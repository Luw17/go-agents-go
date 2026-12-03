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
}
