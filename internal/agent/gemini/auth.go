package gemini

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

// DetectBinary searches customPath, PATH, and standard Linux/Windows directories for `gemini`.
func DetectBinary(customPath string) (string, bool) {
	return proc.FindBinary(
		customPath,
		[]string{"gemini"},
		[]string{"gemini.exe", "gemini.cmd", "gemini"},
		nil,
		nil,
	)
}

func oauthCredsPaths() []string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".gemini", "oauth_creds.json"),
		filepath.Join(home, ".gemini", "google_accounts.json"),
	}
}

func hasOAuthCreds() bool {
	for _, p := range oauthCredsPaths() {
		if info, err := os.Stat(p); err == nil && info.Size() > 10 {
			return true
		}
	}
	return false
}

// CheckAuth determines whether Gemini CLI is authenticated via GEMINI_API_KEY
// or via an existing Google Account OAuth login (`~/.gemini/oauth_creds.json`).
func CheckAuth(binPath string, vault *secrets.Vault) agent.AuthKind {
	if vault != nil {
		if k, err := vault.GetSecret(secrets.GeminiAPIKey); err == nil && k != "" {
			return agent.AuthAPIKey
		}
	}
	if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" || strings.TrimSpace(os.Getenv("GOOGLE_API_KEY")) != "" {
		return agent.AuthAPIKey
	}
	if hasOAuthCreds() {
		return agent.AuthAccount
	}

	home, _ := os.UserHomeDir()
	if home != "" {
		if b, err := os.ReadFile(filepath.Join(home, ".gemini", "settings.json")); err == nil {
			s := string(b)
			if strings.Contains(s, `"oauth-personal"`) || strings.Contains(s, `"login-with-google"`) {
				// Only treat as authenticated if creds file exists or token cached.
				if strings.Contains(s, `"access_token"`) {
					return agent.AuthAccount
				}
			}
		}
	}
	return agent.AuthNone
}

// TestConnection verifies the Gemini CLI version and current authentication state.
func TestConnection(ctx context.Context, binPath string, vault *secrets.Vault) (string, error) {
	if binPath == "" {
		return "", fmt.Errorf("CLI do Google Gemini não encontrado")
	}
	tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(tctx, binPath, "--version")
	proc.ConfigureCmd(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("falha ao executar gemini --version: %v", err)
	}
	ver := strings.TrimSpace(string(out))
	auth := CheckAuth(binPath, vault)
	if auth == agent.AuthNone {
		return fmt.Sprintf("CLI %s detectado, mas ainda não autenticado.", ver), fmt.Errorf("não autenticado")
	}
	return fmt.Sprintf("Conectado! %s (%s)", ver, auth), nil
}

var urlRegex = regexp.MustCompile(`https://[^\s"'<>]+`)

// StartInteractiveLogin starts Gemini CLI OAuth login with Google Account,
// opens the OAuth URL in the default browser if emitted, and completes as soon
// as OAuth credentials are written or the process exits cleanly.
func StartInteractiveLogin(ctx context.Context, binPath string, onStatus func(string)) error {
	if binPath == "" {
		return fmt.Errorf("CLI do Google Gemini não encontrado")
	}

	// Ensure no stale API key env forces API-key mode during interactive Google login.
	lctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(lctx, binPath, "-p", "ok")
	proc.ConfigureCmd(cmd)
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GEMINI_API_KEY=") || strings.HasPrefix(kv, "GOOGLE_API_KEY=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	// Poll for OAuth credentials creation so we can report completion immediately.
	donePoll := make(chan struct{})
	go func() {
		ticker := time.NewTicker(600 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-donePoll:
				return
			case <-lctx.Done():
				proc.KillProcessTree(cmd)
				return
			case <-ticker.C:
				if hasOAuthCreds() {
					if onStatus != nil {
						onStatus("Credenciais Google detectadas!")
					}
					return
				}
			}
		}
	}()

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
					onStatus("Navegador aberto para autenticação Google...")
				}
				continue
			}
		}
	}

	waitErr := cmd.Wait()
	close(donePoll)
	if hasOAuthCreds() {
		return nil
	}
	if waitErr != nil {
		return fmt.Errorf("login encerrado com erro: %v (dica: você também pode usar uma GEMINI_API_KEY gratuita do Google AI Studio)", waitErr)
	}
	return nil
}
