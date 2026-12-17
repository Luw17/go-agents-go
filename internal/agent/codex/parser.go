package codex

import (
	"encoding/json"
	"fmt"
	"strings"

	"go-agents-go/internal/agent"
)

type rawEvent struct {
	Type     string          `json:"type"`
	ThreadID string          `json:"thread_id"`
	Message  string          `json:"message"`
	Error    *rawError       `json:"error"`
	Item     json.RawMessage `json:"item"`
	Usage    *rawUsage       `json:"usage"`
}

type rawError struct {
	Message string `json:"message"`
}

type rawUsage struct {
	InputTokens       int `json:"input_tokens"`
	CachedInputTokens int `json:"cached_input_tokens"`
	OutputTokens      int `json:"output_tokens"`
}

type rawItem struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	Text             string          `json:"text"`
	Command          string          `json:"command"`
	AggregatedOutput string          `json:"aggregated_output"`
	ExitCode         *int            `json:"exit_code"`
	Status           string          `json:"status"`
	Server           string          `json:"server"`
	Tool             string          `json:"tool"`
	Arguments        json.RawMessage `json:"arguments"`
	Result           json.RawMessage `json:"result"`
	Error            *rawError       `json:"error"`
	Changes          []struct {
		Path string `json:"path"`
		Kind string `json:"kind"`
	} `json:"changes"`
}

// ParseStreamLine converts a single JSONL line from `codex exec --json`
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
	case "thread.started":
		if ev.ThreadID != "" {
			return []agent.Event{{
				Kind:      agent.EventInit,
				SessionID: ev.ThreadID,
			}}, nil
		}

	case "item.started":
		var item rawItem
		if err := json.Unmarshal(ev.Item, &item); err != nil {
			return nil, nil
		}
		switch item.Type {
		case "command_execution":
			return []agent.Event{{
				Kind:      agent.EventToolCall,
				ToolID:    item.ID,
				ToolName:  "Bash",
				ToolInput: item.Command,
			}}, nil
		case "mcp_tool_call":
			name := item.Tool
			if item.Server != "" && name != "" {
				name = item.Server + "/" + name
			}
			return []agent.Event{{
				Kind:      agent.EventToolCall,
				ToolID:    item.ID,
				ToolName:  name,
				ToolInput: strings.TrimSpace(string(item.Arguments)),
			}}, nil
		}

	case "item.completed":
		var item rawItem
		if err := json.Unmarshal(ev.Item, &item); err != nil {
			return nil, nil
		}
		switch item.Type {
		case "agent_message", "message":
			if item.Text != "" {
				return []agent.Event{{
					Kind: agent.EventText,
					Text: item.Text,
				}}, nil
			}
		case "reasoning":
			if item.Text != "" {
				return []agent.Event{{
					Kind: agent.EventThinking,
					Text: item.Text,
				}}, nil
			}
		case "command_execution":
			isErr := item.ExitCode != nil && *item.ExitCode != 0
			out := strings.TrimSpace(item.AggregatedOutput)
			if out == "" && item.ExitCode != nil {
				out = fmt.Sprintf("exit code %d", *item.ExitCode)
			}
			return []agent.Event{{
				Kind:        agent.EventToolResult,
				ToolID:      item.ID,
				ToolName:    "Bash",
				Text:        out,
				ToolIsError: isErr,
			}}, nil
		case "mcp_tool_call":
			isErr := item.Error != nil && item.Error.Message != ""
			out := strings.TrimSpace(string(item.Result))
			if isErr {
				out = item.Error.Message
			}
			name := item.Tool
			if item.Server != "" && name != "" {
				name = item.Server + "/" + name
			}
			return []agent.Event{{
				Kind:        agent.EventToolResult,
				ToolID:      item.ID,
				ToolName:    name,
				Text:        out,
				ToolIsError: isErr,
			}}, nil
		case "file_change":
			if len(item.Changes) > 0 {
				var paths []string
				for _, ch := range item.Changes {
					if ch.Kind != "" {
						paths = append(paths, fmt.Sprintf("%s %s", ch.Kind, ch.Path))
					} else {
						paths = append(paths, ch.Path)
					}
				}
				summary := strings.Join(paths, "\n")
				return []agent.Event{
					{
						Kind:      agent.EventToolCall,
						ToolID:    item.ID,
						ToolName:  "Edit",
						ToolInput: summary,
					},
					{
						Kind:     agent.EventToolResult,
						ToolID:   item.ID,
						ToolName: "Edit",
						Text:     "Alterações aplicadas:\n" + summary,
					},
				}, nil
			}
		}

	case "turn.completed":
		res := agent.Event{Kind: agent.EventResult}
		if ev.Usage != nil {
			res.TokensIn = ev.Usage.InputTokens
			res.TokensOut = ev.Usage.OutputTokens
		}
		return []agent.Event{res}, nil

	case "turn.failed", "error":
		msg := strings.TrimSpace(ev.Message)
		if msg == "" && ev.Error != nil {
			msg = strings.TrimSpace(ev.Error.Message)
		}
		if msg == "" {
			msg = "erro na execução do Codex"
		}
		return []agent.Event{{
			Kind: agent.EventError,
			Err:  fmt.Errorf("%s", msg),
		}}, nil
	}

	return nil, nil
}
