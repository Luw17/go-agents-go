package agent

import "context"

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

// PermissionDenial describes a tool call that Claude Code blocked because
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
	MCPConfigPath      string   // optional path to --mcp-config JSON (e.g. embedded SSH/SFTP bridge)
	AppendSystemPrompt string   // optional extra system prompt instructions appended to the turn
}

// Provider is the interface implemented by each coding agent CLI backend
// (e.g. Claude Code, Codex, Gemini CLI).
type Provider interface {
	Name() string
	Available() (string, bool)
	Send(ctx context.Context, prompt string, opts SendOptions) (<-chan Event, error)
}
