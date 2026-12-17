package gemini

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/proc"
	"go-agents-go/internal/secrets"
)

// Provider integrates with the local Google Gemini CLI (`gemini`) on Linux and Windows.
type Provider struct {
	mu           sync.RWMutex
	customBinary string
	vault        *secrets.Vault
}

// New creates a Gemini CLI provider with optional custom binary path and secure vault.
func New(customBinary string, vault *secrets.Vault) *Provider {
	return &Provider{
		customBinary: strings.TrimSpace(customBinary),
		vault:        vault,
	}
}

func (p *Provider) ID() agent.ProviderID {
	return agent.ProviderGemini
}

func (p *Provider) Name() string {
	return "Google Gemini"
}

func (p *Provider) Meta() agent.ProviderMeta {
	return agent.ProviderMeta{
		ID:                   agent.ProviderGemini,
		Name:                 "Google Gemini",
		ShortName:            "Gemini",
		Badge:                "GEMINI",
		Description:          "Agente oficial do Google com conta Google gratuita ou GEMINI_API_KEY (AI Studio).",
		NPMPackage:           "@google/gemini-cli",
		LoginLabel:           "Conectar Conta Google (Navegador)",
		APIKeyEnv:            "GEMINI_API_KEY",
		APIKeyPlaceholder:    "AIza... (salva no cofre seguro do SO)",
		VaultKey:             secrets.GeminiAPIKey,
		Models:               []string{"Padrão", "gemini-2.5-pro", "gemini-2.5-flash", "gemini-3-pro-preview", "gemini-3-flash-preview"},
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

	args := []string{
		"-p", finalPrompt,
		"--output-format", "stream-json",
	}
	if opts.SessionID != "" {
		args = append(args, "--resume", opts.SessionID)
	}
	if opts.Model != "" {
		args = append(args, "-m", opts.Model)
	}
	switch opts.Mode {
	case "acceptEdits":
		args = append(args, "--approval-mode", "auto_edit")
	case "bypassPermissions":
		args = append(args, "--yolo")
	case "plan":
		args = append(args, "--approval-mode", "plan")
	}
	return args
}

// writeTempMCPSettings writes a temporary 0600 settings.json for Gemini CLI
// combining the loopback SSH/SFTP MCP HTTP server and/or @playwright/mcp.
func writeTempMCPSettings(opts agent.SendOptions) (string, func(), error) {
	servers := make(map[string]any)
	if opts.MCPURL != "" {
		serverName := strings.TrimSpace(opts.MCPServerName)
		if serverName == "" {
			serverName = "remote-ssh"
		}
		srvCfg := map[string]any{
			"httpUrl": opts.MCPURL,
		}
		if opts.MCPToken != "" {
			srvCfg["headers"] = map[string]string{
				"Authorization": "Bearer " + opts.MCPToken,
			}
		}
		servers[serverName] = srvCfg
	}
	if opts.PlaywrightEnabled {
		pwArgs := []string{"-y", "@playwright/mcp@latest"}
		if opts.PlaywrightHeadless {
			pwArgs = append(pwArgs, "--headless")
		}
		servers["playwright"] = map[string]any{
			"command": "npx",
			"args":    pwArgs,
		}
	}
	cfg := map[string]any{
		"mcpServers": servers,
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", nil, err
	}
	dir := filepath.Join(os.TempDir(), "go-agents-go-gemini-mcp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(dir, "settings-*.json")
	if err != nil {
		return "", nil, err
	}
	path := f.Name()
	_ = f.Chmod(0o600)
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", nil, err
	}
	_ = f.Close()
	return path, func() { _ = os.Remove(path) }, nil
}

// Send executes a single turn against `gemini -p ... --output-format stream-json`
// and streams normalized events over the returned channel.
func (p *Provider) Send(ctx context.Context, prompt string, opts agent.SendOptions) (<-chan agent.Event, error) {
	binPath, ok := p.Available()
	if !ok {
		return nil, fmt.Errorf("CLI do Google Gemini não encontrado. Instale em Configurações → Agentes ou rode: npm i -g @google/gemini-cli")
	}

	args := buildArgs(prompt, opts)
	cmd := exec.Command(binPath, args...)
	proc.ConfigureCmd(cmd)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}

	env := os.Environ()
	var cleanupMCP func()
	if opts.MCPURL != "" || opts.PlaywrightEnabled {
		if cfgPath, cleanup, err := writeTempMCPSettings(opts); err == nil {
			env = append(env, "GEMINI_CLI_SYSTEM_SETTINGS_PATH="+cfgPath)
			cleanupMCP = cleanup
		}
	}

	if p.vault != nil {
		if apiKey, err := p.vault.GetSecret(secrets.GeminiAPIKey); err == nil && apiKey != "" {
			env = append(env, "GEMINI_API_KEY="+apiKey)
		}
	}
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		if cleanupMCP != nil {
			cleanupMCP()
		}
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		if cleanupMCP != nil {
			cleanupMCP()
		}
		return nil, fmt.Errorf("iniciar gemini: %w", err)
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
		if cleanupMCP != nil {
			defer cleanupMCP()
		}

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
