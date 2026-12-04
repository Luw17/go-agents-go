package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ToolCallRecord stores a tool invocation shown inside an assistant turn.
type ToolCallRecord struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
}

// Message represents a single user or assistant turn in a chat.
type Message struct {
	ID         string           `json:"id"`
	Role       string           `json:"role"` // "user" or "assistant"
	Text       string           `json:"text"`
	Images     []string         `json:"images,omitempty"` // local file paths of attached images
	Thinking   string           `json:"thinking,omitempty"`
	ToolCalls  []ToolCallRecord `json:"tool_calls,omitempty"`
	CostUSD    float64          `json:"cost_usd,omitempty"`
	TokensIn   int              `json:"tokens_in,omitempty"`
	TokensOut  int              `json:"tokens_out,omitempty"`
	DurationMs int64            `json:"duration_ms,omitempty"`
	CreatedAt  time.Time        `json:"created_at"`
}

// Chat represents a conversation nested inside a Project.
type Chat struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	SessionID    string    `json:"session_id,omitempty"` // Claude Code --resume ID
	Model        string    `json:"model,omitempty"`
	Mode         string    `json:"mode,omitempty"`
	AllowedTools []string  `json:"allowed_tools,omitempty"` // per-chat granted tool permissions
	Messages     []Message `json:"messages"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Group organizes related projects in the sidebar (e.g. "Cliente X", "Pessoal").
type Group struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Expanded bool   `json:"expanded"`
}

// Project represents a local folder registered in the global sidebar.
type Project struct {
	ID       string  `json:"id"`
	GroupID  string  `json:"group_id,omitempty"` // "" means "Sem grupo"
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Expanded bool    `json:"expanded"`
	Chats    []*Chat `json:"chats"`
}

// Preferences holds user-editable UI & runtime settings (never secrets/tokens).
type Preferences struct {
	ThemeMode        string  `json:"theme_mode"`        // "dark" or "light"
	SurfacePalette   string  `json:"surface_palette"`   // "midnight", "obsidian", "slate", "nord", "light_clean", "light_warm"
	Accent           string  `json:"accent"`            // "indigo", "blue", "emerald", "amber", "rose", "purple", "cyan", "neutral"
	IconColor        string  `json:"icon_color"`        // "auto", "light", "muted", "accent", "cyan", "amber", "emerald", "dark"
	FontSize         string  `json:"font_size"`         // legacy fallback: "small", "medium", "large"
	FontSizePx       float32 `json:"font_size_px"`      // 11..20 (default 13)
	CodeFontSizePx   float32 `json:"code_font_size_px"` // 10..18 (default 12)
	ExternalEditor   string   `json:"external_editor"`   // e.g. "code", "cursor", "zed"
	ClaudeBinary     string   `json:"claude_binary"`     // optional custom path to claude binary
	DefaultModel     string   `json:"default_model"`     // optional model override
	AllowedTools     []string `json:"allowed_tools,omitempty"` // global pre-approved Claude Code tools
	SidebarVisible   bool     `json:"sidebar_visible"`
	InspectorVisible bool    `json:"inspector_visible"`
	MainSplitOffset  float64 `json:"main_split_offset"`
	RightSplitOffset float64 `json:"right_split_offset"`
	FocusedProjectID string  `json:"focused_project_id,omitempty"`
}

func DefaultPreferences() Preferences {
	return Preferences{
		ThemeMode:        "dark",
		SurfacePalette:   "midnight",
		Accent:           "indigo",
		IconColor:        "auto",
		FontSize:         "medium",
		FontSizePx:       13,
		CodeFontSizePx:   12,
		ExternalEditor:   "code",
		SidebarVisible:   true,
		InspectorVisible: true,
		MainSplitOffset:  0.22,
		RightSplitOffset: 0.62,
	}
}

// State is the persisted global application state.
type State struct {
	Groups       []*Group    `json:"groups"`
	Projects     []*Project  `json:"projects"`
	ActiveProjID string      `json:"active_proj_id"`
	ActiveChatID string      `json:"active_chat_id"`
	Prefs        Preferences `json:"prefs"`
}

// Store manages loading and saving State to disk.
type Store struct {
	mu   sync.Mutex
	path string
	Data State
}

// DefaultPath returns the OS-appropriate config file path.
func DefaultPath() (string, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "go-agents-go", "state.json"), nil
}

// Open loads existing state from disk or initializes a fresh state seeded with initialDir.
func Open(initialDir string) (*Store, error) {
	p, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(p, initialDir)
}

// OpenAt opens or initializes a Store at an explicit path (useful for tests).
func OpenAt(statePath, initialDir string) (*Store, error) {
	s := &Store{
		path: statePath,
		Data: State{Prefs: DefaultPreferences()},
	}

	b, err := os.ReadFile(statePath)
	if err == nil {
		if json.Unmarshal(b, &s.Data) == nil {
			s.normalizePrefs()
			if len(s.Data.Projects) > 0 {
				s.ensureActive()
				return s, nil
			}
		}
	}

	if initialDir != "" {
		if abs, err := filepath.Abs(initialDir); err == nil {
			s.AddProject(abs, "")
		}
	}
	_ = s.Save()
	return s, nil
}

func (s *Store) normalizePrefs() {
	def := DefaultPreferences()
	if s.Data.Prefs.ThemeMode == "" {
		s.Data.Prefs.ThemeMode = def.ThemeMode
	}
	if s.Data.Prefs.SurfacePalette == "" {
		if s.Data.Prefs.ThemeMode == "light" {
			s.Data.Prefs.SurfacePalette = "light_clean"
		} else {
			s.Data.Prefs.SurfacePalette = def.SurfacePalette
		}
	}
	if s.Data.Prefs.Accent == "" {
		s.Data.Prefs.Accent = def.Accent
	}
	if s.Data.Prefs.IconColor == "" {
		s.Data.Prefs.IconColor = def.IconColor
	}
	if s.Data.Prefs.FontSize == "" {
		s.Data.Prefs.FontSize = def.FontSize
	}
	if s.Data.Prefs.FontSizePx < 10 || s.Data.Prefs.FontSizePx > 22 {
		switch s.Data.Prefs.FontSize {
		case "small":
			s.Data.Prefs.FontSizePx = 11.5
		case "large":
			s.Data.Prefs.FontSizePx = 15.5
		default:
			s.Data.Prefs.FontSizePx = def.FontSizePx
		}
	}
	if s.Data.Prefs.CodeFontSizePx < 9 || s.Data.Prefs.CodeFontSizePx > 20 {
		s.Data.Prefs.CodeFontSizePx = def.CodeFontSizePx
	}
	if s.Data.Prefs.ExternalEditor == "" {
		s.Data.Prefs.ExternalEditor = def.ExternalEditor
	}
	if s.Data.Prefs.MainSplitOffset <= 0.04 || s.Data.Prefs.MainSplitOffset >= 0.88 {
		s.Data.Prefs.MainSplitOffset = def.MainSplitOffset
	}
	if s.Data.Prefs.RightSplitOffset <= 0.12 || s.Data.Prefs.RightSplitOffset >= 0.96 {
		s.Data.Prefs.RightSplitOffset = def.RightSplitOffset
	}
}

func (s *Store) ensureActive() {
	if len(s.Data.Projects) == 0 {
		s.Data.ActiveProjID = ""
		s.Data.ActiveChatID = ""
		s.Data.Prefs.FocusedProjectID = ""
		return
	}
	proj := s.findProjectLocked(s.Data.ActiveProjID)
	if proj == nil {
		proj = s.Data.Projects[0]
		s.Data.ActiveProjID = proj.ID
	}
	if s.Data.Prefs.FocusedProjectID != "" && s.findProjectLocked(s.Data.Prefs.FocusedProjectID) == nil {
		s.Data.Prefs.FocusedProjectID = ""
	}
	if len(proj.Chats) == 0 {
		c := &Chat{ID: newID("chat"), Title: "Novo chat", UpdatedAt: time.Now()}
		proj.Chats = []*Chat{c}
		s.Data.ActiveChatID = c.ID
		return
	}
	if s.findChatLocked(proj.ID, s.Data.ActiveChatID) == nil {
		s.Data.ActiveChatID = proj.Chats[0].ID
	}
}

// Save writes the state atomically to disk.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.Data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func newID(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

// --- Groups CRUD ---

func (s *Store) AddGroup(name string) *Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Novo Grupo"
	}
	g := &Group{
		ID:       newID("grp"),
		Name:     name,
		Expanded: true,
	}
	s.Data.Groups = append(s.Data.Groups, g)
	return g
}

func (s *Store) RenameGroup(groupID, newName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return
	}
	for _, g := range s.Data.Groups {
		if g.ID == groupID {
			g.Name = newName
			return
		}
	}
}

// DeleteGroup removes the group and moves its projects to "Sem grupo" (GroupID = "").
func (s *Store) DeleteGroup(groupID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, p := range s.Data.Projects {
		if p.GroupID == groupID {
			p.GroupID = ""
		}
	}
	out := s.Data.Groups[:0]
	for _, g := range s.Data.Groups {
		if g.ID != groupID {
			out = append(out, g)
		}
	}
	s.Data.Groups = out
}

func (s *Store) ToggleGroup(groupID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.Data.Groups {
		if g.ID == groupID {
			g.Expanded = !g.Expanded
			return
		}
	}
}

// --- Projects CRUD ---

func (s *Store) AddProject(absPath, groupID string) *Project {
	s.mu.Lock()
	defer s.mu.Unlock()

	clean := filepath.Clean(absPath)
	for _, p := range s.Data.Projects {
		if filepath.Clean(p.Path) == clean {
			p.Expanded = true
			s.Data.ActiveProjID = p.ID
			if len(p.Chats) > 0 {
				s.Data.ActiveChatID = p.Chats[0].ID
			}
			return p
		}
	}

	chat := &Chat{
		ID:        newID("chat"),
		Title:     "Novo chat",
		UpdatedAt: time.Now(),
	}
	proj := &Project{
		ID:       newID("proj"),
		GroupID:  groupID,
		Name:     filepath.Base(clean),
		Path:     clean,
		Expanded: true,
		Chats:    []*Chat{chat},
	}
	s.Data.Projects = append(s.Data.Projects, proj)
	s.Data.ActiveProjID = proj.ID
	s.Data.ActiveChatID = chat.ID
	return proj
}

func (s *Store) RenameProject(projID, newName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return
	}
	if p := s.findProjectLocked(projID); p != nil {
		p.Name = newName
	}
}

func (s *Store) MoveProjectToGroup(projID, groupID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.findProjectLocked(projID); p != nil {
		p.GroupID = groupID
	}
}

func (s *Store) RemoveProject(projID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	filtered := s.Data.Projects[:0]
	for _, p := range s.Data.Projects {
		if p.ID != projID {
			filtered = append(filtered, p)
		}
	}
	s.Data.Projects = filtered
	s.ensureActive()
}

// --- Chats CRUD ---

func (s *Store) NewChat(projID, title string) *Chat {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.findProjectLocked(projID)
	if p == nil {
		return nil
	}
	if strings.TrimSpace(title) == "" {
		title = "Novo chat"
	}
	c := &Chat{
		ID:        newID("chat"),
		Title:     title,
		UpdatedAt: time.Now(),
	}
	p.Chats = append([]*Chat{c}, p.Chats...)
	p.Expanded = true
	s.Data.ActiveProjID = p.ID
	s.Data.ActiveChatID = c.ID
	return c
}

func (s *Store) RenameChat(projID, chatID, newTitle string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	newTitle = strings.TrimSpace(newTitle)
	if newTitle == "" {
		return
	}
	if c := s.findChatLocked(projID, chatID); c != nil {
		c.Title = newTitle
	}
}

func (s *Store) DeleteChat(projID, chatID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.findProjectLocked(projID)
	if p == nil {
		return
	}
	out := p.Chats[:0]
	for _, c := range p.Chats {
		if c.ID != chatID {
			out = append(out, c)
		}
	}
	p.Chats = out
	s.ensureActive()
}

// MergeImportedChats merges Claude Code CLI/VS Code sessions into projID,
// deduplicating by SessionID and updating existing imported sessions if newer.
func (s *Store) MergeImportedChats(projID string, imported []*Chat) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.findProjectLocked(projID)
	if p == nil || len(imported) == 0 {
		return 0
	}

	bySession := make(map[string]*Chat, len(p.Chats))
	for _, c := range p.Chats {
		if c.SessionID != "" {
			bySession[c.SessionID] = c
		}
	}

	added := 0
	for _, imp := range imported {
		if imp.SessionID == "" {
			continue
		}
		if existing, ok := bySession[imp.SessionID]; ok {
			// Refresh messages if the VS Code / CLI session grew newer, and sync AI/custom title.
			if len(imp.Messages) > len(existing.Messages) {
				existing.Messages = imp.Messages
				existing.UpdatedAt = imp.UpdatedAt
			}
			if imp.Title != "" && imp.Title != "Novo chat" && strings.HasPrefix(existing.ID, "claude-") {
				existing.Title = imp.Title
			}
			continue
		}
		p.Chats = append(p.Chats, imp)
		bySession[imp.SessionID] = imp
		added++
	}

	// Remove empty default "Novo chat" placeholder if real sessions were imported.
	if added > 0 && len(p.Chats) > 1 {
		cleaned := p.Chats[:0]
		for _, c := range p.Chats {
			if c.Title == "Novo chat" && len(c.Messages) == 0 && c.SessionID == "" {
				continue
			}
			cleaned = append(cleaned, c)
		}
		p.Chats = cleaned
	}

	s.ensureActive()
	return added
}

// MergeAllowedTools merges two tool-name slices, trimming whitespace and removing duplicates.
func MergeAllowedTools(groups ...[]string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, g := range groups {
		for _, raw := range g {
			t := strings.TrimSpace(raw)
			if t == "" || seen[t] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// ParseAllowedToolsCSV parses a comma-separated list of tool names into a normalized slice.
func ParseAllowedToolsCSV(csv string) []string {
	parts := strings.Split(csv, ",")
	return MergeAllowedTools(parts)
}

// --- Lookups ---

func (s *Store) FindProject(projID string) *Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findProjectLocked(projID)
}

func (s *Store) findProjectLocked(projID string) *Project {
	for _, p := range s.Data.Projects {
		if p.ID == projID {
			return p
		}
	}
	return nil
}

func (s *Store) FindChat(projID, chatID string) *Chat {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.findChatLocked(projID, chatID)
}

func (s *Store) findChatLocked(projID, chatID string) *Chat {
	p := s.findProjectLocked(projID)
	if p == nil {
		return nil
	}
	for _, c := range p.Chats {
		if c.ID == chatID {
			return c
		}
	}
	return nil
}

func (s *Store) Active() (*Project, *Chat) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.findProjectLocked(s.Data.ActiveProjID)
	if p == nil {
		return nil, nil
	}
	for _, c := range p.Chats {
		if c.ID == s.Data.ActiveChatID {
			return p, c
		}
	}
	if len(p.Chats) > 0 {
		s.Data.ActiveChatID = p.Chats[0].ID
		return p, p.Chats[0]
	}
	return p, nil
}
