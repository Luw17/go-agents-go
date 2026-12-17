package claudecode

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/secrets"
)

// Provider integrates with the local Claude Code CLI (`claude`) on Linux and Windows.
type Provider struct {
	mu           sync.RWMutex
	customBinary string
	vault        *secrets.Vault
}

// New creates a Claude Code provider with optional custom binary path and secure vault.
func New(customBinary string, vault *secrets.Vault) *Provider {
	return &Provider{
		customBinary: customBinary,
		vault:        vault,
	}
}

func (p *Provider) SetCustomBinary(path string) {
	p.mu.Lock()
	p.customBinary = strings.TrimSpace(path)
	p.mu.Unlock()
}

func (p *Provider) ID() agent.ProviderID {
	return agent.ProviderClaude
}

func (p *Provider) Name() string {
	return "Claude Code"
}

func (p *Provider) Meta() agent.ProviderMeta {
	return agent.ProviderMeta{
		ID:                   agent.ProviderClaude,
		Name:                 "Claude Code",
		ShortName:            "Claude",
		Badge:                "CLAUDE",
		Description:          "Agente oficial da Anthropic para edição, refatoração e depuração de código.",
		NPMPackage:           "@anthropic-ai/claude-code",
		LoginLabel:           "Conectar Conta Anthropic (Navegador)",
		APIKeyEnv:            "ANTHROPIC_API_KEY",
		APIKeyPlaceholder:    "sk-ant-api03-... (salva no cofre seguro do SO)",
		VaultKey:             secrets.AnthropicAPIKey,
		Models:               []string{"Padrão", "sonnet", "opus", "haiku"},
		SupportsResume:       true,
		SupportsMCP:          true,
		SupportsAllowedTools: true,
	}
}

// Available checks whether the `claude` CLI is installed and reachable.
func (p *Provider) Available() (string, bool) {
	p.mu.RLock()
	custom := p.customBinary
	p.mu.RUnlock()
	return DetectBinary(custom)
}

// AuthStatus returns the current authentication state.
func (p *Provider) AuthStatus() agent.AuthKind {
	bin, _ := p.Available()
	return CheckAuth(bin, p.vault)
}

// TestConnection verifies the CLI version and authentication state.
func (p *Provider) TestConnection(ctx context.Context) (string, error) {
	bin, _ := p.Available()
	return TestConnection(ctx, bin, p.vault)
}

// StartInteractiveLogin starts `claude auth login` and opens the OAuth URL in the browser.
func (p *Provider) StartInteractiveLogin(ctx context.Context, onStatus func(string)) error {
	bin, _ := p.Available()
	return StartInteractiveLogin(ctx, bin, onStatus)
}

func buildArgs(prompt string, opts agent.SendOptions) []string {
	args := []string{
		"-p", prompt,
		"--output-format", "stream-json",
		"--verbose",
	}
	if opts.SessionID != "" {
		args = append(args, "--resume", opts.SessionID)
	}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	if opts.Mode != "" && opts.Mode != "default" {
		args = append(args, "--permission-mode", opts.Mode)
	}
	if opts.MCPConfigPath != "" {
		args = append(args, "--mcp-config", opts.MCPConfigPath)
	}
	if opts.AppendSystemPrompt != "" {
		args = append(args, "--append-system-prompt", opts.AppendSystemPrompt)
	}
	if len(opts.ExtraDirs) > 0 {
		seenDir := make(map[string]bool, len(opts.ExtraDirs))
		for _, d := range opts.ExtraDirs {
			d = strings.TrimSpace(d)
			if d == "" || seenDir[d] {
				continue
			}
			seenDir[d] = true
			args = append(args, "--add-dir", d)
		}
	}
	if opts.Mode != "bypassPermissions" && len(opts.AllowedTools) > 0 {
		seen := make(map[string]bool, len(opts.AllowedTools))
		var tools []string
		for _, t := range opts.AllowedTools {
			t = strings.TrimSpace(t)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			tools = append(tools, t)
		}
		if len(tools) > 0 {
			// Single comma-separated argument works reliably on both Linux and Windows (including claude.cmd).
			args = append(args, "--allowedTools", strings.Join(tools, ","))
		}
	}
	return args
}

// Send executes a single turn against `claude -p --output-format stream-json --verbose`
// and streams normalized events over the returned channel.
func (p *Provider) Send(ctx context.Context, prompt string, opts agent.SendOptions) (<-chan agent.Event, error) {
	binPath, ok := p.Available()
	if !ok {
		return nil, fmt.Errorf("CLI do Claude Code não encontrado. Instale (`npm i -g @anthropic-ai/claude-code`) ou configure o caminho em Configurações")
	}

	args := buildArgs(prompt, opts)

	cmd := exec.Command(binPath, args...)
	configureCmd(cmd)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}

	// Inject API key from secure vault ONLY into subprocess environment (never logged).
	if p.vault != nil {
		if apiKey, err := p.vault.GetAPIKey(); err == nil && apiKey != "" {
			cmd.Env = append(os.Environ(), "ANTHROPIC_API_KEY="+apiKey)
		}
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("iniciar claude: %w", err)
	}

	// Watch context cancellation and terminate the entire process tree cleanly
	// so no child node/test processes are ever orphaned.
	doneWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			killProcessTree(cmd)
		case <-doneWatch:
		}
	}()

	out := make(chan agent.Event, 64)
	go func() {
		defer close(out)
		defer close(doneWatch)

		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

		for scanner.Scan() {
			events, parseErr := ParseStreamLine(scanner.Bytes())
			if parseErr != nil {
				continue
			}
			for _, ev := range events {
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}

		waitErr := cmd.Wait()
		if waitErr != nil && ctx.Err() == nil {
			errMsg := strings.TrimSpace(stderrBuf.String())
			if errMsg == "" {
				errMsg = waitErr.Error()
			}
			out <- agent.Event{
				Kind: agent.EventError,
				Err:  fmt.Errorf("%s", errMsg),
			}
		}
	}()

	return out, nil
}
