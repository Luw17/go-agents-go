package gemini

import (
	"strings"
	"testing"

	"go-agents-go/internal/agent"
)

func TestParseStreamLine(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantLen  int
		wantKind agent.EventKind
		check    func(t *testing.T, evs []agent.Event)
	}{
		{
			name:     "init",
			input:    `{"type":"init","session_id":"gem_abc","model":"gemini-2.5-pro"}`,
			wantLen:  1,
			wantKind: agent.EventInit,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].SessionID != "gem_abc" {
					t.Fatalf("got SessionID=%q", evs[0].SessionID)
				}
			},
		},
		{
			name:    "user message skipped",
			input:   `{"type":"message","role":"user","content":"oi"}`,
			wantLen: 0,
		},
		{
			name:     "assistant message",
			input:    `{"type":"message","role":"assistant","content":"Olá do Gemini!","delta":true}`,
			wantLen:  1,
			wantKind: agent.EventText,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].Text != "Olá do Gemini!" {
					t.Fatalf("unexpected text: %q", evs[0].Text)
				}
			},
		},
		{
			name:     "tool use",
			input:    `{"type":"tool_use","tool_id":"t1","tool_name":"read_file","parameters":{"path":"main.go"}}`,
			wantLen:  1,
			wantKind: agent.EventToolCall,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].ToolName != "read_file" || !strings.Contains(evs[0].ToolInput, "main.go") {
					t.Fatalf("unexpected tool use: %+v", evs[0])
				}
			},
		},
		{
			name:     "tool result",
			input:    `{"type":"tool_result","tool_id":"t1","tool_name":"read_file","status":"success","output":"package main"}`,
			wantLen:  1,
			wantKind: agent.EventToolResult,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].ToolIsError || evs[0].Text != "package main" {
					t.Fatalf("unexpected tool result: %+v", evs[0])
				}
			},
		},
		{
			name:     "result with stats",
			input:    `{"type":"result","status":"success","stats":{"input_tokens":500,"output_tokens":150,"duration_ms":1200}}`,
			wantLen:  1,
			wantKind: agent.EventResult,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].TokensIn != 500 || evs[0].TokensOut != 150 || evs[0].DurationMs != 1200 {
					t.Fatalf("unexpected stats: %+v", evs[0])
				}
			},
		},
		{
			name:     "error event",
			input:    `{"type":"error","message":"API key invalid"}`,
			wantLen:  1,
			wantKind: agent.EventError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evs, err := ParseStreamLine([]byte(tc.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(evs) != tc.wantLen {
				t.Fatalf("got %d events, want %d", len(evs), tc.wantLen)
			}
			if tc.wantLen > 0 {
				if evs[0].Kind != tc.wantKind {
					t.Fatalf("got kind=%q, want %q", evs[0].Kind, tc.wantKind)
				}
				if tc.check != nil {
					tc.check(t, evs)
				}
			}
		})
	}
}

func TestBuildArgs(t *testing.T) {
	args := buildArgs("explique o código", agent.SendOptions{
		Model:     "gemini-2.5-pro",
		Mode:      "acceptEdits",
		SessionID: "gem_123",
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{"-p explique o código", "--output-format stream-json", "--resume gem_123", "-m gemini-2.5-pro", "--approval-mode auto_edit"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}
}
