package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"go-agents-go/internal/store"
	"go-agents-go/internal/workspace"
)

const (
	dialTimeout    = 15 * time.Second
	maxReadBytes   = 512 * 1024
	defaultExecOut = 128 * 1024
)

var ignoredRemoteDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	".venv":        true,
	"venv":         true,
	"dist":         true,
	"build":        true,
	".next":        true,
	"target":       true,
	"cache":        true,
}

// DirEntry describes a file or folder returned by remote_list_dir.
type DirEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

// WriteOptions controls write safety overrides.
type WriteOptions struct {
	ForceConflict     bool
	ForceOutsideScope bool
}

// Client manages an SSH + SFTP connection to a single remote project.
type Client struct {
	mu       sync.Mutex
	cfg      store.SSHConfig
	secret   string // password or private key passphrase (kept in memory only)
	sshCli   *ssh.Client
	sftpCli  *sftp.Client
	agentEnd func()
	lastErr  string
	tracker  *ConflictTracker
}

// NewClient constructs a Client for cfg (connection is established lazily on Connect/operation).
func NewClient(cfg store.SSHConfig, secret string) *Client {
	return &Client{
		cfg:     cfg,
		secret:  secret,
		tracker: NewConflictTracker(),
	}
}

// Config returns a copy of the SSH configuration.
func (c *Client) Config() store.SSHConfig {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// Tracker returns the optimistic-locking ConflictTracker shared by MCP and editor.
func (c *Client) Tracker() *ConflictTracker {
	return c.tracker
}

// Connected reports whether the SSH + SFTP session is currently alive.
func (c *Client) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sshCli != nil && c.sftpCli != nil
}

// LastError returns the most recent connection error message, if any.
func (c *Client) LastError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastErr
}

// Connect establishes (or reuses) the SSH + SFTP connection.
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ensureConnectedLocked(ctx)
}

func (c *Client) ensureConnectedLocked(ctx context.Context) error {
	if c.sshCli != nil && c.sftpCli != nil {
		// Quick liveness probe via SFTP Getwd.
		if _, err := c.sftpCli.Getwd(); err == nil {
			return nil
		}
		c.closeLocked()
	}

	resolved := ResolveSSHConfig(c.cfg.Host, c.cfg.User, c.cfg.Port, c.cfg.KeyPath)
	if resolved.HostName == "" {
		c.lastErr = "host SSH não configurado"
		return errors.New(c.lastErr)
	}

	authMethods, agentCleanup := buildAuthMethods(resolved.IdentityFiles, c.secret)
	if len(authMethods) == 0 {
		c.lastErr = "nenhum método de autenticação SSH disponível (configure chave SSH, ssh-agent ou senha)"
		return errors.New(c.lastErr)
	}

	sshCfg := &ssh.ClientConfig{
		User:            resolved.User,
		Auth:            authMethods,
		HostKeyCallback: buildHostKeyCallback(),
		Timeout:         dialTimeout,
	}

	addr := net.JoinHostPort(resolved.HostName, fmt.Sprintf("%d", resolved.Port))
	dialer := net.Dialer{Timeout: dialTimeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		if agentCleanup != nil {
			agentCleanup()
		}
		c.lastErr = fmt.Sprintf("falha ao conectar em %s: %v", addr, err)
		return errors.New(c.lastErr)
	}

	clientConn, chans, reqs, err := ssh.NewClientConn(rawConn, addr, sshCfg)
	if err != nil {
		_ = rawConn.Close()
		if agentCleanup != nil {
			agentCleanup()
		}
		c.lastErr = fmt.Sprintf("falha na autenticação SSH (%s@%s): %v", resolved.User, addr, err)
		return errors.New(c.lastErr)
	}

	sshCli := ssh.NewClient(clientConn, chans, reqs)
	sftpCli, err := sftp.NewClient(sshCli)
	if err != nil {
		_ = sshCli.Close()
		if agentCleanup != nil {
			agentCleanup()
		}
		c.lastErr = fmt.Sprintf("falha ao abrir subsistema SFTP: %v", err)
		return errors.New(c.lastErr)
	}

	c.sshCli = sshCli
	c.sftpCli = sftpCli
	c.agentEnd = agentCleanup
	c.lastErr = ""
	return nil
}

// Close closes the SFTP and SSH connections cleanly.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
}

func (c *Client) closeLocked() {
	if c.sftpCli != nil {
		_ = c.sftpCli.Close()
		c.sftpCli = nil
	}
	if c.sshCli != nil {
		_ = c.sshCli.Close()
		c.sshCli = nil
	}
	if c.agentEnd != nil {
		c.agentEnd()
		c.agentEnd = nil
	}
}

// TestConnection connects, verifies BasePath exists, and reports Git branch if present.
func (c *Client) TestConnection(ctx context.Context) (string, error) {
	if err := c.Connect(ctx); err != nil {
		return "", err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	base := CleanRemotePath(c.cfg.BasePath)
	c.mu.Unlock()

	info, err := sftpCli.Stat(base)
	if err != nil {
		return "", fmt.Errorf("conectado via SSH, mas BasePath %q não encontrado: %w", base, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("BasePath %q não é um diretório", base)
	}

	branch := c.GitBranch(ctx)
	if branch != "" {
		return fmt.Sprintf("Conectado! BasePath OK • branch Git: %s", branch), nil
	}
	return "Conectado! BasePath acessível via SFTP.", nil
}

// ListDir lists immediate entries of a directory inside BasePath.
func (c *Client) ListDir(ctx context.Context, reqPath string) ([]DirEntry, error) {
	full, err := ResolvePath(c.cfg.BasePath, reqPath)
	if err != nil {
		return nil, err
	}
	if err := c.Connect(ctx); err != nil {
		return nil, err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	c.mu.Unlock()

	infos, err := sftpCli.ReadDir(full)
	if err != nil {
		return nil, fmt.Errorf("sftp ReadDir %q: %w", full, err)
	}

	entries := make([]DirEntry, 0, len(infos))
	for _, info := range infos {
		p := path.Join(full, info.Name())
		entries = append(entries, DirEntry{
			Name:    info.Name(),
			Path:    RelativeToBase(c.cfg.BasePath, p),
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

// ListFiles walks BasePath over SFTP (up to maxFiles) for the inspector file tree.
func (c *Client) ListFiles(ctx context.Context, maxFiles int) ([]workspace.FileEntry, error) {
	if maxFiles <= 0 {
		maxFiles = 250
	}
	if err := c.Connect(ctx); err != nil {
		return nil, err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	base := CleanRemotePath(c.cfg.BasePath)
	c.mu.Unlock()

	statusMap := c.GitStatus(ctx)

	var entries []workspace.FileEntry
	walker := sftpCli.Walk(base)
	for walker.Step() {
		if ctx.Err() != nil {
			break
		}
		if err := walker.Err(); err != nil {
			continue
		}
		stat := walker.Stat()
		if stat == nil {
			continue
		}
		p := walker.Path()
		name := stat.Name()
		if stat.IsDir() {
			if p != base && (ignoredRemoteDirs[name] || strings.HasPrefix(name, ".")) {
				walker.SkipDir()
			}
			continue
		}
		rel := RelativeToBase(base, p)
		entries = append(entries, workspace.FileEntry{
			RelPath: rel,
			Status:  statusMap[rel],
		})
		if len(entries) >= maxFiles {
			break
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		mi := entries[i].Status != ""
		mj := entries[j].Status != ""
		if mi != mj {
			return mi
		}
		return entries[i].RelPath < entries[j].RelPath
	})
	return entries, nil
}

// ReadFile reads a remote text file via SFTP and records its snapshot for optimistic locking.
func (c *Client) ReadFile(ctx context.Context, reqPath string) (string, FileSnapshot, error) {
	full, err := ResolvePath(c.cfg.BasePath, reqPath)
	if err != nil {
		return "", FileSnapshot{}, err
	}
	if err := c.Connect(ctx); err != nil {
		return "", FileSnapshot{}, err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	c.mu.Unlock()

	info, err := sftpCli.Stat(full)
	if err != nil {
		return "", FileSnapshot{}, fmt.Errorf("sftp Stat %q: %w", full, err)
	}
	if info.IsDir() {
		return "", FileSnapshot{}, fmt.Errorf("%q é um diretório", reqPath)
	}

	f, err := sftpCli.Open(full)
	if err != nil {
		return "", FileSnapshot{}, fmt.Errorf("sftp Open %q: %w", full, err)
	}
	defer f.Close()

	var raw []byte
	truncated := false
	if info.Size() > maxReadBytes {
		raw = make([]byte, maxReadBytes)
		n, _ := io.ReadFull(f, raw)
		raw = raw[:n]
		truncated = true
	} else {
		raw, err = io.ReadAll(f)
		if err != nil {
			return "", FileSnapshot{}, fmt.Errorf("sftp Read %q: %w", full, err)
		}
	}

	if bytes.IndexByte(raw, 0) >= 0 {
		return "(arquivo binário)", FileSnapshot{Path: full, ModTime: info.ModTime(), Size: info.Size()}, nil
	}

	snap := FileSnapshot{
		Path:    full,
		ModTime: info.ModTime(),
		Size:    info.Size(),
		SHA256:  HashBytes(raw),
	}
	if !truncated {
		c.tracker.Record(snap)
	}

	text := string(raw)
	if truncated {
		text += "\n\n// ... arquivo truncado (maior que 512 KB) ..."
	}
	return text, snap, nil
}

// WriteFile writes content to a remote file via SFTP, enforcing WritePaths and optimistic locking.
func (c *Client) WriteFile(ctx context.Context, reqPath, content string, opts WriteOptions) (FileSnapshot, error) {
	full, err := ResolvePath(c.cfg.BasePath, reqPath)
	if err != nil {
		return FileSnapshot{}, err
	}
	if !opts.ForceOutsideScope {
		if err := CheckWriteScope(c.cfg.BasePath, c.cfg.WritePaths, full); err != nil {
			return FileSnapshot{}, err
		}
	}
	if err := c.Connect(ctx); err != nil {
		return FileSnapshot{}, err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	c.mu.Unlock()

	if !opts.ForceConflict {
		if info, statErr := sftpCli.Stat(full); statErr == nil {
			err := c.tracker.CheckBeforeWrite(full, info.ModTime(), info.Size(), func() ([]byte, error) {
				f, oerr := sftpCli.Open(full)
				if oerr != nil {
					return nil, oerr
				}
				defer f.Close()
				return io.ReadAll(f)
			})
			if err != nil {
				return FileSnapshot{}, err
			}
		}
	}

	// Ensure parent directory exists.
	parentDir := path.Dir(full)
	if parentDir != "" && parentDir != "/" {
		_ = sftpCli.MkdirAll(parentDir)
	}

	f, err := sftpCli.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("sftp WriteFile %q: %w", full, err)
	}
	data := []byte(content)
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return FileSnapshot{}, fmt.Errorf("sftp write %q: %w", full, err)
	}
	if err := f.Close(); err != nil {
		return FileSnapshot{}, fmt.Errorf("sftp close %q: %w", full, err)
	}

	info, _ := sftpCli.Stat(full)
	snap := FileSnapshot{
		Path:   full,
		Size:   int64(len(data)),
		SHA256: HashBytes(data),
	}
	if info != nil {
		snap.ModTime = info.ModTime()
		snap.Size = info.Size()
	}
	c.tracker.Record(snap)
	return snap, nil
}

// EditFile performs a targeted string replacement in a remote file with optimistic locking.
func (c *Client) EditFile(ctx context.Context, reqPath, oldText, newText string, replaceAll bool, opts WriteOptions) (FileSnapshot, error) {
	if oldText == "" {
		return FileSnapshot{}, fmt.Errorf("old_text não pode ser vazio")
	}
	full, err := ResolvePath(c.cfg.BasePath, reqPath)
	if err != nil {
		return FileSnapshot{}, err
	}
	if !opts.ForceOutsideScope {
		if err := CheckWriteScope(c.cfg.BasePath, c.cfg.WritePaths, full); err != nil {
			return FileSnapshot{}, err
		}
	}
	if err := c.Connect(ctx); err != nil {
		return FileSnapshot{}, err
	}
	c.mu.Lock()
	sftpCli := c.sftpCli
	c.mu.Unlock()

	info, err := sftpCli.Stat(full)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("sftp Stat %q: %w", full, err)
	}
	f, err := sftpCli.Open(full)
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("sftp Open %q: %w", full, err)
	}
	raw, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return FileSnapshot{}, fmt.Errorf("sftp Read %q: %w", full, err)
	}

	if !opts.ForceConflict {
		if err := c.tracker.CheckBeforeWrite(full, info.ModTime(), info.Size(), func() ([]byte, error) {
			return raw, nil
		}); err != nil {
			return FileSnapshot{}, err
		}
	}

	content := string(raw)
	count := strings.Count(content, oldText)
	if count == 0 {
		return FileSnapshot{}, fmt.Errorf("trecho old_text não encontrado em %q", reqPath)
	}
	if count > 1 && !replaceAll {
		return FileSnapshot{}, fmt.Errorf("old_text aparece %d vezes em %q; forneça mais contexto ou use replace_all=true", count, reqPath)
	}

	var updated string
	if replaceAll {
		updated = strings.ReplaceAll(content, oldText, newText)
	} else {
		updated = strings.Replace(content, oldText, newText, 1)
	}

	// WriteFile will record the new snapshot; we already checked conflict above.
	opts.ForceConflict = true
	return c.WriteFile(ctx, reqPath, updated, opts)
}

// Grep searches for pattern directly on the remote server via SSH (uses rg if available, else grep).
func (c *Client) Grep(ctx context.Context, pattern, subPath string, maxResults int) (string, error) {
	if strings.TrimSpace(pattern) == "" {
		return "", fmt.Errorf("pattern não pode ser vazio")
	}
	target, err := ResolvePath(c.cfg.BasePath, subPath)
	if err != nil {
		return "", err
	}
	if maxResults <= 0 || maxResults > 200 {
		maxResults = 80
	}
	qPat := shellQuote(pattern)
	qDir := shellQuote(target)
	cmd := fmt.Sprintf(
		"if command -v rg >/dev/null 2>&1; then rg -n --no-heading --max-count 50 %s %s | head -n %d; else grep -rnE --exclude-dir=.git --exclude-dir=node_modules --exclude-dir=vendor %s %s | head -n %d; fi",
		qPat, qDir, maxResults, qPat, qDir, maxResults,
	)
	stdout, stderr, _, runErr := c.runRawSSH(ctx, cmd)
	if runErr != nil && stdout == "" {
		if stderr != "" {
			return "", fmt.Errorf("remote_grep: %s", strings.TrimSpace(stderr))
		}
		return "(nenhuma correspondência encontrada)", nil
	}
	if strings.TrimSpace(stdout) == "" {
		return "(nenhuma correspondência encontrada)", nil
	}
	return stdout, nil
}

// Find searches for files by name pattern directly on the remote server via SSH.
func (c *Client) Find(ctx context.Context, namePattern, subPath string, maxResults int) (string, error) {
	target, err := ResolvePath(c.cfg.BasePath, subPath)
	if err != nil {
		return "", err
	}
	if maxResults <= 0 || maxResults > 300 {
		maxResults = 100
	}
	if strings.TrimSpace(namePattern) == "" {
		namePattern = "*"
	}
	cmd := fmt.Sprintf(
		"find %s -maxdepth 8 \\( -name .git -o -name node_modules -o -name vendor \\) -prune -o -iname %s -print | head -n %d",
		shellQuote(target), shellQuote(namePattern), maxResults,
	)
	stdout, stderr, _, runErr := c.runRawSSH(ctx, cmd)
	if runErr != nil && stdout == "" {
		return "", fmt.Errorf("remote_find: %s (%v)", strings.TrimSpace(stderr), runErr)
	}
	if strings.TrimSpace(stdout) == "" {
		return "(nenhum arquivo encontrado)", nil
	}
	return stdout, nil
}

// Exec runs an arbitrary shell command on the remote server inside BasePath[/subDir].
// Respects cfg.AllowExec.
func (c *Client) Exec(ctx context.Context, command, subDir string) (string, string, int, error) {
	if !c.cfg.AllowExec {
		return "", "", 1, fmt.Errorf("execução de comandos SSH (remote_exec) está desabilitada nas configurações deste projeto")
	}
	workDir, err := ResolvePath(c.cfg.BasePath, subDir)
	if err != nil {
		return "", "", 1, err
	}
	fullCmd := fmt.Sprintf("cd %s && %s", shellQuote(workDir), command)
	return c.runRawSSH(ctx, fullCmd)
}

// GitBranch returns the remote repository's current branch name, or "" if unavailable.
func (c *Client) GitBranch(ctx context.Context) string {
	cmd := fmt.Sprintf("git -C %s rev-parse --abbrev-ref HEAD 2>/dev/null", shellQuote(CleanRemotePath(c.cfg.BasePath)))
	out, _, code, err := c.runRawSSH(ctx, cmd)
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

// GitStatus returns remote `git status --porcelain` parsed into relPath -> status.
func (c *Client) GitStatus(ctx context.Context) map[string]string {
	cmd := fmt.Sprintf("git -C %s status --porcelain 2>/dev/null", shellQuote(CleanRemotePath(c.cfg.BasePath)))
	out, _, code, err := c.runRawSSH(ctx, cmd)
	if err != nil || code != 0 {
		return make(map[string]string)
	}
	return workspace.ParseGitStatus(out)
}

// GitDiff returns remote `git diff HEAD --no-color` parsed for the inspector Diff tab.
func (c *Client) GitDiff(ctx context.Context) ([]workspace.DiffLine, int) {
	base := shellQuote(CleanRemotePath(c.cfg.BasePath))
	cmd := fmt.Sprintf("git -C %s diff HEAD --no-color 2>/dev/null || git -C %s diff --no-color 2>/dev/null", base, base)
	out, _, _, err := c.runRawSSH(ctx, cmd)
	if err != nil {
		return nil, 0
	}
	return workspace.ParseGitDiff(out)
}

func (c *Client) runRawSSH(ctx context.Context, command string) (string, string, int, error) {
	if err := c.Connect(ctx); err != nil {
		return "", "", 1, err
	}
	c.mu.Lock()
	sshCli := c.sshCli
	c.mu.Unlock()

	sess, err := sshCli.NewSession()
	if err != nil {
		return "", "", 1, fmt.Errorf("ssh session: %w", err)
	}
	defer sess.Close()

	var stdout, stderr limitedBuffer
	stdout.max = defaultExecOut
	stderr.max = defaultExecOut
	sess.Stdout = &stdout
	sess.Stderr = &stderr

	done := make(chan error, 1)
	go func() {
		done <- sess.Run(command)
	}()

	select {
	case <-ctx.Done():
		_ = sess.Signal(ssh.SIGKILL)
		_ = sess.Close()
		return stdout.String(), stderr.String(), 130, ctx.Err()
	case err := <-done:
		code := 0
		if err != nil {
			var exitErr *ssh.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitStatus()
			} else {
				code = 1
			}
		}
		return stdout.String(), stderr.String(), code, err
	}
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.max - l.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			l.buf.Write(p)
		} else {
			l.buf.Write(p[:rem])
			l.buf.WriteString("\n... (saída truncada)")
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string {
	return l.buf.String()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func buildAuthMethods(identityFiles []string, secret string) ([]ssh.AuthMethod, func()) {
	var methods []ssh.AuthMethod
	var cleanup func()

	// 1. Try ssh-agent first (standard on Linux/macOS).
	if am, cl, ok := sshAgentAuth(); ok {
		methods = append(methods, am)
		cleanup = cl
	}

	// 2. Try explicit/config identity files plus default ~/.ssh/id_* keys.
	home, _ := os.UserHomeDir()
	candidates := append([]string(nil), identityFiles...)
	defaults := []string{
		filepath.Join(home, ".ssh", "id_ed25519"),
		filepath.Join(home, ".ssh", "id_rsa"),
		filepath.Join(home, ".ssh", "id_ecdsa"),
	}
	for _, d := range defaults {
		if !containsStr(candidates, d) {
			candidates = append(candidates, d)
		}
	}

	var signers []ssh.Signer
	for _, keyPath := range candidates {
		raw, err := os.ReadFile(keyPath)
		if err != nil {
			continue
		}
		signer, err := ssh.ParsePrivateKey(raw)
		if err != nil && secret != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(secret))
		}
		if err == nil && signer != nil {
			signers = append(signers, signer)
		}
	}
	if len(signers) > 0 {
		methods = append(methods, ssh.PublicKeys(signers...))
	}

	// 3. Password & keyboard-interactive fallback when secret is provided.
	if secret != "" {
		methods = append(methods, ssh.Password(secret))
		methods = append(methods, ssh.KeyboardInteractive(func(user, instruction string, questions []string, echos []bool) ([]string, error) {
			answers := make([]string, len(questions))
			for i := range questions {
				answers[i] = secret
			}
			return answers, nil
		}))
	}

	return methods, cleanup
}

func buildHostKeyCallback() ssh.HostKeyCallback {
	home, err := os.UserHomeDir()
	if err == nil {
		khPath := filepath.Join(home, ".ssh", "known_hosts")
		if cb, err := knownhosts.New(khPath); err == nil {
			return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
				err := cb(hostname, remote, key)
				if err == nil {
					return nil
				}
				var keyErr *knownhosts.KeyError
				if errors.As(err, &keyErr) && len(keyErr.Want) == 0 {
					// Unknown host (not yet in known_hosts): allow first connection (TOFU) for dev VPN servers.
					return nil
				}
				return err
			}
		}
	}
	// If ~/.ssh/known_hosts does not exist yet, allow connection (dev VPN environment).
	return ssh.InsecureIgnoreHostKey()
}
