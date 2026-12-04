package claudecode

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"go-agents-go/internal/agent"
)

type rawPermissionDenial struct {
	ToolName  string          `json:"tool_name"`
	ToolUseID string          `json:"tool_use_id"`
	ToolInput json.RawMessage `json:"tool_input"`
}

type rawLine struct {
	Type              string                `json:"type"`
	Subtype           string                `json:"subtype"`
	SessionID         string                `json:"session_id"`
	Result            string                `json:"result"`
	IsError           bool                  `json:"is_error"`
	CostUSD           float64               `json:"total_cost_usd"`
	Duration          int64                 `json:"duration_ms"`
	Message           json.RawMessage       `json:"message"`
	Usage             *rawUsage             `json:"usage"`
	PermissionDenials []rawPermissionDenial `json:"permission_denials"`
}

type rawUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type rawMessage struct {
	Content []rawContentBlock `json:"content"`
	Usage   *rawUsage         `json:"usage"`
}

type rawContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

var permDenialTextRegex = regexp.MustCompile(`(?i)requested permissions? to use ([A-Za-z0-9_.:-]+)`)

// ParseStreamLine converts a single NDJSON line from
// `claude -p --output-format stream-json --verbose` into zero or more normalized agent.Events.
func ParseStreamLine(line []byte) ([]agent.Event, error) {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" {
		return nil, nil
	}

	var rl rawLine
	if err := json.Unmarshal([]byte(trimmed), &rl); err != nil {
		return nil, fmt.Errorf("invalid stream-json line: %w", err)
	}

	switch rl.Type {
	case "system":
		if rl.SessionID != "" {
			return []agent.Event{{
				Kind:      agent.EventInit,
				SessionID: rl.SessionID,
			}}, nil
		}
		return nil, nil

	case "assistant":
		var msg rawMessage
		if err := json.Unmarshal(rl.Message, &msg); err != nil {
			return nil, nil
		}
		var events []agent.Event
		for _, block := range msg.Content {
			switch block.Type {
			case "thinking":
				if block.Thinking != "" {
					events = append(events, agent.Event{
						Kind:      agent.EventThinking,
						SessionID: rl.SessionID,
						Text:      block.Thinking,
					})
				}
			case "text":
				if block.Text != "" {
					events = append(events, agent.Event{
						Kind:      agent.EventText,
						SessionID: rl.SessionID,
						Text:      block.Text,
					})
				}
			case "tool_use":
				events = append(events, agent.Event{
					Kind:      agent.EventToolCall,
					SessionID: rl.SessionID,
					ToolID:    block.ID,
					ToolName:  block.Name,
					ToolInput: summarizeToolInput(block.Input),
				})
			}
		}
		return events, nil

	case "user":
		var msg rawMessage
		if err := json.Unmarshal(rl.Message, &msg); err != nil {
			return nil, nil
		}
		var events []agent.Event
		for _, block := range msg.Content {
			if block.Type == "tool_result" {
				resText := extractToolResultText(block.Content)
				ev := agent.Event{
					Kind:        agent.EventToolResult,
					SessionID:   rl.SessionID,
					ToolID:      block.ToolUseID,
					Text:        resText,
					ToolIsError: block.IsError,
				}
				if toolName := detectPermissionDenialTool(resText); toolName != "" {
					ev.PermissionDenials = []agent.PermissionDenial{{
						ToolName:  toolName,
						ToolUseID: block.ToolUseID,
					}}
				}
				events = append(events, ev)
			}
		}
		return events, nil

	case "result":
		ev := agent.Event{
			Kind:       agent.EventResult,
			SessionID:  rl.SessionID,
			Text:       rl.Result,
			CostUSD:    rl.CostUSD,
			DurationMs: rl.Duration,
		}
		if rl.Usage != nil {
			ev.TokensIn = rl.Usage.InputTokens
			ev.TokensOut = rl.Usage.OutputTokens
		}
		for _, pd := range rl.PermissionDenials {
			if strings.TrimSpace(pd.ToolName) == "" {
				continue
			}
			ev.PermissionDenials = append(ev.PermissionDenials, agent.PermissionDenial{
				ToolName:  strings.TrimSpace(pd.ToolName),
				ToolUseID: pd.ToolUseID,
				ToolInput: summarizeToolInput(pd.ToolInput),
			})
		}
		if rl.IsError {
			ev.Kind = agent.EventError
			ev.Err = fmt.Errorf("%s", rl.Result)
		}
		return []agent.Event{ev}, nil

	default:
		return nil, nil
	}
}

func detectPermissionDenialTool(text string) string {
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "haven't granted") && !strings.Contains(lower, "not granted") && !strings.Contains(lower, "permission") {
		return ""
	}
	if m := permDenialTextRegex.FindStringSubmatch(text); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func summarizeToolInput(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return string(raw)
	}
	for _, key := range []string{"file_path", "path", "command", "pattern", "query"} {
		if v, ok := m[key]; ok {
			return fmt.Sprintf("%v", v)
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return string(raw)
	}
	s := string(b)
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

func extractToolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if len(s) > 600 {
			return s[:600] + "\n..."
		}
		return s
	}
	return string(raw)
}
