package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrConflict indicates a remote file was modified on the server since it was last read.
var ErrConflict = errors.New("conflito de edição detectado no servidor")

// FileSnapshot records the mtime, size, and SHA-256 hash of a remote file at read/write time.
type FileSnapshot struct {
	Path    string
	ModTime time.Time
	Size    int64
	SHA256  string
}

// HashBytes computes the lowercase hex SHA-256 of content.
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ConflictTracker implements optimistic locking for shared dev servers.
// Whenever a file is read or written via SFTP, its snapshot is recorded.
// Before a subsequent write, the current remote metadata/content is compared.
type ConflictTracker struct {
	mu        sync.RWMutex
	snapshots map[string]FileSnapshot
}

func NewConflictTracker() *ConflictTracker {
	return &ConflictTracker{
		snapshots: make(map[string]FileSnapshot),
	}
}

func (ct *ConflictTracker) Record(snap FileSnapshot) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	ct.snapshots[snap.Path] = snap
}

func (ct *ConflictTracker) Get(remotePath string) (FileSnapshot, bool) {
	ct.mu.RLock()
	defer ct.mu.RUnlock()
	s, ok := ct.snapshots[remotePath]
	return s, ok
}

// CheckBeforeWrite compares the recorded snapshot with current remote state.
// readCurrentBytes is called lazily only if ModTime or Size changed, to verify the SHA-256 hash.
func (ct *ConflictTracker) CheckBeforeWrite(remotePath string, currentModTime time.Time, currentSize int64, readCurrentBytes func() ([]byte, error)) error {
	prev, ok := ct.Get(remotePath)
	if !ok {
		return nil
	}
	if prev.ModTime.Equal(currentModTime) && prev.Size == currentSize {
		return nil
	}
	// ModTime or size changed; verify content hash to avoid false positives (e.g. touch).
	if readCurrentBytes != nil {
		b, err := readCurrentBytes()
		if err == nil {
			curHash := HashBytes(b)
			if curHash == prev.SHA256 {
				return nil
			}
			return fmt.Errorf("%w: %q foi alterado no servidor por outro dev (lido em %s, alterado em %s). Releia o arquivo antes de gravar ou confirme sobrescrita",
				ErrConflict, remotePath, prev.ModTime.Format(time.TimeOnly), currentModTime.Format(time.TimeOnly))
		}
	}
	return fmt.Errorf("%w: %q foi alterado no servidor (mtime/tamanho mudou). Releia o arquivo antes de gravar ou confirme sobrescrita",
		ErrConflict, remotePath)
}
