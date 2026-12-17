package remote

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// ErrOutsideBasePath indicates a requested path escapes the project's BasePath.
var ErrOutsideBasePath = errors.New("caminho fora da raiz configurada (BasePath)")

// ErrOutsideWriteScope indicates a write/edit targets a path outside WritePaths.
var ErrOutsideWriteScope = errors.New("caminho fora do escopo de escrita (WritePaths)")

// CleanRemotePath normalizes a POSIX remote path (always forward slashes).
func CleanRemotePath(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

// ResolvePath resolves reqPath relative to basePath and verifies it stays within basePath.
func ResolvePath(basePath, reqPath string) (string, error) {
	base := CleanRemotePath(basePath)
	req := strings.TrimSpace(strings.ReplaceAll(reqPath, `\`, "/"))

	var full string
	if req == "" || req == "." {
		full = base
	} else if strings.HasPrefix(req, "/") {
		full = path.Clean(req)
	} else {
		full = path.Clean(path.Join(base, req))
	}

	if !isWithin(base, full) {
		return "", fmt.Errorf("%w: %q não está dentro de %q", ErrOutsideBasePath, reqPath, base)
	}
	return full, nil
}

// CheckWriteScope verifies whether resolvedPath is allowed to be written under basePath + writePaths.
// When writePaths is empty, any path inside basePath is writable.
func CheckWriteScope(basePath string, writePaths []string, resolvedPath string) error {
	base := CleanRemotePath(basePath)
	target := CleanRemotePath(resolvedPath)

	if !isWithin(base, target) {
		return fmt.Errorf("%w: %q está fora de BasePath (%q)", ErrOutsideBasePath, target, base)
	}
	if len(writePaths) == 0 {
		return nil
	}

	var allowed []string
	for _, wp := range writePaths {
		wp = strings.TrimSpace(strings.ReplaceAll(wp, `\`, "/"))
		if wp == "" {
			continue
		}
		var absWP string
		if strings.HasPrefix(wp, "/") {
			absWP = path.Clean(wp)
		} else {
			absWP = path.Clean(path.Join(base, wp))
		}
		allowed = append(allowed, absWP)
		if isWithin(absWP, target) {
			return nil
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %q não pertence às pastas permitidas (%s). Peça confirmação explícita ao usuário antes de usar force_outside_scope=true",
		ErrOutsideWriteScope, target, strings.Join(allowed, ", "))
}

// RelativeToBase returns target relative to basePath (POSIX slashes).
func RelativeToBase(basePath, resolvedPath string) string {
	base := CleanRemotePath(basePath)
	target := CleanRemotePath(resolvedPath)
	if base == target {
		return "."
	}
	prefix := base
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return strings.TrimPrefix(target, prefix)
}

func isWithin(parent, child string) bool {
	if parent == "/" {
		return strings.HasPrefix(child, "/")
	}
	if child == parent {
		return true
	}
	return strings.HasPrefix(child, parent+"/")
}
