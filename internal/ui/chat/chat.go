package chat

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/store"
	uiassets "go-agents-go/internal/ui/assets"
	uitheme "go-agents-go/internal/ui/theme"
)

// pasteAwareEntry extends widget.Entry to:
// - send on Enter, insert newline on Shift+Enter
// - intercept Ctrl+V for clipboard images and files while keeping normal text paste
type pasteAwareEntry struct {
	widget.Entry
	onPasteAttachments func([]string)
	onSubmit           func()
	shiftHeld          bool
}

func newPasteAwareEntry(onPaste func([]string), onSubmit func()) *pasteAwareEntry {
	e := &pasteAwareEntry{
		onPasteAttachments: onPaste,
		onSubmit:           onSubmit,
	}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.ExtendBaseWidget(e)
	return e
}

func (e *pasteAwareEntry) KeyDown(ev *fyne.KeyEvent) {
	if ev.Name == desktop.KeyShiftLeft || ev.Name == desktop.KeyShiftRight {
		e.shiftHeld = true
	}
	e.Entry.KeyDown(ev)
}

func (e *pasteAwareEntry) KeyUp(ev *fyne.KeyEvent) {
	if ev.Name == desktop.KeyShiftLeft || ev.Name == desktop.KeyShiftRight {
		e.shiftHeld = false
	}
	e.Entry.KeyUp(ev)
}

func (e *pasteAwareEntry) FocusLost() {
	e.shiftHeld = false
	e.Entry.FocusLost()
}

func (e *pasteAwareEntry) TypedKey(ev *fyne.KeyEvent) {
	if ev.Name == fyne.KeyReturn || ev.Name == fyne.KeyEnter {
		if !e.shiftHeld {
			if e.onSubmit != nil {
				e.onSubmit()
			}
			return
		}
	}
	e.Entry.TypedKey(ev)
}

func (e *pasteAwareEntry) TypedShortcut(s fyne.Shortcut) {
	if _, ok := s.(*fyne.ShortcutPaste); ok {
		if paths, ok := tryPasteClipboardAttachments(); ok && len(paths) > 0 {
			if e.onPasteAttachments != nil {
				e.onPasteAttachments(paths)
			}
			return
		}
	}
	e.Entry.TypedShortcut(s)
}

// Callbacks connects the chat view to the window controller.
type Callbacks struct {
	OnSend           func(prompt, mode, model string, attachments []string)
	OnStop           func()
	OnOpenFile       func(relPath string)
	OnApproveTools   func(tools []string, always bool)
	OnSelectProvider   func(providerID agent.ProviderID)
	OnHandoff          func(targetProvider agent.ProviderID)
	OnTogglePlaywright func(enabled bool)
}

// Panel renders the scrollable agent conversation timeline and bottom prompt composer.
type Panel struct {
	win    fyne.Window
	root   *fyne.Container
	cb     Callbacks
	list   *fyne.Container
	scroll *container.Scroll

	promptEntry    *pasteAwareEntry
	providerSelect *widget.Select
	modeSelect     *widget.Select
	modelSelect    *widget.Select
	playwrightBtn  *widget.Button
	playwrightOn   bool
	sendBtn        *widget.Button
	metaLabel      *widget.Label
	attachBox      *fyne.Container
	pendingAtts    []string

	activeProvider  agent.ProviderMeta
	suppressProvCB  bool
	hasMessages     bool
	activeChatID    string
	visibleLimit    int
	activeWorkDir   string
	activeIsRemote  bool
	showingEmpty    bool
	streaming       bool
	stickToBottom   bool
	scrollBottomBox fyne.CanvasObject
	scrollBtnRect   *canvas.Rectangle
	composerRect    *canvas.Rectangle

	// Live streaming references
	liveThinkLabel *widget.Label
	liveThinkAcc   *widget.Accordion
	liveToolsAcc   *widget.Accordion
	liveBodyBox    *fyne.Container
	liveBodyRT     *widget.RichText
	liveFilesBox   *fyne.Container
	liveMetaTxt    *canvas.Text
	liveRawText    string
	permCard       fyne.CanvasObject
}

func New(win fyne.Window, cb Callbacks) *Panel {
	p := &Panel{win: win, cb: cb, stickToBottom: true}

	p.list = newFitWidthVBox(theme.Padding()*2, func() {
		if p.scroll != nil {
			if p.stickToBottom {
				p.scroll.ScrollToBottom()
			}
			p.updateScrollBottomVisibility()
		}
	})
	p.scroll = container.NewVScroll(container.NewPadded(p.list))
	p.scroll.OnScrolled = func(_ fyne.Position) {
		p.updateScrollBottomVisibility()
	}

	scrollBtn := widget.NewButton("↓ Mais recente", func() {
		p.stickToBottom = true
		p.scroll.ScrollToBottom()
		if p.scrollBottomBox != nil {
			p.scrollBottomBox.Hide()
		}
	})
	scrollBtn.Importance = widget.HighImportance
	p.scrollBtnRect = canvas.NewRectangle(uitheme.CardElevated)
	p.scrollBtnRect.StrokeColor = uitheme.BorderAccent
	p.scrollBtnRect.StrokeWidth = 1
	p.scrollBtnRect.CornerRadius = 7
	p.scrollBottomBox = container.NewPadded(container.NewStack(p.scrollBtnRect, container.NewPadded(scrollBtn)))
	p.scrollBottomBox.Hide()

	scrollOverlay := container.NewVBox(
		layout.NewSpacer(),
		container.NewHBox(layout.NewSpacer(), p.scrollBottomBox),
	)
	timelineStack := container.NewStack(p.scroll, scrollOverlay)

	submitPrompt := func() {
		if p.streaming {
			return
		}
		text := strings.TrimSpace(p.promptEntry.Text)
		if text == "" && len(p.pendingAtts) == 0 {
			return
		}
		if text == "" {
			text = "Analise os arquivos/imagens anexados."
		}
		atts := append([]string(nil), p.pendingAtts...)
		p.promptEntry.SetText("")
		p.pendingAtts = nil
		p.renderPendingAttachments()

		model := p.modelSelect.Selected
		if model == "Padrão" {
			model = ""
		}
		p.stickToBottom = true
		if p.cb.OnSend != nil {
			p.cb.OnSend(text, mapMode(p.modeSelect.Selected), model, atts)
		}
	}

	p.promptEntry = newPasteAwareEntry(func(paths []string) {
		p.addAttachments(paths)
	}, submitPrompt)
	p.promptEntry.SetPlaceHolder("Pergunte ao Claude Code... (Enter envia • Shift+Enter nova linha • Ctrl+V cola prints/arquivos)")
	p.promptEntry.SetMinRowsVisible(5)

	p.attachBox = newFitWidthVBox(4, nil)
	p.attachBox.Hide()

	providerLabels := []string{"Claude Code", "ChatGPT (Codex)", "Google Gemini"}
	providerLabelToID := map[string]agent.ProviderID{
		"Claude Code":     agent.ProviderClaude,
		"ChatGPT (Codex)": agent.ProviderCodex,
		"Google Gemini":   agent.ProviderGemini,
	}
	p.activeProvider = agent.ProviderMeta{
		ID:     agent.ProviderClaude,
		Name:   "Claude Code",
		Models: []string{"Padrão", "sonnet", "opus", "haiku"},
	}

	p.providerSelect = widget.NewSelect(providerLabels, func(sel string) {
		if p.suppressProvCB || p.streaming {
			return
		}
		id, ok := providerLabelToID[sel]
		if !ok || id == p.activeProvider.ID {
			return
		}
		if p.hasMessages {
			if p.cb.OnHandoff != nil {
				p.cb.OnHandoff(id)
			}
			return
		}
		if p.cb.OnSelectProvider != nil {
			p.cb.OnSelectProvider(id)
		}
	})
	p.suppressProvCB = true
	p.providerSelect.SetSelected("Claude Code")
	p.suppressProvCB = false

	p.modeSelect = widget.NewSelect([]string{"Auto-Edit", "Permitir Tudo", "Plan", "Padrão"}, nil)
	p.modeSelect.SetSelected("Auto-Edit")

	p.modelSelect = widget.NewSelect([]string{"Padrão", "sonnet", "opus", "haiku"}, nil)
	p.modelSelect.SetSelected("Padrão")

	p.metaLabel = widget.NewLabel("Claude Code")
	p.metaLabel.Truncation = fyne.TextTruncateEllipsis
	p.metaLabel.Alignment = fyne.TextAlignTrailing

	attachBtn := widget.NewButtonWithIcon("Anexar", uitheme.IconPaperclip, p.pickAttachmentFile)
	attachBtn.Importance = widget.LowImportance

	p.playwrightBtn = widget.NewButton("Navegador: OFF", func() {
		p.SetPlaywrightEnabled(!p.playwrightOn)
		if p.cb.OnTogglePlaywright != nil {
			p.cb.OnTogglePlaywright(p.playwrightOn)
		}
	})
	p.playwrightBtn.Importance = widget.LowImportance

	p.sendBtn = widget.NewButtonWithIcon("Enviar", uitheme.IconSend, func() {
		if p.streaming {
			if p.cb.OnStop != nil {
				p.cb.OnStop()
			}
			return
		}
		submitPrompt()
	})
	p.sendBtn.Importance = widget.HighImportance

	toolbar := container.NewBorder(
		nil, nil,
		container.NewHBox(p.providerSelect, p.modeSelect, p.modelSelect, attachBtn, p.playwrightBtn),
		p.sendBtn,
		p.metaLabel,
	)

	p.composerRect = canvas.NewRectangle(uitheme.Surface)
	p.composerRect.StrokeColor = uitheme.Border
	p.composerRect.StrokeWidth = 1
	p.composerRect.CornerRadius = 8
	composer := container.NewStack(p.composerRect, container.NewPadded(container.NewVBox(
		p.attachBox,
		p.promptEntry,
		toolbar,
	)))

	p.root = container.NewBorder(
		nil,
		container.NewPadded(composer),
		nil, nil,
		timelineStack,
	)
	return p
}

// RefreshTheme updates custom surface rectangles when the user switches palettes live.
func (p *Panel) RefreshTheme() {
	if p.composerRect != nil {
		p.composerRect.FillColor = uitheme.Surface
		p.composerRect.StrokeColor = uitheme.Border
		p.composerRect.Refresh()
	}
	if p.scrollBtnRect != nil {
		p.scrollBtnRect.FillColor = uitheme.CardElevated
		p.scrollBtnRect.StrokeColor = uitheme.BorderAccent
		p.scrollBtnRect.Refresh()
	}
}

func (p *Panel) updateScrollBottomVisibility() {
	if p.scroll == nil || p.scrollBottomBox == nil || p.scroll.Content == nil {
		return
	}
	viewH := p.scroll.Size().Height
	contentH := p.scroll.Content.Size().Height
	maxY := contentH - viewH
	if maxY <= 40 {
		p.stickToBottom = true
		if p.scrollBottomBox.Visible() {
			p.scrollBottomBox.Hide()
		}
		return
	}
	atBottom := p.scroll.Offset.Y >= maxY-64
	p.stickToBottom = atBottom
	if atBottom {
		if p.scrollBottomBox.Visible() {
			p.scrollBottomBox.Hide()
		}
	} else {
		if !p.scrollBottomBox.Visible() {
			p.scrollBottomBox.Show()
		}
	}
}

func (p *Panel) pickAttachmentFile() {
	if p.win == nil {
		return
	}
	d := dialog.NewFileOpen(func(r fyne.URIReadCloser, err error) {
		if err != nil || r == nil {
			return
		}
		path := r.URI().Path()
		_ = r.Close()
		if path != "" {
			p.addAttachments([]string{path})
		}
	}, p.win)
	d.Resize(fyne.NewSize(820, 560))
	d.Show()
}

func (p *Panel) addAttachments(paths []string) {
	for _, path := range paths {
		if path == "" {
			continue
		}
		p.pendingAtts = append(p.pendingAtts, path)
	}
	p.renderPendingAttachments()
}

func (p *Panel) renderPendingAttachments() {
	p.attachBox.Objects = nil
	if len(p.pendingAtts) == 0 {
		p.attachBox.Hide()
		p.attachBox.Refresh()
		if p.root != nil {
			p.root.Refresh()
		}
		return
	}

	// Arrange attachment chips in a responsive wrapping flow (click chip to preview, click ✕ to remove).
	flow := newFlowWrap()
	for i, attPath := range p.pendingAtts {
		idx := i
		pathCopy := attPath
		name := filepath.Base(pathCopy)
		icon := uitheme.IconFileCode
		if isImageFile(pathCopy) {
			icon = uitheme.IconImage
		}

		previewBtn := widget.NewButtonWithIcon(name, icon, func() {
			p.showAttachmentPreview(pathCopy)
		})
		previewBtn.Importance = widget.LowImportance

		removeBtn := widget.NewButton("✕", func() {
			if idx >= 0 && idx < len(p.pendingAtts) {
				p.pendingAtts = append(p.pendingAtts[:idx], p.pendingAtts[idx+1:]...)
				p.renderPendingAttachments()
			}
		})
		removeBtn.Importance = widget.LowImportance

		chip := makeCard(uitheme.Card, uitheme.Border, container.NewHBox(previewBtn, removeBtn))
		flow.Add(chip)
	}
	p.attachBox.Add(flow)
	p.attachBox.Show()
	p.attachBox.Refresh()
	if p.root != nil {
		p.root.Refresh()
	}
}

func (p *Panel) showAttachmentPreview(attPath string) {
	if p.win == nil {
		return
	}
	name := filepath.Base(attPath)
	pathLbl := canvas.NewText(attPath, uitheme.Muted)
	pathLbl.TextStyle = fyne.TextStyle{Monospace: true}
	pathLbl.TextSize = uitheme.FontSizeCode - 1

	if isImageFile(attPath) {
		img := canvas.NewImageFromFile(attPath)
		img.FillMode = canvas.ImageFillContain
		img.SetMinSize(fyne.NewSize(700, 460))
		content := container.NewBorder(
			container.NewPadded(pathLbl),
			nil, nil, nil,
			container.NewStack(canvas.NewRectangle(uitheme.Bg), container.NewPadded(img)),
		)
		d := dialog.NewCustom("Preview — "+name, "Fechar", content, p.win)
		d.Resize(fyne.NewSize(780, 560))
		d.Show()
		return
	}

	b, err := os.ReadFile(attPath)
	txt := string(b)
	if err != nil {
		txt = fmt.Sprintf("Erro ao ler arquivo: %v", err)
	} else if len(txt) > 32000 {
		txt = txt[:32000] + "\n\n... (preview truncado)"
	}
	entry := widget.NewMultiLineEntry()
	entry.TextStyle = fyne.TextStyle{Monospace: true}
	entry.SetText(txt)
	entry.Disable()

	content := container.NewBorder(
		container.NewPadded(pathLbl),
		nil, nil, nil,
		container.NewScroll(entry),
	)
	d := dialog.NewCustom("Preview — "+name, "Fechar", content, p.win)
	d.Resize(fyne.NewSize(740, 520))
	d.Show()
}

func mapMode(uiMode string) string {
	switch uiMode {
	case "Auto-Edit":
		return "acceptEdits"
	case "Permitir Tudo":
		return "bypassPermissions"
	case "Plan":
		return "plan"
	default:
		return "default"
	}
}

// CurrentMode returns the CLI permission-mode currently selected in the composer.
func (p *Panel) CurrentMode() string {
	return mapMode(p.modeSelect.Selected)
}

// CurrentModel returns the model override currently selected in the composer ("" for default).
func (p *Panel) CurrentModel() string {
	if p.modelSelect.Selected == "Padrão" {
		return ""
	}
	return p.modelSelect.Selected
}

func (p *Panel) CanvasObject() fyne.CanvasObject {
	return p.root
}

func (p *Panel) SetDefaultModel(model string) {
	if model == "" {
		p.modelSelect.SetSelected("Padrão")
	} else {
		p.modelSelect.SetSelected(model)
	}
}

// SetActiveProvider updates the composer's selected agent, available model list,
// and visual labels to match the active chat's provider.
func (p *Panel) SetActiveProvider(meta agent.ProviderMeta, selectedModel string) {
	p.activeProvider = meta
	p.suppressProvCB = true
	p.providerSelect.SetSelected(meta.Name)
	p.suppressProvCB = false

	models := meta.Models
	if len(models) == 0 {
		models = []string{"Padrão"}
	}
	p.modelSelect.Options = models
	found := false
	for _, m := range models {
		if m == selectedModel {
			found = true
			break
		}
	}
	if selectedModel != "" && found {
		p.modelSelect.SetSelected(selectedModel)
	} else {
		p.modelSelect.SetSelected("Padrão")
	}
	p.modelSelect.Refresh()
	p.metaLabel.SetText(meta.Name)
}

// SetPromptText pre-fills the prompt composer (e.g. for agent handoff context).
func (p *Panel) SetPromptText(text string) {
	p.promptEntry.SetText(text)
	p.promptEntry.Refresh()
}

// SetPlaywrightEnabled updates the visual state of the 1-click Playwright toggle button.
func (p *Panel) SetPlaywrightEnabled(enabled bool) {
	p.playwrightOn = enabled
	if p.playwrightBtn == nil {
		return
	}
	if enabled {
		p.playwrightBtn.SetText("Navegador: ON")
		p.playwrightBtn.Importance = widget.HighImportance
	} else {
		p.playwrightBtn.SetText("Navegador: OFF")
		p.playwrightBtn.Importance = widget.LowImportance
	}
	p.playwrightBtn.Refresh()
}

func (p *Panel) SetStreaming(active bool) {
	p.streaming = active
	if active {
		p.sendBtn.SetText("Parar")
		p.sendBtn.SetIcon(uitheme.IconStop)
		p.sendBtn.Importance = widget.DangerImportance
	} else {
		p.sendBtn.SetText("Enviar")
		p.sendBtn.SetIcon(uitheme.IconSend)
		p.sendBtn.Importance = widget.HighImportance
	}
	p.sendBtn.Refresh()
}

func (p *Panel) SetMeta(text string) {
	p.metaLabel.SetText(text)
}

// RenderChat replaces the timeline with all persisted messages for the active chat.
func (p *Panel) RenderChat(proj *store.Project, chat *store.Chat) {
	// Never wipe out the live streaming card if we are currently streaming into this same chat.
	if p.streaming && chat != nil && chat.ID == p.activeChatID {
		return
	}
	p.list.Objects = nil
	p.permCard = nil
	p.showingEmpty = false

	if proj == nil || chat == nil {
		p.activeWorkDir = ""
		logo := canvas.NewImageFromResource(uiassets.AppIcon)
		logo.FillMode = canvas.ImageFillContain
		logo.SetMinSize(fyne.NewSize(56, 56))
		brand := canvas.NewText("Go Agents Go!", uitheme.Text)
		brand.TextSize = uitheme.FontSizeUI + 4
		brand.TextStyle = fyne.TextStyle{Bold: true}
		brand.Alignment = fyne.TextAlignCenter
		empty := widget.NewLabel("Adicione ou selecione um projeto na barra lateral para começar.")
		empty.Alignment = fyne.TextAlignCenter
		p.list.Add(container.NewCenter(container.NewPadded(container.NewVBox(
			container.NewCenter(logo),
			brand,
			empty,
		))))
		p.showingEmpty = true
		p.list.Refresh()
		return
	}

	p.activeWorkDir = proj.Path
	p.activeIsRemote = proj.IsRemote()
	p.hasMessages = len(chat.Messages) > 0
	agentName := p.activeProvider.Name
	if agentName == "" {
		agentName = uitheme.ProviderDisplayName(chat.EffectiveProvider())
	}
	p.promptEntry.SetPlaceHolder(fmt.Sprintf("Pergunte ao %s em %s... (Enter envia • Shift+Enter nova linha)", agentName, proj.Name))
	p.promptEntry.Refresh()

	p.stickToBottom = true
	if p.scrollBottomBox != nil {
		p.scrollBottomBox.Hide()
	}

	if len(chat.Messages) == 0 {
		p.activeChatID = chat.ID
		p.visibleLimit = 30
		p.list.Add(p.makeEmptyState(proj))
		p.showingEmpty = true
		p.list.Refresh()
		return
	}

	const pageSize = 30
	if chat.ID != p.activeChatID || p.visibleLimit <= 0 {
		p.activeChatID = chat.ID
		p.visibleLimit = pageSize
	}

	total := len(chat.Messages)
	start := 0
	if total > p.visibleLimit {
		start = total - p.visibleLimit
	}

	objs := make([]fyne.CanvasObject, 0, (total-start)+1)
	if start > 0 {
		remaining := start
		loadMore := pageSize
		if remaining < loadMore {
			loadMore = remaining
		}
		projRef := proj
		chatRef := chat
		loadBtn := widget.NewButton(
			fmt.Sprintf("↑ Carregar mais %d mensagens anteriores (%d ocultas)", loadMore, remaining),
			func() {
				p.visibleLimit += pageSize
				p.RenderChat(projRef, chatRef)
			},
		)
		loadBtn.Importance = widget.LowImportance
		objs = append(objs, container.NewCenter(container.NewPadded(loadBtn)))
	}

	for _, m := range chat.Messages[start:] {
		if m.Role == "user" {
			objs = append(objs, p.makeUserCard(m.Text, m.Images))
		} else {
			objs = append(objs, p.makeAssistantCard(m))
		}
	}
	p.list.Objects = objs
	p.list.Refresh()
	p.scroll.ScrollToBottom()
	p.updateScrollBottomVisibility()
}

// BeginLiveTurn clears any empty state card, appends the user message, and prepares a live assistant section.
func (p *Panel) BeginLiveTurn(userPrompt string, images []string) {
	if p.showingEmpty {
		p.list.Objects = nil
		p.showingEmpty = false
	}
	p.list.Add(p.makeUserCard(userPrompt, images))

	p.liveRawText = ""
	hdr := p.makeAssistantHeader(func() string { return p.liveRawText }, nil)

	p.liveThinkLabel = widget.NewLabel("")
	p.liveThinkLabel.Wrapping = fyne.TextWrapWord
	p.liveThinkAcc = widget.NewAccordion(widget.NewAccordionItem("Pensamento", p.liveThinkLabel))
	p.liveThinkAcc.Hide()

	p.liveToolsAcc = widget.NewAccordion()
	p.liveToolsAcc.Hide()

	p.hasMessages = true
	p.liveBodyRT = newEditorialRichText(fmt.Sprintf("_Conectando ao %s..._", p.activeProvider.Name))
	p.liveBodyBox = newFitWidthVBox(4, nil, p.liveBodyRT)

	p.liveFilesBox = newFitWidthVBox(4, nil)
	p.liveFilesBox.Hide()

	p.liveMetaTxt = canvas.NewText("", uitheme.Muted)
	p.liveMetaTxt.TextSize = uitheme.FontSizeUI - 2.5

	p.ClearPermissionPrompt()

	p.list.Add(makeEditorialAssistantContainer(newFitWidthVBox(8, nil,
		hdr,
		p.liveThinkAcc,
		p.liveToolsAcc,
		p.liveBodyBox,
		p.liveFilesBox,
		p.liveMetaTxt,
	)))
	p.list.Refresh()
	p.scroll.ScrollToBottom()
}

func (p *Panel) followScrollIfSticky() {
	if p.stickToBottom {
		p.scroll.ScrollToBottom()
	}
	p.updateScrollBottomVisibility()
}

func (p *Panel) UpdateLiveThinking(thinking string) {
	if p.liveThinkLabel == nil || thinking == "" {
		return
	}
	p.liveThinkLabel.SetText(thinking)
	p.liveThinkAcc.Show()
	p.list.Refresh()
	p.followScrollIfSticky()
}

func (p *Panel) AddLiveToolCall(tc store.ToolCallRecord) {
	if p.liveToolsAcc == nil {
		return
	}
	title := tc.Name
	if tc.Input != "" {
		title = fmt.Sprintf("%s  %s", tc.Name, truncate(tc.Input, 64))
	}
	body := widget.NewLabel(tc.Input)
	body.Wrapping = fyne.TextWrapWord
	p.liveToolsAcc.Append(widget.NewAccordionItem(title, body))
	p.liveToolsAcc.Show()
	p.list.Refresh()
	p.followScrollIfSticky()
}

func (p *Panel) UpdateLiveText(markdown string) {
	if p.liveBodyBox == nil || markdown == p.liveRawText {
		return
	}
	p.liveRawText = markdown
	p.liveBodyBox.Objects = []fyne.CanvasObject{buildMarkdownBodyWithWindow(markdown, p.win)}
	p.liveBodyBox.Refresh()
	p.list.Refresh()
	p.followScrollIfSticky()
}

// ClearPermissionPrompt removes any active tool-permission approval card from the timeline.
func (p *Panel) ClearPermissionPrompt() {
	if p.permCard == nil {
		return
	}
	p.list.Remove(p.permCard)
	p.permCard = nil
	p.list.Refresh()
	p.scroll.Refresh()
}

// ShowPermissionPrompt renders an interactive approval card in the chat timeline whenever
// Claude Code blocks one or more tools due to missing non-interactive permissions.
func (p *Panel) ShowPermissionPrompt(denials []agent.PermissionDenial) {
	p.ClearPermissionPrompt()
	if len(denials) == 0 {
		return
	}

	seen := make(map[string]bool)
	var toolNames []string
	var descLines []string
	for _, d := range denials {
		name := strings.TrimSpace(d.ToolName)
		if name == "" {
			continue
		}
		if !seen[name] {
			seen[name] = true
			toolNames = append(toolNames, name)
		}
		if d.ToolInput != "" {
			descLines = append(descLines, fmt.Sprintf("• %s: %s", name, truncate(d.ToolInput, 120)))
		} else {
			descLines = append(descLines, fmt.Sprintf("• %s", name))
		}
	}
	if len(toolNames) == 0 {
		return
	}

	hdr := canvas.NewText("PERMISSÃO SOLICITADA PELO CLAUDE CODE", uitheme.Amber)
	hdr.TextSize = uitheme.FontSizeUI - 1.5
	hdr.TextStyle = fyne.TextStyle{Bold: true}

	info := widget.NewLabel(fmt.Sprintf(
		"O Claude Code precisa da sua autorização para usar: %s\n\n%s",
		strings.Join(toolNames, ", "),
		strings.Join(descLines, "\n"),
	))
	info.Wrapping = fyne.TextWrapWord

	allowChatBtn := widget.NewButton("Permitir neste chat e continuar", func() {
		p.ClearPermissionPrompt()
		if p.cb.OnApproveTools != nil {
			p.cb.OnApproveTools(toolNames, false)
		}
	})
	allowChatBtn.Importance = widget.HighImportance

	allowAlwaysBtn := widget.NewButton("Permitir sempre e continuar", func() {
		p.ClearPermissionPrompt()
		if p.cb.OnApproveTools != nil {
			p.cb.OnApproveTools(toolNames, true)
		}
	})

	denyBtn := widget.NewButton("Recusar", func() {
		p.ClearPermissionPrompt()
	})
	denyBtn.Importance = widget.LowImportance

	actions := newFlowWrap(allowChatBtn, allowAlwaysBtn, denyBtn)
	p.permCard = makeCard(uitheme.AmberBg, uitheme.Amber, newFitWidthVBox(6, nil, hdr, info, actions))
	p.list.Add(p.permCard)
	p.list.Refresh()
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
}

func (p *Panel) UpdateLiveFileLinks(text string, tools []store.ToolCallRecord) {
	if p.liveFilesBox == nil {
		return
	}
	files := extractProjectFiles(p.activeWorkDir, p.activeIsRemote, text, tools)
	if len(files) == 0 {
		return
	}
	p.liveFilesBox.Objects = []fyne.CanvasObject{p.buildFileChipsRow(files)}
	p.liveFilesBox.Show()
	p.liveFilesBox.Refresh()
	p.followScrollIfSticky()
}

func (p *Panel) SetLiveFooter(meta string) {
	if p.liveMetaTxt == nil {
		return
	}
	p.liveMetaTxt.Text = meta
	p.liveMetaTxt.Refresh()
}

func (p *Panel) makeEmptyState(proj *store.Project) fyne.CanvasObject {
	title := canvas.NewText(proj.Name, uitheme.Text)
	title.TextSize = uitheme.FontSizeUI + 5
	title.TextStyle = fyne.TextStyle{Bold: true}

	loc := proj.DisplayLocation()
	if proj.IsRemote() {
		loc = "SSH • " + loc
	}
	sub := widget.NewLabel(loc)
	sub.TextStyle = fyne.TextStyle{Monospace: true}
	sub.Wrapping = fyne.TextWrapBreak

	agentName := p.activeProvider.Name
	if agentName == "" {
		agentName = "Claude Code"
	}
	hintText := fmt.Sprintf("Envie um prompt abaixo para iniciar uma conversa com %s neste projeto (ou troque o agente na barra inferior).", agentName)
	if proj.IsRemote() {
		hintText = fmt.Sprintf("Projeto remoto SSH/SFTP (Zero Footprint): %s roda 100%% local e acessa o servidor via ponte MCP embutida.", agentName)
	}
	hint := widget.NewLabel(hintText)
	hint.Wrapping = fyne.TextWrapWord

	suggestions := newFlowWrap(
		p.suggestionBtn("Explicar arquitetura do projeto"),
		p.suggestionBtn("Revisar alterações no git diff"),
		p.suggestionBtn("Rodar testes e corrigir falhas"),
	)

	emblem := canvas.NewImageFromResource(uiassets.TopBarIcon)
	emblem.FillMode = canvas.ImageFillContain
	emblem.SetMinSize(fyne.NewSize(26, 26))

	return container.NewPadded(makeCard(uitheme.Surface, uitheme.Border, newFitWidthVBox(6, nil,
		container.NewHBox(emblem, title),
		sub,
		hint,
		suggestions,
	)))
}

func (p *Panel) suggestionBtn(prompt string) fyne.CanvasObject {
	btn := widget.NewButton(prompt, func() {
		p.promptEntry.SetText(prompt)
	})
	btn.Importance = widget.LowImportance
	return btn
}

var pastedContentRegex = regexp.MustCompile(`(?s)<pasted_content[^>]*>(.*?)</pasted_content>`)

// makeUserCard renders user prompts cleanly, collapsing <pasted_content> blocks
// and very long walls of text into compact accordions (just like VS Code).
func (p *Panel) makeUserCard(text string, images []string) fyne.CanvasObject {
	hdrTxt := canvas.NewText("VOCÊ", uitheme.Cyan)
	hdrTxt.TextSize = uitheme.FontSizeUI - 2.5
	hdrTxt.TextStyle = fyne.TextStyle{Bold: true}

	// Extract <pasted_content ...>...</pasted_content> blocks into collapsible accordions.
	var pastedBlocks []string
	cleanText := pastedContentRegex.ReplaceAllStringFunc(text, func(match string) string {
		sub := pastedContentRegex.FindStringSubmatch(match)
		if len(sub) >= 2 {
			pastedBlocks = append(pastedBlocks, strings.TrimSpace(sub[1]))
		}
		return ""
	})
	cleanText = strings.TrimSpace(cleanText)

	var bodySlot *fyne.Container
	var formattedBody fyne.CanvasObject
	var selectableBody fyne.CanvasObject

	if cleanText != "" {
		lines := strings.Split(cleanText, "\n")
		if len(cleanText) > 700 || len(lines) > 12 {
			preview := cleanText
			if len(preview) > 320 {
				preview = preview[:320] + "…"
			}
			rt := widget.NewRichTextFromMarkdown(preview)
			rt.Wrapping = fyne.TextWrapWord
			fullEntry := newSelectableText(cleanText, false, fyne.TextWrapWord)
			fullEntry.SetMinRowsVisible(10)
			formattedBody = newFitWidthVBox(4, nil, rt, widget.NewAccordion(
				widget.NewAccordionItem(fmt.Sprintf("Ver mensagem completa (%d linhas)", len(lines)), fullEntry),
			))
		} else {
			rt := widget.NewRichTextFromMarkdown(cleanText)
			rt.Wrapping = fyne.TextWrapWord
			formattedBody = rt
		}
		bodySlot = newFitWidthVBox(0, nil, formattedBody)
	}

	var hdr fyne.CanvasObject = hdrTxt
	if p.win != nil && cleanText != "" {
		actions := container.NewHBox()
		if bodySlot != nil {
			selecting := false
			var selBtn *widget.Button
			selBtn = widget.NewButton("Selecionar", func() {
				selecting = !selecting
				if selecting {
					selBtn.SetText("Formatado")
					if selectableBody == nil {
						se := newSelectableText(cleanText, false, fyne.TextWrapWord)
						lines := strings.Count(cleanText, "\n") + 2
						if lines < 3 {
							lines = 3
						}
						if lines > 16 {
							lines = 16
						}
						se.SetMinRowsVisible(lines)
						selectableBody = se
					}
					bodySlot.Objects = []fyne.CanvasObject{selectableBody}
				} else {
					selBtn.SetText("Selecionar")
					bodySlot.Objects = []fyne.CanvasObject{formattedBody}
				}
				bodySlot.Refresh()
				p.list.Refresh()
			})
			selBtn.Importance = widget.LowImportance
			actions.Add(selBtn)
		}

		rawCopy := cleanText
		var copyBtn *widget.Button
		copyBtn = widget.NewButton("Copiar", func() {
			p.win.Clipboard().SetContent(rawCopy)
			copyBtn.SetText("Copiado")
			time.AfterFunc(1500*time.Millisecond, func() {
				fyne.Do(func() {
					copyBtn.SetText("Copiar")
				})
			})
		})
		copyBtn.Importance = widget.LowImportance
		actions.Add(copyBtn)
		hdr = container.NewBorder(nil, nil, container.NewCenter(hdrTxt), actions)
	}

	items := []fyne.CanvasObject{hdr}

	if len(images) > 0 {
		attRow := newFlowWrap()
		for _, attPath := range images {
			ap := attPath
			ic := uitheme.IconFileCode
			if isImageFile(ap) {
				ic = uitheme.IconImage
			}
			btn := widget.NewButtonWithIcon(filepath.Base(ap), ic, func() {
				p.showAttachmentPreview(ap)
			})
			btn.Importance = widget.LowImportance
			attRow.Add(btn)
		}
		items = append(items, attRow)
	}

	if bodySlot != nil {
		items = append(items, bodySlot)
	}

	if len(pastedBlocks) > 0 {
		var accItems []*widget.AccordionItem
		for i, pb := range pastedBlocks {
			lineCount := strings.Count(pb, "\n") + 1
			display := pb
			if len(display) > 4000 {
				display = display[:4000] + "\n\n... (conteúdo truncado na visualização)"
			}
			lbl := widget.NewLabel(display)
			lbl.Wrapping = fyne.TextWrapWord
			title := fmt.Sprintf("Conteúdo colado #%d  (%d linhas • %d chars)", i+1, lineCount, len(pb))
			accItems = append(accItems, widget.NewAccordionItem(title, lbl))
		}
		items = append(items, widget.NewAccordion(accItems...))
	}

	return makeCard(uitheme.UserCard, uitheme.BorderAccent, newFitWidthVBox(4, nil, items...))
}

func (p *Panel) makeAssistantHeader(getText func() string, onToggleSelect func(selecting bool)) fyne.CanvasObject {
	provID := string(p.activeProvider.ID)
	provName := p.activeProvider.Name
	if provName == "" {
		provName = "Claude Code"
	}
	dot := canvas.NewCircle(uitheme.ProviderColor(provID))
	dotBox := container.NewGridWrap(fyne.NewSize(8, 8), dot)

	hdrTxt := canvas.NewText(provName, uitheme.ProviderColor(provID))
	hdrTxt.TextSize = uitheme.FontSizeUI - 1.5
	hdrTxt.TextStyle = fyne.TextStyle{Bold: true}

	left := container.NewHBox(container.NewCenter(dotBox), hdrTxt)

	if p.win == nil || getText == nil {
		return left
	}

	actions := container.NewHBox()
	if onToggleSelect != nil {
		selecting := false
		var selBtn *widget.Button
		selBtn = widget.NewButton("Selecionar", func() {
			selecting = !selecting
			if selecting {
				selBtn.SetText("Formatado")
			} else {
				selBtn.SetText("Selecionar")
			}
			onToggleSelect(selecting)
		})
		selBtn.Importance = widget.LowImportance
		actions.Add(selBtn)
	}

	var copyBtn *widget.Button
	copyBtn = widget.NewButton("Copiar", func() {
		txt := strings.TrimSpace(getText())
		if txt == "" {
			return
		}
		p.win.Clipboard().SetContent(txt)
		copyBtn.SetText("Copiado")
		time.AfterFunc(1500*time.Millisecond, func() {
			fyne.Do(func() {
				copyBtn.SetText("Copiar")
			})
		})
	})
	copyBtn.Importance = widget.LowImportance
	actions.Add(copyBtn)
	return container.NewBorder(nil, nil, left, actions)
}

func makeEditorialAssistantContainer(content fyne.CanvasObject) fyne.CanvasObject {
	// Clean editorial canvas without heavy card borders — matches modern Claude/IDE chat typography.
	padLeft := canvas.NewRectangle(color.Transparent)
	padLeft.SetMinSize(fyne.NewSize(8, 1))
	padRight := canvas.NewRectangle(color.Transparent)
	padRight.SetMinSize(fyne.NewSize(8, 1))
	bottomDivider := canvas.NewRectangle(uitheme.Border)
	bottomDivider.SetMinSize(fyne.NewSize(1, 1))

	inner := container.NewBorder(makeVSpacer(4), makeVSpacer(10), padLeft, padRight, content)
	return newFitWidthVBox(0, nil, inner, bottomDivider)
}

func (p *Panel) makeAssistantCard(m store.Message) fyne.CanvasObject {
	rawText := m.Text

	var bodySlot *fyne.Container
	var formattedBody fyne.CanvasObject
	var selectableBody fyne.CanvasObject
	var toggleFn func(bool)

	if m.Text != "" {
		formattedBody = buildMarkdownBodyWithWindow(m.Text, p.win)
		bodySlot = newFitWidthVBox(0, nil, formattedBody)
		toggleFn = func(selecting bool) {
			if selecting {
				if selectableBody == nil {
					se := newSelectableText(rawText, false, fyne.TextWrapWord)
					lines := strings.Count(rawText, "\n") + 2
					if lines < 4 {
						lines = 4
					}
					if lines > 22 {
						lines = 22
					}
					se.SetMinRowsVisible(lines)
					selectableBody = se
				}
				bodySlot.Objects = []fyne.CanvasObject{selectableBody}
			} else {
				bodySlot.Objects = []fyne.CanvasObject{formattedBody}
			}
			bodySlot.Refresh()
			p.list.Refresh()
		}
	}

	hdr := p.makeAssistantHeader(func() string { return rawText }, toggleFn)

	items := []fyne.CanvasObject{hdr}

	if m.Thinking != "" {
		lbl := widget.NewLabel(m.Thinking)
		lbl.Wrapping = fyne.TextWrapWord
		items = append(items, widget.NewAccordion(widget.NewAccordionItem("Pensamento", lbl)))
	}

	if len(m.ToolCalls) > 0 {
		var accItems []*widget.AccordionItem
		for _, tc := range m.ToolCalls {
			title := tc.Name
			if tc.Input != "" {
				title = fmt.Sprintf("%s  %s", tc.Name, truncate(tc.Input, 64))
			}
			detail := tc.Input
			if tc.Output != "" {
				detail += "\n\nSaída:\n" + tc.Output
			}
			lbl := widget.NewLabel(detail)
			lbl.Wrapping = fyne.TextWrapWord
			accItems = append(accItems, widget.NewAccordionItem(title, lbl))
		}
		items = append(items, widget.NewAccordion(accItems...))
	}

	if bodySlot != nil {
		items = append(items, bodySlot)
	}

	if files := extractProjectFiles(p.activeWorkDir, p.activeIsRemote, m.Text, m.ToolCalls); len(files) > 0 {
		items = append(items, p.buildFileChipsRow(files))
	}

	if m.CostUSD > 0 || m.TokensIn > 0 || m.DurationMs > 0 {
		meta := canvas.NewText(
			fmt.Sprintf("$%.4f  •  %d in / %d out  •  %.1fs", m.CostUSD, m.TokensIn, m.TokensOut, float64(m.DurationMs)/1000.0),
			uitheme.Muted,
		)
		meta.TextSize = uitheme.FontSizeUI - 2.5
		items = append(items, meta)
	}

	return makeEditorialAssistantContainer(newFitWidthVBox(8, nil, items...))
}

func (p *Panel) buildFileChipsRow(files []string) fyne.CanvasObject {
	lbl := canvas.NewText("Arquivos citados (clique para abrir no editor):", uitheme.Muted)
	lbl.TextSize = uitheme.FontSizeUI - 2.5
	lbl.TextStyle = fyne.TextStyle{Bold: true}

	flow := newFlowWrap()
	for _, rel := range files {
		r := rel
		btn := widget.NewButtonWithIcon(r, uitheme.IconFileCode, func() {
			if p.cb.OnOpenFile != nil {
				p.cb.OnOpenFile(r)
			}
		})
		btn.Importance = widget.LowImportance
		flow.Add(btn)
	}
	return newFitWidthVBox(4, nil, lbl, flow)
}

var fileRefRegex = regexp.MustCompile(`(?:\x60([^\x60\s]+)\x60|\[[^\]]+\]\(([^)\s]+)\)|\b([A-Za-z0-9_.\-/]+\.[A-Za-z0-9]{1,8})\b)`)

func extractProjectFiles(workDir string, isRemote bool, text string, tools []store.ToolCallRecord) []string {
	if workDir == "" {
		return nil
	}
	seen := make(map[string]bool)
	var out []string

	tryAdd := func(candidate string) {
		c := strings.TrimSpace(candidate)
		c = strings.TrimPrefix(c, "file://")
		c = strings.Trim(c, `"'()[]<>.,;`)
		if c == "" || strings.HasPrefix(c, "http://") || strings.HasPrefix(c, "https://") {
			return
		}
		if idx := strings.IndexAny(c, "#:"); idx > 0 {
			c = c[:idx]
		}
		c = strings.TrimPrefix(c, "./")
		if isRemote {
			base := strings.TrimRight(strings.ReplaceAll(workDir, `\`, "/"), "/")
			c = strings.ReplaceAll(c, `\`, "/")
			if strings.HasPrefix(c, base+"/") {
				c = strings.TrimPrefix(c, base+"/")
			} else if strings.HasPrefix(c, "/") {
				return
			}
			c = strings.TrimPrefix(c, "./")
			if c == "" || c == "." || strings.HasPrefix(c, "..") || !strings.Contains(c, ".") || seen[c] {
				return
			}
			seen[c] = true
			out = append(out, c)
			return
		}
		if filepath.IsAbs(c) {
			if rel, err := filepath.Rel(workDir, c); err == nil && !strings.HasPrefix(rel, "..") {
				c = rel
			} else {
				return
			}
		}
		c = filepath.ToSlash(filepath.Clean(c))
		if c == "." || strings.HasPrefix(c, "..") || seen[c] {
			return
		}
		full := filepath.Join(workDir, filepath.FromSlash(c))
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			return
		}
		seen[c] = true
		out = append(out, c)
	}

	for _, tc := range tools {
		for _, tok := range strings.Fields(tc.Input) {
			tryAdd(tok)
		}
	}
	for _, m := range fileRefRegex.FindAllStringSubmatch(text, -1) {
		for i := 1; i < len(m); i++ {
			if m[i] != "" {
				tryAdd(m[i])
			}
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func makeCard(bg, border color.Color, content fyne.CanvasObject) fyne.CanvasObject {
	rect := canvas.NewRectangle(bg)
	rect.StrokeColor = border
	rect.StrokeWidth = 1
	rect.CornerRadius = 7
	return container.NewStack(rect, container.NewPadded(content))
}

func truncate(s string, max int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
