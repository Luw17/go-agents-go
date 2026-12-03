package theme

import (
	"strings"

	"fyne.io/fyne/v2"
)

// dynamicIcon implements fyne.Resource, injecting the active IconColorHex into SVG stroke/fill
// and including the hex color in Name() so Fyne's icon cache updates immediately on theme change.
type dynamicIcon struct {
	id   string
	body string
}

func (d *dynamicIcon) Name() string {
	return d.id + "-" + strings.TrimPrefix(IconColorHex, "#") + ".svg"
}

func (d *dynamicIcon) Content() []byte {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">` +
		strings.ReplaceAll(d.body, "{{COLOR}}", IconColorHex) +
		`</svg>`
	return []byte(svg)
}

func svgIcon(id, body string) fyne.Resource {
	return &dynamicIcon{id: id, body: body}
}

// Crisp Lucide-style SVG icons with dynamic theme/user-configurable stroke & fill colors.
var (
	IconFolder = svgIcon("folder",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)

	IconFolderOpen = svgIcon("folder-open",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>`)

	IconGroup = svgIcon("layers",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M12 2 2 7l10 5 10-5-10-5Z"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m2 17 10 5 10-5"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m2 12 10 5 10-5"/>`)

	IconPlus = svgIcon("plus",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2.2" stroke-linecap="round" d="M5 12h14"/><path fill="none" stroke="{{COLOR}}" stroke-width="2.2" stroke-linecap="round" d="M12 5v14"/>`)

	IconChat = svgIcon("chat",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>`)

	IconGitBranch = svgIcon("git-branch",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M6 3v12"/><circle fill="none" stroke="{{COLOR}}" stroke-width="2" cx="18" cy="6" r="3"/><circle fill="none" stroke="{{COLOR}}" stroke-width="2" cx="6" cy="18" r="3"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M18 9a9 9 0 0 1-9 9"/>`)

	IconDiff = svgIcon("diff",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M12 3v12"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M6 9h12"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M6 19h12"/>`)

	IconFileCode = svgIcon("file-code",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M14 2v4a2 2 0 0 0 2 2h4"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m10 13-2 2 2 2"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m14 17 2-2-2-2"/>`)

	IconTerminal = svgIcon("terminal",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m4 17 6-6-6-6"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M12 19h8"/>`)

	IconSend = svgIcon("send",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m22 2-7 20-4-9-9-4Z"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M22 2 11 13"/>`)

	IconStop = svgIcon("stop",
		`<rect fill="none" stroke="{{COLOR}}" stroke-width="2.2" width="14" height="14" x="5" y="5" rx="2"/>`)

	IconPanelLeft = svgIcon("panel-left",
		`<rect fill="none" stroke="{{COLOR}}" stroke-width="2" width="18" height="18" x="3" y="3" rx="2"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" d="M9 3v18"/>`)

	IconPanelRight = svgIcon("panel-right",
		`<rect fill="none" stroke="{{COLOR}}" stroke-width="2" width="18" height="18" x="3" y="3" rx="2"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" d="M15 3v18"/>`)

	IconRefresh = svgIcon("refresh",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M21 3v5h-5"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M8 16H3v5"/>`)

	IconSparkles = svgIcon("sparkles",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M12 3 14.5 9.5 21 12l-6.5 2.5L12 21l-2.5-6.5L3 12l6.5-2.5L12 3Z"/>`)

	IconSettings = svgIcon("settings",
		`<circle fill="none" stroke="{{COLOR}}" stroke-width="2" cx="12" cy="12" r="3"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>`)

	IconMore = svgIcon("more",
		`<circle fill="{{COLOR}}" cx="12" cy="5" r="1.7"/><circle fill="{{COLOR}}" cx="12" cy="12" r="1.7"/><circle fill="{{COLOR}}" cx="12" cy="19" r="1.7"/>`)

	IconArrowLeft = svgIcon("arrow-left",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m12 19-7-7 7-7"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M19 12H5"/>`)

	IconExternalLink = svgIcon("external-link",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M15 3h6v6"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="M10 14 21 3"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)

	IconSave = svgIcon("save",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M17 21v-8H7v8"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M7 3v5h8"/>`)

	IconSearch = svgIcon("search",
		`<circle fill="none" stroke="{{COLOR}}" stroke-width="2" cx="11" cy="11" r="7"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" d="m20 20-3.5-3.5"/>`)

	IconImage = svgIcon("image",
		`<rect fill="none" stroke="{{COLOR}}" stroke-width="2" width="18" height="18" x="3" y="3" rx="2"/><circle fill="{{COLOR}}" cx="9" cy="9" r="1.5"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m21 15-3.1-3.1a2 2 0 0 0-2.8 0L6 21"/>`)

	IconClipboard = svgIcon("clipboard",
		`<rect fill="none" stroke="{{COLOR}}" stroke-width="2" width="8" height="4" x="8" y="2" rx="1"/><path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/>`)

	IconPaperclip = svgIcon("paperclip",
		`<path fill="none" stroke="{{COLOR}}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/>`)
)
