package claudecode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEncodeProjectDir(t *testing.T) {
	got := EncodeProjectDir("/home/luw/Projetos-pessoais/go-content-go")
	want := "-home-luw-Projetos-pessoais-go-content-go"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLoadSessionsFromDir(t *testing.T) {
	dir := t.TempDir()
	sample := `{"type":"user","sessionId":"abc-123","timestamp":"2026-12-03T16:40:07Z","message":{"role":"user","content":"me explica esse projeto"}}
{"type":"assistant","sessionId":"abc-123","timestamp":"2026-12-03T16:40:10Z","message":{"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"README.md"}}]}}
{"type":"user","sessionId":"abc-123","timestamp":"2026-12-03T16:40:11Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"hello readme"}]}}
{"type":"assistant","sessionId":"abc-123","timestamp":"2026-12-03T16:40:15Z","message":{"content":[{"type":"text","text":"Este projeto é em Go."}]}}
`
	if err := os.WriteFile(filepath.Join(dir, "abc-123.jsonl"), []byte(sample), 0o600); err != nil {
		t.Fatal(err)
	}

	chats, err := LoadSessionsFromDir(dir, 10)
	if err != nil {
		t.Fatalf("LoadSessionsFromDir: %v", err)
	}
	if len(chats) != 1 {
		t.Fatalf("got %d chats, want 1", len(chats))
	}
	ch := chats[0]
	if ch.SessionID != "abc-123" {
		t.Fatalf("got SessionID %q", ch.SessionID)
	}
	if len(ch.Messages) != 2 {
		t.Fatalf("got %d messages, want 2 (user + merged assistant)", len(ch.Messages))
	}
	if len(ch.Messages[1].ToolCalls) != 1 || ch.Messages[1].ToolCalls[0].Output != "hello readme" {
		t.Fatalf("unexpected tool calls: %+v", ch.Messages[1].ToolCalls)
	}
}
