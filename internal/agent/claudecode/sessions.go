package claudecode

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go-agents-go/internal/store"
)

// EncodeProjectDir encodes a local workspace path into Claude Code's ~/.claude/projects/<dir> naming.
func EncodeProjectDir(workDir string) string {
	clean := filepath.Clean(workDir)
	var b strings.Builder
	for _, r := range clean {
		switch r {
		case '/', '\\', ':', '.', ' ':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ClaudeProjectsRoot returns ~/.claude/projects.
func ClaudeProjectsRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// LoadProjectSessions reads existing Claude Code CLI & VS Code sessions for workDir
// from ~/.claude/projects/<encoded-workDir>/*.jsonl.
func LoadProjectSessions(workDir string, maxSessions int) ([]*store.Chat, error) {
	root := ClaudeProjectsRoot()
	if root == "" {
		return nil, nil
	}
	return LoadSessionsFromDir(filepath.Join(root, EncodeProjectDir(workDir)), maxSessions)
}

type sessionFileInfo struct {
	path    string
	id      string
	modTime time.Time
}

// LoadSessionsFromDir parses Claude Code *.jsonl session files from an explicit directory.
func LoadSessionsFromDir(dir string, maxSessions int) ([]*store.Chat, error) {
	if maxSessions <= 0 {
		maxSessions = 25
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var files []sessionFileInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".jsonl") || strings.HasPrefix(name, "agent-") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() == 0 {
			continue
		}
		files = append(files, sessionFileInfo{
			path:    filepath.Join(dir, name),
			id:      strings.TrimSuffix(name, ".jsonl"),
			modTime: info.ModTime(),
		})
	}

	// Most recently updated sessions first.
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.After(files[j].modTime)
	})
	if len(files) > maxSessions {
		files = files[:maxSessions]
	}

	var chats []*store.Chat
	for _, sf := range files {
		ch, err := parseSessionFile(sf.path, sf.id, sf.modTime)
		if err != nil || ch == nil || len(ch.Messages) == 0 {
			continue
		}
		chats = append(chats, ch)
	}
	return chats, nil
}

type jsonlEntry struct {
	Type        string          `json:"type"`
	IsSidechain bool            `json:"isSidechain"`
	IsMeta      bool            `json:"isMeta"`
	SessionID   string          `json:"sessionId"`
	AITitle     string          `json:"aiTitle"`
	CustomTitle string          `json:"customTitle"`
	Timestamp   string          `json:"timestamp"`
	Message     json.RawMessage `json:"message"`
}

type jsonlMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

func parseSessionFile(filePath, sessionID string, modTime time.Time) (*store.Chat, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var messages []store.Message
	var fallbackTitle string
	var aiTitle string
	var customTitle string
	lastTime := modTime

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.Contains(line, `"type":"api-request-blob"`) {
			continue
		}
		var entry jsonlEntry
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}
		if entry.IsSidechain || entry.IsMeta {
			continue
		}
		if entry.SessionID != "" {
			sessionID = entry.SessionID
		}
		if entry.Type == "ai-title" && strings.TrimSpace(entry.AITitle) != "" {
			aiTitle = strings.TrimSpace(entry.AITitle)
			continue
		}
		if entry.Type == "custom-title" && strings.TrimSpace(entry.CustomTitle) != "" {
			customTitle = strings.TrimSpace(entry.CustomTitle)
			continue
		}
		ts := modTime
		if entry.Timestamp != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
				ts = parsed
				lastTime = parsed
			}
		}

		switch entry.Type {
		case "user":
			var msg jsonlMessage
			if json.Unmarshal(entry.Message, &msg) != nil {
				continue
			}
			// Real user prompt is usually a JSON string; tool_result arrays are attached to assistant tool calls.
			var promptStr string
			if json.Unmarshal(msg.Content, &promptStr) == nil {
				promptStr = strings.TrimSpace(promptStr)
				if promptStr == "" || strings.HasPrefix(promptStr, "<local-command-") || strings.HasPrefix(promptStr, "<command-name>") {
					continue
				}
				if fallbackTitle == "" {
					fallbackTitle = cleanSessionTitle(promptStr)
				}
				messages = append(messages, store.Message{
					ID:        "imp-u-" + sessionID,
					Role:      "user",
					Text:      promptStr,
					CreatedAt: ts,
				})
				continue
			}

			var blocks []rawContentBlock
			if json.Unmarshal(msg.Content, &blocks) == nil {
				var userTextParts []string
				imageCount := 0
				for _, b := range blocks {
					switch b.Type {
					case "text":
						t := strings.TrimSpace(b.Text)
						if t != "" && !strings.HasPrefix(t, "<local-command-") && !strings.HasPrefix(t, "<command-name>") {
							userTextParts = append(userTextParts, t)
						}
					case "image":
						imageCount++
					case "tool_result":
						// Attach tool_result to the last assistant message's matching tool call.
						if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
							last := &messages[len(messages)-1]
							for i := range last.ToolCalls {
								if last.ToolCalls[i].ID == b.ToolUseID {
									last.ToolCalls[i].Output = extractToolResultText(b.Content)
									break
								}
							}
						}
					}
				}
				if imageCount > 0 {
					userTextParts = append([]string{"[Imagem anexada na conversa]"}, userTextParts...)
				}
				if len(userTextParts) > 0 {
					joined := strings.Join(userTextParts, "\n")
					if fallbackTitle == "" {
						fallbackTitle = cleanSessionTitle(joined)
					}
					messages = append(messages, store.Message{
						ID:        "imp-u-" + sessionID,
						Role:      "user",
						Text:      joined,
						CreatedAt: ts,
					})
				}
			}

		case "assistant":
			var msg rawMessage
			if json.Unmarshal(entry.Message, &msg) != nil {
				continue
			}
			// Merge consecutive assistant JSONL entries into one assistant turn.
			var target *store.Message
			if len(messages) > 0 && messages[len(messages)-1].Role == "assistant" {
				target = &messages[len(messages)-1]
			} else {
				messages = append(messages, store.Message{
					ID:        "imp-a-" + sessionID,
					Role:      "assistant",
					CreatedAt: ts,
				})
				target = &messages[len(messages)-1]
			}

			for _, block := range msg.Content {
				switch block.Type {
				case "thinking":
					if strings.TrimSpace(block.Thinking) != "" {
						if target.Thinking != "" {
							target.Thinking += "\n"
						}
						target.Thinking += block.Thinking
					}
				case "text":
					if strings.TrimSpace(block.Text) != "" {
						if target.Text != "" {
							target.Text += "\n"
						}
						target.Text += block.Text
					}
				case "tool_use":
					target.ToolCalls = append(target.ToolCalls, store.ToolCallRecord{
						ID:    block.ID,
						Name:  block.Name,
						Input: summarizeToolInput(block.Input),
					})
				}
			}
		}
	}

	if len(messages) == 0 {
		return nil, nil
	}
	title := fallbackTitle
	if aiTitle != "" {
		title = cleanSessionTitle(aiTitle)
	}
	if customTitle != "" {
		title = cleanSessionTitle(customTitle)
	}
	if title == "" {
		title = "Sessão " + sessionID[:min(8, len(sessionID))]
	}

	return &store.Chat{
		ID:        "claude-" + sessionID,
		Title:     title,
		SessionID: sessionID,
		Messages:  messages,
		UpdatedAt: lastTime,
	}, nil
}

func cleanSessionTitle(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) > 36 {
		return s[:36] + "…"
	}
	return s
}
