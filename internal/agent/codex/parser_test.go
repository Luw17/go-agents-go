package codex

import (
	"strings"
	"testing"

	"go-agents-go/internal/agent"
)

func TestParseStreamLine(t *testing.T) {
	lines := []struct {
		name     string
		input    string
		wantKind agent.EventKind
		check    func(t *testing.T, evs []agent.Event)
	}{
		{
			name:     "thread started",
			input:    `{"type":"thread.started","thread_id":"thr_123"}`,
			wantKind: agent.EventInit,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].SessionID != "thr_123" {
					t.Fatalf("got SessionID=%q, want thr_123", evs[0].SessionID)
				}
			},
		},
		{
			name:     "agent message",
			input:    `{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":"Olá do Codex!"}}`,
			wantKind: agent.EventText,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].Text != "Olá do Codex!" {
					t.Fatalf("unexpected text: %q", evs[0].Text)
				}
			},
		},
		{
			name:     "reasoning",
			input:    `{"type":"item.completed","item":{"id":"r1","type":"reasoning","text":"Pensando..."}}`,
			wantKind: agent.EventThinking,
		},
		{
			name:     "command started",
			input:    `{"type":"item.started","item":{"id":"c1","type":"command_execution","command":"go test ./..."}}`,
			wantKind: agent.EventToolCall,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].ToolName != "Bash" || evs[0].ToolInput != "go test ./..." {
					t.Fatalf("unexpected tool call: %+v", evs[0])
				}
			},
		},
		{
			name:     "command completed",
			input:    `{"type":"item.completed","item":{"id":"c1","type":"command_execution","aggregated_output":"PASS","exit_code":0}}`,
			wantKind: agent.EventToolResult,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].ToolIsError || evs[0].Text != "PASS" {
					t.Fatalf("unexpected tool result: %+v", evs[0])
				}
			},
		},
		{
			name:     "turn completed with usage",
			input:    `{"type":"turn.completed","usage":{"input_tokens":1200,"output_tokens":350}}`,
			wantKind: agent.EventResult,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].TokensIn != 1200 || evs[0].TokensOut != 350 {
					t.Fatalf("unexpected tokens: in=%d out=%d", evs[0].TokensIn, evs[0].TokensOut)
				}
			},
		},
		{
			name:     "turn failed",
			input:    `{"type":"turn.failed","error":{"message":"rate limit"}}`,
			wantKind: agent.EventError,
			check: func(t *testing.T, evs []agent.Event) {
				if evs[0].Err == nil || !strings.Contains(evs[0].Err.Error(), "rate limit") {
					t.Fatalf("unexpected err: %v", evs[0].Err)
				}
			},
		},
	}

	for _, tc := range lines {
		t.Run(tc.name, func(t *testing.T) {
			evs, err := ParseStreamLine([]byte(tc.input))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(evs) == 0 {
				t.Fatalf("expected at least 1 event")
			}
			if evs[0].Kind != tc.wantKind {
				t.Fatalf("got kind=%q, want %q", evs[0].Kind, tc.wantKind)
			}
			if tc.check != nil {
				tc.check(t, evs)
			}
		})
	}
}

func TestBuildArgs(t *testing.T) {
	args := buildArgs("corrija o bug", agent.SendOptions{
		WorkDir:       "/tmp/proj",
		Model:         "gpt-5.3-codex",
		Mode:          "acceptEdits",
		MCPServerName: "remote-ssh",
		MCPURL:        "http://127.0.0.1:9999/mcp",
		MCPToken:      "tok123",
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{"exec", "--json", "-m gpt-5.3-codex", "--full-auto", "-C /tmp/proj", "mcp_servers.remote-ssh.url", "corrija o bug"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args %q missing %q", joined, want)
		}
	}

	resumeArgs := buildArgs("continue", agent.SendOptions{
		SessionID: "thr_999",
		Mode:      "plan",
	})
	rJoined := strings.Join(resumeArgs, " ")
	for _, want := range []string{"exec resume", "--sandbox read-only", "thr_999", "continue"} {
		if !strings.Contains(rJoined, want) {
			t.Fatalf("resume args %q missing %q", rJoined, want)
		}
	}
}
