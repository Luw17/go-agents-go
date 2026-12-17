package gemini

import (
	"encoding/json"
	"fmt"
	"strings"

	"go-agents-go/internal/agent"
)

type rawEvent struct {
	Type       string          `json:"type"`
	SessionID  string          `json:"session_id"`
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	Text       string          `json:"text"`
	Delta      bool            `json:"delta"`
	ToolName   string          `json:"tool_name"`
	ToolID     string          `json:"tool_id"`
	Parameters json.RawMessage `json:"parameters"`
	Status     string          `json:"status"`
	Output     string          `json:"output"`
	Message    string          `json:"message"`
	Error      *struct {
		Message string `json:"message"`
	} `json:"error"`
	Stats *struct {
		InputTokens  int   `json:"input_tokens"`
		OutputTokens int   `json:"output_tokens"`
		DurationMs   int64 `json:"duration_ms"`
	} `json:"stats"`
}

// ParseStreamLine converts a single JSONL line from `gemini --output-format stream-json`
// into zero or more normalized agent.Event values.
func ParseStreamLine(line []byte) ([]agent.Event, error) {
	trimmed := strings.TrimSpace(string(line))
	if trimmed == "" || !strings.HasPrefix(trimmed, "{") {
		return nil, nil
	}

	var ev rawEvent
	if err := json.Unmarshal([]byte(trimmed), &ev); err != nil {
		return nil, err
	}

	switch ev.Type {
	case "init":
		if ev.SessionID != "" {
			return []agent.Event{{
				Kind:      agent.EventInit,
				SessionID: ev.SessionID,
			}}, nil
		}

	case "message":
		// Skip echoed user prompts.
		if strings.EqualFold(ev.Role, "user") {
			return nil, nil
		}
		txt := ev.Content
		if txt == "" {
			txt = ev.Text
		}
		if txt != "" {
			return []agent.Event{{
				Kind:    agent.EventText,
				Text:    txt,
				IsDelta: ev.Delta,
			}}, nil
		}

	case "thought", "thinking":
		txt := ev.Content
		if txt == "" {
			txt = ev.Text
		}
		if txt != "" {
			return []agent.Event{{
				Kind: agent.EventThinking,
				Text: txt,
			}}, nil
		}

	case "tool_use":
		return []agent.Event{{
			Kind:      agent.EventToolCall,
			ToolID:    ev.ToolID,
			ToolName:  ev.ToolName,
			ToolInput: strings.TrimSpace(string(ev.Parameters)),
		}}, nil

	case "tool_result":
		isErr := strings.EqualFold(ev.Status, "error") || strings.EqualFold(ev.Status, "failed")
		return []agent.Event{{
			Kind:        agent.EventToolResult,
			ToolID:      ev.ToolID,
			ToolName:    ev.ToolName,
			Text:        ev.Output,
			ToolIsError: isErr,
		}}, nil

	case "result":
		res := agent.Event{Kind: agent.EventResult}
		if ev.Stats != nil {
			res.TokensIn = ev.Stats.InputTokens
			res.TokensOut = ev.Stats.OutputTokens
			res.DurationMs = ev.Stats.DurationMs
		}
		if strings.EqualFold(ev.Status, "error") && ev.Error != nil && ev.Error.Message != "" {
			return []agent.Event{
				{Kind: agent.EventError, Err: fmt.Errorf("%s", ev.Error.Message)},
				res,
			}, nil
		}
		return []agent.Event{res}, nil

	case "error":
		msg := strings.TrimSpace(ev.Message)
		if msg == "" && ev.Error != nil {
			msg = strings.TrimSpace(ev.Error.Message)
		}
		if msg == "" {
			msg = "erro na execução do Gemini CLI"
		}
		return []agent.Event{{
			Kind: agent.EventError,
			Err:  fmt.Errorf("%s", msg),
		}}, nil
	}

	return nil, nil
}
