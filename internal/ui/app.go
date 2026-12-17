package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/claudecode"
	"go-agents-go/internal/attachments"
	"go-agents-go/internal/mcpbridge"
	"go-agents-go/internal/remote"
	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
	uiassets "go-agents-go/internal/ui/assets"
	"go-agents-go/internal/ui/chat"
	"go-agents-go/internal/ui/inspector"
	"go-agents-go/internal/ui/settings"
	"go-agents-go/internal/ui/sidebar"
	uitheme "go-agents-go/internal/ui/theme"
	"go-agents-go/internal/workspace"
)

// App manages the Fyne application, shared state, and one or more workspace windows.
type App struct {
	fyneApp   fyne.App
	store     *store.Store
	vault     *secrets.Vault
	providers *agent.Registry
	remoteMgr *remote.Manager

	mu      sync.Mutex
	windows []*workspaceWindow
}

// workspaceWindow represents either the main window (Global/Focus mode)
// or a dedicated isolated project window ("Abrir em nova janela").
type workspaceWindow struct {
	app            *App
	win            fyne.Window
	isDedicated    bool
	isolatedProjID string // non-empty for dedicated project windows
	localChatID    string // used by dedicated windows

	sidebar   *sidebar.Panel
	chat      *chat.Panel
	inspector *inspector.Panel

	topBarBg      *canvas.Rectangle
	projBadgeBg   *canvas.Rectangle
	brandTxt      *canvas.Text
	projBadgeTxt  *canvas.Text
	statusTxt     *canvas.Text
	exitFocusBtn  *widget.Button
	mainSplit     *container.Split
	centerRight   *container.Split
	splashOverlay fyne.CanvasObject
	splashBar     *widget.ProgressBarInfinite

	sidebarVisible   bool
	inspectorVisible bool

	mu                  sync.Mutex
	cancelTurn          context.CancelFunc
	wsGen               atomic.Uint64
	statusGen           atomic.Uint64
	lastWorkspaceProjID string
}

func New(st *store.Store, vault *secrets.Vault, reg *agent.Registry) *App {
	fa := app.NewWithID("dev.goagentsgo.app")
	fa.SetIcon(uiassets.AppIcon)
	a := &App{
		fyneApp:   fa,
		store:     st,
		vault:     vault,
		providers: reg,
		remoteMgr: remote.NewManager(vault),
	}
	a.applyTheme()
	a.openWindow("")
	go a.syncAllProjectSessions()
	go attachments.Prune(st.Data.Prefs.AttachmentMaxDays, st.Data.Prefs.AttachmentMaxMB)
	return a
}

func (a *App) syncAllProjectSessions() {
	projects := append([]*store.Project(nil), a.store.Data.Projects...)
	totalAdded := 0
	synced := false
	for _, p := range projects {
		if p.IsRemote() {
			continue
		}
		imported, err := claudecode.LoadProjectSessions(p.Path, 25)
		if err != nil || len(imported) == 0 {
			continue
		}
		synced = true
		totalAdded += a.store.MergeImportedChats(p.ID, imported)
	}
	if totalAdded > 0 {
		_ = a.store.Save()
		a.mu.Lock()
		wins := append([]*workspaceWindow(nil), a.windows...)
		a.mu.Unlock()
		fyne.Do(func() {
			for _, ww := range wins {
				ww.inspector.AppendLog(fmt.Sprintf("OK %d sessão(ões) do Claude Code/VS Code importada(s).", totalAdded))
				ww.renderSidebarOnly()
			}
		})
	} else if synced {
		_ = a.store.Save()
	}
}

func (a *App) Run() {
	if len(a.windows) > 0 {
		a.windows[0].win.ShowAndRun()
	}
}

func (a *App) applyTheme() {
	p := a.store.Data.Prefs
	a.fyneApp.Settings().SetTheme(uitheme.New(uitheme.Options{
		SurfacePalette: p.SurfacePalette,
		Accent:         p.Accent,
		IconColor:      p.IconColor,
		FontSizePx:     p.FontSizePx,
		CodeFontSizePx: p.CodeFontSizePx,
	}))
	a.mu.Lock()
	wins := append([]*workspaceWindow(nil), a.windows...)
	a.mu.Unlock()
	for _, ww := range wins {
		ww.refreshThemeAndStatus()
	}
}

func (a *App) openWindow(isolatedProjID string) {
	isDedicated := isolatedProjID != ""
	title := "Go Agents Go!"
	if isDedicated {
		if p := a.store.FindProject(isolatedProjID); p != nil {
			title = fmt.Sprintf("Go Agents Go! — %s", p.Name)
		}
	}

	w := a.fyneApp.NewWindow(title)
	w.SetIcon(uiassets.AppIcon)
	if isDedicated {
		w.Resize(fyne.NewSize(1240, 800))
	} else {
		w.Resize(fyne.NewSize(1420, 880))
	}

	ww := &workspaceWindow{
		app:              a,
		win:              w,
		isDedicated:      isDedicated,
		isolatedProjID:   isolatedProjID,
		sidebarVisible:   a.store.Data.Prefs.SidebarVisible,
		inspectorVisible: a.store.Data.Prefs.InspectorVisible,
	}
	if isDedicated {
		if p := a.store.FindProject(isolatedProjID); p != nil && len(p.Chats) > 0 {
			ww.localChatID = p.Chats[0].ID
		}
	}

	ww.inspector = inspector.New(inspector.Callbacks{
		OnRefresh:      ww.refreshWorkspaceAsync,
		OnSelectFile:   ww.openFilePreview,
		OnSaveFile:     ww.saveEditorFile,
		OnOpenExternal: func() { ww.openExternalEditor("") },
	})

	ww.sidebar = sidebar.New(w, sidebar.Callbacks{
		OnAddGroup:       ww.promptAddGroup,
		OnRenameGroup:    ww.promptRenameGroup,
		OnDeleteGroup:    ww.deleteGroup,
		OnToggleGroup:    ww.toggleGroup,
		OnAddProject:     ww.openFolderPicker,
		OnAddSSHProject:  ww.promptAddSSHProject,
		OnEditSSHProject: ww.promptEditSSHProject,
		OnDisconnectSSH:  ww.disconnectSSHProject,
		OnToggleProj:     ww.toggleProject,
		OnFocusProject: ww.focusProject,
		OnExitFocus:    ww.exitFocus,
		OnOpenWindow:   func(projID string) { a.openWindow(projID) },
		OnOpenExternal: ww.openExternalEditor,
		OnImportClaude: ww.syncProjectSessions,
		OnRenameProj:   ww.promptRenameProject,
		OnMoveProj:            ww.promptMoveProject,
		OnRemoveProj:          ww.removeProject,
		OnNewChat:             ww.createNewChat,
		OnNewChatWithProvider: ww.createNewChatWithProvider,
		OnSelectChat:          ww.selectChat,
		OnRenameChat:          ww.promptRenameChat,
		OnDeleteChat:          ww.deleteChat,
	})

	ww.chat = chat.New(w, chat.Callbacks{
		OnSend:           ww.sendPrompt,
		OnStop:           ww.stopCurrentTurn,
		OnOpenFile:       ww.openFileFromChat,
		OnApproveTools:   ww.approveToolsAndContinue,
		OnSelectProvider: ww.selectChatProvider,
		OnHandoff:        ww.handoffChatToProvider,
		OnTogglePlaywright: func(enabled bool) {
			a.store.Data.Prefs.PlaywrightEnabled = enabled
			_ = a.store.Save()
			state := "desativado"
			if enabled {
				state = "ativado (Playwright MCP)"
			}
			ww.inspector.AppendLog("OK controle do navegador " + state)
		},
	})
	ww.chat.SetDefaultModel(a.store.Data.Prefs.DefaultModel)
	ww.chat.SetPlaywrightEnabled(a.store.Data.Prefs.PlaywrightEnabled)

	ww.buildLayout()

	// Ctrl+S saves the active file in the lightweight editor.
	w.Canvas().AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyS,
		Modifier: fyne.KeyModifierShortcutDefault,
	}, func(_ fyne.Shortcut) {
		ww.inspector.SaveCurrentFile()
	})

	w.SetOnClosed(func() {
		ww.stopCurrentTurn()
		// Persist user's custom split sizes before closing.
		if !ww.isDedicated {
			prefs := &a.store.Data.Prefs
			if ww.sidebarVisible && ww.mainSplit.Offset > 0.04 && ww.mainSplit.Offset < 0.88 {
				prefs.MainSplitOffset = ww.mainSplit.Offset
			}
			if ww.inspectorVisible && ww.centerRight.Offset > 0.12 && ww.centerRight.Offset < 0.96 {
				prefs.RightSplitOffset = ww.centerRight.Offset
			}
			_ = a.store.Save()
		}
		a.mu.Lock()
		out := a.windows[:0]
		for _, item := range a.windows {
			if item != ww {
				out = append(out, item)
			}
		}
		a.windows = out
		remaining := len(a.windows)
		a.mu.Unlock()
		if remaining == 0 {
			a.remoteMgr.CloseAll()
		}
	})

	a.mu.Lock()
	a.windows = append(a.windows, ww)
	a.mu.Unlock()

	if isDedicated {
		w.Show()
	}

	// Keep the branded splash overlay visible briefly while the OS/WM maps and sizes
	// the window, then populate & reveal the workspace cleanly at the final viewport size.
	go func() {
		time.Sleep(320 * time.Millisecond)
		fyne.Do(func() {
			ww.syncAllViews()
			ww.mainSplit.Refresh()
			ww.centerRight.Refresh()
			if ww.splashBar != nil {
				ww.splashBar.Stop()
			}
			if ww.splashOverlay != nil {
				ww.splashOverlay.Hide()
			}
		})
	}()
}

func (ww *workspaceWindow) buildLayout() {
	prefs := &ww.app.store.Data.Prefs

	brandLogo := canvas.NewImageFromResource(uiassets.TopBarIcon)
	brandLogo.FillMode = canvas.ImageFillContain
	brandLogo.SetMinSize(fyne.NewSize(24, 24))

	ww.brandTxt = canvas.NewText("Go Agents Go!", uitheme.Text)
	ww.brandTxt.TextSize = 14
	ww.brandTxt.TextStyle = fyne.TextStyle{Bold: true}

	ww.projBadgeTxt = canvas.NewText("Sem projeto", uitheme.Cyan)
	ww.projBadgeTxt.TextSize = 11.5
	ww.projBadgeTxt.TextStyle = fyne.TextStyle{Bold: true}
	ww.projBadgeBg = canvas.NewRectangle(uitheme.Card)
	ww.projBadgeBg.CornerRadius = 8
	ww.projBadgeBg.StrokeColor = uitheme.Border
	ww.projBadgeBg.StrokeWidth = 1
	projBadge := container.NewStack(ww.projBadgeBg, container.NewPadded(container.NewHBox(widget.NewIcon(uitheme.IconGitBranch), ww.projBadgeTxt)))

	ww.exitFocusBtn = widget.NewButtonWithIcon("Todos os projetos", uitheme.IconArrowLeft, ww.exitFocus)
	ww.exitFocusBtn.Importance = widget.LowImportance
	ww.exitFocusBtn.Hide()

	openExtBtn := widget.NewButtonWithIcon("", uitheme.IconExternalLink, func() {
		ww.openExternalEditor("")
	})
	openExtBtn.Importance = widget.LowImportance

	ww.statusTxt = canvas.NewText("", uitheme.Green)
	ww.statusTxt.TextSize = 11.5
	ww.statusTxt.TextStyle = fyne.TextStyle{Bold: true}

	settingsBtn := widget.NewButtonWithIcon("", uitheme.IconSettings, func() {
		ww.openSettings("")
	})
	settingsBtn.Importance = widget.LowImportance

	ww.centerRight = container.NewHSplit(
		wrapMinWidth(220, ww.chat.CanvasObject()),
		wrapMinWidth(160, ww.inspector.CanvasObject()),
	)
	ww.centerRight.Offset = prefs.RightSplitOffset
	if !ww.inspectorVisible {
		ww.centerRight.Trailing.Hide()
		ww.centerRight.Offset = 1.0
	}

	ww.mainSplit = container.NewHSplit(
		wrapMinWidth(130, ww.sidebar.CanvasObject()),
		ww.centerRight,
	)
	ww.mainSplit.Offset = prefs.MainSplitOffset
	if !ww.sidebarVisible {
		ww.mainSplit.Leading.Hide()
		ww.mainSplit.Offset = 0.0
	}

	toggleLeftBtn := widget.NewButtonWithIcon("", uitheme.IconPanelLeft, func() {
		ww.sidebarVisible = !ww.sidebarVisible
		prefs.SidebarVisible = ww.sidebarVisible
		if ww.sidebarVisible {
			ww.mainSplit.Leading.Show()
			ww.mainSplit.Offset = prefs.MainSplitOffset
		} else {
			if ww.mainSplit.Offset > 0.08 {
				prefs.MainSplitOffset = ww.mainSplit.Offset
			}
			ww.mainSplit.Leading.Hide()
			ww.mainSplit.Offset = 0.0
		}
		_ = ww.app.store.Save()
		ww.mainSplit.Refresh()
	})
	toggleLeftBtn.Importance = widget.LowImportance

	toggleRightBtn := widget.NewButtonWithIcon("", uitheme.IconPanelRight, func() {
		ww.inspectorVisible = !ww.inspectorVisible
		prefs.InspectorVisible = ww.inspectorVisible
		if ww.inspectorVisible {
			ww.centerRight.Trailing.Show()
			ww.centerRight.Offset = prefs.RightSplitOffset
		} else {
			if ww.centerRight.Offset < 0.92 {
				prefs.RightSplitOffset = ww.centerRight.Offset
			}
			ww.centerRight.Trailing.Hide()
			ww.centerRight.Offset = 1.0
		}
		_ = ww.app.store.Save()
		ww.centerRight.Refresh()
	})
	toggleRightBtn.Importance = widget.LowImportance

	layoutChatBtn := widget.NewButton("Chat", func() {
		ww.applyLayoutPreset("chat")
	})
	layoutChatBtn.Importance = widget.LowImportance

	layoutSplitBtn := widget.NewButton("Dividido", func() {
		ww.applyLayoutPreset("split")
	})
	layoutSplitBtn.Importance = widget.LowImportance

	layoutCodeBtn := widget.NewButton("Código", func() {
		ww.applyLayoutPreset("code")
	})
	layoutCodeBtn.Importance = widget.LowImportance

	ww.topBarBg = canvas.NewRectangle(uitheme.Surface)
	topBar := container.NewStack(
		ww.topBarBg,
		container.NewPadded(container.NewHBox(
			toggleLeftBtn,
			brandLogo,
			ww.brandTxt,
			projBadge,
			ww.exitFocusBtn,
			openExtBtn,
			layout.NewSpacer(),
			layoutChatBtn,
			layoutSplitBtn,
			layoutCodeBtn,
			layout.NewSpacer(),
			ww.statusTxt,
			settingsBtn,
			toggleRightBtn,
		)),
	)

	mainContent := container.NewBorder(topBar, nil, nil, nil, ww.mainSplit)
	ww.splashOverlay, ww.splashBar = buildSplashOverlay()
	ww.win.SetContent(container.NewStack(mainContent, ww.splashOverlay))
	ww.resetStatusBadge()
}

func buildSplashOverlay() (fyne.CanvasObject, *widget.ProgressBarInfinite) {
	bg := canvas.NewRectangle(uitheme.Bg)

	logo := canvas.NewImageFromResource(uiassets.AppIcon)
	logo.FillMode = canvas.ImageFillContain
	logo.SetMinSize(fyne.NewSize(76, 76))

	title := canvas.NewText("Go Agents Go!", uitheme.Text)
	title.TextSize = 20
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Alignment = fyne.TextAlignCenter

	sub := canvas.NewText("Carregando workspace...", uitheme.Muted)
	sub.TextSize = 12
	sub.Alignment = fyne.TextAlignCenter

	bar := widget.NewProgressBarInfinite()
	barWrap := container.NewGridWrap(fyne.NewSize(200, bar.MinSize().Height), bar)

	gap := canvas.NewRectangle(color.Transparent)
	gap.SetMinSize(fyne.NewSize(1, 8))

	centerBox := container.NewVBox(
		container.NewCenter(logo),
		gap,
		title,
		sub,
		container.NewCenter(barWrap),
	)

	return container.NewStack(bg, container.NewCenter(centerBox)), bar
}

func makeBadge(bg color.Color, content fyne.CanvasObject) fyne.CanvasObject {
	rect := canvas.NewRectangle(bg)
	rect.CornerRadius = 8
	rect.StrokeColor = uitheme.Border
	rect.StrokeWidth = 1
	return container.NewStack(rect, container.NewPadded(content))
}

// flexiblePaneLayout caps the reported minimum width of a split pane so the user
// can freely resize panels wider or narrower without Fyne's HSplit clamping early.
type flexiblePaneLayout struct {
	minWidth float32
}

func (l *flexiblePaneLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var minH float32
	for _, o := range objects {
		if h := o.MinSize().Height; h > minH {
			minH = h
		}
	}
	return fyne.NewSize(l.minWidth, minH)
}

func (l *flexiblePaneLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(size)
	}
}

func wrapMinWidth(minW float32, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.New(&flexiblePaneLayout{minWidth: minW}, obj)
}

func (ww *workspaceWindow) activeContext() (*store.Project, *store.Chat) {
	if ww.isDedicated {
		p := ww.app.store.FindProject(ww.isolatedProjID)
		if p == nil {
			return nil, nil
		}
		if c := ww.app.store.FindChat(p.ID, ww.localChatID); c != nil {
			return p, c
		}
		if len(p.Chats) > 0 {
			ww.localChatID = p.Chats[0].ID
			return p, p.Chats[0]
		}
		return p, nil
	}
	return ww.app.store.Active()
}

func (ww *workspaceWindow) focusedProjectID() string {
	if ww.isDedicated {
		return ww.isolatedProjID
	}
	return ww.app.store.Data.Prefs.FocusedProjectID
}

func (ww *workspaceWindow) refreshThemeAndStatus() {
	ww.topBarBg.FillColor = uitheme.Surface
	ww.topBarBg.Refresh()
	if ww.projBadgeBg != nil {
		ww.projBadgeBg.FillColor = uitheme.Card
		ww.projBadgeBg.StrokeColor = uitheme.Border
		ww.projBadgeBg.Refresh()
	}
	if ww.brandTxt != nil {
		ww.brandTxt.Color = uitheme.Text
		ww.brandTxt.Refresh()
	}
	ww.projBadgeTxt.Color = uitheme.Cyan
	ww.projBadgeTxt.Refresh()
	ww.sidebar.RefreshTheme()
	ww.chat.RefreshTheme()
	ww.inspector.RefreshTheme()
	ww.syncAllViews()
}

func (ww *workspaceWindow) activeProvider() agent.Provider {
	_, ch := ww.activeContext()
	id := agent.ProviderID(ww.app.store.Data.Prefs.DefaultProvider)
	if ch != nil {
		id = agent.ProviderID(ch.EffectiveProvider())
	}
	return ww.app.providers.Resolve(id)
}

func (ww *workspaceWindow) openSettings(focusProvider agent.ProviderID) {
	settings.Show(ww.win, ww.app.store, ww.app.vault, ww.app.providers, focusProvider,
		func() {
			ww.app.applyTheme()
		},
		func() {
			ww.refreshActiveProviderAndStatus()
		},
	)
}

func (ww *workspaceWindow) refreshActiveProviderAndStatus() {
	_, ch := ww.activeContext()
	if prov := ww.activeProvider(); prov != nil {
		selModel := ww.app.store.Data.Prefs.ProviderPrefs(string(prov.ID())).DefaultModel
		if ch != nil && ch.Model != "" {
			selModel = ch.Model
		}
		ww.chat.SetActiveProvider(prov.Meta(), selModel)
	}
	ww.chat.SetPlaywrightEnabled(ww.app.store.Data.Prefs.PlaywrightEnabled)
	ww.resetStatusBadge()
}

// renderSidebarOnly rebuilds only the sidebar tree without touching the chat timeline
// or spawning git/filesystem refreshes — keeps expanding/collapsing folders instantaneous.
func (ww *workspaceWindow) renderSidebarOnly() {
	proj, ch := ww.activeContext()
	activeProjID, activeChatID := "", ""
	if proj != nil {
		activeProjID = proj.ID
	}
	if ch != nil {
		activeChatID = ch.ID
	}
	focusedID := ww.focusedProjectID()
	if !ww.isDedicated && focusedID != "" {
		ww.exitFocusBtn.Show()
	} else {
		ww.exitFocusBtn.Hide()
	}
	ww.sidebar.RenderTree(ww.app.store.Data.Groups, ww.app.store.Data.Projects, activeProjID, activeChatID, focusedID, ww.isDedicated)
}

func (ww *workspaceWindow) syncAllViews() {
	proj, ch := ww.activeContext()
	ww.renderSidebarOnly()

	if prov := ww.activeProvider(); prov != nil {
		selModel := ww.app.store.Data.Prefs.ProviderPrefs(string(prov.ID())).DefaultModel
		if ch != nil && ch.Model != "" {
			selModel = ch.Model
		}
		ww.chat.SetActiveProvider(prov.Meta(), selModel)
	}

	ww.chat.RenderChat(proj, ch)
	ww.resetStatusBadge()
	ww.updateSessionMetrics(ch)

	projID := ""
	if proj != nil {
		projID = proj.ID
	}
	if projID != ww.lastWorkspaceProjID || projID == "" {
		ww.lastWorkspaceProjID = projID
		ww.refreshWorkspaceAsync()
	}
}

func (ww *workspaceWindow) updateSessionMetrics(ch *store.Chat) {
	if ch == nil {
		ww.inspector.SetMetrics(0, 0, 0, 0, 0)
		return
	}
	var tools, inTok, outTok int
	var cost float64
	var dur int64
	for _, m := range ch.Messages {
		tools += len(m.ToolCalls)
		inTok += m.TokensIn
		outTok += m.TokensOut
		cost += m.CostUSD
		dur += m.DurationMs
	}
	ww.inspector.SetMetrics(tools, inTok, outTok, cost, dur)
}

func (ww *workspaceWindow) refreshWorkspaceAsync() {
	gen := ww.wsGen.Add(1)
	proj, _ := ww.activeContext()
	if proj == nil {
		ww.projBadgeTxt.Text = "Sem projeto"
		ww.projBadgeTxt.Color = uitheme.Cyan
		ww.projBadgeTxt.Refresh()
		ww.inspector.SetFiles(nil)
		ww.inspector.SetDiff(nil, 0)
		return
	}

	if proj.IsRemote() {
		p := proj
		ww.projBadgeTxt.Text = fmt.Sprintf("SSH  •  %s (conectando...)", p.Name)
		ww.projBadgeTxt.Color = uitheme.Amber
		ww.projBadgeTxt.Refresh()

		go func() {
			cli := ww.app.remoteMgr.Get(p)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			if err := cli.Connect(ctx); err != nil {
				if ww.wsGen.Load() != gen {
					return
				}
				fyne.Do(func() {
					if ww.wsGen.Load() != gen {
						return
					}
					ww.projBadgeTxt.Text = fmt.Sprintf("SSH !  %s (desconectado)", p.Name)
					ww.projBadgeTxt.Color = uitheme.Amber
					ww.projBadgeTxt.Refresh()
					ww.inspector.AppendLog(fmt.Sprintf("ERR SSH (%s): %v", p.SSH.Host, err))
					ww.inspector.SetFiles(nil)
					ww.inspector.SetDiff(nil, 0)
				})
				return
			}

			branch := cli.GitBranch(ctx)
			files, listErr := cli.ListFiles(ctx, 300)
			diffLines, diffFiles := cli.GitDiff(ctx)
			if ww.wsGen.Load() != gen {
				return
			}

			fyne.Do(func() {
				if ww.wsGen.Load() != gen {
					return
				}
				if branch != "" {
					ww.projBadgeTxt.Text = fmt.Sprintf("SSH ●  %s  •  %s", p.Name, branch)
				} else {
					ww.projBadgeTxt.Text = fmt.Sprintf("SSH ●  %s  •  %s", p.Name, p.SSH.Host)
				}
				ww.projBadgeTxt.Color = uitheme.Green
				ww.projBadgeTxt.Refresh()
				if listErr != nil {
					ww.inspector.AppendLog(fmt.Sprintf("ERR SFTP listar arquivos (%s): %v", p.Name, listErr))
				}
				ww.inspector.SetFiles(files)
				ww.inspector.SetDiff(diffLines, diffFiles)
			})
		}()
		return
	}

	dir := proj.Path
	name := proj.Name
	go func() {
		branch := workspace.GitBranch(dir)
		files := workspace.ListFiles(dir, 300)
		diffLines, diffFiles := workspace.GitDiff(dir)
		if ww.wsGen.Load() != gen {
			return
		}

		fyne.Do(func() {
			if ww.wsGen.Load() != gen {
				return
			}
			if branch != "" {
				ww.projBadgeTxt.Text = fmt.Sprintf("%s  •  %s", name, branch)
			} else {
				ww.projBadgeTxt.Text = name
			}
			ww.projBadgeTxt.Color = uitheme.Cyan
			ww.projBadgeTxt.Refresh()
			ww.inspector.SetFiles(files)
			ww.inspector.SetDiff(diffLines, diffFiles)
		})
	}()
}

func showFormModal(win fyne.Window, title, confirm, cancel string, items []*widget.FormItem, onConfirm func(bool)) {
	d := dialog.NewForm(title, confirm, cancel, items, onConfirm, win)
	d.Resize(fyne.NewSize(460, 200))
	d.Show()
}

// --- Group / Project / Chat Actions ---

func (ww *workspaceWindow) promptAddGroup() {
	entry := widget.NewEntry()
	entry.SetPlaceHolder("Ex: Cliente X, Pessoal, Infra...")
	showFormModal(ww.win, "Novo Grupo de Projetos", "Criar", "Cancelar", []*widget.FormItem{
		widget.NewFormItem("Nome do Grupo", entry),
	}, func(ok bool) {
		if !ok || strings.TrimSpace(entry.Text) == "" {
			return
		}
		ww.app.store.AddGroup(entry.Text)
		_ = ww.app.store.Save()
		ww.renderSidebarOnly()
	})
}

func (ww *workspaceWindow) promptRenameGroup(groupID string) {
	var cur string
	for _, g := range ww.app.store.Data.Groups {
		if g.ID == groupID {
			cur = g.Name
			break
		}
	}
	entry := widget.NewEntry()
	entry.SetText(cur)
	showFormModal(ww.win, "Renomear Grupo", "Salvar", "Cancelar", []*widget.FormItem{
		widget.NewFormItem("Nome", entry),
	}, func(ok bool) {
		if !ok {
			return
		}
		ww.app.store.RenameGroup(groupID, entry.Text)
		_ = ww.app.store.Save()
		ww.renderSidebarOnly()
	})
}

func (ww *workspaceWindow) deleteGroup(groupID string) {
	dialog.ShowConfirm("Excluir grupo?", "Os projetos dentro dele serão movidos para \"Sem grupo\" e nenhum arquivo será apagado.", func(ok bool) {
		if !ok {
			return
		}
		ww.app.store.DeleteGroup(groupID)
		_ = ww.app.store.Save()
		ww.renderSidebarOnly()
	}, ww.win)
}

func (ww *workspaceWindow) toggleGroup(groupID string) {
	ww.app.store.ToggleGroup(groupID)
	_ = ww.app.store.Save()
	ww.renderSidebarOnly()
}

func (ww *workspaceWindow) openFolderPicker(groupID string) {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil || uri == nil {
			return
		}
		path := uri.Path()
		if _, statErr := os.Stat(path); statErr != nil {
			return
		}
		p := ww.app.store.AddProject(path, groupID)
		_ = ww.app.store.Save()
		ww.inspector.AppendLog(fmt.Sprintf("OK projeto adicionado: %s (%s)", p.Name, p.Path))
		ww.syncAllViews()
		ww.syncProjectSessions(p.ID)
	}, ww.win)
	d.Resize(fyne.NewSize(820, 560))
	d.Show()
}

func (ww *workspaceWindow) promptAddSSHProject(groupID string) {
	showSSHProjectDialog(ww.win, ww.app.remoteMgr, ww.app.vault, nil, func(name string, cfg store.SSHConfig, secret string, secretChanged bool) {
		p := ww.app.store.AddSSHProject(name, groupID, cfg)
		if secretChanged && ww.app.vault != nil {
			if err := ww.app.vault.SetSecret(secrets.SSHPasswordKey(p.ID), secret); err != nil {
				ww.inspector.AppendLog(fmt.Sprintf("ERR salvar segredo SSH no cofre: %v", err))
			}
		}
		_ = ww.app.store.Save()
		ww.inspector.AppendLog(fmt.Sprintf("OK projeto remoto SSH adicionado: %s (%s)", p.Name, p.DisplayLocation()))
		ww.syncAllViews()
	})
}

func (ww *workspaceWindow) promptEditSSHProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil || !p.IsRemote() {
		return
	}
	showSSHProjectDialog(ww.win, ww.app.remoteMgr, ww.app.vault, p, func(name string, cfg store.SSHConfig, secret string, secretChanged bool) {
		ww.app.store.UpdateSSHProject(projID, name, cfg)
		if secretChanged && ww.app.vault != nil {
			if err := ww.app.vault.SetSecret(secrets.SSHPasswordKey(projID), secret); err != nil {
				ww.inspector.AppendLog(fmt.Sprintf("ERR salvar segredo SSH no cofre: %v", err))
			}
		}
		ww.app.remoteMgr.Invalidate(projID)
		_ = ww.app.store.Save()
		ww.inspector.AppendLog(fmt.Sprintf("OK configuração SSH atualizada: %s", p.DisplayLocation()))
		ww.syncAllViews()
	})
}

func (ww *workspaceWindow) disconnectSSHProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil || !p.IsRemote() {
		return
	}
	ww.app.remoteMgr.Invalidate(projID)
	ww.inspector.AppendLog(fmt.Sprintf("OK desconectado de %s", p.DisplayLocation()))
	if cur, _ := ww.activeContext(); cur != nil && cur.ID == projID {
		ww.projBadgeTxt.Text = fmt.Sprintf("SSH ○  %s (desconectado)", p.Name)
		ww.projBadgeTxt.Color = uitheme.Muted
		ww.projBadgeTxt.Refresh()
	}
}

func (ww *workspaceWindow) syncProjectSessions(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	dir := p.Path
	name := p.Name
	go func() {
		imported, err := claudecode.LoadProjectSessions(dir, 25)
		if err != nil {
			fyne.Do(func() {
				ww.inspector.AppendLog(fmt.Sprintf("ERR importar sessões de %s: %v", name, err))
			})
			return
		}
		added := ww.app.store.MergeImportedChats(projID, imported)
		_ = ww.app.store.Save()
		fyne.Do(func() {
			if added > 0 {
				ww.inspector.AppendLog(fmt.Sprintf("OK %d sessão(ões) importada(s) do Claude Code/VS Code em %s.", added, name))
			} else if len(imported) > 0 {
				ww.inspector.AppendLog(fmt.Sprintf("OK sessões de %s já estão sincronizadas (%d).", name, len(imported)))
			} else {
				ww.inspector.AppendLog(fmt.Sprintf("Nenhuma sessão anterior do Claude encontrada para %s.", name))
			}
			ww.syncAllViews()
		})
	}()
}

func (ww *workspaceWindow) toggleProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	p.Expanded = !p.Expanded
	_ = ww.app.store.Save()
	ww.renderSidebarOnly()
}

func (ww *workspaceWindow) focusProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	ww.app.store.Data.Prefs.FocusedProjectID = projID
	ww.app.store.Data.ActiveProjID = projID
	if len(p.Chats) > 0 {
		ww.app.store.Data.ActiveChatID = p.Chats[0].ID
	}
	_ = ww.app.store.Save()
	ww.syncAllViews()
}

func (ww *workspaceWindow) exitFocus() {
	ww.app.store.Data.Prefs.FocusedProjectID = ""
	_ = ww.app.store.Save()
	ww.syncAllViews()
}

func (ww *workspaceWindow) openExternalEditor(projID string) {
	var p *store.Project
	if projID != "" {
		p = ww.app.store.FindProject(projID)
	} else {
		p, _ = ww.activeContext()
	}
	if p == nil {
		return
	}
	ed := ww.app.store.Data.Prefs.ExternalEditor
	if p.IsRemote() {
		if err := workspace.OpenExternalSSH(ed, p.SSH.Host, p.SSH.User, p.SSH.BasePath); err != nil {
			ww.inspector.AppendLog(fmt.Sprintf("ERR abrir Remote-SSH em %q: %v", ed, err))
			dialog.ShowError(err, ww.win)
			return
		}
		ww.inspector.AppendLog(fmt.Sprintf("OK aberto via Remote-SSH em %s: %s", ed, p.DisplayLocation()))
		return
	}
	if err := workspace.OpenExternalEditor(ed, p.Path); err != nil {
		ww.inspector.AppendLog(fmt.Sprintf("ERR abrir editor %q: %v", ed, err))
		dialog.ShowError(err, ww.win)
		return
	}
	ww.inspector.AppendLog(fmt.Sprintf("OK aberto em %s: %s", ed, p.Path))
}

func (ww *workspaceWindow) promptRenameProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	entry := widget.NewEntry()
	entry.SetText(p.Name)
	showFormModal(ww.win, "Renomear Projeto", "Salvar", "Cancelar", []*widget.FormItem{
		widget.NewFormItem("Nome amigável", entry),
	}, func(ok bool) {
		if !ok {
			return
		}
		ww.app.store.RenameProject(projID, entry.Text)
		_ = ww.app.store.Save()
		ww.syncAllViews()
	})
}

func (ww *workspaceWindow) promptMoveProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	labels := []string{"Sem grupo"}
	idByLabel := map[string]string{"Sem grupo": ""}
	selected := "Sem grupo"
	for _, g := range ww.app.store.Data.Groups {
		labels = append(labels, g.Name)
		idByLabel[g.Name] = g.ID
		if g.ID == p.GroupID {
			selected = g.Name
		}
	}
	sel := widget.NewSelect(labels, nil)
	sel.SetSelected(selected)
	showFormModal(ww.win, "Mover Projeto para Grupo", "Mover", "Cancelar", []*widget.FormItem{
		widget.NewFormItem("Grupo", sel),
	}, func(ok bool) {
		if !ok {
			return
		}
		ww.app.store.MoveProjectToGroup(projID, idByLabel[sel.Selected])
		_ = ww.app.store.Save()
		ww.syncAllViews()
	})
}

func (ww *workspaceWindow) removeProject(projID string) {
	p := ww.app.store.FindProject(projID)
	if p == nil {
		return
	}
	dialog.ShowConfirm("Remover projeto da lista?", fmt.Sprintf("Remover %q da barra lateral? Os arquivos no disco/servidor não serão alterados.", p.Name), func(ok bool) {
		if !ok {
			return
		}
		if p.IsRemote() {
			ww.app.remoteMgr.Invalidate(projID)
			if ww.app.vault != nil {
				_ = ww.app.vault.DeleteSecret(secrets.SSHPasswordKey(projID))
			}
		}
		ww.app.store.RemoveProject(projID)
		_ = ww.app.store.Save()
		ww.syncAllViews()
	}, ww.win)
}

func (ww *workspaceWindow) createNewChat(projID string) {
	ww.createNewChatWithProvider(projID, ww.app.store.Data.Prefs.DefaultProvider)
}

func (ww *workspaceWindow) createNewChatWithProvider(projID, providerID string) {
	c := ww.app.store.NewChatWithProvider(projID, "Novo chat", providerID)
	if ww.isDedicated && c != nil {
		ww.localChatID = c.ID
	}
	_ = ww.app.store.Save()
	ww.syncAllViews()
	ww.warnIfProviderNotReady(agent.ProviderID(providerID))
}

func (ww *workspaceWindow) warnIfProviderNotReady(id agent.ProviderID) {
	prov := ww.app.providers.Resolve(id)
	if prov == nil {
		return
	}
	go func() {
		_, ok := prov.Available()
		var auth agent.AuthKind
		if ok {
			auth = prov.AuthStatus()
		}
		if ok && auth != agent.AuthNone {
			return
		}
		meta := prov.Meta()
		reason := fmt.Sprintf("O CLI do %s ainda não está instalado neste PC.", meta.Name)
		if ok {
			reason = fmt.Sprintf("O %s está instalado, mas ainda não foi autenticado.", meta.Name)
		}
		fyne.Do(func() {
			dialog.ShowConfirm(
				"Configurar "+meta.Name,
				reason+"\n\nDeseja abrir Configurações agora para instalar/conectar em 1 clique?",
				func(yes bool) {
					if yes {
						ww.openSettings(meta.ID)
					}
				},
				ww.win,
			)
		})
	}()
}

func (ww *workspaceWindow) selectChatProvider(providerID agent.ProviderID) {
	_, ch := ww.activeContext()
	if ch == nil {
		return
	}
	ch.Provider = string(providerID)
	ch.SessionID = ""
	ch.Model = ww.app.store.Data.Prefs.ProviderPrefs(string(providerID)).DefaultModel
	_ = ww.app.store.Save()
	ww.syncAllViews()
	ww.warnIfProviderNotReady(providerID)
}

func (ww *workspaceWindow) handoffChatToProvider(targetID agent.ProviderID) {
	proj, ch := ww.activeContext()
	if proj == nil || ch == nil {
		return
	}
	fromName := uitheme.ProviderDisplayName(ch.EffectiveProvider())
	toName := uitheme.ProviderDisplayName(string(targetID))

	dialog.ShowConfirm(
		"Continuar em "+toName+"?",
		fmt.Sprintf("Este chat já tem histórico com %s.\n\nDeseja criar um novo chat com %s levando um resumo do contexto atual?", fromName, toName),
		func(ok bool) {
			if !ok {
				ww.syncAllViews()
				return
			}
			summary := buildHandoffSummary(fromName, ch)
			newTitle := fmt.Sprintf("%s (via %s)", ch.Title, uitheme.ProviderShortBadge(ch.EffectiveProvider()))
			nc := ww.app.store.NewChatWithProvider(proj.ID, newTitle, string(targetID))
			if ww.isDedicated && nc != nil {
				ww.localChatID = nc.ID
			}
			_ = ww.app.store.Save()
			ww.syncAllViews()
			ww.chat.SetPromptText(summary)
			ww.inspector.AppendLog(fmt.Sprintf("OK handoff preparado: %s -> %s", fromName, toName))
			ww.warnIfProviderNotReady(targetID)
		},
		ww.win,
	)
}

func buildHandoffSummary(fromName string, ch *store.Chat) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Continuando tarefa iniciada no %s (chat: %q).\nResumo das últimas mensagens:\n\n", fromName, ch.Title))
	start := 0
	if len(ch.Messages) > 6 {
		start = len(ch.Messages) - 6
	}
	for _, m := range ch.Messages[start:] {
		role := "Usuário"
		if m.Role != "user" {
			role = fromName
		}
		txt := strings.TrimSpace(m.Text)
		if len(txt) > 600 {
			txt = txt[:600] + "…"
		}
		if txt == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("**%s:** %s\n\n", role, txt))
	}
	b.WriteString("Com base nesse contexto, continue daqui: ")
	return b.String()
}

func (ww *workspaceWindow) selectChat(projID, chatID string) {
	if ww.isDedicated {
		ww.localChatID = chatID
	} else {
		ww.app.store.Data.ActiveProjID = projID
		ww.app.store.Data.ActiveChatID = chatID
		_ = ww.app.store.Save()
	}
	ww.syncAllViews()
}

func (ww *workspaceWindow) promptRenameChat(projID, chatID string) {
	c := ww.app.store.FindChat(projID, chatID)
	if c == nil {
		return
	}
	entry := widget.NewEntry()
	entry.SetText(c.Title)
	showFormModal(ww.win, "Renomear Chat", "Salvar", "Cancelar", []*widget.FormItem{
		widget.NewFormItem("Título", entry),
	}, func(ok bool) {
		if !ok {
			return
		}
		ww.app.store.RenameChat(projID, chatID, entry.Text)
		_ = ww.app.store.Save()
		ww.renderSidebarOnly()
	})
}

func (ww *workspaceWindow) deleteChat(projID, chatID string) {
	ww.app.store.DeleteChat(projID, chatID)
	_ = ww.app.store.Save()
	ww.syncAllViews()
}

func (ww *workspaceWindow) applyLayoutPreset(mode string) {
	prefs := &ww.app.store.Data.Prefs
	switch mode {
	case "chat":
		ww.sidebarVisible = true
		ww.inspectorVisible = false
		ww.mainSplit.Leading.Show()
		ww.mainSplit.Offset = 0.20
		ww.centerRight.Trailing.Hide()
		ww.centerRight.Offset = 1.0
	case "code":
		ww.sidebarVisible = false
		ww.inspectorVisible = true
		ww.mainSplit.Leading.Hide()
		ww.mainSplit.Offset = 0.0
		ww.centerRight.Trailing.Show()
		ww.centerRight.Offset = 0.36
	default: // "split"
		ww.sidebarVisible = true
		ww.inspectorVisible = true
		ww.mainSplit.Leading.Show()
		ww.mainSplit.Offset = 0.19
		ww.centerRight.Trailing.Show()
		ww.centerRight.Offset = 0.52
	}
	prefs.SidebarVisible = ww.sidebarVisible
	prefs.InspectorVisible = ww.inspectorVisible
	if ww.sidebarVisible && ww.mainSplit.Offset > 0.05 {
		prefs.MainSplitOffset = ww.mainSplit.Offset
	}
	if ww.inspectorVisible && ww.centerRight.Offset < 0.95 {
		prefs.RightSplitOffset = ww.centerRight.Offset
	}
	_ = ww.app.store.Save()
	ww.mainSplit.Refresh()
	ww.centerRight.Refresh()
}

func (ww *workspaceWindow) openFileFromChat(relPath string) {
	if !ww.inspectorVisible || ww.centerRight.Offset > 0.55 {
		ww.applyLayoutPreset("code")
	}
	ww.openFilePreview(relPath)
}

func (ww *workspaceWindow) openFilePreview(relPath string) {
	proj, _ := ww.activeContext()
	if proj == nil {
		return
	}
	if proj.IsRemote() {
		p := proj
		go func() {
			cli := ww.app.remoteMgr.Get(p)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			content, _, err := cli.ReadFile(ctx, relPath)
			if err != nil {
				content = fmt.Sprintf("Erro ao ler arquivo remoto via SFTP: %v", err)
			}
			fyne.Do(func() {
				ww.inspector.SetFile(relPath, content)
			})
		}()
		return
	}
	dir := proj.Path
	go func() {
		content, err := workspace.ReadFile(dir, relPath)
		if err != nil {
			content = fmt.Sprintf("Erro ao ler arquivo: %v", err)
		}
		fyne.Do(func() {
			ww.inspector.SetFile(relPath, content)
		})
	}()
}

func (ww *workspaceWindow) saveEditorFile(relPath, content string) error {
	proj, _ := ww.activeContext()
	if proj == nil {
		return fmt.Errorf("nenhum projeto ativo")
	}
	if proj.IsRemote() {
		cli := ww.app.remoteMgr.Get(proj)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, err := cli.WriteFile(ctx, relPath, content, remote.WriteOptions{})
		if err != nil {
			if errors.Is(err, remote.ErrConflict) || errors.Is(err, remote.ErrOutsideWriteScope) {
				title := "Confirmar gravação remota"
				if errors.Is(err, remote.ErrConflict) {
					title = "Conflito detectado no servidor"
				}
				dialog.ShowConfirm(title, err.Error()+"\n\nDeseja gravar mesmo assim?", func(ok bool) {
					if !ok {
						return
					}
					go func() {
						ctx2, cancel2 := context.WithTimeout(context.Background(), 20*time.Second)
						defer cancel2()
						_, err2 := cli.WriteFile(ctx2, relPath, content, remote.WriteOptions{
							ForceConflict:     true,
							ForceOutsideScope: true,
						})
						fyne.Do(func() {
							if err2 != nil {
								dialog.ShowError(err2, ww.win)
								ww.inspector.AppendLog(fmt.Sprintf("ERR SFTP salvar %s: %v", relPath, err2))
								return
							}
							ww.inspector.SetFile(relPath, content)
							ww.inspector.AppendLog(fmt.Sprintf("OK salvo via SFTP (forçado): %s", relPath))
							ww.refreshWorkspaceAsync()
						})
					}()
				}, ww.win)
			}
			return err
		}
		ww.inspector.AppendLog(fmt.Sprintf("OK salvo via SFTP: %s", relPath))
		ww.refreshWorkspaceAsync()
		return nil
	}
	if err := workspace.WriteFile(proj.Path, relPath, content); err != nil {
		return err
	}
	ww.refreshWorkspaceAsync()
	return nil
}

// --- Claude Code Execution & Streaming ---

func (ww *workspaceWindow) stopCurrentTurn() {
	ww.mu.Lock()
	cancel := ww.cancelTurn
	ww.cancelTurn = nil
	ww.mu.Unlock()
	if cancel != nil {
		cancel()
		ww.inspector.AppendLog("ERR execução cancelada (árvore de processos encerrada).")
	}
}

func (ww *workspaceWindow) isStreaming() bool {
	ww.mu.Lock()
	defer ww.mu.Unlock()
	return ww.cancelTurn != nil
}

func (ww *workspaceWindow) approveToolsAndContinue(tools []string, always bool) {
	_, ch := ww.activeContext()
	if ch == nil || len(tools) == 0 {
		return
	}
	ch.AllowedTools = store.MergeAllowedTools(ch.AllowedTools, tools)
	if always {
		provID := ch.EffectiveProvider()
		pcfg := ww.app.store.Data.Prefs.ProviderPrefs(provID)
		pcfg.AllowedTools = store.MergeAllowedTools(pcfg.AllowedTools, tools)
		ww.app.store.Data.Prefs.SetProviderPrefs(provID, pcfg)
	}
	_ = ww.app.store.Save()

	scope := "neste chat"
	if always {
		scope = "sempre"
	}
	ww.inspector.AppendLog(fmt.Sprintf("OK permissão concedida (%s): %s", scope, strings.Join(tools, ", ")))

	mode := ww.chat.CurrentMode()
	if mode == "" && ch.Mode != "" {
		mode = ch.Mode
	}
	model := ww.chat.CurrentModel()
	if model == "" && ch.Model != "" {
		model = ch.Model
	}
	continuePrompt := fmt.Sprintf("Permissão concedida para %s. Pode continuar e concluir a tarefa anterior.", strings.Join(tools, ", "))
	ww.sendPrompt(continuePrompt, mode, model, nil)
}

func (ww *workspaceWindow) sendPrompt(prompt, mode, model string, images []string) {
	proj, ch := ww.activeContext()
	if proj == nil || ch == nil {
		return
	}

	if len(ch.Messages) == 0 || ch.Title == "Novo chat" {
		title := strings.TrimSpace(strings.ReplaceAll(prompt, "\n", " "))
		if len(title) > 34 {
			title = title[:34] + "…"
		}
		ch.Title = title
	}
	ch.Mode = mode
	ch.Model = model
	ch.UpdatedAt = time.Now()
	ch.Messages = append(ch.Messages, store.Message{
		ID:        fmt.Sprintf("u-%d", time.Now().UnixNano()),
		Role:      "user",
		Text:      prompt,
		Images:    images,
		CreatedAt: time.Now(),
	})
	_ = ww.app.store.Save()

	ww.sidebar.RenderTree(ww.app.store.Data.Groups, ww.app.store.Data.Projects, proj.ID, ch.ID, ww.focusedProjectID(), ww.isDedicated)
	ww.chat.BeginLiveTurn(prompt, images)
	ww.chat.SetStreaming(true)
	ww.statusTxt.Text = "● Streaming..."
	ww.statusTxt.Color = uitheme.Amber
	ww.statusTxt.Refresh()

	// Build final CLI prompt including attached file/image paths so Claude Code reads them.
	cliPrompt := prompt
	if len(images) > 0 {
		var attRefs strings.Builder
		attRefs.WriteString("Arquivos/imagens anexados pelo usuário (leia e analise com a ferramenta Read antes de responder):\n")
		for _, att := range images {
			attRefs.WriteString("- " + att + "\n")
		}
		attRefs.WriteString("\n")
		cliPrompt = attRefs.String() + prompt
	}

	ctx, cancel := context.WithCancel(context.Background())
	ww.mu.Lock()
	ww.cancelTurn = cancel
	ww.mu.Unlock()

	prov := ww.activeProvider()
	if prov == nil {
		return
	}
	provMeta := prov.Meta()

	pwEnabled := ww.app.store.Data.Prefs.PlaywrightEnabled
	pwHeadless := ww.app.store.Data.Prefs.PlaywrightHeadless

	allowedTools := store.MergeAllowedTools(ww.app.store.Data.Prefs.ProviderPrefs(string(prov.ID())).AllowedTools, ch.AllowedTools)
	if proj.IsRemote() && provMeta.SupportsAllowedTools {
		allowedTools = store.MergeAllowedTools(allowedTools, mcpbridge.DefaultAllowedMCPTools(*proj.SSH, mode))
	}
	if pwEnabled && provMeta.SupportsAllowedTools {
		allowedTools = store.MergeAllowedTools(allowedTools, []string{"mcp__playwright__*"})
	}
	var extraDirs []string
	if len(images) > 0 {
		for _, imgPath := range images {
			if d := filepath.Dir(imgPath); d != "" && d != "." {
				extraDirs = append(extraDirs, d)
			}
		}
		if provMeta.SupportsAllowedTools {
			allowedTools = store.MergeAllowedTools(allowedTools, []string{"Read"})
		}
	}
	ww.inspector.AppendLog(fmt.Sprintf("$ %s %q (proj=%s, mode=%s, tools=%d, imgs=%d, browser=%v)", prov.ID(), prompt, proj.Name, mode, len(allowedTools), len(images), pwEnabled))

	go func() {
		defer func() {
			cancel()
			ww.mu.Lock()
			ww.cancelTurn = nil
			ww.mu.Unlock()
		}()

		sendOpts := agent.SendOptions{
			WorkDir:            proj.Path,
			SessionID:          ch.SessionID,
			Model:              model,
			Mode:               mode,
			AllowedTools:       allowedTools,
			ExtraDirs:          extraDirs,
			PlaywrightEnabled:  pwEnabled,
			PlaywrightHeadless: pwHeadless,
		}

		var mcpSrv *mcpbridge.Server
		if proj.IsRemote() {
			cli := ww.app.remoteMgr.Get(proj)
			var mcpErr error
			mcpSrv, mcpErr = mcpbridge.Start(cli)
			if mcpErr != nil {
				errText := fmt.Sprintf("**Erro ao iniciar ponte MCP SSH/SFTP:**\n\n%s", mcpErr.Error())
				ch.Messages = append(ch.Messages, store.Message{
					ID:        fmt.Sprintf("a-%d", time.Now().UnixNano()),
					Role:      "assistant",
					Text:      errText,
					CreatedAt: time.Now(),
				})
				_ = ww.app.store.Save()
				fyne.Do(func() {
					ww.chat.UpdateLiveText(errText)
					ww.chat.SetStreaming(false)
					ww.inspector.AppendLog("ERR " + mcpErr.Error())
					ww.resetStatusBadge()
				})
				return
			}
			defer mcpSrv.Close()

			// Agent runs 100% locally (never chdir into a remote path).
			sendOpts.WorkDir = ""
			sendOpts.MCPServerName = mcpbridge.ServerName
			sendOpts.MCPURL = mcpSrv.URL()
			sendOpts.MCPToken = mcpSrv.Token()
			sendOpts.AppendSystemPrompt = mcpbridge.BuildRemoteSystemPrompt(*proj.SSH)

			loc := proj.DisplayLocation()
			fyne.Do(func() {
				ww.inspector.AppendLog(fmt.Sprintf("SSH ponte MCP local ativa para %s (%s)", prov.Name(), loc))
			})
		}

		if mcpSrv != nil || pwEnabled {
			cfgPath, cleanupCfg, cfgErr := mcpbridge.WriteCombinedConfig(mcpSrv, pwEnabled, pwHeadless)
			if cfgErr != nil {
				errText := fmt.Sprintf("**Erro ao gerar config MCP temporária:**\n\n%s", cfgErr.Error())
				ch.Messages = append(ch.Messages, store.Message{
					ID:        fmt.Sprintf("a-%d", time.Now().UnixNano()),
					Role:      "assistant",
					Text:      errText,
					CreatedAt: time.Now(),
				})
				_ = ww.app.store.Save()
				fyne.Do(func() {
					ww.chat.UpdateLiveText(errText)
					ww.chat.SetStreaming(false)
					ww.inspector.AppendLog("ERR " + cfgErr.Error())
					ww.resetStatusBadge()
				})
				return
			}
			defer cleanupCfg()
			sendOpts.MCPConfigPath = cfgPath
			if pwEnabled {
				fyne.Do(func() {
					ww.inspector.AppendLog("MCP Playwright (navegador) ativo para este turno")
				})
			}
		}

		evCh, err := prov.Send(ctx, cliPrompt, sendOpts)
		if err != nil {
			errText := fmt.Sprintf("**Erro ao executar %s:**\n\n%s", prov.Name(), err.Error())
			ch.Messages = append(ch.Messages, store.Message{
				ID:        fmt.Sprintf("a-%d", time.Now().UnixNano()),
				Role:      "assistant",
				Text:      errText,
				CreatedAt: time.Now(),
			})
			_ = ww.app.store.Save()
			fyne.Do(func() {
				ww.chat.UpdateLiveText(errText)
				ww.chat.SetStreaming(false)
				ww.inspector.AppendLog("ERR " + err.Error())
				ww.resetStatusBadge()
			})
			return
		}

		assistantMsg := store.Message{
			ID:        fmt.Sprintf("a-%d", time.Now().UnixNano()),
			Role:      "assistant",
			CreatedAt: time.Now(),
		}

		denialByTool := make(map[string]agent.PermissionDenial)
		var denialOrder []string
		recordDenials := func(list []agent.PermissionDenial) {
			for _, d := range list {
				name := strings.TrimSpace(d.ToolName)
				if name == "" {
					continue
				}
				if d.ToolInput == "" && d.ToolUseID != "" {
					for _, tc := range assistantMsg.ToolCalls {
						if tc.ID == d.ToolUseID && tc.Input != "" {
							d.ToolInput = tc.Input
							break
						}
					}
				}
				if existing, ok := denialByTool[name]; ok {
					if existing.ToolInput == "" && d.ToolInput != "" {
						denialByTool[name] = d
					}
					continue
				}
				denialByTool[name] = d
				denialOrder = append(denialOrder, name)
			}
		}

		for ev := range evCh {
			if ev.SessionID != "" {
				ch.SessionID = ev.SessionID
			}
			if len(ev.PermissionDenials) > 0 {
				recordDenials(ev.PermissionDenials)
			}
			switch ev.Kind {
			case agent.EventInit:
				fyne.Do(func() {
					ww.inspector.AppendLog("OK sessão conectada: " + ev.SessionID)
				})
			case agent.EventThinking:
				if assistantMsg.Thinking != "" {
					assistantMsg.Thinking += "\n"
				}
				assistantMsg.Thinking += ev.Text
				snap := assistantMsg.Thinking
				fyne.Do(func() {
					ww.chat.UpdateLiveThinking(snap)
				})
			case agent.EventToolCall:
				tc := store.ToolCallRecord{
					ID:    ev.ToolID,
					Name:  ev.ToolName,
					Input: ev.ToolInput,
				}
				assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, tc)
				fyne.Do(func() {
					ww.chat.AddLiveToolCall(tc)
					ww.inspector.AppendLog(fmt.Sprintf("TOOL %s %s", tc.Name, tc.Input))
				})
			case agent.EventToolResult:
				for i := range assistantMsg.ToolCalls {
					if assistantMsg.ToolCalls[i].ID == ev.ToolID {
						assistantMsg.ToolCalls[i].Output = ev.Text
						break
					}
				}
			case agent.EventText:
				if !ev.IsDelta && assistantMsg.Text != "" {
					assistantMsg.Text += "\n"
				}
				assistantMsg.Text += ev.Text
				snap := assistantMsg.Text
				fyne.Do(func() {
					ww.chat.UpdateLiveText(snap)
				})
			case agent.EventResult:
				assistantMsg.CostUSD = ev.CostUSD
				assistantMsg.TokensIn = ev.TokensIn
				assistantMsg.TokensOut = ev.TokensOut
				assistantMsg.DurationMs = ev.DurationMs
				if assistantMsg.Text == "" && ev.Text != "" {
					assistantMsg.Text = ev.Text
				}
				footer := fmt.Sprintf("$%.4f  •  %d in / %d out  •  %.1fs", ev.CostUSD, ev.TokensIn, ev.TokensOut, float64(ev.DurationMs)/1000.0)
				fyne.Do(func() {
					if assistantMsg.Text != "" {
						ww.chat.UpdateLiveText(assistantMsg.Text)
					}
					ww.chat.SetLiveFooter(footer)
					ww.chat.SetMeta(footer)
					ww.inspector.AppendLog("OK concluído (" + footer + ")")
				})
			case agent.EventError:
				if ev.Err != nil {
					if assistantMsg.Text != "" {
						assistantMsg.Text += "\n\n"
					}
					assistantMsg.Text += "**Erro:** " + ev.Err.Error()
					snap := assistantMsg.Text
					errStr := ev.Err.Error()
					fyne.Do(func() {
						ww.chat.UpdateLiveText(snap)
						ww.inspector.AppendLog("ERR " + errStr)
					})
				}
			}
		}

		ch.Messages = append(ch.Messages, assistantMsg)
		ch.UpdatedAt = time.Now()
		_ = ww.app.store.Save()

		var pendingDenials []agent.PermissionDenial
		for _, name := range denialOrder {
			pendingDenials = append(pendingDenials, denialByTool[name])
		}

		fyne.Do(func() {
			ww.chat.SetStreaming(false)
			curProj, curChat := ww.activeContext()
			if curChat != nil && curChat.ID == ch.ID {
				ww.chat.RenderChat(curProj, curChat)
				if len(pendingDenials) > 0 {
					ww.chat.ShowPermissionPrompt(pendingDenials)
					ww.inspector.AppendLog(fmt.Sprintf("PERM autorização solicitada: %s", strings.Join(denialOrder, ", ")))
				}
			}
			ww.resetStatusBadge()
			ww.updateSessionMetrics(curChat)
			ww.refreshWorkspaceAsync()
		})
	}()
}

func (ww *workspaceWindow) resetStatusBadge() {
	gen := ww.statusGen.Add(1)
	prov := ww.activeProvider()
	if prov == nil {
		return
	}
	name := prov.Name()
	provID := string(prov.ID())
	go func() {
		_, ok := prov.Available()
		var auth agent.AuthKind
		if ok {
			auth = prov.AuthStatus()
		}
		if ww.statusGen.Load() != gen {
			return
		}
		fyne.Do(func() {
			if ww.statusGen.Load() != gen || ww.isStreaming() {
				return
			}
			if !ok {
				ww.statusTxt.Text = fmt.Sprintf("● %s (CLI ausente)", name)
				ww.statusTxt.Color = uitheme.Amber
				ww.statusTxt.Refresh()
				return
			}
			switch auth {
			case agent.AuthAccount, agent.AuthAPIKey:
				ww.statusTxt.Text = "● " + name
				ww.statusTxt.Color = uitheme.ProviderColor(provID)
			default:
				ww.statusTxt.Text = fmt.Sprintf("● %s (Não autenticado)", name)
				ww.statusTxt.Color = uitheme.Amber
			}
			ww.statusTxt.Refresh()
		})
	}()
}
