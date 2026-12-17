package mcpbridge

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-agents-go/internal/remote"
	"go-agents-go/internal/store"
)

const ServerName = "remote-ssh"

// Server is a lightweight embedded MCP Streamable HTTP server bound to 127.0.0.1.
// It bridges Claude Code CLI (running 100% locally) to a remote server via SSH/SFTP
// with zero footprint on the remote host.
type Server struct {
	client   *remote.Client
	token    string
	listener net.Listener
	httpSrv  *http.Server
	url      string
}

// Start launches the embedded MCP HTTP server on an ephemeral loopback port.
func Start(client *remote.Client) (*Server, error) {
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, fmt.Errorf("gerar token MCP: %w", err)
	}
	token := hex.EncodeToString(tokBytes)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("iniciar listener MCP local: %w", err)
	}

	s := &Server{
		client:   client,
		token:    token,
		listener: ln,
		url:      fmt.Sprintf("http://%s/mcp", ln.Addr().String()),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handleMCP)
	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		_ = s.httpSrv.Serve(ln)
	}()

	return s, nil
}

// URL returns the loopback MCP endpoint URL.
func (s *Server) URL() string {
	return s.url
}

// Token returns the ephemeral Bearer token required by this MCP server.
func (s *Server) Token() string {
	return s.token
}

// Close shuts down the local MCP HTTP server cleanly.
func (s *Server) Close() {
	if s == nil || s.httpSrv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.httpSrv.Shutdown(ctx)
}

// WriteTempConfig writes a temporary 0600 JSON file suitable for `claude --mcp-config <path>`.
func (s *Server) WriteTempConfig() (string, func(), error) {
	return WriteCombinedConfig(s, false, false)
}

// WriteCombinedConfig writes a temporary 0600 MCP JSON config suitable for `claude --mcp-config <path>`,
// combining the embedded SSH/SFTP server (if non-nil) and/or @playwright/mcp (if enabled).
func WriteCombinedConfig(sshSrv *Server, playwrightEnabled, playwrightHeadless bool) (string, func(), error) {
	servers := make(map[string]any)
	if sshSrv != nil {
		servers[ServerName] = map[string]any{
			"type": "http",
			"url":  sshSrv.url,
			"headers": map[string]string{
				"Authorization": "Bearer " + sshSrv.token,
			},
		}
	}
	if playwrightEnabled {
		pwArgs := []string{"-y", "@playwright/mcp@latest"}
		if playwrightHeadless {
			pwArgs = append(pwArgs, "--headless")
		}
		servers["playwright"] = map[string]any{
			"type":    "stdio",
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
	dir := filepath.Join(os.TempDir(), "go-agents-go-mcp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(dir, "mcp-ssh-*.json")
	if err != nil {
		return "", nil, err
	}
	path := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", nil, err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return "", nil, err
	}
	return path, func() { _ = os.Remove(path) }, nil
}

// BuildRemoteSystemPrompt constructs the session prompt appendix guiding Claude Code
// to work primarily on the remote server via MCP while keeping local access available.
func BuildRemoteSystemPrompt(cfg store.SSHConfig) string {
	var b strings.Builder
	b.WriteString("AMBIENTE REMOTO VIA SSH/SFTP (MCP local embutido):\n")
	target := cfg.Host
	if cfg.User != "" {
		target = cfg.User + "@" + target
	}
	fmt.Fprintf(&b, "- Este projeto está hospedado no servidor remoto `%s`, com raiz de leitura/busca (`BasePath`): `%s`.\n", target, remote.CleanRemotePath(cfg.BasePath))
	b.WriteString("- Para explorar, buscar, ler, editar arquivos ou rodar comandos neste projeto, priorize SEMPRE as ferramentas MCP remotas (`remote_list_dir`, `remote_read_file`, `remote_write_file`, `remote_edit_file`, `remote_grep`, `remote_find`, `remote_exec`).\n")
	b.WriteString("- O acesso local não foi desabilitado: você pode continuar lendo arquivos/anotações locais quando o usuário mencionar caminhos locais.\n")
	if len(cfg.WritePaths) > 0 {
		fmt.Fprintf(&b, "- ESCOPO DE ESCRITA FOCADO (`WritePaths`): você pode ler e buscar em todo `%s`, mas só deve editar livremente dentro de: %s. Se precisar modificar algo fora dessas pastas, peça confirmação explícita ao usuário antes de usar `force_outside_scope=true`.\n",
			remote.CleanRemotePath(cfg.BasePath), strings.Join(cfg.WritePaths, ", "))
	}
	b.WriteString("- PROTEÇÃO DE EQUIPE (Optimistic Locking): se `remote_write_file` ou `remote_edit_file` alertar que o arquivo foi modificado no servidor por outro dev, releia o arquivo com `remote_read_file` e mescle com cuidado antes de salvar.\n")
	if !cfg.AllowExec {
		b.WriteString("- Execução de shell remoto (`remote_exec`) está desabilitada para este projeto; trabalhe apenas com leitura/edição de arquivos SFTP e buscas (`remote_grep`/`remote_find`).\n")
	}
	return b.String()
}

// DefaultAllowedMCPTools returns the MCP tool names that can be pre-approved for a turn
// according to the project's SSH policy and selected permission mode.
func DefaultAllowedMCPTools(cfg store.SSHConfig, mode string) []string {
	prefix := "mcp__" + ServerName + "__"
	tools := []string{
		prefix + "remote_read_file",
		prefix + "remote_list_dir",
		prefix + "remote_grep",
		prefix + "remote_find",
	}
	if mode == "acceptEdits" || mode == "bypassPermissions" {
		tools = append(tools,
			prefix+"remote_write_file",
			prefix+"remote_edit_file",
		)
	}
	if cfg.AllowExec && (mode == "bypassPermissions" || !cfg.RequireExecApproval) {
		tools = append(tools, prefix+"remote_exec")
	}
	return tools
}

// --- JSON-RPC 2.0 / MCP Protocol Handling ---

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	authHdr := r.Header.Get("Authorization")
	expected := "Bearer " + s.token
	if subtle.ConstantTimeCompare([]byte(authHdr), []byte(expected)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet || r.Method == http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*1024*1024)).Decode(&req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}

	// JSON-RPC notifications have no ID.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	switch req.Method {
	case "initialize":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "go-agents-go-ssh-bridge",
					"version": "1.0.0",
				},
			},
		})
	case "ping":
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": s.toolDefinitions()},
		})
	case "tools/call":
		res := s.dispatchToolCall(r.Context(), req.Params)
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  res,
		})
	default:
		writeRPC(w, rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		})
	}
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) toolDefinitions() []map[string]any {
	tools := []map[string]any{
		{
			"name":        "remote_read_file",
			"description": "Lê um arquivo do servidor remoto via SFTP (relativo ao BasePath ou absoluto dentro do BasePath) e registra o snapshot mtime/hash para detecção de conflitos.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Caminho do arquivo remoto (relativo ao BasePath ou absoluto dentro dele)."},
				},
				"required": []string{"path"},
			},
		},
		{
			"name":        "remote_write_file",
			"description": "Grava ou cria um arquivo no servidor remoto via SFTP. Respeita WritePaths e valida conflito de edição (optimistic locking) antes de sobrescrever.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":                map[string]any{"type": "string", "description": "Caminho do arquivo remoto."},
					"content":             map[string]any{"type": "string", "description": "Conteúdo completo a ser gravado."},
					"force_conflict":      map[string]any{"type": "boolean", "description": "Sobrescrever mesmo se modificado externamente no servidor (use apenas após confirmação do usuário)."},
					"force_outside_scope": map[string]any{"type": "boolean", "description": "Permitir gravação fora de WritePaths (use apenas após confirmação explícita do usuário)."},
				},
				"required": []string{"path", "content"},
			},
		},
		{
			"name":        "remote_edit_file",
			"description": "Substitui um trecho exato em um arquivo remoto via SFTP com detecção de conflito (optimistic locking) e validação de WritePaths.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":                map[string]any{"type": "string", "description": "Caminho do arquivo remoto."},
					"old_text":            map[string]any{"type": "string", "description": "Trecho exato atual a substituir."},
					"new_text":            map[string]any{"type": "string", "description": "Novo conteúdo que substituirá old_text."},
					"replace_all":         map[string]any{"type": "boolean", "description": "Substituir todas as ocorrências."},
					"force_conflict":      map[string]any{"type": "boolean", "description": "Ignorar alerta de conflito externo após confirmação."},
					"force_outside_scope": map[string]any{"type": "boolean", "description": "Permitir edição fora de WritePaths após confirmação explícita."},
				},
				"required": []string{"path", "old_text", "new_text"},
			},
		},
		{
			"name":        "remote_list_dir",
			"description": "Lista arquivos e subpastas de um diretório no servidor remoto via SFTP.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path": map[string]any{"type": "string", "description": "Diretório relativo ao BasePath (vazio ou '.' para a raiz)."},
				},
			},
		},
		{
			"name":        "remote_grep",
			"description": "Busca padrões de texto/regex diretamente no servidor remoto via SSH (rg/grep) sem baixar o projeto.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern":     map[string]any{"type": "string", "description": "Expressão regular ou texto a buscar."},
					"path":        map[string]any{"type": "string", "description": "Subpasta opcional dentro de BasePath."},
					"max_results": map[string]any{"type": "integer", "description": "Máximo de linhas retornadas (padrão 80)."},
				},
				"required": []string{"pattern"},
			},
		},
		{
			"name":        "remote_find",
			"description": "Encontra arquivos por padrão de nome diretamente no servidor remoto via SSH.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"pattern":     map[string]any{"type": "string", "description": "Padrão glob case-insensitive (ex.: '*.php', '*auth*')."},
					"path":        map[string]any{"type": "string", "description": "Subpasta opcional dentro de BasePath."},
					"max_results": map[string]any{"type": "integer", "description": "Máximo de resultados (padrão 100)."},
				},
				"required": []string{"pattern"},
			},
		},
		{
			"name":        "remote_exec",
			"description": "Executa um comando shell no servidor remoto dentro do BasePath (ex.: git status, wp-cli, composer, leitura de logs). Requer AllowExec habilitado.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{"type": "string", "description": "Comando shell a executar."},
					"subdir":  map[string]any{"type": "string", "description": "Subdiretório opcional dentro de BasePath."},
				},
				"required": []string{"command"},
			},
		},
	}
	return tools
}

func (s *Server) dispatchToolCall(ctx context.Context, rawParams json.RawMessage) map[string]any {
	var call struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &call); err != nil {
		return toolErr("parâmetros inválidos: " + err.Error())
	}

	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	switch call.Name {
	case "remote_read_file":
		p := strArg(call.Arguments, "path")
		content, snap, err := s.client.ReadFile(ctx, p)
		if err != nil {
			return toolErr(err.Error())
		}
		header := fmt.Sprintf("# %s (size=%d, mtime=%s)\n", snap.Path, snap.Size, snap.ModTime.UTC().Format(time.RFC3339))
		return toolOK(header + content)

	case "remote_write_file":
		p := strArg(call.Arguments, "path")
		content := strArg(call.Arguments, "content")
		snap, err := s.client.WriteFile(ctx, p, content, remote.WriteOptions{
			ForceConflict:     boolArg(call.Arguments, "force_conflict"),
			ForceOutsideScope: boolArg(call.Arguments, "force_outside_scope"),
		})
		if err != nil {
			return toolErr(err.Error())
		}
		return toolOK(fmt.Sprintf("Arquivo gravado com sucesso: %s (%d bytes)", snap.Path, snap.Size))

	case "remote_edit_file":
		p := strArg(call.Arguments, "path")
		oldText := strArg(call.Arguments, "old_text")
		newText := strArg(call.Arguments, "new_text")
		snap, err := s.client.EditFile(ctx, p, oldText, newText, boolArg(call.Arguments, "replace_all"), remote.WriteOptions{
			ForceConflict:     boolArg(call.Arguments, "force_conflict"),
			ForceOutsideScope: boolArg(call.Arguments, "force_outside_scope"),
		})
		if err != nil {
			return toolErr(err.Error())
		}
		return toolOK(fmt.Sprintf("Arquivo editado com sucesso: %s (%d bytes)", snap.Path, snap.Size))

	case "remote_list_dir":
		p := strArg(call.Arguments, "path")
		entries, err := s.client.ListDir(ctx, p)
		if err != nil {
			return toolErr(err.Error())
		}
		var b strings.Builder
		for _, e := range entries {
			kind := "FILE"
			if e.IsDir {
				kind = "DIR "
			}
			fmt.Fprintf(&b, "%s  %8d  %s\n", kind, e.Size, e.Path)
		}
		if b.Len() == 0 {
			return toolOK("(diretório vazio)")
		}
		return toolOK(b.String())

	case "remote_grep":
		pattern := strArg(call.Arguments, "pattern")
		sub := strArg(call.Arguments, "path")
		maxRes := intArg(call.Arguments, "max_results")
		out, err := s.client.Grep(ctx, pattern, sub, maxRes)
		if err != nil {
			return toolErr(err.Error())
		}
		return toolOK(out)

	case "remote_find":
		pattern := strArg(call.Arguments, "pattern")
		sub := strArg(call.Arguments, "path")
		maxRes := intArg(call.Arguments, "max_results")
		out, err := s.client.Find(ctx, pattern, sub, maxRes)
		if err != nil {
			return toolErr(err.Error())
		}
		return toolOK(out)

	case "remote_exec":
		command := strArg(call.Arguments, "command")
		sub := strArg(call.Arguments, "subdir")
		stdout, stderr, exitCode, err := s.client.Exec(ctx, command, sub)
		var b strings.Builder
		fmt.Fprintf(&b, "exit_code: %d\n", exitCode)
		if stdout != "" {
			b.WriteString("--- stdout ---\n")
			b.WriteString(stdout)
			if !strings.HasSuffix(stdout, "\n") {
				b.WriteString("\n")
			}
		}
		if stderr != "" {
			b.WriteString("--- stderr ---\n")
			b.WriteString(stderr)
			if !strings.HasSuffix(stderr, "\n") {
				b.WriteString("\n")
			}
		}
		if err != nil && exitCode != 0 && stdout == "" && stderr == "" {
			return toolErr(err.Error())
		}
		if exitCode != 0 {
			return toolErr(b.String())
		}
		return toolOK(b.String())

	default:
		return toolErr("ferramenta desconhecida: " + call.Name)
	}
}

func toolOK(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": text},
		},
		"isError": false,
	}
}

func toolErr(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": msg},
		},
		"isError": true,
	}
}

func strArg(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func boolArg(m map[string]any, key string) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func intArg(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}
