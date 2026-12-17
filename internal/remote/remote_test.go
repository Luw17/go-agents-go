package remote

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResolveSSHConfigFromFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config")
	content := `
# Dev servers over VPN
Host cliente-dev
    HostName 10.20.30.40
    User deploy
    Port 2222
    IdentityFile ~/.ssh/id_cliente

Host *
    User fallbackuser
    Port 2200
`
	if err := os.WriteFile(cfgPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	got := resolveSSHConfigFromFile(cfgPath, "cliente-dev", "", 0, "", "/home/tester")
	if got.HostName != "10.20.30.40" {
		t.Fatalf("HostName = %q, want 10.20.30.40", got.HostName)
	}
	if got.User != "deploy" {
		t.Fatalf("User = %q, want deploy", got.User)
	}
	if got.Port != 2222 {
		t.Fatalf("Port = %d, want 2222", got.Port)
	}
	if len(got.IdentityFiles) != 1 || got.IdentityFiles[0] != filepath.Join("/home/tester", ".ssh", "id_cliente") {
		t.Fatalf("IdentityFiles = %#v", got.IdentityFiles)
	}

	// Explicit overrides take precedence over ~/.ssh/config.
	gotOverride := resolveSSHConfigFromFile(cfgPath, "cliente-dev", "alice", 2229, "", "/home/tester")
	if gotOverride.User != "alice" || gotOverride.Port != 2229 {
		t.Fatalf("override failed: %+v", gotOverride)
	}
}

func TestResolvePathAndWriteScope(t *testing.T) {
	base := "/var/www/site"
	writePaths := []string{"wp-content/plugins/meu-plugin", "/var/www/site/wp-content/mu-plugins"}

	// Relative path inside BasePath.
	p, err := ResolvePath(base, "wp-content/themes/tema/functions.php")
	if err != nil || p != "/var/www/site/wp-content/themes/tema/functions.php" {
		t.Fatalf("ResolvePath relative: got %q, err=%v", p, err)
	}

	// Traversal outside BasePath must be blocked.
	if _, err := ResolvePath(base, "../../etc/passwd"); !errors.Is(err, ErrOutsideBasePath) {
		t.Fatalf("expected ErrOutsideBasePath for traversal, got %v", err)
	}

	// Writing inside allowed WritePaths succeeds.
	okPath, _ := ResolvePath(base, "wp-content/plugins/meu-plugin/init.php")
	if err := CheckWriteScope(base, writePaths, okPath); err != nil {
		t.Fatalf("expected write allowed, got %v", err)
	}

	// Writing outside WritePaths (e.g. colleague's theme) is blocked with ErrOutsideWriteScope.
	if err := CheckWriteScope(base, writePaths, p); !errors.Is(err, ErrOutsideWriteScope) {
		t.Fatalf("expected ErrOutsideWriteScope, got %v", err)
	}

	// Empty WritePaths allows writing anywhere inside BasePath.
	if err := CheckWriteScope(base, nil, p); err != nil {
		t.Fatalf("expected unrestricted write within BasePath, got %v", err)
	}
}

func TestConflictTrackerOptimisticLock(t *testing.T) {
	ct := NewConflictTracker()
	t0 := time.Date(2026, 12, 4, 15, 0, 0, 0, time.UTC)
	orig := []byte("<?php echo 'v1';")
	ct.Record(FileSnapshot{
		Path:    "/var/www/site/index.php",
		ModTime: t0,
		Size:    int64(len(orig)),
		SHA256:  HashBytes(orig),
	})

	// Unchanged mtime & size -> OK without reading content.
	if err := ct.CheckBeforeWrite("/var/www/site/index.php", t0, int64(len(orig)), nil); err != nil {
		t.Fatalf("unchanged file should pass: %v", err)
	}

	// Changed mtime but identical content (e.g. touch) -> OK.
	if err := ct.CheckBeforeWrite("/var/www/site/index.php", t0.Add(time.Minute), int64(len(orig)), func() ([]byte, error) {
		return orig, nil
	}); err != nil {
		t.Fatalf("same hash should pass: %v", err)
	}

	// Changed mtime and content (another dev edited) -> ErrConflict.
	modified := []byte("<?php echo 'v2-by-colleague';")
	err := ct.CheckBeforeWrite("/var/www/site/index.php", t0.Add(2*time.Minute), int64(len(modified)), func() ([]byte, error) {
		return modified, nil
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
}
