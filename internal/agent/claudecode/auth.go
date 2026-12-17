package claudecode

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/proc"
	"go-agents-go/internal/secrets"
)

// AuthKind aliases agent.AuthKind for backward compatibility.
type AuthKind = agent.AuthKind

const (
	AuthNone    = agent.AuthNone
	AuthAccount = agent.AuthAccount
	AuthAPIKey  = agent.AuthAPIKey
)

// DetectBinary searches customPath, PATH, and standard Linux/Windows install directories.
func DetectBinary(customPath string) (string, bool) {
	customPath = strings.TrimSpace(customPath)
	if customPath != "" {
		if info, err := os.Stat(customPath); err == nil && !info.IsDir() {
			return customPath, true
		}
		if p, err := exec.LookPath(customPath); err == nil {
			return p, true
		}
	}

	candidates := []string{"claude"}
	if runtime.GOOS == "windows" {
		candidates = []string{"claude.exe", "claude.cmd", "claude"}
	}
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
	}

	home, _ := os.UserHomeDir()
	var commonPaths []string
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		localAppData := os.Getenv("LOCALAPPDATA")
		commonPaths = []string{
			filepath.Join(appData, "npm", "claude.cmd"),
			filepath.Join(appData, "npm", "claude.exe"),
			filepath.Join(localAppData, "Programs", "claude", "claude.exe"),
			filepath.Join(home, ".claude", "local", "claude.exe"),
		}
	} else {
		commonPaths = []string{
			filepath.Join(home, ".local", "bin", "claude"),
			filepath.Join(home, ".claude", "local", "claude"),
			filepath.Join(home, ".npm-global", "bin", "claude"),
			filepath.Join(home, ".local", "share", "pnpm", "claude"),
			"/usr/local/bin/claude",
		}
	}
	for _, p := range commonPaths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

// CheckAuth determines whether the user is authenticated via API Key (vault/env)
// or via an existing Claude Code account login.
func CheckAuth(binPath string, vault *secrets.Vault) AuthKind {
	if vault != nil {
		if k, err := vault.GetAPIKey(); err == nil && k != "" {
			return AuthAPIKey
		}
	}
	if strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")) != "" {
		return AuthAPIKey
	}

	// Check common Claude Code credential files created by CLI/VS Code login.
	home, _ := os.UserHomeDir()
	if home != "" {
		credFiles := []string{
			filepath.Join(home, ".claude", ".credentials.json"),
			filepath.Join(home, ".claude", "credentials.json"),
		}
		for _, cf := range credFiles {
			if info, err := os.Stat(cf); err == nil && info.Size() > 10 {
				return AuthAccount
			}
		}
		if b, err := os.ReadFile(filepath.Join(home, ".claude.json")); err == nil {
			if strings.Contains(string(b), `"oauthAccount"`) {
				return AuthAccount
			}
		}
	}

	// Fallback: ask `claude auth status` with a short timeout.
	if binPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binPath, "auth", "status")
		configureCmd(cmd)
		out, err := cmd.CombinedOutput()
		if err == nil && strings.Contains(strings.ToLower(string(out)), "logged") {
			return AuthAccount
		}
	}

	return AuthNone
}

// TestConnection verifies the CLI version and current authentication state.
func TestConnection(ctx context.Context, binPath string, vault *secrets.Vault) (string, error) {
	if binPath == "" {
		return "", fmt.Errorf("CLI do Claude Code não encontrado")
	}
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(tctx, binPath, "--version")
	configureCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("falha ao executar claude --version: %v", err)
	}
	ver := strings.TrimSpace(string(out))
	auth := CheckAuth(binPath, vault)
	if auth == AuthNone {
		return fmt.Sprintf("CLI %s detectado, mas ainda não autenticado.", ver), fmt.Errorf("não autenticado")
	}
	return fmt.Sprintf("Conectado! %s (%s)", ver, auth), nil
}

var urlRegex = regexp.MustCompile(`https://[^\s"'<>]+`)

// StartInteractiveLogin runs `claude auth login`, opens any OAuth URL in the
// default browser if emitted, and returns once login completes.
func StartInteractiveLogin(ctx context.Context, binPath string, onStatus func(string)) error {
	if binPath == "" {
		return fmt.Errorf("CLI do Claude Code não encontrado")
	}
	cmd := exec.CommandContext(ctx, binPath, "auth", "login")
	configureCmd(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	opened := false
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if !opened {
			if u := urlRegex.FindString(line); u != "" {
				opened = true
				proc.OpenBrowserURL(u)
				if onStatus != nil {
					onStatus("Navegador aberto para autenticação Anthropic...")
				}
			}
		}
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("login encerrado com erro: %v", err)
	}
	return nil
}
