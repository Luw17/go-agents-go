package chat

import (
	"image/color"
	"regexp"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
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

	// Pass 1: resize visible children to the target width so wrapping widgets
	// (RichText, Label, tables, flow rows) recompute their wrapped height.
	for _, o := range objects {
		if !o.Visible() {
			continue
		}
		o.Resize(fyne.NewSize(w, o.MinSize().Height))
	}

	// Pass 2: position children using their updated heights.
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
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(w, h))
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

// --- Markdown Block Splitter (Prose, Tables, Fenced Code Blocks) ---

type mdBlockKind int

const (
	mdBlockProse mdBlockKind = iota
	mdBlockTable
	mdBlockCode
)

type mdBlock struct {
	Kind    mdBlockKind
	Text    string
	Lang    string
	Headers []string
	Rows    [][]string
}

var tableSepCellRegex = regexp.MustCompile(`^:?-{3,}:?$`)

// parseMarkdownBlocks splits markdown into prose, GFM pipe tables, and fenced code blocks
// so tables and code blocks can be rendered responsively without clipping or width blowouts.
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
		trimmed := strings.TrimSpace(lines[i])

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

		proseBuf = append(proseBuf, lines[i])
		i++
	}
	flushProse()
	return blocks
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
// with proper wrapping prose, responsive tables, and horizontally scrollable code blocks.
func buildMarkdownBody(md string) fyne.CanvasObject {
	blocks := parseMarkdownBlocks(md)
	if len(blocks) == 0 {
		rt := widget.NewRichTextFromMarkdown(md)
		rt.Wrapping = fyne.TextWrapWord
		return rt
	}
	if len(blocks) == 1 && blocks[0].Kind == mdBlockProse {
		rt := widget.NewRichTextFromMarkdown(blocks[0].Text)
		rt.Wrapping = fyne.TextWrapWord
		return rt
	}

	objs := make([]fyne.CanvasObject, 0, len(blocks))
	for _, b := range blocks {
		switch b.Kind {
		case mdBlockProse:
			rt := widget.NewRichTextFromMarkdown(b.Text)
			rt.Wrapping = fyne.TextWrapWord
			objs = append(objs, rt)
		case mdBlockTable:
			objs = append(objs, buildResponsiveTable(b.Headers, b.Rows))
		case mdBlockCode:
			objs = append(objs, buildCodeBlockCard(b.Lang, b.Text))
		}
	}
	return newFitWidthVBox(6, nil, objs...)
}

// buildCodeBlockCard renders a fenced code block inside a styled dark card with
// horizontal scrolling so long lines never overflow or clip the chat layout.
func buildCodeBlockCard(lang, code string) fyne.CanvasObject {
	codeTxt := widget.NewRichText(&widget.TextSegment{
		Text: code,
		Style: widget.RichTextStyle{
			TextStyle: fyne.TextStyle{Monospace: true},
			SizeName:  theme.SizeNameText,
		},
	})
	codeTxt.Wrapping = fyne.TextWrapOff

	// Add bottom padding inside HScroll so the horizontal scrollbar never overlaps the last line.
	hScroll := container.NewHScroll(container.NewPadded(codeTxt))
	hScroll.SetMinSize(fyne.NewSize(0, codeTxt.MinSize().Height+theme.Padding()*2+14))

	var content fyne.CanvasObject = hScroll
	if lang != "" {
		hdr := canvas.NewText(strings.ToUpper(lang), uitheme.Muted)
		hdr.TextSize = uitheme.FontSizeCode - 1.5
		hdr.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
		content = newFitWidthVBox(2, nil, hdr, hScroll)
	}

	bg := canvas.NewRectangle(uitheme.Bg)
	bg.CornerRadius = 6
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
