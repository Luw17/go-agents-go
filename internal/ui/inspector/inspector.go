package inspector

import (
	"fmt"
	"image/color"
	"path"
	"sort"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	uitheme "go-agents-go/internal/ui/theme"
	"go-agents-go/internal/workspace"
)

// Callbacks wires inspector actions back to the window controller.
type Callbacks struct {
	OnRefresh      func()
	OnSelectFile   func(relPath string)
	OnSaveFile     func(relPath, content string) error
	OnOpenExternal func()
	OnToggleExpand func()
}

// Panel is the right-hand inspector with dedicated Diff, Tree+Editor, and Metrics/Terminal tabs.
type Panel struct {
	root *fyne.Container
	bg   *canvas.Rectangle
	tabs *container.AppTabs
	cb   Callbacks

	// Diff state
	diffLines   []workspace.DiffLine
	diffList    *widget.List
	diffSummary *canvas.Text
	diffEmpty   *widget.Label
	diffStack   *fyne.Container

	// File Tree + Filter + Editor state
	allFiles       []workspace.FileEntry
	fileStatusMap  map[string]string
	treeChildren   map[string][]string // dirID -> child IDs ("" is root)
	treeIsDir      map[string]bool
	filteredFiles  []workspace.FileEntry
	fileFilterBox  *widget.Entry
	fileTree       *widget.Tree
	searchList     *widget.List
	explorerStack  *fyne.Container
	fileExplorerBg *canvas.Rectangle
	fileSplit      *container.Split
	explorerOpen   bool

	currentRelPath string
	savedContent   string
	dirty          bool
	fileBannerBg   *canvas.Rectangle
	fileNameTxt    *canvas.Text
	fileDirTxt     *canvas.Text
	fileLinesTxt   *canvas.Text
	saveStatusTxt  *canvas.Text
	fileEditor     *widget.Entry
	saveBtn        *widget.Button

	// Metrics & Terminal log state
	metricsTxt *canvas.Text
	logBg      *canvas.Rectangle
	logLines   []string
	logList    *widget.List
}

func New(cb Callbacks) *Panel {
	p := &Panel{
		cb:            cb,
		explorerOpen:  true,
		fileStatusMap: make(map[string]string),
		treeChildren:  make(map[string][]string),
		treeIsDir:     make(map[string]bool),
		logLines: []string{
			"go-agents-go pronto.",
			"Selecione um projeto na barra lateral ou envie um prompt para o Claude Code.",
		},
	}

	// --- Diff Tab ---
	p.diffSummary = canvas.NewText("Nenhuma alteração no Git", uitheme.Muted)
	p.diffSummary.TextSize = uitheme.FontSizeUI - 1.5
	p.diffSummary.TextStyle = fyne.TextStyle{Bold: true}

	refreshBtn := widget.NewButtonWithIcon("", uitheme.IconRefresh, func() {
		if p.cb.OnRefresh != nil {
			p.cb.OnRefresh()
		}
	})
	refreshBtn.Importance = widget.LowImportance

	diffHeader := container.NewBorder(nil, nil, nil, refreshBtn, container.NewHBox(p.diffSummary))

	p.diffList = widget.NewList(
		func() int { return len(p.diffLines) },
		func() fyne.CanvasObject {
			bg := canvas.NewRectangle(uitheme.Bg)
			gutter := canvas.NewText("   ", uitheme.Gutter)
			gutter.TextStyle = fyne.TextStyle{Monospace: true}
			gutter.TextSize = uitheme.FontSizeCode - 1

			code := canvas.NewText(" ", uitheme.Text)
			code.TextStyle = fyne.TextStyle{Monospace: true}
			code.TextSize = uitheme.FontSizeCode

			row := container.NewBorder(nil, nil, container.NewHBox(gutter), nil, code)
			return container.NewStack(bg, container.NewPadded(row))
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(p.diffLines) {
				return
			}
			line := p.diffLines[id]
			stack := obj.(*fyne.Container)
			bg := stack.Objects[0].(*canvas.Rectangle)
			padded := stack.Objects[1].(*fyne.Container)
			row := padded.Objects[0].(*fyne.Container)
			code := row.Objects[0].(*canvas.Text)
			gutterBox := row.Objects[1].(*fyne.Container)
			gutter := gutterBox.Objects[0].(*canvas.Text)

			var fg, bgCol color.Color
			fg = uitheme.Text
			bgCol = uitheme.Bg
			gutterText := fmt.Sprintf("%4s %4s ", line.OldNum, line.NewNum)

			switch line.Kind {
			case workspace.DiffFileHeader:
				fg = uitheme.Amber
				bgCol = uitheme.CardElevated
				gutterText = " FILE    "
				code.TextStyle = fyne.TextStyle{Monospace: true, Bold: true}
			case workspace.DiffHunkHeader:
				fg = uitheme.Cyan
				bgCol = uitheme.HunkBg
				gutterText = "   @@    "
				code.TextStyle = fyne.TextStyle{Monospace: true}
			case workspace.DiffAdded:
				fg = uitheme.Green
				bgCol = uitheme.GreenBg
				code.TextStyle = fyne.TextStyle{Monospace: true}
			case workspace.DiffRemoved:
				fg = uitheme.Red
				bgCol = uitheme.RedBg
				code.TextStyle = fyne.TextStyle{Monospace: true}
			default:
				code.TextStyle = fyne.TextStyle{Monospace: true}
			}

			bg.FillColor = bgCol
			bg.Refresh()
			gutter.Text = gutterText
			gutter.Color = uitheme.Gutter
			gutter.TextSize = uitheme.FontSizeCode - 1
			gutter.Refresh()
			code.Text = strings.ReplaceAll(line.Text, "\t", "    ")
			code.Color = fg
			code.TextSize = uitheme.FontSizeCode
			code.Refresh()
		},
	)
	p.diffList.HideSeparators = true

	p.diffEmpty = widget.NewLabel("Nenhuma alteração pendente no Git deste projeto.")
	p.diffEmpty.Alignment = fyne.TextAlignCenter
	p.diffEmpty.Wrapping = fyne.TextWrapWord

	p.diffStack = container.NewStack(p.diffList, container.NewCenter(p.diffEmpty))

	diffTab := container.NewBorder(
		container.NewPadded(diffHeader),
		nil, nil, nil,
		p.diffStack,
	)

	// --- File Tree + Search + Lightweight Editor Tab ---
	p.fileFilterBox = widget.NewEntry()
	p.fileFilterBox.SetPlaceHolder("Buscar arquivo...")
	p.fileFilterBox.OnChanged = func(q string) {
		p.applyFileFilter(q)
	}

	p.fileTree = widget.NewTree(
		func(uid widget.TreeNodeID) []widget.TreeNodeID {
			return p.treeChildren[uid]
		},
		func(uid widget.TreeNodeID) bool {
			return uid == "" || p.treeIsDir[uid]
		},
		func(branch bool) fyne.CanvasObject {
			ic := widget.NewIcon(uitheme.IconFileCode)
			if branch {
				ic.SetResource(uitheme.IconFolder)
			}
			lbl := widget.NewLabel("name")
			lbl.Truncation = fyne.TextTruncateEllipsis
			badge := canvas.NewText(" ", uitheme.Amber)
			badge.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
			badge.TextSize = uitheme.FontSizeCode - 1
			return container.NewBorder(nil, nil, ic, container.NewPadded(badge), lbl)
		},
		func(uid widget.TreeNodeID, branch bool, obj fyne.CanvasObject) {
			row := obj.(*fyne.Container)
			lbl := row.Objects[0].(*widget.Label)
			ic := row.Objects[1].(*widget.Icon)
			badgeWrap := row.Objects[2].(*fyne.Container)
			badge := badgeWrap.Objects[0].(*canvas.Text)

			base := path.Base(uid)
			lbl.SetText(base)
			if branch {
				if p.fileTree.IsBranchOpen(uid) {
					ic.SetResource(uitheme.IconFolderOpen)
				} else {
					ic.SetResource(uitheme.IconFolder)
				}
				badge.Text = ""
			} else {
				ic.SetResource(uitheme.IconFileCode)
				st := p.fileStatusMap[uid]
				badge.Text = st
				badge.TextSize = uitheme.FontSizeCode - 1
				switch st {
				case "A", "?":
					badge.Color = uitheme.Green
				case "D":
					badge.Color = uitheme.Red
				default:
					badge.Color = uitheme.Amber
				}
			}
			badge.Refresh()
		},
	)
	p.fileTree.OnSelected = func(uid widget.TreeNodeID) {
		if p.treeIsDir[uid] {
			p.fileTree.ToggleBranch(uid)
			p.fileTree.Unselect(uid)
			return
		}
		if p.cb.OnSelectFile != nil {
			p.cb.OnSelectFile(uid)
		}
	}

	p.searchList = widget.NewList(
		func() int { return len(p.filteredFiles) },
		func() fyne.CanvasObject {
			ic := widget.NewIcon(uitheme.IconFileCode)
			name := widget.NewLabel("file.go")
			name.Truncation = fyne.TextTruncateEllipsis
			badge := canvas.NewText(" ", uitheme.Amber)
			badge.TextStyle = fyne.TextStyle{Bold: true, Monospace: true}
			badge.TextSize = uitheme.FontSizeCode - 1
			return container.NewBorder(nil, nil, ic, container.NewPadded(badge), name)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(p.filteredFiles) {
				return
			}
			f := p.filteredFiles[id]
			row := obj.(*fyne.Container)
			name := row.Objects[0].(*widget.Label)
			badgeWrap := row.Objects[2].(*fyne.Container)
			badge := badgeWrap.Objects[0].(*canvas.Text)

			name.SetText(f.RelPath)
			badge.Text = f.Status
			badge.TextSize = uitheme.FontSizeCode - 1
			switch f.Status {
			case "A", "?":
				badge.Color = uitheme.Green
			case "D":
				badge.Color = uitheme.Red
			default:
				badge.Color = uitheme.Amber
			}
			badge.Refresh()
		},
	)
	p.searchList.HideSeparators = true
	p.searchList.OnSelected = func(id widget.ListItemID) {
		if id < 0 || id >= len(p.filteredFiles) {
			return
		}
		if p.cb.OnSelectFile != nil {
			p.cb.OnSelectFile(p.filteredFiles[id].RelPath)
		}
	}
	p.searchList.Hide()

	p.explorerStack = container.NewStack(p.fileTree, p.searchList)
	p.fileExplorerBg = canvas.NewRectangle(uitheme.Bg)
	fileExplorerPane := container.NewStack(
		p.fileExplorerBg,
		container.NewBorder(
			container.NewPadded(p.fileFilterBox),
			nil, nil, nil,
			p.explorerStack,
		),
	)

	// Prominent Editor File Banner
	p.fileNameTxt = canvas.NewText("Nenhum arquivo aberto", uitheme.Text)
	p.fileNameTxt.TextSize = uitheme.FontSizeUI + 1
	p.fileNameTxt.TextStyle = fyne.TextStyle{Bold: true}

	p.fileDirTxt = canvas.NewText("Selecione um arquivo na árvore ao lado ou clique em um link no chat", uitheme.Muted)
	p.fileDirTxt.TextSize = uitheme.FontSizeCode - 1
	p.fileDirTxt.TextStyle = fyne.TextStyle{Monospace: true}

	p.fileLinesTxt = canvas.NewText("", uitheme.Muted)
	p.fileLinesTxt.TextSize = uitheme.FontSizeUI - 2

	p.saveStatusTxt = canvas.NewText("", uitheme.Green)
	p.saveStatusTxt.TextSize = uitheme.FontSizeUI - 1.5
	p.saveStatusTxt.TextStyle = fyne.TextStyle{Bold: true}

	p.saveBtn = widget.NewButtonWithIcon("Salvar", uitheme.IconSave, func() {
		p.SaveCurrentFile()
	})
	p.saveBtn.Importance = widget.HighImportance
	p.saveBtn.Disable()

	openExtBtn := widget.NewButtonWithIcon("", uitheme.IconExternalLink, func() {
		if p.cb.OnOpenExternal != nil {
			p.cb.OnOpenExternal()
		}
	})
	openExtBtn.Importance = widget.LowImportance

	toggleExplorerBtn := widget.NewButtonWithIcon("", uitheme.IconPanelLeft, func() {
		p.explorerOpen = !p.explorerOpen
		if p.explorerOpen {
			p.fileSplit.Leading.Show()
			p.fileSplit.Offset = 0.30
		} else {
			p.fileSplit.Leading.Hide()
			p.fileSplit.Offset = 0.0
		}
		p.fileSplit.Refresh()
	})
	toggleExplorerBtn.Importance = widget.LowImportance

	p.fileEditor = widget.NewMultiLineEntry()
	p.fileEditor.TextStyle = fyne.TextStyle{Monospace: true}
	p.fileEditor.Wrapping = fyne.TextWrapOff
	p.fileEditor.Disable()
	p.fileEditor.OnChanged = func(val string) {
		if p.currentRelPath == "" {
			return
		}
		isDirty := val != p.savedContent
		if isDirty != p.dirty {
			p.dirty = isDirty
			p.updateFileHeader()
		}
		p.fileLinesTxt.Text = fmt.Sprintf("%d linhas", strings.Count(val, "\n")+1)
		p.fileLinesTxt.Refresh()
	}

	p.fileBannerBg = canvas.NewRectangle(uitheme.Card)
	p.fileBannerBg.StrokeColor = uitheme.Border
	p.fileBannerBg.StrokeWidth = 1
	p.fileBannerBg.CornerRadius = 6

	fileInfoCol := container.NewVBox(
		container.NewHBox(p.fileNameTxt, p.saveStatusTxt, p.fileLinesTxt),
		p.fileDirTxt,
	)

	editorHeader := container.NewStack(
		p.fileBannerBg,
		container.NewPadded(container.NewBorder(
			nil, nil,
			toggleExplorerBtn,
			container.NewHBox(p.saveBtn, openExtBtn),
			fileInfoCol,
		)),
	)

	editorPane := container.NewBorder(
		container.NewPadded(editorHeader),
		nil, nil, nil,
		container.NewScroll(p.fileEditor),
	)

	p.fileSplit = container.NewHSplit(
		wrapPaneMinWidth(110, fileExplorerPane),
		wrapPaneMinWidth(140, editorPane),
	)
	p.fileSplit.Offset = 0.30

	// --- Metrics & Terminal Tab ---
	p.metricsTxt = canvas.NewText("Sessão: 0 tools  •  0 in / 0 out  •  $0.0000", uitheme.Muted)
	p.metricsTxt.TextSize = uitheme.FontSizeUI - 2
	p.metricsTxt.TextStyle = fyne.TextStyle{Bold: true}

	p.logList = widget.NewList(
		func() int { return len(p.logLines) },
		func() fyne.CanvasObject {
			txt := canvas.NewText(" ", uitheme.Text)
			txt.TextStyle = fyne.TextStyle{Monospace: true}
			txt.TextSize = uitheme.FontSizeCode
			return container.NewHBox(txt)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(p.logLines) {
				return
			}
			box := obj.(*fyne.Container)
			txt := box.Objects[0].(*canvas.Text)
			l := p.logLines[id]
			txt.Text = l
			txt.TextSize = uitheme.FontSizeCode
			switch {
			case strings.HasPrefix(l, "$"):
				txt.Color = uitheme.Cyan
			case strings.HasPrefix(l, "ERR"):
				txt.Color = uitheme.Red
			case strings.HasPrefix(l, "OK"):
				txt.Color = uitheme.Green
			default:
				txt.Color = uitheme.Muted
			}
			txt.Refresh()
		},
	)
	p.logList.HideSeparators = true

	clearLogsBtn := widget.NewButton("Limpar", func() {
		p.logLines = nil
		p.logList.Refresh()
	})
	clearLogsBtn.Importance = widget.LowImportance

	p.logBg = canvas.NewRectangle(uitheme.Bg)
	termTab := container.NewBorder(
		container.NewPadded(container.NewHBox(p.metricsTxt, layout.NewSpacer(), clearLogsBtn)),
		nil, nil, nil,
		container.NewStack(p.logBg, container.NewPadded(p.logList)),
	)

	p.tabs = container.NewAppTabs(
		container.NewTabItemWithIcon("Diff", uitheme.IconDiff, diffTab),
		container.NewTabItemWithIcon("Arquivos", uitheme.IconFileCode, p.fileSplit),
		container.NewTabItemWithIcon("Terminal", uitheme.IconTerminal, termTab),
	)

	p.bg = canvas.NewRectangle(uitheme.Surface)
	p.root = container.NewStack(p.bg, p.tabs)
	return p
}

func (p *Panel) CanvasObject() fyne.CanvasObject {
	return p.root
}

type minWidthLayout struct {
	minWidth float32
}

func (l *minWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var minH float32
	for _, o := range objects {
		if h := o.MinSize().Height; h > minH {
			minH = h
		}
	}
	return fyne.NewSize(l.minWidth, minH)
}

func (l *minWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

func wrapPaneMinWidth(minW float32, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.New(&minWidthLayout{minWidth: minW}, obj)
}

func (p *Panel) RefreshTheme() {
	p.bg.FillColor = uitheme.Surface
	p.bg.Refresh()
	p.fileExplorerBg.FillColor = uitheme.Bg
	p.fileExplorerBg.Refresh()
	p.fileBannerBg.FillColor = uitheme.Card
	p.fileBannerBg.StrokeColor = uitheme.Border
	p.fileBannerBg.Refresh()
	p.logBg.FillColor = uitheme.Bg
	p.logBg.Refresh()

	p.diffSummary.Color = uitheme.Muted
	p.diffSummary.TextSize = uitheme.FontSizeUI - 1.5
	p.diffSummary.Refresh()

	p.fileNameTxt.Color = uitheme.Text
	p.fileNameTxt.TextSize = uitheme.FontSizeUI + 1
	p.fileNameTxt.Refresh()

	p.fileDirTxt.Color = uitheme.Muted
	p.fileDirTxt.TextSize = uitheme.FontSizeCode - 1
	p.fileDirTxt.Refresh()

	p.metricsTxt.Color = uitheme.Muted
	p.metricsTxt.TextSize = uitheme.FontSizeUI - 2
	p.metricsTxt.Refresh()

	p.diffList.Refresh()
	p.fileTree.Refresh()
	p.searchList.Refresh()
	p.logList.Refresh()
}

func (p *Panel) SetFiles(files []workspace.FileEntry) {
	p.allFiles = files
	p.fileStatusMap = make(map[string]string, len(files))
	p.treeChildren = make(map[string][]string)
	p.treeIsDir = make(map[string]bool)

	childSet := make(map[string]map[string]bool)
	addChild := func(parent, child string) {
		if childSet[parent] == nil {
			childSet[parent] = make(map[string]bool)
		}
		if !childSet[parent][child] {
			childSet[parent][child] = true
			p.treeChildren[parent] = append(p.treeChildren[parent], child)
		}
	}

	for _, f := range files {
		p.fileStatusMap[f.RelPath] = f.Status
		parts := strings.Split(f.RelPath, "/")
		parent := ""
		for i := 0; i < len(parts)-1; i++ {
			dirID := parts[i]
			if parent != "" {
				dirID = parent + "/" + parts[i]
			}
			p.treeIsDir[dirID] = true
			addChild(parent, dirID)
			parent = dirID
		}
		addChild(parent, f.RelPath)
	}

	// Sort each folder's children: directories first, then alphabetical.
	for k, kids := range p.treeChildren {
		sort.Slice(kids, func(i, j int) bool {
			di, dj := p.treeIsDir[kids[i]], p.treeIsDir[kids[j]]
			if di != dj {
				return di
			}
			return kids[i] < kids[j]
		})
		p.treeChildren[k] = kids
	}

	p.applyFileFilter(p.fileFilterBox.Text)
	if len(files) > 0 {
		p.tabs.Items[1].Text = fmt.Sprintf("Arquivos (%d)", len(files))
	} else {
		p.tabs.Items[1].Text = "Arquivos"
	}
	p.fileTree.Refresh()
	p.tabs.Refresh()
}

func (p *Panel) applyFileFilter(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		p.searchList.Hide()
		p.fileTree.Show()
		p.fileTree.Refresh()
		return
	}
	var out []workspace.FileEntry
	for _, f := range p.allFiles {
		if strings.Contains(strings.ToLower(f.RelPath), q) {
			out = append(out, f)
		}
	}
	p.filteredFiles = out
	p.fileTree.Hide()
	p.searchList.Show()
	p.searchList.UnselectAll()
	p.searchList.Refresh()
}

func (p *Panel) SetDiff(lines []workspace.DiffLine, fileCount int) {
	p.diffLines = lines
	if len(lines) == 0 {
		p.diffSummary.Text = "Nenhuma alteração no Git"
		p.diffEmpty.Show()
		p.diffList.Hide()
		p.tabs.Items[0].Text = "Diff"
	} else {
		p.diffSummary.Text = fmt.Sprintf("%d arquivo(s) alterado(s)  •  %d linhas", fileCount, len(lines))
		p.diffEmpty.Hide()
		p.diffList.Show()
		p.tabs.Items[0].Text = fmt.Sprintf("Diff (%d)", fileCount)
	}
	p.diffSummary.Refresh()
	p.diffList.Refresh()
	p.tabs.Refresh()
}

func (p *Panel) SetFile(relPath, content string) {
	p.currentRelPath = relPath
	p.savedContent = content
	p.dirty = false

	if content == "(arquivo binário)" {
		p.fileEditor.SetText(content)
		p.fileEditor.Disable()
	} else {
		p.fileEditor.Enable()
		p.fileEditor.SetText(content)
	}
	p.fileLinesTxt.Text = fmt.Sprintf("•  %d linhas", strings.Count(content, "\n")+1)
	p.fileLinesTxt.Refresh()

	// Open parent folders in the tree and highlight the file!
	parts := strings.Split(relPath, "/")
	cur := ""
	for i := 0; i < len(parts)-1; i++ {
		if cur == "" {
			cur = parts[i]
		} else {
			cur += "/" + parts[i]
		}
		p.fileTree.OpenBranch(cur)
	}
	p.fileTree.Select(relPath)

	p.updateFileHeader()
	p.tabs.SelectIndex(1)
}

func (p *Panel) updateFileHeader() {
	if p.currentRelPath == "" {
		p.fileNameTxt.Text = "Nenhum arquivo aberto"
		p.fileDirTxt.Text = "Selecione um arquivo na árvore ao lado ou clique em um link no chat"
		p.saveStatusTxt.Text = ""
		p.saveBtn.Disable()
	} else {
		base := path.Base(p.currentRelPath)
		dir := path.Dir(p.currentRelPath)
		if dir == "." {
			dir = "./"
		} else {
			dir += "/"
		}
		p.fileDirTxt.Text = dir
		if p.dirty {
			p.fileNameTxt.Text = base + " *"
			p.saveStatusTxt.Text = "● Modificado"
			p.saveStatusTxt.Color = uitheme.Amber
			p.saveBtn.Enable()
		} else {
			p.fileNameTxt.Text = base
			p.saveStatusTxt.Text = "✓ Salvo"
			p.saveStatusTxt.Color = uitheme.Green
			p.saveBtn.Disable()
		}
	}
	p.fileNameTxt.Refresh()
	p.fileDirTxt.Refresh()
	p.saveStatusTxt.Refresh()
}

func (p *Panel) SaveCurrentFile() {
	if p.currentRelPath == "" || !p.dirty || p.cb.OnSaveFile == nil {
		return
	}
	content := p.fileEditor.Text
	if err := p.cb.OnSaveFile(p.currentRelPath, content); err != nil {
		p.saveStatusTxt.Text = "Erro ao salvar"
		p.saveStatusTxt.Color = uitheme.Red
		p.saveStatusTxt.Refresh()
		p.AppendLog(fmt.Sprintf("ERR salvar %s: %v", p.currentRelPath, err))
		return
	}
	p.savedContent = content
	p.dirty = false
	p.updateFileHeader()
	p.AppendLog("OK arquivo salvo: " + p.currentRelPath)
}

func (p *Panel) SetMetrics(toolsCount, tokensIn, tokensOut int, costUSD float64, durationMs int64) {
	p.metricsTxt.Text = fmt.Sprintf(
		"Sessão: %d tools  •  %d in / %d out  •  $%.4f  •  %.1fs",
		toolsCount, tokensIn, tokensOut, costUSD, float64(durationMs)/1000.0,
	)
	p.metricsTxt.Refresh()
}

func (p *Panel) AppendLog(line string) {
	p.logLines = append(p.logLines, line)
	if len(p.logLines) > 400 {
		p.logLines = p.logLines[len(p.logLines)-400:]
	}
	p.logList.Refresh()
	p.logList.ScrollToBottom()
}
