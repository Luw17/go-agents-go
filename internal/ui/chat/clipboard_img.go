package chat

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func isImageFile(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return true
	default:
		return false
	}
}

// tryPasteClipboardAttachments checks if the OS clipboard holds an image or copied file list.
// Returns (paths, true) if attachments were captured, or (nil, false) if normal text paste should proceed.
func tryPasteClipboardAttachments() ([]string, bool) {
	if runtime.GOOS == "windows" {
		return pasteWindowsClipboard()
	}
	return pasteLinuxClipboard()
}

func pasteLinuxClipboard() ([]string, bool) {
	// Wayland: inspect MIME types quickly with wl-paste --list-types.
	if _, err := exec.LookPath("wl-paste"); err == nil {
		typesOut, err := exec.Command("wl-paste", "--list-types").Output()
		if err == nil {
			types := string(typesOut)
			// 1. Copied files (text/uri-list)
			if strings.Contains(types, "text/uri-list") {
				if raw, err := exec.Command("wl-paste", "--type", "text/uri-list").Output(); err == nil {
					if paths := parseURIList(string(raw)); len(paths) > 0 {
						return paths, true
					}
				}
			}
			// 2. Copied image / screenshot
			for _, mime := range []string{"image/png", "image/jpeg", "image/webp"} {
				if strings.Contains(types, mime) {
					if b, err := exec.Command("wl-paste", "--type", mime).Output(); err == nil && len(b) > 0 {
						ext := ".png"
						if mime == "image/jpeg" {
							ext = ".jpg"
						} else if mime == "image/webp" {
							ext = ".webp"
						}
						if p, err := writeAttachmentBytes(b, ext); err == nil {
							return []string{p}, true
						}
					}
				}
			}
		}
		return nil, false
	}

	// X11 fallback via xclip
	if _, err := exec.LookPath("xclip"); err == nil {
		targetsOut, err := exec.Command("xclip", "-selection", "clipboard", "-t", "TARGETS", "-o").Output()
		if err == nil {
			targets := string(targetsOut)
			if strings.Contains(targets, "text/uri-list") {
				if raw, err := exec.Command("xclip", "-selection", "clipboard", "-t", "text/uri-list", "-o").Output(); err == nil {
					if paths := parseURIList(string(raw)); len(paths) > 0 {
						return paths, true
					}
				}
			}
			if strings.Contains(targets, "image/png") {
				if b, err := exec.Command("xclip", "-selection", "clipboard", "-t", "image/png", "-o").Output(); err == nil && len(b) > 0 {
					if p, err := writeAttachmentBytes(b, ".png"); err == nil {
						return []string{p}, true
					}
				}
			}
		}
	}
	return nil, false
}

func pasteWindowsClipboard() ([]string, bool) {
	// 1. Check copied files
	out, err := exec.Command("powershell", "-NoProfile", "-Command",
		`$f = Get-Clipboard -Format FileDropList; if ($f) { $f | ForEach-Object { $_.FullName } }`).Output()
	if err == nil {
		var paths []string
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			p := strings.TrimSpace(line)
			if p != "" {
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					paths = append(paths, p)
				}
			}
		}
		if len(paths) > 0 {
			return paths, true
		}
	}

	// 2. Check clipboard image
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	attachDir := filepath.Join(cfgDir, "go-agents-go", "attachments")
	_ = os.MkdirAll(attachDir, 0o755)
	outPath := filepath.Join(attachDir, fmt.Sprintf("print-%s.png", time.Now().Format("150405")))
	script := fmt.Sprintf(`$img = Get-Clipboard -Format Image; if ($img -eq $null) { exit 1 }; $img.Save('%s', [System.Drawing.Imaging.ImageFormat]::Png)`, outPath)
	if err := exec.Command("powershell", "-NoProfile", "-Command", script).Run(); err == nil {
		return []string{outPath}, true
	}
	return nil, false
}

func parseURIList(raw string) []string {
	var paths []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "file://") {
			if u, err := url.Parse(line); err == nil {
				p := u.Path
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					paths = append(paths, p)
				}
			}
		}
	}
	return paths
}

func writeAttachmentBytes(data []byte, ext string) (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		cfgDir = os.TempDir()
	}
	attachDir := filepath.Join(cfgDir, "go-agents-go", "attachments")
	if err := os.MkdirAll(attachDir, 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join(attachDir, fmt.Sprintf("print-%s%s", time.Now().Format("150405"), ext))
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}
