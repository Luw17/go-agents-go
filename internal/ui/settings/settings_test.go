package settings

import (
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/claudecode"
	"go-agents-go/internal/agent/codex"
	"go-agents-go/internal/agent/gemini"
	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
)

func TestSettingsShowDoesNotHang(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	w := a.NewWindow("test")

	st, err := store.OpenAt(filepath.Join(t.TempDir(), "state.json"), "")
	if err != nil {
		t.Fatal(err)
	}
	v := secrets.New()
	reg := agent.NewRegistry(
		claudecode.New("", v),
		codex.New("", v),
		gemini.New("", v),
	)

	done := make(chan struct{})
	go func() {
		Show(w, st, v, reg, "", func() {}, func() {})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("settings.Show hung for >4s!")
	}
}
