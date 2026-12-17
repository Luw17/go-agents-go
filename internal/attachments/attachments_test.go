package attachments

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneByAgeAndSize(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()

	// Create 3 files: 1 old (40 days ago, 1 MB), 2 recent (2 days ago & 1 day ago, 1 MB each)
	chunk := bytes.Repeat([]byte("a"), 1024*1024)
	fOld := filepath.Join(dir, "print-old.png")
	fMid := filepath.Join(dir, "print-mid.png")
	fNew := filepath.Join(dir, "print-new.png")

	for _, f := range []string{fOld, fMid, fNew} {
		if err := os.WriteFile(f, chunk, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Chtimes(fOld, now.Add(-40*24*time.Hour), now.Add(-40*24*time.Hour))
	_ = os.Chtimes(fMid, now.Add(-2*24*time.Hour), now.Add(-2*24*time.Hour))
	_ = os.Chtimes(fNew, now.Add(-1*24*time.Hour), now.Add(-1*24*time.Hour))

	// Prune older than 30 days and cap at 1 MB -> should remove fOld (by age) and fMid (by size), keeping fNew.
	removed, freed := PruneAt(dir, 30, 1, now)
	if removed != 2 {
		t.Fatalf("got removed=%d, want 2", removed)
	}
	if freed != 2*1024*1024 {
		t.Fatalf("got freed=%d, want 2MB", freed)
	}
	count, total := StatsAt(dir)
	if count != 1 || total != 1024*1024 {
		t.Fatalf("got count=%d total=%d, want 1 / 1MB", count, total)
	}
	if _, err := os.Stat(fNew); err != nil {
		t.Fatalf("expected newest file to survive: %v", err)
	}
}
