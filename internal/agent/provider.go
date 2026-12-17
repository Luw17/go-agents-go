package agent

import "context"

// ProviderID uniquely identifies a coding agent backend.
type ProviderID string

const (
	ProviderClaude ProviderID = "claude"
	ProviderCodex  ProviderID = "codex"
	ProviderGemini ProviderID = "gemini"
)

// AuthKind describes how a provider is currently authenticated.
type AuthKind string

const (
	AuthNone    AuthKind = "Não autenticado"
	AuthAccount AuthKind = "Autenticado via Conta"
	AuthAPIKey  AuthKind = "Autenticado via API Key"
)

// ProviderMeta holds static UI and capability metadata for a provider.
type ProviderMeta struct {
	ID                   ProviderID
	Name                 string   // e.g. "Claude Code", "ChatGPT (Codex)", "Gemini"
	ShortName            string   // e.g. "Claude", "Codex", "Gemini"
	Badge                string   // e.g. "CLAUDE", "CODEX", "GEMINI"
	Description          string   // short friendly description
	NPMPackage           string   // e.g. "@openai/codex"
	LoginLabel           string   // e.g. "Conectar Conta ChatGPT (Navegador)"
	APIKeyEnv            string   // e.g. "OPENAI_API_KEY"
	APIKeyPlaceholder    string   // e.g. "sk-... (salva no cofre seguro do SO)"
	VaultKey             string   // key name inside internal/secrets.Vault
	Models               []string // first entry is always "Padrão"
	SupportsResume       bool
	SupportsMCP          bool
	SupportsAllowedTools bool
}

// EventKind identifies the type of event emitted by an agent stream.
type EventKind string

const (
	EventInit       EventKind = "init"
	EventThinking   EventKind = "thinking"
	EventText       EventKind = "text"
	EventToolCall   EventKind = "tool_call"
	EventToolResult EventKind = "tool_result"
	EventResult     EventKind = "result"
	EventError      EventKind = "error"
)

// PermissionDenial describes a tool call that an agent blocked because
// the user had not yet granted permission in non-interactive mode.
type PermissionDenial struct {
	ToolName  string
	ToolUseID string
	ToolInput string
}

// Event is a normalized streaming event emitted by any Agent Provider.
type Event struct {
	Kind              EventKind
	SessionID         string
	Text              string
	IsDelta           bool
	ToolName          string
	ToolID            string
	ToolInput         string
	ToolIsError       bool
	PermissionDenials []PermissionDenial
	CostUSD           float64
	TokensIn          int
	TokensOut         int
	DurationMs        int64
	Err               error
}

// SendOptions configures a single prompt turn against a Provider.
type SendOptions struct {
	WorkDir            string
	SessionID          string
	Model              string
	Mode               string   // "acceptEdits", "plan", "bypassPermissions", "default"
	AllowedTools       []string // e.g. ["WebSearch", "WebFetch", "Bash(git status)"]
	ExtraDirs          []string // extra local directories to grant read access (e.g. attached images)
	MCPConfigPath      string   // optional path to --mcp-config JSON (Claude Code)
	MCPServerName      string   // optional embedded MCP server name (e.g. "remote-ssh")
	MCPURL             string   // optional loopback MCP HTTP URL (Codex / Gemini)
	MCPToken           string   // optional Bearer token for loopback MCP HTTP server
	PlaywrightEnabled  bool     // inject @playwright/mcp browser automation server
	PlaywrightHeadless bool     // run Playwright browser in headless mode
	AppendSystemPrompt string   // optional extra system prompt instructions appended to the turn
}

// Provider is the interface implemented by each coding agent CLI backend
// (Claude Code, ChatGPT/Codex CLI, Google Gemini CLI).
type Provider interface {
	ID() ProviderID
	Name() string
	Meta() ProviderMeta
	Available() (string, bool)
	SetCustomBinary(path string)
	AuthStatus() AuthKind
	TestConnection(ctx context.Context) (string, error)
	StartInteractiveLogin(ctx context.Context, onStatus func(string)) error
	Send(ctx context.Context, prompt string, opts SendOptions) (<-chan Event, error)
}
