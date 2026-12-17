package proc

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// FindBinary searches customPath, PATH, and standard OS install directories.
func FindBinary(customPath string, unixNames, winNames, extraUnixPaths, extraWinPaths []string) (string, bool) {
	customPath = strings.TrimSpace(customPath)
	if customPath != "" {
		if info, err := os.Stat(customPath); err == nil && !info.IsDir() {
			return customPath, true
		}
		if p, err := exec.LookPath(customPath); err == nil {
			return p, true
		}
	}

	names := unixNames
	if runtime.GOOS == "windows" {
		names = winNames
	}
	for _, name := range names {
		if p, err := exec.LookPath(name); err == nil {
			return p, true
		}
	}

	home, _ := os.UserHomeDir()
	var commonPaths []string
	if runtime.GOOS == "windows" {
		appData := os.Getenv("APPDATA")
		localAppData := os.Getenv("LOCALAPPDATA")
		for _, n := range winNames {
			if appData != "" {
				commonPaths = append(commonPaths, filepath.Join(appData, "npm", n))
			}
			if localAppData != "" {
				commonPaths = append(commonPaths, filepath.Join(localAppData, "pnpm", n))
			}
		}
		commonPaths = append(commonPaths, extraWinPaths...)
	} else {
		for _, n := range unixNames {
			if home != "" {
				commonPaths = append(commonPaths,
					filepath.Join(home, ".local", "bin", n),
					filepath.Join(home, ".npm-global", "bin", n),
					filepath.Join(home, ".local", "share", "pnpm", n),
					filepath.Join(home, ".local", "share", "pnpm", "bin", n),
				)
			}
			commonPaths = append(commonPaths, "/usr/local/bin/"+n, "/usr/bin/"+n)
		}
		commonPaths = append(commonPaths, extraUnixPaths...)
	}

	for _, p := range commonPaths {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, true
		}
	}
	return "", false
}

// InstallNPMPackage installs a global npm CLI package (e.g. @openai/codex)
// streaming progress lines to onLog so the UI can show live feedback.
func InstallNPMPackage(ctx context.Context, pkg string, onLog func(string)) error {
	pkg = strings.TrimSpace(pkg)
	if pkg == "" {
		return fmt.Errorf("pacote npm inválido")
	}

	npmBin, ok := FindBinary("", []string{"npm"}, []string{"npm.cmd", "npm.exe", "npm"}, nil, nil)
	if !ok {
		return fmt.Errorf("npm não encontrado no sistema. Instale o Node.js (https://nodejs.org) e tente novamente, ou rode: npm i -g %s", pkg)
	}

	if onLog != nil {
		onLog(fmt.Sprintf("Executando: npm install -g %s ...", pkg))
	}

	cmd := exec.CommandContext(ctx, npmBin, "install", "-g", pkg)
	ConfigureCmd(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("falha ao iniciar npm: %w", err)
	}

	var lastLine string
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		lastLine = line
		if onLog != nil {
			onLog(line)
		}
	}

	if err := cmd.Wait(); err != nil {
		if lastLine != "" {
			return fmt.Errorf("falha ao instalar %s: %s (%v)", pkg, lastLine, err)
		}
		return fmt.Errorf("falha ao instalar %s: %v", pkg, err)
	}
	return nil
}
