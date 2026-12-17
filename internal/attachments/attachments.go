package attachments

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Dir returns the directory where pasted clipboard screenshots are cached.
// Only files inside this directory are ever managed or pruned by the app.
func Dir() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	return filepath.Join(cfgDir, "go-agents-go", "attachments")
}

// SaveBytes writes pasted image bytes into Dir() with a collision-free timestamped name.
func SaveBytes(data []byte, ext string) (string, error) {
	return SaveBytesAt(Dir(), data, ext)
}

// SaveBytesAt writes pasted image bytes into dir (exported for testing).
func SaveBytesAt(dir string, data []byte, ext string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if ext == "" || !strings.HasPrefix(ext, ".") {
		ext = ".png"
	}
	now := time.Now()
	name := fmt.Sprintf("print-%s-%03d%s", now.Format("20060102-150405"), now.Nanosecond()/1e6, ext)
	outPath := filepath.Join(dir, name)
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

// Stats returns the number of cached attachment files and their total size in bytes.
func Stats() (int, int64) {
	return StatsAt(Dir())
}

// StatsAt returns file count and total bytes inside dir.
func StatsAt(dir string) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	var count int
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if info, err := e.Info(); err == nil {
			count++
			total += info.Size()
		}
	}
	return count, total
}

// Prune removes cached attachments in Dir() older than maxDays (when > 0)
// and then removes oldest files until total size <= maxMB (when > 0).
func Prune(maxDays, maxMB int) (int, int64) {
	return PruneAt(Dir(), maxDays, maxMB, time.Now())
}

// PruneAt performs retention cleanup on dir using an explicit reference time (for tests).
func PruneAt(dir string, maxDays, maxMB int, now time.Time) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}

	type fileMeta struct {
		path    string
		size    int64
		modTime time.Time
	}

	var kept []fileMeta
	var removed int
	var freed int64

	cutoff := time.Time{}
	if maxDays > 0 {
		cutoff = now.Add(-time.Duration(maxDays) * 24 * time.Hour)
	}

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if !cutoff.IsZero() && info.ModTime().Before(cutoff) {
			if os.Remove(full) == nil {
				removed++
				freed += info.Size()
				continue
			}
		}
		kept = append(kept, fileMeta{
			path:    full,
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}

	if maxMB > 0 {
		limitBytes := int64(maxMB) * 1024 * 1024
		var total int64
		for _, f := range kept {
			total += f.size
		}
		if total > limitBytes {
			// Oldest files first so recent screenshots are preserved.
			sort.Slice(kept, func(i, j int) bool {
				return kept[i].modTime.Before(kept[j].modTime)
			})
			for _, f := range kept {
				if total <= limitBytes {
					break
				}
				if os.Remove(f.path) == nil {
					total -= f.size
					removed++
					freed += f.size
				}
			}
		}
	}

	return removed, freed
}

// ClearAll deletes all cached screenshots in Dir().
func ClearAll() (int, int64) {
	return ClearAllAt(Dir())
}

// ClearAllAt deletes all regular files in dir.
func ClearAllAt(dir string) (int, int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	var removed int
	var freed int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if os.Remove(filepath.Join(dir, e.Name())) == nil {
			removed++
			freed += info.Size()
		}
	}
	return removed, freed
}

// FormatBytes formats a byte count into a human-friendly string (KB/MB/GB).
func FormatBytes(b int64) string {
	switch {
	case b >= 1024*1024*1024:
		return fmt.Sprintf("%.2f GB", float64(b)/(1024*1024*1024))
	case b >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(b)/(1024*1024))
	case b >= 1024:
		return fmt.Sprintf("%.0f KB", float64(b)/1024)
	default:
		return fmt.Sprintf("%d B", b)
	}
}
