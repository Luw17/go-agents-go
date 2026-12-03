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
