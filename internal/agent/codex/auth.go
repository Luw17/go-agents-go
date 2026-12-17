package codex

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/proc"
	"go-agents-go/internal/secrets"
)

// DetectBinary searches customPath, PATH, and standard Linux/Windows directories for `codex`.
func DetectBinary(customPath string) (string, bool) {
	return proc.FindBinary(
		customPath,
		[]string{"codex"},
		[]string{"codex.exe", "codex.cmd", "codex"},
		nil,
		nil,
	)
}

// CheckAuth determines whether Codex CLI is authenticated via OPENAI_API_KEY
// or via an existing ChatGPT account login (`~/.codex/auth.json`).
func CheckAuth(binPath string, vault *secrets.Vault) agent.AuthKind {
	if vault != nil {
		if k, err := vault.GetSecret(secrets.OpenAIAPIKey); err == nil && k != "" {
			return agent.AuthAPIKey
		}
	}
	if strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) != "" {
		return agent.AuthAPIKey
	}

	codexHome := strings.TrimSpace(os.Getenv("CODEX_HOME"))
	if codexHome == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			codexHome = filepath.Join(home, ".codex")
		}
	}
	if codexHome != "" {
		authFile := filepath.Join(codexHome, "auth.json")
		if b, err := os.ReadFile(authFile); err == nil && len(b) > 10 {
			s := string(b)
			if strings.Contains(s, "access_token") || strings.Contains(s, "OPENAI_API_KEY") || strings.Contains(s, "tokens") {
				return agent.AuthAccount
			}
		}
	}

	if binPath != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binPath, "login", "status")
		proc.ConfigureCmd(cmd)
		out, err := cmd.CombinedOutput()
		low := strings.ToLower(string(out))
		if err == nil && (strings.Contains(low, "logged in") || strings.Contains(low, "authenticated") || strings.Contains(low, "chatgpt")) {
			return agent.AuthAccount
		}
	}

	return agent.AuthNone
}

// TestConnection verifies the Codex CLI version and current authentication state.
func TestConnection(ctx context.Context, binPath string, vault *secrets.Vault) (string, error) {
	if binPath == "" {
		return "", fmt.Errorf("CLI do ChatGPT/Codex não encontrado")
	}
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(tctx, binPath, "--version")
	proc.ConfigureCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("falha ao executar codex --version: %v", err)
	}
	ver := strings.TrimSpace(string(out))
	auth := CheckAuth(binPath, vault)
	if auth == agent.AuthNone {
		return fmt.Sprintf("CLI %s detectado, mas ainda não autenticado.", ver), fmt.Errorf("não autenticado")
	}
	return fmt.Sprintf("Conectado! %s (%s)", ver, auth), nil
}

var urlRegex = regexp.MustCompile(`https://[^\s"'<>]+`)

// StartInteractiveLogin runs `codex login`, opens any OAuth URL in the default browser,
// and waits for login completion.
func StartInteractiveLogin(ctx context.Context, binPath string, onStatus func(string)) error {
	if binPath == "" {
		return fmt.Errorf("CLI do ChatGPT/Codex não encontrado")
	}
	cmd := exec.CommandContext(ctx, binPath, "login")
	proc.ConfigureCmd(cmd)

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
					onStatus("Navegador aberto para autenticação ChatGPT / OpenAI...")
				}
				continue
			}
		}
		if onStatus != nil {
			onStatus(line)
		}
	}

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("login encerrado com erro: %v", err)
	}
	return nil
}
