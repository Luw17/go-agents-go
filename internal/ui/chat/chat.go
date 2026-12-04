package chat

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/store"
	uiassets "go-agents-go/internal/ui/assets"
	uitheme "go-agents-go/internal/ui/theme"
)

// pasteAwareEntry extends widget.Entry to intercept Ctrl+V for clipboard images and files
// while keeping standard text paste working normally.
type pasteAwareEntry struct {
	widget.Entry
	onPasteAttachments func([]string)
}

func newPasteAwareEntry(onPaste func([]string)) *pasteAwareEntry {
	e := &pasteAwareEntry{onPasteAttachments: onPaste}
	e.MultiLine = true
	e.Wrapping = fyne.TextWrapWord
	e.ExtendBaseWidget(e)
	return e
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
	OnSend         func(prompt, mode, model string, attachments []string)
	OnStop         func()
	OnOpenFile     func(relPath string)
	OnApproveTools func(tools []string, always bool)
}

// Panel renders the scrollable agent conversation timeline and bottom prompt composer.
type Panel struct {
	win    fyne.Window
	root   *fyne.Container
	cb     Callbacks
	list   *fyne.Container
	scroll *container.Scroll

	promptEntry *pasteAwareEntry
	modeSelect  *widget.Select
	modelSelect *widget.Select
	sendBtn     *widget.Button
	metaLabel   *widget.Label
	attachBox   *fyne.Container
	pendingAtts []string

	activeWorkDir string
	showingEmpty  bool
	streaming     bool

	// Live streaming references
	liveThinkLabel *widget.Label
	liveThinkAcc   *widget.Accordion
	liveToolsAcc   *widget.Accordion
	liveBodyBox    *fyne.Container
	liveBodyRT     *widget.RichText
	liveFilesBox   *fyne.Container
	liveMetaTxt    *canvas.Text
	permCard       fyne.CanvasObject
}

func New(win fyne.Window, cb Callbacks) *Panel {
	p := &Panel{win: win, cb: cb}

	p.list = newFitWidthVBox(theme.Padding()*2, func() {
		if p.scroll != nil {
			p.scroll.Refresh()
		}
	})
	p.scroll = container.NewVScroll(container.NewPadded(p.list))

	p.promptEntry = newPasteAwareEntry(func(paths []string) {
		p.addAttachments(paths)
	})
	p.promptEntry.SetPlaceHolder("Pergunte ao Claude Code... (Ctrl+V cola texto, prints ou arquivos)")
	p.promptEntry.SetMinRowsVisible(3)

	p.attachBox = newFitWidthVBox(4, nil)
	p.attachBox.Hide()

	p.modeSelect = widget.NewSelect([]string{"Auto-Edit", "Permitir Tudo", "Plan", "Padrão"}, nil)
	p.modeSelect.SetSelected("Auto-Edit")

	p.modelSelect = widget.NewSelect([]string{"Padrão", "sonnet", "opus", "haiku"}, nil)
	p.modelSelect.SetSelected("Padrão")

	p.metaLabel = widget.NewLabel("Claude Code CLI")
	p.metaLabel.Truncation = fyne.TextTruncateEllipsis
	p.metaLabel.Alignment = fyne.TextAlignTrailing

	attachBtn := widget.NewButtonWithIcon("Anexar", uitheme.IconPaperclip, p.pickAttachmentFile)
	attachBtn.Importance = widget.LowImportance

	p.sendBtn = widget.NewButtonWithIcon("Enviar", uitheme.IconSend, func() {
		if p.streaming {
			if p.cb.OnStop != nil {
				p.cb.OnStop()
			}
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
		if p.cb.OnSend != nil {
			p.cb.OnSend(text, mapMode(p.modeSelect.Selected), model, atts)
		}
	})
	p.sendBtn.Importance = widget.HighImportance

	toolbar := container.NewBorder(
		nil, nil,
		container.NewHBox(p.modeSelect, p.modelSelect, attachBtn),
		p.sendBtn,
		p.metaLabel,
	)

	composer := makeCard(uitheme.Surface, uitheme.Border, container.NewVBox(
		p.attachBox,
		p.promptEntry,
		toolbar,
	))

	p.root = container.NewBorder(
		nil,
		container.NewPadded(composer),
		nil, nil,
		p.scroll,
	)
	return p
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
	p.promptEntry.SetPlaceHolder(fmt.Sprintf("Pergunte ao Claude Code em %s...", proj.Name))
	p.promptEntry.Refresh()

	if len(chat.Messages) == 0 {
		p.list.Add(p.makeEmptyState(proj))
		p.showingEmpty = true
		p.list.Refresh()
		return
	}

	for _, m := range chat.Messages {
		if m.Role == "user" {
			p.list.Add(p.makeUserCard(m.Text, m.Images))
		} else {
			p.list.Add(p.makeAssistantCard(m))
		}
	}
	p.list.Refresh()
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
}

// BeginLiveTurn clears any empty state card, appends the user message, and prepares a live assistant card.
func (p *Panel) BeginLiveTurn(userPrompt string, images []string) {
	if p.showingEmpty {
		p.list.Objects = nil
		p.showingEmpty = false
	}
	p.list.Add(p.makeUserCard(userPrompt, images))

	hdr := canvas.NewText("CLAUDE CODE", uitheme.Primary)
	hdr.TextSize = uitheme.FontSizeUI - 2.5
	hdr.TextStyle = fyne.TextStyle{Bold: true}

	p.liveThinkLabel = widget.NewLabel("")
	p.liveThinkLabel.Wrapping = fyne.TextWrapWord
	p.liveThinkAcc = widget.NewAccordion(widget.NewAccordionItem("Pensamento", p.liveThinkLabel))
	p.liveThinkAcc.Hide()

	p.liveToolsAcc = widget.NewAccordion()
	p.liveToolsAcc.Hide()

	p.liveBodyRT = widget.NewRichTextFromMarkdown("_Conectando ao Claude Code..._")
	p.liveBodyRT.Wrapping = fyne.TextWrapWord
	p.liveBodyBox = newFitWidthVBox(4, nil, p.liveBodyRT)

	p.liveFilesBox = newFitWidthVBox(4, nil)
	p.liveFilesBox.Hide()

	p.liveMetaTxt = canvas.NewText("", uitheme.Muted)
	p.liveMetaTxt.TextSize = uitheme.FontSizeUI - 2.5

	p.ClearPermissionPrompt()

	p.list.Add(makeCard(uitheme.Surface, uitheme.Border, newFitWidthVBox(4, nil,
		hdr,
		p.liveThinkAcc,
		p.liveToolsAcc,
		p.liveBodyBox,
		p.liveFilesBox,
		p.liveMetaTxt,
	)))
	p.list.Refresh()
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
}

func (p *Panel) UpdateLiveThinking(thinking string) {
	if p.liveThinkLabel == nil || thinking == "" {
		return
	}
	p.liveThinkLabel.SetText(thinking)
	p.liveThinkAcc.Show()
	p.list.Refresh()
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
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
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
}

func (p *Panel) UpdateLiveText(markdown string) {
	if p.liveBodyBox == nil {
		return
	}
	// If markdown contains tables or fenced code blocks, render with our responsive block renderer;
	// otherwise update the fast RichText in place during streaming.
	if strings.Contains(markdown, "```") || strings.Contains(markdown, "~~~") || strings.Contains(markdown, "|") {
		p.liveBodyBox.Objects = []fyne.CanvasObject{buildMarkdownBody(markdown)}
		p.liveBodyBox.Refresh()
	} else if p.liveBodyRT != nil {
		if len(p.liveBodyBox.Objects) != 1 || p.liveBodyBox.Objects[0] != p.liveBodyRT {
			p.liveBodyBox.Objects = []fyne.CanvasObject{p.liveBodyRT}
		}
		p.liveBodyRT.ParseMarkdown(markdown)
		p.liveBodyBox.Refresh()
	}
	p.list.Refresh()
	p.scroll.Refresh()
	p.scroll.ScrollToBottom()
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
	files := extractProjectFiles(p.activeWorkDir, text, tools)
	if len(files) == 0 {
		return
	}
	p.liveFilesBox.Objects = []fyne.CanvasObject{p.buildFileChipsRow(files)}
	p.liveFilesBox.Show()
	p.liveFilesBox.Refresh()
	p.scroll.ScrollToBottom()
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

	sub := widget.NewLabel(proj.Path)
	sub.TextStyle = fyne.TextStyle{Monospace: true}
	sub.Wrapping = fyne.TextWrapBreak

	hint := widget.NewLabel("Envie um prompt abaixo para iniciar uma conversa com o Claude Code neste projeto.")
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
	hdr := canvas.NewText("VOCÊ", uitheme.Cyan)
	hdr.TextSize = uitheme.FontSizeUI - 2.5
	hdr.TextStyle = fyne.TextStyle{Bold: true}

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

	if cleanText != "" {
		lines := strings.Split(cleanText, "\n")
		if len(cleanText) > 700 || len(lines) > 12 {
			preview := cleanText
			if len(preview) > 320 {
				preview = preview[:320] + "…"
			}
			rt := widget.NewRichTextFromMarkdown(preview)
			rt.Wrapping = fyne.TextWrapWord
			items = append(items, rt)

			fullLbl := widget.NewLabel(cleanText)
			fullLbl.Wrapping = fyne.TextWrapWord
			items = append(items, widget.NewAccordion(
				widget.NewAccordionItem(fmt.Sprintf("Ver mensagem completa (%d linhas)", len(lines)), fullLbl),
			))
		} else {
			rt := widget.NewRichTextFromMarkdown(cleanText)
			rt.Wrapping = fyne.TextWrapWord
			items = append(items, rt)
		}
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

func (p *Panel) makeAssistantCard(m store.Message) fyne.CanvasObject {
	hdr := canvas.NewText("CLAUDE CODE", uitheme.Primary)
	hdr.TextSize = uitheme.FontSizeUI - 2.5
	hdr.TextStyle = fyne.TextStyle{Bold: true}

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

	if m.Text != "" {
		items = append(items, buildMarkdownBody(m.Text))
	}

	if files := extractProjectFiles(p.activeWorkDir, m.Text, m.ToolCalls); len(files) > 0 {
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

	return makeCard(uitheme.Surface, uitheme.Border, newFitWidthVBox(4, nil, items...))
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

func extractProjectFiles(workDir, text string, tools []store.ToolCallRecord) []string {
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
