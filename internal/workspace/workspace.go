package workspace

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const gitCmdTimeout = 5 * time.Second

// FileEntry represents a file inside a project directory.
type FileEntry struct {
	RelPath string
	Status  string // "M", "A", "D", "?", ""
}

// DiffLineKind classifies a single line of a unified git diff.
type DiffLineKind int

const (
	DiffContext DiffLineKind = iota
	DiffFileHeader
	DiffHunkHeader
	DiffAdded
	DiffRemoved
)

// DiffLine is a parsed line ready for virtualized rendering in the Diff viewer.
type DiffLine struct {
	Kind   DiffLineKind
	OldNum string
	NewNum string
	Text   string
}

var ignoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	".venv":        true,
	"venv":         true,
	"dist":         true,
	"build":        true,
	"bin":          true,
	".next":        true,
	"target":       true,
}

// GitBranch returns the active git branch name for dir, or "" if not a git repo.
func GitBranch(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// GitStatus returns a map of relative path (slash-separated) -> short status ("M", "A", "D", "?").
func GitStatus(dir string) map[string]string {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return make(map[string]string)
	}
	return ParseGitStatus(string(out))
}

// ParseGitStatus parses `git status --porcelain` output into relPath -> short status.
func ParseGitStatus(raw string) map[string]string {
	res := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 4 {
			continue
		}
		code := strings.TrimSpace(line[:2])
		path := strings.TrimSpace(line[3:])
		if idx := strings.Index(path, " -> "); idx >= 0 {
			path = path[idx+4:]
		}
		path = strings.Trim(path, `"`)
		switch {
		case strings.Contains(code, "?"):
			res[path] = "?"
		case strings.Contains(code, "A"):
			res[path] = "A"
		case strings.Contains(code, "D"):
			res[path] = "D"
		default:
			res[path] = "M"
		}
	}
	return res
}

// ListFiles walks dir up to maxFiles entries, annotating modified files with git status.
func ListFiles(dir string, maxFiles int) []FileEntry {
	if maxFiles <= 0 {
		maxFiles = 250
	}
	statusMap := GitStatus(dir)
	var entries []FileEntry

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if path != dir && (ignoredDirs[name] || strings.HasPrefix(name, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		entries = append(entries, FileEntry{
			RelPath: rel,
			Status:  statusMap[rel],
		})
		if len(entries) >= maxFiles {
			return fs.SkipAll
		}
		return nil
	})

	sort.Slice(entries, func(i, j int) bool {
		// Modified files first, then alphabetical.
		mi := entries[i].Status != ""
		mj := entries[j].Status != ""
		if mi != mj {
			return mi
		}
		return entries[i].RelPath < entries[j].RelPath
	})
	return entries
}

// ReadFile reads a text file relative to dir, truncating safely if larger than 256 KB.
func ReadFile(dir, relPath string) (string, error) {
	full := filepath.Join(dir, filepath.FromSlash(relPath))
	info, err := os.Stat(full)
	if err != nil {
		return "", err
	}
	const maxSize = 256 * 1024
	if info.Size() > maxSize {
		f, err := os.Open(full)
		if err != nil {
			return "", err
		}
		defer f.Close()
		buf := make([]byte, maxSize)
		n, _ := f.Read(buf)
		return string(buf[:n]) + "\n\n// ... arquivo truncado (maior que 256 KB) ...", nil
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return "(arquivo binário)", nil
	}
	return string(b), nil
}

// WriteFile writes updated text content back to dir/relPath safely.
func WriteFile(dir, relPath, content string) error {
	full := filepath.Join(dir, filepath.FromSlash(relPath))
	return os.WriteFile(full, []byte(content), 0o644)
}

// OpenExternalEditor opens dir in the user's configured external editor (e.g. "code", "cursor", "zed").
func OpenExternalEditor(editorCmd, dir string) error {
	editorCmd = strings.TrimSpace(editorCmd)
	if editorCmd == "" {
		editorCmd = "code"
	}
	parts := strings.Fields(editorCmd)
	bin := parts[0]
	args := append(parts[1:], dir)
	cmd := exec.Command(bin, args...)
	return cmd.Start()
}

// OpenExternalSSH opens a remote SSH project in VS Code / Cursor Remote-SSH
// (`code --remote ssh-remote+<host> <basePath>`).
func OpenExternalSSH(editorCmd, host, user, basePath string) error {
	editorCmd = strings.TrimSpace(editorCmd)
	if editorCmd == "" {
		editorCmd = "code"
	}
	parts := strings.Fields(editorCmd)
	bin := parts[0]
	remoteTarget := strings.TrimSpace(host)
	if u := strings.TrimSpace(user); u != "" && !strings.Contains(remoteTarget, "@") {
		remoteTarget = u + "@" + remoteTarget
	}
	if basePath == "" {
		basePath = "/"
	}
	args := append(parts[1:], "--remote", "ssh-remote+"+remoteTarget, basePath)
	cmd := exec.Command(bin, args...)
	return cmd.Start()
}

// GitDiff returns parsed unified diff lines (working tree + staged) and count of changed files.
func GitDiff(dir string) ([]DiffLine, int) {
	ctx, cancel := context.WithTimeout(context.Background(), gitCmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "HEAD", "--no-color")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		// Fallback to unstaged diff (e.g. repo with no commits yet).
		ctx2, cancel2 := context.WithTimeout(context.Background(), gitCmdTimeout)
		defer cancel2()
		cmd2 := exec.CommandContext(ctx2, "git", "diff", "--no-color")
		cmd2.Dir = dir
		out, _ = cmd2.Output()
	}
	return ParseGitDiff(string(out))
}

// ParseGitDiff parses raw unified git diff output into DiffLines and changed file count.
func ParseGitDiff(raw string) ([]DiffLine, int) {
	raw = strings.TrimRight(raw, "\n")
	if raw == "" {
		return nil, 0
	}

	var lines []DiffLine
	fileCount := 0
	oldLine, newLine := 0, 0

	for _, l := range strings.Split(raw, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			fileCount++
			parts := strings.Split(l, " b/")
			title := l
			if len(parts) == 2 {
				title = parts[1]
			}
			lines = append(lines, DiffLine{Kind: DiffFileHeader, Text: title})
		case strings.HasPrefix(l, "index "), strings.HasPrefix(l, "--- "), strings.HasPrefix(l, "+++ "), strings.HasPrefix(l, "new file"), strings.HasPrefix(l, "deleted file"):
			// Omit noisy git metadata lines for a cleaner Antigravity-like diff view.
			continue
		case strings.HasPrefix(l, "@@ "):
			oldLine, newLine = parseHunkStart(l)
			lines = append(lines, DiffLine{Kind: DiffHunkHeader, Text: l})
		case strings.HasPrefix(l, "+"):
			lines = append(lines, DiffLine{
				Kind:   DiffAdded,
				NewNum: strconv.Itoa(newLine),
				Text:   l,
			})
			newLine++
		case strings.HasPrefix(l, "-"):
			lines = append(lines, DiffLine{
				Kind:   DiffRemoved,
				OldNum: strconv.Itoa(oldLine),
				Text:   l,
			})
			oldLine++
		default:
			lines = append(lines, DiffLine{
				Kind:   DiffContext,
				OldNum: fmt.Sprintf("%d", oldLine),
				NewNum: fmt.Sprintf("%d", newLine),
				Text:   l,
			})
			oldLine++
			newLine++
		}
	}
	return lines, fileCount
}

func parseHunkStart(hunk string) (int, int) {
	// Format: @@ -oldStart,oldCount +newStart,newCount @@
	oldNum, newNum := 1, 1
	fields := strings.Fields(hunk)
	for _, f := range fields {
		if strings.HasPrefix(f, "-") {
			s := strings.TrimPrefix(f, "-")
			if i := strings.IndexByte(s, ','); i >= 0 {
				s = s[:i]
			}
			if n, err := strconv.Atoi(s); err == nil {
				oldNum = n
			}
		} else if strings.HasPrefix(f, "+") {
			s := strings.TrimPrefix(f, "+")
			if i := strings.IndexByte(s, ','); i >= 0 {
				s = s[:i]
			}
			if n, err := strconv.Atoi(s); err == nil {
				newNum = n
			}
		}
	}
	return oldNum, newNum
}
