package remote

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ResolvedSSHConfig is the merged SSH connection configuration after consulting ~/.ssh/config.
type ResolvedSSHConfig struct {
	HostAlias     string
	HostName      string
	Port          int
	User          string
	IdentityFiles []string
}

type sshConfigBlock struct {
	patterns      []string
	hostName      string
	user          string
	port          int
	identityFiles []string
}

// ResolveSSHConfig merges explicit fields with ~/.ssh/config (if present).
func ResolveSSHConfig(hostAlias, user string, port int, keyPath string) ResolvedSSHConfig {
	home, _ := os.UserHomeDir()
	cfgPath := filepath.Join(home, ".ssh", "config")
	return resolveSSHConfigFromFile(cfgPath, hostAlias, user, port, keyPath, home)
}

func resolveSSHConfigFromFile(cfgPath, hostAlias, user string, port int, keyPath, home string) ResolvedSSHConfig {
	res := ResolvedSSHConfig{
		HostAlias: strings.TrimSpace(hostAlias),
		HostName:  strings.TrimSpace(hostAlias),
		Port:      port,
		User:      strings.TrimSpace(user),
	}
	if kp := expandHome(strings.TrimSpace(keyPath), home); kp != "" {
		res.IdentityFiles = append(res.IdentityFiles, kp)
	}

	blocks := parseSSHConfigFile(cfgPath)
	for _, b := range blocks {
		if !matchHostPatterns(b.patterns, res.HostAlias) {
			continue
		}
		if res.HostName == res.HostAlias && b.hostName != "" {
			res.HostName = b.hostName
		}
		if res.User == "" && b.user != "" {
			res.User = b.user
		}
		if res.Port == 0 && b.port > 0 {
			res.Port = b.port
		}
		for _, idf := range b.identityFiles {
			expanded := expandHome(idf, home)
			if expanded != "" && !containsStr(res.IdentityFiles, expanded) {
				res.IdentityFiles = append(res.IdentityFiles, expanded)
			}
		}
	}

	if res.Port <= 0 {
		res.Port = 22
	}
	if res.User == "" {
		if u := os.Getenv("USER"); u != "" {
			res.User = u
		} else if u := os.Getenv("USERNAME"); u != "" {
			res.User = u
		}
	}
	return res
}

// ListSSHConfigHosts returns concrete host aliases defined in ~/.ssh/config (excluding wildcards).
func ListSSHConfigHosts() []string {
	home, _ := os.UserHomeDir()
	blocks := parseSSHConfigFile(filepath.Join(home, ".ssh", "config"))
	var hosts []string
	seen := make(map[string]bool)
	for _, b := range blocks {
		for _, pat := range b.patterns {
			if strings.ContainsAny(pat, "*?!") || seen[pat] {
				continue
			}
			seen[pat] = true
			hosts = append(hosts, pat)
		}
	}
	return hosts
}

func parseSSHConfigFile(path string) []sshConfigBlock {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var blocks []sshConfigBlock
	var cur *sshConfigBlock

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Strip inline comments not inside quotes.
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		key, val := splitSSHDirective(line)
		if key == "" || val == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			blocks = append(blocks, sshConfigBlock{patterns: strings.Fields(val)})
			cur = &blocks[len(blocks)-1]
		case "hostname":
			if cur != nil && cur.hostName == "" {
				cur.hostName = unquote(val)
			}
		case "user":
			if cur != nil && cur.user == "" {
				cur.user = unquote(val)
			}
		case "port":
			if cur != nil && cur.port == 0 {
				if p, err := strconv.Atoi(unquote(val)); err == nil && p > 0 {
					cur.port = p
				}
			}
		case "identityfile":
			if cur != nil {
				cur.identityFiles = append(cur.identityFiles, unquote(val))
			}
		}
	}
	return blocks
}

func splitSSHDirective(line string) (string, string) {
	// OpenSSH allows either whitespace or '=' as delimiter.
	for i, r := range line {
		if r == ' ' || r == '\t' || r == '=' {
			key := strings.TrimSpace(line[:i])
			val := strings.TrimSpace(strings.TrimLeft(line[i:], " \t="))
			return key, val
		}
	}
	return "", ""
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}

func matchHostPatterns(patterns []string, host string) bool {
	matched := false
	for _, pat := range patterns {
		neg := false
		if strings.HasPrefix(pat, "!") {
			neg = true
			pat = pat[1:]
		}
		ok := wildcardMatch(pat, host)
		if ok {
			if neg {
				return false
			}
			matched = true
		}
	}
	return matched
}

func wildcardMatch(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	ok, err := filepath.Match(pattern, s)
	if err != nil {
		return pattern == s
	}
	return ok
}

func expandHome(p, home string) string {
	if p == "" {
		return ""
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:])
	}
	return p
}

func containsStr(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
