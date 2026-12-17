package sidebar

import (
	"fmt"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/store"
	uitheme "go-agents-go/internal/ui/theme"
)

// Callbacks wires sidebar user actions back to the window controller.
type Callbacks struct {
	OnAddGroup     func()
	OnRenameGroup  func(groupID string)
	OnDeleteGroup  func(groupID string)
	OnToggleGroup    func(groupID string)
	OnAddProject     func(groupID string)
	OnAddSSHProject  func(groupID string)
	OnEditSSHProject func(projID string)
	OnDisconnectSSH  func(projID string)
	OnToggleProj     func(projID string)
	OnFocusProject func(projID string)
	OnExitFocus    func()
	OnOpenWindow   func(projID string)
	OnOpenExternal func(projID string)
	OnImportClaude func(projID string)
	OnRenameProj   func(projID string)
	OnMoveProj     func(projID string)
	OnRemoveProj          func(projID string)
	OnNewChat             func(projID string)
	OnNewChatWithProvider func(projID, providerID string)
	OnSelectChat          func(projID, chatID string)
	OnRenameChat   func(projID, chatID string)
	OnDeleteChat   func(projID, chatID string)
}

// Panel renders the hierarchical Groups -> Projects -> Chats tree (or Focused Project view).
type Panel struct {
	win         fyne.Window
	root        *fyne.Container
	bg          *canvas.Rectangle
	cb          Callbacks
	headerBox   *fyne.Container
	projectsBox *fyne.Container
}

func New(win fyne.Window, cb Callbacks) *Panel {
	p := &Panel{win: win, cb: cb}

	p.headerBox = container.NewVBox()
	p.projectsBox = container.NewVBox()

	content := container.NewBorder(
		container.NewPadded(p.headerBox),
		nil, nil, nil,
		container.NewVScroll(container.NewPadded(p.projectsBox)),
	)

	p.bg = canvas.NewRectangle(uitheme.Surface)
	p.root = container.NewStack(p.bg, content)
	return p
}

func (p *Panel) CanvasObject() fyne.CanvasObject {
	return p.root
}

func (p *Panel) RefreshTheme() {
	p.bg.FillColor = uitheme.Surface
	p.bg.Refresh()
}

// RenderTree rebuilds the sidebar in either Global Mode (Groups -> Projects -> Chats)
// or Focused Mode (single isolated project + "Todos os projetos" button).
func (p *Panel) RenderTree(groups []*store.Group, projects []*store.Project, activeProjID, activeChatID, focusedProjID string, isDedicatedWin bool) {
	p.headerBox.Objects = nil
	p.projectsBox.Objects = nil

	if focusedProjID != "" {
		if !isDedicatedWin {
			backBtn := widget.NewButtonWithIcon("Todos os projetos", uitheme.IconArrowLeft, func() {
				if p.cb.OnExitFocus != nil {
					p.cb.OnExitFocus()
				}
			})
			backBtn.Alignment = widget.ButtonAlignLeading
			backBtn.Importance = widget.LowImportance
			p.headerBox.Add(backBtn)
		} else {
			lbl := canvas.NewText("JANELA ISOLADA", uitheme.Cyan)
			lbl.TextSize = uitheme.FontSizeUI - 2
			lbl.TextStyle = fyne.TextStyle{Bold: true}
			p.headerBox.Add(lbl)
		}
		p.headerBox.Refresh()

		for _, proj := range projects {
			if proj.ID == focusedProjID {
				p.renderProjectBlock(proj, activeProjID, activeChatID, true, 0)
				break
			}
		}
		p.projectsBox.Refresh()
		return
	}

	// Global Mode Header
	hdrTxt := canvas.NewText("PROJETOS & CHATS", uitheme.Muted)
	hdrTxt.TextSize = uitheme.FontSizeUI - 2
	hdrTxt.TextStyle = fyne.TextStyle{Bold: true}

	addGrpBtn := widget.NewButtonWithIcon("Grupo", uitheme.IconGroup, func() {
		if p.cb.OnAddGroup != nil {
			p.cb.OnAddGroup()
		}
	})
	addGrpBtn.Importance = widget.LowImportance

	var addProjBtn *widget.Button
	addProjBtn = widget.NewButtonWithIcon("Projeto", uitheme.IconPlus, func() {
		m := fyne.NewMenu("",
			fyne.NewMenuItem("Projeto Local (pasta no PC)", func() {
				if p.cb.OnAddProject != nil {
					p.cb.OnAddProject("")
				}
			}),
			fyne.NewMenuItem("Projeto Remoto (SSH / SFTP)", func() {
				if p.cb.OnAddSSHProject != nil {
					p.cb.OnAddSSHProject("")
				}
			}),
		)
		showMenuAt(p.win, addProjBtn, m)
	})
	addProjBtn.Importance = widget.LowImportance

	p.headerBox.Add(container.NewVBox(
		hdrTxt,
		container.NewGridWithColumns(2, addGrpBtn, addProjBtn),
		widget.NewSeparator(),
	))
	p.headerBox.Refresh()

	if len(projects) == 0 && len(groups) == 0 {
		empty := widget.NewLabel("Nenhum projeto adicionado.\nClique em \"+ Projeto\" acima.")
		empty.Wrapping = fyne.TextWrapWord
		p.projectsBox.Add(empty)
		p.projectsBox.Refresh()
		return
	}

	// Render each Group and its Projects
	for _, g := range groups {
		grp := g
		arrow := "▸ "
		if grp.Expanded {
			arrow = "▾ "
		}
		grpBtn := widget.NewButtonWithIcon(arrow+grp.Name, uitheme.IconGroup, func() {
			if p.cb.OnToggleGroup != nil {
				p.cb.OnToggleGroup(grp.ID)
			}
		})
		grpBtn.Alignment = widget.ButtonAlignLeading
		grpBtn.Importance = widget.LowImportance

		var menuBtn *widget.Button
		menuBtn = widget.NewButtonWithIcon("", uitheme.IconMore, func() {
			m := fyne.NewMenu("",
				fyne.NewMenuItem("Adicionar projeto local neste grupo", func() {
					if p.cb.OnAddProject != nil {
						p.cb.OnAddProject(grp.ID)
					}
				}),
				fyne.NewMenuItem("Adicionar projeto remoto (SSH) neste grupo", func() {
					if p.cb.OnAddSSHProject != nil {
						p.cb.OnAddSSHProject(grp.ID)
					}
				}),
				fyne.NewMenuItem("Renomear grupo", func() {
					if p.cb.OnRenameGroup != nil {
						p.cb.OnRenameGroup(grp.ID)
					}
				}),
				fyne.NewMenuItem("Excluir grupo (mantém projetos)", func() {
					if p.cb.OnDeleteGroup != nil {
						p.cb.OnDeleteGroup(grp.ID)
					}
				}),
			)
			showMenuAt(p.win, menuBtn, m)
		})
		menuBtn.Importance = widget.LowImportance

		p.projectsBox.Add(container.NewBorder(nil, nil, nil, menuBtn, grpBtn))

		if grp.Expanded {
			count := 0
			for _, proj := range projects {
				if proj.GroupID == grp.ID {
					count++
					p.renderProjectBlock(proj, activeProjID, activeChatID, false, 12)
				}
			}
			if count == 0 {
				emptyGrp := canvas.NewText("    (vazio)", uitheme.Muted)
				emptyGrp.TextSize = uitheme.FontSizeUI - 2
				p.projectsBox.Add(emptyGrp)
			}
		}
	}

	// Render Ungrouped Projects ("Sem grupo")
	var ungrouped []*store.Project
	for _, proj := range projects {
		if proj.GroupID == "" {
			ungrouped = append(ungrouped, proj)
		}
	}
	if len(ungrouped) > 0 {
		if len(groups) > 0 {
			sepTxt := canvas.NewText("SEM GRUPO", uitheme.Muted)
			sepTxt.TextSize = uitheme.FontSizeUI - 2.5
			sepTxt.TextStyle = fyne.TextStyle{Bold: true}
			p.projectsBox.Add(container.NewPadded(sepTxt))
		}
		for _, proj := range ungrouped {
			p.renderProjectBlock(proj, activeProjID, activeChatID, false, 0)
		}
	}

	p.projectsBox.Refresh()
}

func (p *Panel) renderProjectBlock(proj *store.Project, activeProjID, activeChatID string, isFocused bool, indentPx float32) {
	pr := proj
	icon := uitheme.IconFolder
	if pr.Expanded || isFocused {
		icon = uitheme.IconFolderOpen
	}

	label := pr.Name
	if pr.IsRemote() {
		label = "[SSH] " + pr.Name
	}
	projBtn := widget.NewButtonWithIcon(label, icon, func() {
		if !isFocused && p.cb.OnToggleProj != nil {
			p.cb.OnToggleProj(pr.ID)
		}
	})
	projBtn.Alignment = widget.ButtonAlignLeading
	if pr.ID == activeProjID {
		projBtn.Importance = widget.MediumImportance
	} else {
		projBtn.Importance = widget.LowImportance
	}

	newChatBtn := widget.NewButtonWithIcon("", uitheme.IconPlus, func() {
		if p.cb.OnNewChat != nil {
			p.cb.OnNewChat(pr.ID)
		}
	})
	newChatBtn.Importance = widget.LowImportance

	var moreBtn *widget.Button
	moreBtn = widget.NewButtonWithIcon("", uitheme.IconMore, func() {
		items := []*fyne.MenuItem{}
		if !isFocused {
			items = append(items, fyne.NewMenuItem("Focar neste projeto", func() {
				if p.cb.OnFocusProject != nil {
					p.cb.OnFocusProject(pr.ID)
				}
			}))
		}
		extLabel := "Abrir no editor externo"
		if pr.IsRemote() {
			extLabel = "Abrir no editor externo (Remote-SSH)"
		}
		items = append(items,
			fyne.NewMenuItem("Abrir em nova janela", func() {
				if p.cb.OnOpenWindow != nil {
					p.cb.OnOpenWindow(pr.ID)
				}
			}),
			fyne.NewMenuItem(extLabel, func() {
				if p.cb.OnOpenExternal != nil {
					p.cb.OnOpenExternal(pr.ID)
				}
			}),
		)
		if pr.IsRemote() {
			items = append(items,
				fyne.NewMenuItem("Configurar SSH / SFTP...", func() {
					if p.cb.OnEditSSHProject != nil {
						p.cb.OnEditSSHProject(pr.ID)
					}
				}),
				fyne.NewMenuItem("Desconectar SSH", func() {
					if p.cb.OnDisconnectSSH != nil {
						p.cb.OnDisconnectSSH(pr.ID)
					}
				}),
			)
		} else {
			items = append(items,
				fyne.NewMenuItem("Sincronizar sessões do Claude", func() {
					if p.cb.OnImportClaude != nil {
						p.cb.OnImportClaude(pr.ID)
					}
				}),
			)
		}
		items = append(items,
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Novo chat com Claude Code", func() {
				if p.cb.OnNewChatWithProvider != nil {
					p.cb.OnNewChatWithProvider(pr.ID, "claude")
				}
			}),
			fyne.NewMenuItem("Novo chat com ChatGPT (Codex)", func() {
				if p.cb.OnNewChatWithProvider != nil {
					p.cb.OnNewChatWithProvider(pr.ID, "codex")
				}
			}),
			fyne.NewMenuItem("Novo chat com Google Gemini", func() {
				if p.cb.OnNewChatWithProvider != nil {
					p.cb.OnNewChatWithProvider(pr.ID, "gemini")
				}
			}),
			fyne.NewMenuItemSeparator(),
			fyne.NewMenuItem("Renomear projeto", func() {
				if p.cb.OnRenameProj != nil {
					p.cb.OnRenameProj(pr.ID)
				}
			}),
			fyne.NewMenuItem("Mover para grupo...", func() {
				if p.cb.OnMoveProj != nil {
					p.cb.OnMoveProj(pr.ID)
				}
			}),
			fyne.NewMenuItem("Remover da lista", func() {
				if p.cb.OnRemoveProj != nil {
					p.cb.OnRemoveProj(pr.ID)
				}
			}),
		)
		showMenuAt(p.win, moreBtn, fyne.NewMenu("", items...))
	})
	moreBtn.Importance = widget.LowImportance

	var leftIndent fyne.CanvasObject
	if indentPx > 0 {
		sp := canvas.NewRectangle(uitheme.Surface)
		sp.SetMinSize(fyne.NewSize(indentPx, 1))
		leftIndent = sp
	}

	p.projectsBox.Add(container.NewBorder(nil, nil, leftIndent, container.NewHBox(newChatBtn, moreBtn), projBtn))

	if pr.Expanded || isFocused {
		for _, chat := range pr.Chats {
			ch := chat
			isActive := pr.ID == activeProjID && ch.ID == activeChatID

			chatBtn := widget.NewButtonWithIcon(ch.Title, uitheme.IconChat, func() {
				if p.cb.OnSelectChat != nil {
					p.cb.OnSelectChat(pr.ID, ch.ID)
				}
			})
			chatBtn.Alignment = widget.ButtonAlignLeading
			if isActive {
				chatBtn.Importance = widget.HighImportance
			} else {
				chatBtn.Importance = widget.LowImportance
			}

			provID := ch.EffectiveProvider()
			badgeTxt := canvas.NewText(uitheme.ProviderShortBadge(provID), uitheme.ProviderColor(provID))
			badgeTxt.TextSize = uitheme.FontSizeUI - 3.5
			badgeTxt.TextStyle = fyne.TextStyle{Bold: true}

			timeTxt := canvas.NewText(formatRelTime(ch.UpdatedAt), uitheme.Muted)
			timeTxt.TextSize = uitheme.FontSizeUI - 3

			var chatMore *widget.Button
			chatMore = widget.NewButtonWithIcon("", uitheme.IconMore, func() {
				m := fyne.NewMenu("",
					fyne.NewMenuItem("Renomear chat", func() {
						if p.cb.OnRenameChat != nil {
							p.cb.OnRenameChat(pr.ID, ch.ID)
						}
					}),
					fyne.NewMenuItem("Excluir chat", func() {
						if p.cb.OnDeleteChat != nil {
							p.cb.OnDeleteChat(pr.ID, ch.ID)
						}
					}),
				)
				showMenuAt(p.win, chatMore, m)
			})
			chatMore.Importance = widget.LowImportance

			chatIndent := canvas.NewRectangle(uitheme.Surface)
			chatIndent.SetMinSize(fyne.NewSize(indentPx+12, 1))

			p.projectsBox.Add(container.NewBorder(
				nil, nil,
				chatIndent,
				container.NewHBox(container.NewCenter(badgeTxt), container.NewCenter(timeTxt), chatMore),
				chatBtn,
			))
		}
	}
}

func showMenuAt(win fyne.Window, anchor fyne.CanvasObject, menu *fyne.Menu) {
	if win == nil {
		return
	}
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(anchor)
	pos.Y += anchor.Size().Height
	widget.ShowPopUpMenuAtPosition(menu, win.Canvas(), pos)
}

func formatRelTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "agora"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
