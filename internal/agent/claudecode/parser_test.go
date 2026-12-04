package claudecode

import (
	"testing"

	"go-agents-go/internal/agent"
)

func TestParseStreamLine(t *testing.T) {
	tests := []struct {
		name     string
		line     string
		wantKind agent.EventKind
		wantLen  int
	}{
		{
			name:     "system init",
			line:     `{"type":"system","subtype":"init","session_id":"sess-123"}`,
			wantKind: agent.EventInit,
			wantLen:  1,
		},
		{
			name:     "assistant thinking and text",
			line:     `{"type":"assistant","session_id":"sess-123","message":{"content":[{"type":"thinking","thinking":"analisando"},{"type":"text","text":"pronto"}]}}`,
			wantKind: agent.EventThinking,
			wantLen:  2,
		},
		{
			name:     "assistant tool_use",
			line:     `{"type":"assistant","session_id":"sess-123","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"main.go"}}]}}`,
			wantKind: agent.EventToolCall,
			wantLen:  1,
		},
		{
			name:     "result summary",
			line:     `{"type":"result","session_id":"sess-123","total_cost_usd":0.012,"duration_ms":950,"usage":{"input_tokens":1000,"output_tokens":200}}`,
			wantKind: agent.EventResult,
			wantLen:  1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evs, err := ParseStreamLine([]byte(tc.line))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(evs) != tc.wantLen {
				t.Fatalf("got %d events, want %d", len(evs), tc.wantLen)
			}
			if evs[0].Kind != tc.wantKind {
				t.Fatalf("got kind %q, want %q", evs[0].Kind, tc.wantKind)
			}
		})
	}
}

func TestParsePermissionDenials(t *testing.T) {
	t.Run("result permission_denials array", func(t *testing.T) {
		line := `{"type":"result","session_id":"s1","total_cost_usd":0.01,"duration_ms":500,"permission_denials":[{"tool_name":"WebSearch","tool_use_id":"tu1","tool_input":{"query":"golang fyne"}},{"tool_name":"WebFetch","tool_use_id":"tu2","tool_input":{"url":"https://example.com"}}]}`
		evs, err := ParseStreamLine([]byte(line))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(evs) != 1 || len(evs[0].PermissionDenials) != 2 {
			t.Fatalf("expected 2 permission denials, got %+v", evs)
		}
		if evs[0].PermissionDenials[0].ToolName != "WebSearch" || evs[0].PermissionDenials[0].ToolInput != "golang fyne" {
			t.Fatalf("unexpected first denial: %+v", evs[0].PermissionDenials[0])
		}
		if evs[0].PermissionDenials[1].ToolName != "WebFetch" {
			t.Fatalf("unexpected second denial: %+v", evs[0].PermissionDenials[1])
		}
	})

	t.Run("tool_result fallback detection", func(t *testing.T) {
		line := `{"type":"user","session_id":"s1","message":{"content":[{"type":"tool_result","tool_use_id":"tu9","is_error":true,"content":"Claude requested permissions to use WebSearch, but you haven't granted it yet."}]}}`
		evs, err := ParseStreamLine([]byte(line))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(evs) != 1 || !evs[0].ToolIsError {
			t.Fatalf("expected tool error event, got %+v", evs)
		}
		if len(evs[0].PermissionDenials) != 1 || evs[0].PermissionDenials[0].ToolName != "WebSearch" {
			t.Fatalf("expected WebSearch denial from tool_result, got %+v", evs[0].PermissionDenials)
		}
	})
}

func TestBuildArgsPermissions(t *testing.T) {
	args := buildArgs("hello", agent.SendOptions{
		SessionID:    "sess-1",
		Model:        "sonnet",
		Mode:         "acceptEdits",
		AllowedTools: []string{"WebSearch", " WebFetch ", "WebSearch", ""},
	})
	joined := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--allowedTools" && i+1 < len(args) {
			joined = args[i+1]
		}
	}
	if joined != "WebSearch,WebFetch" {
		t.Fatalf("got --allowedTools=%q, want %q (args=%v)", joined, "WebSearch,WebFetch", args)
	}

	bypassArgs := buildArgs("hello", agent.SendOptions{
		Mode:         "bypassPermissions",
		AllowedTools: []string{"WebSearch"},
	})
	hasBypass := false
	for i := 0; i < len(bypassArgs); i++ {
		if bypassArgs[i] == "--permission-mode" && i+1 < len(bypassArgs) && bypassArgs[i+1] == "bypassPermissions" {
			hasBypass = true
		}
		if bypassArgs[i] == "--allowedTools" {
			t.Fatalf("should not pass --allowedTools when bypassPermissions is set: %v", bypassArgs)
		}
	}
	if !hasBypass {
		t.Fatalf("expected --permission-mode bypassPermissions in %v", bypassArgs)
	}
}
