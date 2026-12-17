package chat

import (
	"image/color"
	"regexp"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	uitheme "go-agents-go/internal/ui/theme"
)

// fitWidthVBoxLayout arranges children vertically using the exact available width
// and reports MinSize().Width = 0 (like CSS min-width: 0) so parent VScroll/HSplit
// containers never overflow or clip content on resize or fullscreen transitions.
type fitWidthVBoxLayout struct {
	padding     float32
	onRelayout  func()
	lastWidth   float32
	lastHeight  float32
	inRelayout  bool
}

func newFitWidthVBox(padding float32, onRelayout func(), objects ...fyne.CanvasObject) *fyne.Container {
	l := &fitWidthVBoxLayout{padding: padding, onRelayout: onRelayout}
	return container.New(l, objects...)
}

func (l *fitWidthVBoxLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var totalH float32
	visible := 0
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		if visible > 0 {
			totalH += l.padding
		}
		totalH += o.MinSize().Height
		visible++
	}
	return fyne.NewSize(0, totalH)
}

func (l *fitWidthVBoxLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	w := size.Width
	if w < 1 {
		return
	}

	// Pass 1: only resize visible children whose width actually changed, so nested
	// fitWidthVBoxLayout containers avoid exponential O(2^depth) relayout cascades.
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		cur := o.Size()
		if absf(cur.Width-w) > 0.5 {
			o.Resize(fyne.NewSize(w, o.MinSize().Height))
		}
	}

	// Pass 2: position children using their updated heights, skipping redundant resizes.
	var y float32
	visible := 0
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		if visible > 0 {
			y += l.padding
		}
		h := o.MinSize().Height
		pos := fyne.NewPos(0, y)
		if o.Position() != pos {
			o.Move(pos)
		}
		cur := o.Size()
		if absf(cur.Width-w) > 0.5 || absf(cur.Height-h) > 0.5 {
			o.Resize(fyne.NewSize(w, h))
		}
		y += h
		visible++
	}

	// If width or computed total height changed, notify the enclosing VScroll once
	// so it adjusts its scrollable content height cleanly (e.g. on fullscreen toggle).
	widthChanged := absf(w-l.lastWidth) > 1
	heightChanged := absf(y-l.lastHeight) > 1
	l.lastWidth = w
	l.lastHeight = y
	if (widthChanged || heightChanged) && l.onRelayout != nil && !l.inRelayout {
		l.inRelayout = true
		l.onRelayout()
		l.inRelayout = false
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// flowWrapLayout lays out chips/buttons horizontally and wraps them onto
// subsequent lines when they exceed the available width.
type flowWrapLayout struct {
	hGap      float32
	vGap      float32
	lastWidth float32
}

func newFlowWrap(objects ...fyne.CanvasObject) *fyne.Container {
	return container.New(&flowWrapLayout{hGap: 6, vGap: 6}, objects...)
}

func (f *flowWrapLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	w := f.lastWidth
	if w <= 0 {
		w = 480
	}
	return fyne.NewSize(0, f.measureHeight(objects, w))
}

func (f *flowWrapLayout) measureHeight(objects []fyne.CanvasObject, maxW float32) float32 {
	var x, y, rowH float32
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		itemW := ms.Width
		if itemW > maxW && maxW > 0 {
			itemW = maxW
		}
		if x > 0 && x+itemW > maxW {
			y += rowH + f.vGap
			x = 0
			rowH = 0
		}
		if ms.Height > rowH {
			rowH = ms.Height
		}
		x += itemW + f.hGap
	}
	return y + rowH
}

func (f *flowWrapLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	maxW := size.Width
	if maxW <= 0 {
		return
	}
	f.lastWidth = maxW
	var x, y, rowH float32
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		ms := o.MinSize()
		itemW := ms.Width
		if itemW > maxW {
			itemW = maxW
		}
		if x > 0 && x+itemW > maxW {
			y += rowH + f.vGap
			x = 0
			rowH = 0
		}
		o.Move(fyne.NewPos(x, y))
		o.Resize(fyne.NewSize(itemW, ms.Height))
		if ms.Height > rowH {
			rowH = ms.Height
		}
		x += itemW + f.hGap
	}
}

// --- Markdown Block Splitter (Headings, Prose, Lists, Quotes, Rules, Tables, Code) ---

type mdBlockKind int

const (
	mdBlockProse mdBlockKind = iota
	mdBlockTable
	mdBlockCode
	mdBlockHeading
	mdBlockList
	mdBlockQuote
	mdBlockRule
)

type mdListItem struct {
	Marker string // "•" or "1."
	Indent int    // nesting depth (0, 1, 2...)
	Text   string
}

type mdBlock struct {
	Kind    mdBlockKind
	Level   int // 1..4 for headings
	Text    string
	Lang    string
	Headers []string
	Rows    [][]string
	Items   []mdListItem
}

var (
	tableSepCellRegex = regexp.MustCompile(`^:?-{3,}:?$`)
	headingRegex      = regexp.MustCompile(`^(#{1,4})\s+(.+)$`)
	unorderedListRe   = regexp.MustCompile(`^(\s*)[-*+]\s+(.+)$`)
	orderedListRe     = regexp.MustCompile(`^(\s*)(\d+[.)])\s+(.+)$`)
	hrRegex           = regexp.MustCompile(`^\s*([-*_]\s*){3,}$`)
)

// parseMarkdownBlocks splits markdown into editorial blocks (headings, prose, lists,
// blockquotes, horizontal rules, GFM tables, and fenced code blocks) so every element
// renders with clean hierarchy, hanging indents, and zero clipping.
func parseMarkdownBlocks(md string) []mdBlock {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	lines := strings.Split(md, "\n")
	var blocks []mdBlock
	var proseBuf []string

	flushProse := func() {
		joined := strings.TrimSpace(strings.Join(proseBuf, "\n"))
		proseBuf = nil
		if joined != "" {
			blocks = append(blocks, mdBlock{Kind: mdBlockProse, Text: joined})
		}
	}

	i := 0
	for i < len(lines) {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)

		// Blank line splits paragraphs cleanly for editorial vertical rhythm.
		if trimmed == "" {
			flushProse()
			i++
			continue
		}

		// Fenced code block (``` or ~~~)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence := trimmed[:3]
			lang := strings.TrimSpace(trimmed[3:])
			flushProse()
			i++
			var codeLines []string
			for i < len(lines) {
				if strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
					i++
					break
				}
				codeLines = append(codeLines, lines[i])
				i++
			}
			blocks = append(blocks, mdBlock{
				Kind: mdBlockCode,
				Lang: lang,
				Text: strings.Join(codeLines, "\n"),
			})
			continue
		}

		// Heading (# .. ####)
		if m := headingRegex.FindStringSubmatch(trimmed); len(m) == 3 {
			flushProse()
			blocks = append(blocks, mdBlock{
				Kind:  mdBlockHeading,
				Level: len(m[1]),
				Text:  strings.TrimSpace(strings.TrimRight(m[2], "#")),
			})
			i++
			continue
		}

		// Horizontal rule (---, ***, ___)
		if hrRegex.MatchString(raw) {
			flushProse()
			blocks = append(blocks, mdBlock{Kind: mdBlockRule})
			i++
			continue
		}

		// Blockquote (> ...)
		if strings.HasPrefix(trimmed, ">") {
			flushProse()
			var qLines []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, ">") {
					break
				}
				qLines = append(qLines, strings.TrimSpace(strings.TrimPrefix(t, ">")))
				i++
			}
			blocks = append(blocks, mdBlock{
				Kind: mdBlockQuote,
				Text: strings.Join(qLines, "\n"),
			})
			continue
		}

		// GFM pipe table: header row followed by separator row (`| --- | --- |`)
		if i+1 < len(lines) && isTableRow(lines[i]) && isTableSeparator(lines[i+1]) {
			flushProse()
			headers := splitTableCells(lines[i])
			i += 2
			var rows [][]string
			for i < len(lines) && isTableRow(lines[i]) {
				row := splitTableCells(lines[i])
				rows = append(rows, row)
				i++
			}
			blocks = append(blocks, mdBlock{
				Kind:    mdBlockTable,
				Headers: headers,
				Rows:    rows,
			})
			continue
		}

		// Bullet or numbered list block
		if item, ok := parseListLine(raw); ok {
			flushProse()
			items := []mdListItem{item}
			i++
			for i < len(lines) {
				if nextItem, ok := parseListLine(lines[i]); ok {
					items = append(items, nextItem)
					i++
					continue
				}
				// Indented continuation line belongs to previous list item.
				if strings.TrimSpace(lines[i]) != "" && (strings.HasPrefix(lines[i], "  ") || strings.HasPrefix(lines[i], "\t")) {
					items[len(items)-1].Text += " " + strings.TrimSpace(lines[i])
					i++
					continue
				}
				break
			}
			blocks = append(blocks, mdBlock{
				Kind:  mdBlockList,
				Items: items,
			})
			continue
		}

		proseBuf = append(proseBuf, raw)
		i++
	}
	flushProse()
	return blocks
}

func parseListLine(line string) (mdListItem, bool) {
	if m := unorderedListRe.FindStringSubmatch(line); len(m) == 3 {
		spaces := len(strings.ReplaceAll(m[1], "\t", "  "))
		return mdListItem{
			Marker: "•",
			Indent: spaces / 2,
			Text:   strings.TrimSpace(m[2]),
		}, true
	}
	if m := orderedListRe.FindStringSubmatch(line); len(m) == 4 {
		spaces := len(strings.ReplaceAll(m[1], "\t", "  "))
		return mdListItem{
			Marker: m[2],
			Indent: spaces / 2,
			Text:   strings.TrimSpace(m[3]),
		}, true
	}
	return mdListItem{}, false
}

func isTableRow(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || !strings.Contains(t, "|") {
		return false
	}
	cells := splitTableCells(t)
	return len(cells) >= 2
}

func isTableSeparator(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || !strings.Contains(t, "|") || !strings.Contains(t, "-") {
		return false
	}
	cells := splitTableCells(t)
	if len(cells) < 2 {
		return false
	}
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if !tableSepCellRegex.MatchString(c) {
			return false
		}
	}
	return true
}

func splitTableCells(line string) []string {
	t := strings.TrimSpace(line)
	t = strings.TrimPrefix(t, "|")
	t = strings.TrimSuffix(t, "|")
	raw := strings.Split(t, "|")
	out := make([]string, len(raw))
	for i, c := range raw {
		out[i] = strings.TrimSpace(c)
	}
	return out
}

// buildMarkdownBody renders a markdown string into a width-fitting vertical container
// with editorial typography, hanging-indent lists, responsive tables, and elevated code cards.
func buildMarkdownBody(md string) fyne.CanvasObject {
	return buildMarkdownBodyWithWindow(md, nil)
}

func buildMarkdownBodyWithWindow(md string, win fyne.Window) fyne.CanvasObject {
	blocks := parseMarkdownBlocks(md)
	if len(blocks) == 0 {
		return newEditorialRichText(md)
	}

	objs := make([]fyne.CanvasObject, 0, len(blocks))
	for idx, b := range blocks {
		switch b.Kind {
		case mdBlockHeading:
			objs = append(objs, buildHeadingBlock(b.Level, b.Text, idx > 0))
		case mdBlockProse:
			objs = append(objs, newEditorialRichText(b.Text))
		case mdBlockList:
			objs = append(objs, buildListBlock(b.Items))
		case mdBlockQuote:
			objs = append(objs, buildQuoteBlock(b.Text))
		case mdBlockRule:
			objs = append(objs, buildRuleBlock())
		case mdBlockTable:
			objs = append(objs, buildResponsiveTable(b.Headers, b.Rows))
		case mdBlockCode:
			objs = append(objs, buildCodeBlockCard(b.Lang, b.Text, win))
		}
	}
	return newFitWidthVBox(10, nil, objs...)
}

func newEditorialRichText(md string) *widget.RichText {
	rt := widget.NewRichTextFromMarkdown(md)
	rt.Wrapping = fyne.TextWrapWord
	styleEditorialSegments(rt.Segments)
	rt.Refresh()
	return rt
}

func styleEditorialSegments(segs []widget.RichTextSegment) {
	for _, seg := range segs {
		switch s := seg.(type) {
		case *widget.TextSegment:
			if s.Style.TextStyle.Monospace {
				s.Style.ColorName = uitheme.ColorNameInlineCode
				// Subtle non-breaking spaces make inline code stand out like a pill.
				if s.Text != "" && !strings.HasPrefix(s.Text, "\u00A0") {
					s.Text = "\u00A0" + s.Text + "\u00A0"
				}
			} else if s.Style.TextStyle.Bold {
				s.Style.ColorName = theme.ColorNameForeground
			} else if s.Style.ColorName == "" || s.Style.ColorName == theme.ColorNameForeground {
				s.Style.ColorName = uitheme.ColorNameBodyText
			}
		case *widget.ParagraphSegment:
			styleEditorialSegments(s.Texts)
		case *widget.ListSegment:
			styleEditorialSegments(s.Items)
		}
	}
}

func buildHeadingBlock(level int, text string, addTopSpace bool) fyne.CanvasObject {
	sizeName := theme.SizeNameSubHeadingText
	topGap := float32(8)
	switch level {
	case 1, 2:
		sizeName = theme.SizeNameHeadingText
		topGap = 14
	case 3:
		sizeName = theme.SizeNameSubHeadingText
		topGap = 10
	default:
		sizeName = theme.SizeNameText
		topGap = 8
	}

	// Render heading with wrapping RichText so long headings never clip on narrow panes.
	clean := strings.TrimSpace(text)
	clean = strings.TrimPrefix(clean, "**")
	clean = strings.TrimSuffix(clean, "**")
	rt := widget.NewRichText(&widget.TextSegment{
		Text: clean,
		Style: widget.RichTextStyle{
			ColorName: theme.ColorNameForeground,
			SizeName:  sizeName,
			TextStyle: fyne.TextStyle{Bold: true},
		},
	})
	rt.Wrapping = fyne.TextWrapWord

	if !addTopSpace {
		return rt
	}
	spacer := canvas.NewRectangle(color.Transparent)
	spacer.SetMinSize(fyne.NewSize(1, topGap))
	return newFitWidthVBox(0, nil, spacer, rt)
}

func buildListBlock(items []mdListItem) fyne.CanvasObject {
	rows := make([]fyne.CanvasObject, 0, len(items))
	for _, it := range items {
		indentPx := float32(8 + it.Indent*16)
		if indentPx > 56 {
			indentPx = 56
		}
		padLeft := canvas.NewRectangle(color.Transparent)
		padLeft.SetMinSize(fyne.NewSize(indentPx, 1))

		markerTxt := canvas.NewText(it.Marker, uitheme.Muted)
		markerTxt.TextSize = uitheme.FontSizeUI
		markerTxt.TextStyle = fyne.TextStyle{Bold: true}
		markerWrap := container.NewVBox(
			makeVSpacer(4),
			markerTxt,
		)

		markerGap := canvas.NewRectangle(color.Transparent)
		markerGap.SetMinSize(fyne.NewSize(6, 1))

		leading := container.NewHBox(padLeft, markerWrap, markerGap)
		itemRT := newEditorialRichText(it.Text)

		row := container.NewBorder(nil, nil, leading, nil, itemRT)
		rows = append(rows, row)
	}
	return newFitWidthVBox(3, nil, rows...)
}

func buildQuoteBlock(text string) fyne.CanvasObject {
	bar := canvas.NewRectangle(uitheme.Primary)
	bar.SetMinSize(fyne.NewSize(3, 16))
	bar.CornerRadius = 2

	rt := newEditorialRichText(text)
	bg := canvas.NewRectangle(uitheme.Surface)
	bg.CornerRadius = 6

	inner := container.NewBorder(nil, nil, bar, nil, container.NewPadded(rt))
	return container.NewStack(bg, inner)
}

func buildRuleBlock() fyne.CanvasObject {
	line := canvas.NewRectangle(uitheme.Border)
	line.SetMinSize(fyne.NewSize(1, 1))
	return newFitWidthVBox(0, nil, makeVSpacer(4), line, makeVSpacer(4))
}

func makeVSpacer(h float32) fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(1, h))
	return r
}

// selectableTextEntry is a read-only multiline Entry that allows mouse drag
// selection, double-click word selection, Ctrl+C, and Ctrl+A while blocking edits.
type selectableTextEntry struct {
	widget.Entry
}

func newSelectableText(text string, mono bool, wrap fyne.TextWrap) *selectableTextEntry {
	e := &selectableTextEntry{}
	e.MultiLine = true
	e.Wrapping = wrap
	e.TextStyle = fyne.TextStyle{Monospace: mono}
	e.Text = text
	e.ExtendBaseWidget(e)
	return e
}

func (e *selectableTextEntry) TypedRune(_ rune) {}

func (e *selectableTextEntry) TypedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyLeft, fyne.KeyRight, fyne.KeyUp, fyne.KeyDown,
		fyne.KeyHome, fyne.KeyEnd, fyne.KeyPageUp, fyne.KeyPageDown:
		e.Entry.TypedKey(ev)
	}
}

func (e *selectableTextEntry) TypedShortcut(s fyne.Shortcut) {
	switch s.(type) {
	case *fyne.ShortcutCopy, *fyne.ShortcutSelectAll:
		e.Entry.TypedShortcut(s)
	}
}

// buildCodeBlockCard renders a fenced code block (or ASCII tree) inside a clean elevated
// charcoal container with mouse text selection, horizontal scrolling, and a one-click Copy button.
func buildCodeBlockCard(lang, code string, win fyne.Window) fyne.CanvasObject {
	codeEntry := newSelectableText(code, true, fyne.TextWrapOff)
	lines := strings.Count(code, "\n") + 1
	if lines < 1 {
		lines = 1
	}
	if lines > 24 {
		lines = 24
	}
	codeEntry.SetMinRowsVisible(lines)

	var content fyne.CanvasObject = codeEntry
	if lang != "" || win != nil {
		var left fyne.CanvasObject
		if lang != "" {
			hdr := canvas.NewText(strings.ToUpper(lang), uitheme.Muted)
			hdr.TextSize = uitheme.FontSizeCode - 1.5
			hdr.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
			left = hdr
		} else {
			left = layout.NewSpacer()
		}

		var right fyne.CanvasObject
		if win != nil {
			codeCopy := code
			var copyBtn *widget.Button
			copyBtn = widget.NewButton("Copiar", func() {
				win.Clipboard().SetContent(codeCopy)
				copyBtn.SetText("Copiado")
				time.AfterFunc(1500*time.Millisecond, func() {
					fyne.Do(func() {
						copyBtn.SetText("Copiar")
					})
				})
			})
			copyBtn.Importance = widget.LowImportance
			right = copyBtn
		}

		if lang != "" || right != nil {
			topBar := container.NewBorder(nil, nil, left, right)
			content = newFitWidthVBox(2, nil, topBar, codeEntry)
		}
	}

	bg := canvas.NewRectangle(uitheme.CodeBg)
	bg.CornerRadius = 8
	bg.StrokeColor = uitheme.Border
	bg.StrokeWidth = 1
	return container.NewStack(bg, container.NewPadded(content))
}

// responsiveTableLayout lays out table cells with word-wrapping and proportional
// column widths that adapt cleanly to both narrow splits and fullscreen viewports.
type responsiveTableLayout struct {
	cols        int
	minColWidth float32
	lastWidth   float32
}

func (l *responsiveTableLayout) effectiveWidth(avail float32) float32 {
	minTotal := float32(l.cols)*l.minColWidth + float32(l.cols+1)
	if avail < minTotal {
		return minTotal
	}
	return avail
}

func (l *responsiveTableLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if l.cols <= 0 || len(objects) == 0 {
		return fyne.NewSize(0, 0)
	}
	w := l.lastWidth
	if w <= 0 {
		w = l.effectiveWidth(600)
	}
	colW := (w - float32(l.cols+1)) / float32(l.cols)
	if colW < l.minColWidth {
		colW = l.minColWidth
	}
	rows := (len(objects) + l.cols - 1) / l.cols
	var totalH float32 = 1
	for r := 0; r < rows; r++ {
		var rowH float32
		for c := 0; c < l.cols; c++ {
			idx := r*l.cols + c
			if idx >= len(objects) {
				break
			}
			if h := objects[idx].MinSize().Height; h > rowH {
				rowH = h
			}
		}
		totalH += rowH + 1
	}
	return fyne.NewSize(float32(l.cols)*colW+float32(l.cols+1), totalH)
}

func (l *responsiveTableLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if l.cols <= 0 || len(objects) == 0 {
		return
	}
	w := l.effectiveWidth(size.Width)
	l.lastWidth = w
	const gap float32 = 1
	colW := (w - gap*float32(l.cols+1)) / float32(l.cols)
	if colW < l.minColWidth {
		colW = l.minColWidth
	}

	rows := (len(objects) + l.cols - 1) / l.cols
	// Pass 1: resize every cell to colW so wrapped RichText calculates accurate height.
	for _, o := range objects {
		o.Resize(fyne.NewSize(colW, o.MinSize().Height))
	}

	// Pass 2: measure row heights and place cells.
	y := gap
	for r := 0; r < rows; r++ {
		var rowH float32
		for c := 0; c < l.cols; c++ {
			idx := r*l.cols + c
			if idx >= len(objects) {
				break
			}
			if h := objects[idx].MinSize().Height; h > rowH {
				rowH = h
			}
		}
		x := gap
		for c := 0; c < l.cols; c++ {
			idx := r*l.cols + c
			if idx >= len(objects) {
				break
			}
			objects[idx].Move(fyne.NewPos(x, y))
			objects[idx].Resize(fyne.NewSize(colW, rowH))
			x += colW + gap
		}
		y += rowH + gap
	}
}

// responsiveTableWrap adapts the table to the available width: when all columns fit
// comfortably (>= minColWidth each), the table fills 100% of the width with wrapping
// cells; when there are too many columns for the viewport, HScroll activates cleanly.
type responsiveTableWrap struct {
	widget.BaseWidget
	grid        *fyne.Container
	layout      *responsiveTableLayout
	border      *canvas.Rectangle
	inner       *fyne.Container
	scroll      *container.Scroll
	lastAvailW  float32
}

func buildResponsiveTable(headers []string, rows [][]string) fyne.CanvasObject {
	cols := len(headers)
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return widget.NewLabel("")
	}

	cells := make([]fyne.CanvasObject, 0, cols*(len(rows)+1))
	for c := 0; c < cols; c++ {
		txt := ""
		if c < len(headers) {
			txt = headers[c]
		}
		cells = append(cells, makeTableCell(txt, true, uitheme.CardElevated))
	}
	for rIdx, r := range rows {
		rowBg := uitheme.Surface
		if rIdx%2 == 1 {
			rowBg = uitheme.Card
		}
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(r) {
				txt = r[c]
			}
			cells = append(cells, makeTableCell(txt, false, rowBg))
		}
	}

	minColW := float32(120)
	if cols <= 3 {
		minColW = 100
	}
	tblLayout := &responsiveTableLayout{cols: cols, minColWidth: minColW}
	grid := container.New(tblLayout, cells...)
	border := canvas.NewRectangle(uitheme.Border)
	inner := container.NewStack(border, grid)
	scroll := container.NewHScroll(inner)

	tw := &responsiveTableWrap{
		grid:   grid,
		layout: tblLayout,
		border: border,
		inner:  inner,
		scroll: scroll,
	}
	tw.ExtendBaseWidget(tw)
	return tw
}

func makeTableCell(md string, isHeader bool, bgCol color.Color) fyne.CanvasObject {
	bg := canvas.NewRectangle(bgCol)
	content := strings.TrimSpace(md)
	if content == "" {
		content = " "
	}
	if isHeader && !strings.HasPrefix(content, "**") {
		content = "**" + content + "**"
	}
	rt := widget.NewRichTextFromMarkdown(content)
	rt.Wrapping = fyne.TextWrapWord
	return container.NewStack(bg, container.NewPadded(rt))
}

func (tw *responsiveTableWrap) CreateRenderer() fyne.WidgetRenderer {
	return &responsiveTableRenderer{tw: tw}
}

type responsiveTableRenderer struct {
	tw *responsiveTableWrap
}

func (r *responsiveTableRenderer) Layout(size fyne.Size) {
	if size.Width <= 0 {
		return
	}
	r.tw.lastAvailW = size.Width
	targetW := r.tw.layout.effectiveWidth(size.Width)
	r.tw.layout.lastWidth = targetW
	r.tw.grid.Resize(fyne.NewSize(targetW, r.tw.grid.MinSize().Height))
	gridMin := r.tw.grid.MinSize()
	r.tw.inner.Resize(fyne.NewSize(targetW, gridMin.Height))

	scrollH := gridMin.Height
	if targetW > size.Width+1 {
		// Reserve space for horizontal scrollbar so it never overlaps the bottom row.
		scrollH += 14
	}
	r.tw.scroll.Resize(fyne.NewSize(size.Width, scrollH))
}

func (r *responsiveTableRenderer) MinSize() fyne.Size {
	avail := r.tw.lastAvailW
	if avail <= 0 {
		avail = 600
	}
	targetW := r.tw.layout.effectiveWidth(avail)
	r.tw.layout.lastWidth = targetW
	gridMin := r.tw.grid.MinSize()
	h := gridMin.Height
	if targetW > avail+1 {
		h += 14
	}
	// Report Width = 0 so parent VScroll/HSplit never clips or inflates width.
	return fyne.NewSize(0, h)
}

func (r *responsiveTableRenderer) Refresh() {
	r.tw.border.FillColor = uitheme.Border
	r.tw.border.Refresh()
	r.tw.scroll.Refresh()
}

func (r *responsiveTableRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.tw.scroll}
}

func (r *responsiveTableRenderer) Destroy() {}
