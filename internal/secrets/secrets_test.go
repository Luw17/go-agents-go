package secrets

import (
	"path/filepath"
	"testing"
)

func TestFallbackEncryptionRoundTrip(t *testing.T) {
	v := &Vault{fallbackPath: filepath.Join(t.TempDir(), "secrets.enc")}
	want := "sk-ant-test-secret-12345"

	if err := v.writeFallback(map[string]string{accountKey: want}); err != nil {
		t.Fatalf("writeFallback: %v", err)
	}
	gotMap, err := v.readFallback()
	if err != nil {
		t.Fatalf("readFallback: %v", err)
	}
	if gotMap[accountKey] != want {
		t.Fatalf("got %q, want %q", gotMap[accountKey], want)
	}

	sshKey := SSHPasswordKey("proj-123")
	gotMap[sshKey] = "super-secret-pass"
	if err := v.writeFallback(gotMap); err != nil {
		t.Fatalf("writeFallback multi: %v", err)
	}
	got2, err := v.readFallback()
	if err != nil {
		t.Fatalf("readFallback multi: %v", err)
	}
	if got2[accountKey] != want || got2[sshKey] != "super-secret-pass" {
		t.Fatalf("unexpected multi-key map: %#v", got2)
	}
}
