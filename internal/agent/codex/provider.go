package codex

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
	"go-agents-go/internal/agent/proc"
	"go-agents-go/internal/secrets"
)

// Provider integrates with the local OpenAI Codex CLI (`codex`) on Linux and Windows.
type Provider struct {
	mu           sync.RWMutex
	customBinary string
	vault        *secrets.Vault
}

// New creates a ChatGPT/Codex provider with optional custom binary path and secure vault.
func New(customBinary string, vault *secrets.Vault) *Provider {
	return &Provider{
		customBinary: strings.TrimSpace(customBinary),
		vault:        vault,
	}
}

func (p *Provider) ID() agent.ProviderID {
	return agent.ProviderCodex
}

func (p *Provider) Name() string {
	return "ChatGPT (Codex)"
}

func (p *Provider) Meta() agent.ProviderMeta {
	return agent.ProviderMeta{
		ID:                   agent.ProviderCodex,
		Name:                 "ChatGPT (Codex)",
		ShortName:            "Codex",
		Badge:                "CODEX",
		Description:          "Agente oficial da OpenAI usando sua conta ChatGPT Plus/Pro ou OPENAI_API_KEY.",
		NPMPackage:           "@openai/codex",
		LoginLabel:           "Conectar Conta ChatGPT (Navegador)",
		APIKeyEnv:            "OPENAI_API_KEY",
		APIKeyPlaceholder:    "sk-... (salva no cofre seguro do SO)",
		VaultKey:             secrets.OpenAIAPIKey,
		Models:               []string{"Padrão", "gpt-5.3-codex", "gpt-5.2-codex", "gpt-5.1-codex", "o3", "o4-mini"},
		SupportsResume:       true,
		SupportsMCP:          true,
		SupportsAllowedTools: false,
	}
}

func (p *Provider) SetCustomBinary(path string) {
	p.mu.Lock()
	p.customBinary = strings.TrimSpace(path)
	p.mu.Unlock()
}

func (p *Provider) Available() (string, bool) {
	p.mu.RLock()
	custom := p.customBinary
	p.mu.RUnlock()
	return DetectBinary(custom)
}

func (p *Provider) AuthStatus() agent.AuthKind {
	bin, _ := p.Available()
	return CheckAuth(bin, p.vault)
}

func (p *Provider) TestConnection(ctx context.Context) (string, error) {
	bin, _ := p.Available()
	return TestConnection(ctx, bin, p.vault)
}

func (p *Provider) StartInteractiveLogin(ctx context.Context, onStatus func(string)) error {
	bin, _ := p.Available()
	return StartInteractiveLogin(ctx, bin, onStatus)
}

func buildArgs(prompt string, opts agent.SendOptions) []string {
	finalPrompt := prompt
	if strings.TrimSpace(opts.AppendSystemPrompt) != "" {
		finalPrompt = "[Instruções de ambiente]\n" + strings.TrimSpace(opts.AppendSystemPrompt) + "\n\n[Pedido do usuário]\n" + prompt
	}

	var args []string
	if opts.SessionID != "" {
		args = append(args, "exec", "resume")
	} else {
		args = append(args, "exec")
	}

	args = append(args, "--json", "--skip-git-repo-check")

	if opts.Model != "" {
		args = append(args, "-m", opts.Model)
	}

	// Map app modes to Codex sandbox / approval flags.
	switch opts.Mode {
	case "plan":
		args = append(args, "--sandbox", "read-only")
	case "acceptEdits":
		args = append(args, "--full-auto")
	case "bypassPermissions":
		args = append(args, "--dangerously-bypass-approvals-and-sandbox")
	default:
		args = append(args, "--sandbox", "workspace-write")
	}

	if opts.WorkDir != "" && opts.SessionID == "" {
		args = append(args, "-C", opts.WorkDir)
	}

	// Inject embedded loopback MCP server (e.g. remote SSH/SFTP bridge) via inline -c overrides
	// so we never pollute the user's global ~/.codex/config.toml.
	if opts.MCPURL != "" {
		srvName := strings.TrimSpace(opts.MCPServerName)
		if srvName == "" {
			srvName = "remote-ssh"
		}
		args = append(args,
			"-c", fmt.Sprintf(`mcp_servers.%s.url=%q`, srvName, opts.MCPURL),
		)
		if opts.MCPToken != "" {
			args = append(args,
				"-c", fmt.Sprintf(`mcp_servers.%s.http_headers.Authorization=%q`, srvName, "Bearer "+opts.MCPToken),
			)
		}
	}

	if opts.PlaywrightEnabled {
		pwArgs := `["-y","@playwright/mcp@latest"]`
		if opts.PlaywrightHeadless {
			pwArgs = `["-y","@playwright/mcp@latest","--headless"]`
		}
		args = append(args,
			"-c", `mcp_servers.playwright.command="npx"`,
			"-c", `mcp_servers.playwright.args=`+pwArgs,
		)
	}

	if opts.SessionID != "" {
		args = append(args, opts.SessionID, finalPrompt)
	} else {
		args = append(args, finalPrompt)
	}
	return args
}

// Send executes a single turn against `codex exec --json` and streams normalized events.
func (p *Provider) Send(ctx context.Context, prompt string, opts agent.SendOptions) (<-chan agent.Event, error) {
	binPath, ok := p.Available()
	if !ok {
		return nil, fmt.Errorf("CLI do ChatGPT/Codex não encontrado. Instale em Configurações → Agentes ou rode: npm i -g @openai/codex")
	}

	args := buildArgs(prompt, opts)
	cmd := exec.Command(binPath, args...)
	proc.ConfigureCmd(cmd)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}

	if p.vault != nil {
		if apiKey, err := p.vault.GetSecret(secrets.OpenAIAPIKey); err == nil && apiKey != "" {
			cmd.Env = append(os.Environ(), "OPENAI_API_KEY="+apiKey)
		}
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("iniciar codex: %w", err)
	}

	doneWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			proc.KillProcessTree(cmd)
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
