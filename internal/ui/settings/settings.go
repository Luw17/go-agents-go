package settings

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/agent/claudecode"
	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
	uitheme "go-agents-go/internal/ui/theme"
)

type labeledOption struct {
	Label string
	Value string
}

var surfaceOptions = []labeledOption{
	{"Midnight Slate (Escuro)", "midnight"},
	{"Obsidian Pure (Preto)", "obsidian"},
	{"Nordic Frost (Escuro Azulado)", "nord"},
	{"Dracula Velvet (Escuro Roxo)", "dracula"},
	{"Claro Clean", "light_clean"},
	{"Claro Quente (Papel)", "light_warm"},
}

var accentOptions = []labeledOption{
	{"Indigo", "indigo"},
	{"Azul", "blue"},
	{"Esmeralda", "emerald"},
	{"Âmbar / Laranja", "amber"},
	{"Rosa", "rose"},
	{"Roxo", "purple"},
	{"Ciano", "cyan"},
	{"Neutro", "neutral"},
}

var iconColorOptions = []labeledOption{
	{"Automático (Tema)", "auto"},
	{"Branco / Claro", "light"},
	{"Cinza Suave", "muted"},
	{"Cor de Destaque", "accent"},
	{"Ciano", "cyan"},
	{"Âmbar", "amber"},
	{"Esmeralda", "emerald"},
	{"Escuro", "dark"},
}

// Show opens the Settings & Authentication modal dialog.
func Show(win fyne.Window, st *store.Store, vault *secrets.Vault, prov *claudecode.Provider, onApply func()) {
	prefs := &st.Data.Prefs
	suppressApply := true

	// --- Tab 1: Aparência ---
	surfLabels := make([]string, len(surfaceOptions))
	curSurfLabel := surfaceOptions[0].Label
	for i, o := range surfaceOptions {
		surfLabels[i] = o.Label
		if o.Value == prefs.SurfacePalette {
			curSurfLabel = o.Label
		}
	}
	surfaceSelect := widget.NewSelect(surfLabels, func(sel string) {
		if suppressApply {
			return
		}
		for _, o := range surfaceOptions {
			if o.Label == sel {
				prefs.SurfacePalette = o.Value
				if strings.HasPrefix(o.Value, "light_") {
					prefs.ThemeMode = "light"
				} else {
					prefs.ThemeMode = "dark"
				}
				break
			}
		}
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	})
	surfaceSelect.SetSelected(curSurfLabel)

	accentLabels := make([]string, len(accentOptions))
	curAccentLabel := accentOptions[0].Label
	for i, o := range accentOptions {
		accentLabels[i] = o.Label
		if o.Value == prefs.Accent {
			curAccentLabel = o.Label
		}
	}
	accentSelect := widget.NewSelect(accentLabels, func(sel string) {
		if suppressApply {
			return
		}
		for _, o := range accentOptions {
			if o.Label == sel {
				prefs.Accent = o.Value
				break
			}
		}
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	})
	accentSelect.SetSelected(curAccentLabel)

	iconLabels := make([]string, len(iconColorOptions))
	curIconLabel := iconColorOptions[0].Label
	for i, o := range iconColorOptions {
		iconLabels[i] = o.Label
		if o.Value == prefs.IconColor {
			curIconLabel = o.Label
		}
	}
	iconSelect := widget.NewSelect(iconLabels, func(sel string) {
		if suppressApply {
			return
		}
		for _, o := range iconColorOptions {
			if o.Label == sel {
				prefs.IconColor = o.Value
				break
			}
		}
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	})
	iconSelect.SetSelected(curIconLabel)

	// UI Font Size slider (11..20px)
	uiFontVal := widget.NewLabel(fmt.Sprintf("%.0f px", prefs.FontSizePx))
	uiFontSlider := widget.NewSlider(11, 20)
	uiFontSlider.Step = 1
	uiFontSlider.Value = float64(prefs.FontSizePx)
	uiFontSlider.OnChanged = func(v float64) {
		prefs.FontSizePx = float32(v)
		uiFontVal.SetText(fmt.Sprintf("%.0f px", v))
	}
	uiFontSlider.OnChangeEnded = func(v float64) {
		if suppressApply {
			return
		}
		prefs.FontSizePx = float32(v)
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	}

	// Code & Diff Font Size slider (10..18px)
	codeFontVal := widget.NewLabel(fmt.Sprintf("%.0f px", prefs.CodeFontSizePx))
	codeFontSlider := widget.NewSlider(10, 18)
	codeFontSlider.Step = 1
	codeFontSlider.Value = float64(prefs.CodeFontSizePx)
	codeFontSlider.OnChanged = func(v float64) {
		prefs.CodeFontSizePx = float32(v)
		codeFontVal.SetText(fmt.Sprintf("%.0f px", v))
	}
	codeFontSlider.OnChangeEnded = func(v float64) {
		if suppressApply {
			return
		}
		prefs.CodeFontSizePx = float32(v)
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	}

	resetLookBtn := widget.NewButton("Restaurar Padrão", func() {
		def := store.DefaultPreferences()
		prefs.SurfacePalette = def.SurfacePalette
		prefs.ThemeMode = def.ThemeMode
		prefs.Accent = def.Accent
		prefs.IconColor = def.IconColor
		prefs.FontSizePx = def.FontSizePx
		prefs.CodeFontSizePx = def.CodeFontSizePx
		suppressApply = true
		surfaceSelect.SetSelected(surfaceOptions[0].Label)
		accentSelect.SetSelected(accentOptions[0].Label)
		iconSelect.SetSelected(iconColorOptions[0].Label)
		uiFontSlider.SetValue(float64(def.FontSizePx))
		codeFontSlider.SetValue(float64(def.CodeFontSizePx))
		suppressApply = false
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	})
	resetLookBtn.Importance = widget.LowImportance
	suppressApply = false

	appearanceTab := container.NewVScroll(container.NewPadded(container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Cores da Interface", surfaceSelect),
			widget.NewFormItem("Cor de Destaque", accentSelect),
			widget.NewFormItem("Cor dos Ícones", iconSelect),
			widget.NewFormItem("Fonte da Interface", container.NewBorder(nil, nil, nil, uiFontVal, uiFontSlider)),
			widget.NewFormItem("Fonte de Código / Diff", container.NewBorder(nil, nil, nil, codeFontVal, codeFontSlider)),
		),
		container.NewHBox(resetLookBtn),
	)))

	// --- Tab 2: Autenticação & CLI ---
	var closed atomic.Bool

	cliStatus := canvas.NewText("Verificando CLI...", uitheme.Muted)
	cliStatus.TextSize = uitheme.FontSizeUI - 1
	cliStatus.TextStyle = fyne.TextStyle{Bold: true}

	authStatusTxt := canvas.NewText("Status: verificando...", uitheme.Muted)
	authStatusTxt.TextSize = uitheme.FontSizeUI - 0.5
	authStatusTxt.TextStyle = fyne.TextStyle{Bold: true}
	vaultInfoTxt := canvas.NewText("Armazenamento seguro: "+vault.BackendName(), uitheme.Muted)
	vaultInfoTxt.TextSize = uitheme.FontSizeUI - 2

	// Refresh CLI & Auth status off the UI thread so opening Settings never blocks
	// on D-Bus keyring IPC or `claude auth status` subprocesses.
	refreshStatusAsync := func() {
		go func() {
			binPath, found := prov.Available()
			auth := prov.AuthStatus()
			backend := vault.BackendName()
			if closed.Load() {
				return
			}
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				if found {
					cliStatus.Text = "CLI detectado: " + binPath
					cliStatus.Color = uitheme.Green
				} else {
					cliStatus.Text = "CLI não encontrado — instale com: npm i -g @anthropic-ai/claude-code"
					cliStatus.Color = uitheme.Amber
				}
				cliStatus.Refresh()

				authStatusTxt.Text = "Status: " + string(auth)
				switch auth {
				case claudecode.AuthAccount, claudecode.AuthAPIKey:
					authStatusTxt.Color = uitheme.Green
				default:
					authStatusTxt.Color = uitheme.Amber
				}
				authStatusTxt.Refresh()

				vaultInfoTxt.Text = "Armazenamento seguro: " + backend
				vaultInfoTxt.Refresh()
			})
		}()
	}

	feedbackLbl := widget.NewLabel("")
	feedbackLbl.Wrapping = fyne.TextWrapWord

	loginBtn := widget.NewButton("Conectar Conta Anthropic (Navegador)", func() {
		feedbackLbl.SetText("Iniciando fluxo de login do Claude Code...")
		go func() {
			bin, ok := prov.Available()
			if !ok {
				fyne.Do(func() {
					if !closed.Load() {
						feedbackLbl.SetText("Instale o Claude Code CLI primeiro ou informe o caminho do binário abaixo.")
					}
				})
				return
			}
			err := claudecode.StartInteractiveLogin(context.Background(), bin, func(msg string) {
				fyne.Do(func() {
					if !closed.Load() {
						feedbackLbl.SetText(msg)
					}
				})
			})
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				if err != nil {
					feedbackLbl.SetText("Erro no login: " + err.Error())
				} else {
					feedbackLbl.SetText("Autenticação concluída com sucesso!")
				}
				refreshStatusAsync()
				if onApply != nil {
					onApply()
				}
			})
		}()
	})
	loginBtn.Importance = widget.HighImportance

	testBtn := widget.NewButton("Testar Conexão", func() {
		feedbackLbl.SetText("Testando conexão com Claude Code...")
		go func() {
			bin, _ := prov.Available()
			msg, err := claudecode.TestConnection(context.Background(), bin, vault)
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				if err != nil {
					feedbackLbl.SetText(fmt.Sprintf("%s (%v)", msg, err))
				} else {
					feedbackLbl.SetText(msg)
				}
				refreshStatusAsync()
			})
		}()
	})

	apiKeyEntry := widget.NewPasswordEntry()
	apiKeyEntry.SetPlaceHolder("sk-ant-api03-... (salva no cofre seguro do SO)")

	saveKeyBtn := widget.NewButton("Salvar API Key", func() {
		key := strings.TrimSpace(apiKeyEntry.Text)
		if key == "" {
			feedbackLbl.SetText("Informe uma API Key válida.")
			return
		}
		feedbackLbl.SetText("Salvando API Key no cofre seguro...")
		go func() {
			err := vault.SetAPIKey(key)
			backend := vault.BackendName()
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				if err != nil {
					feedbackLbl.SetText("Erro ao salvar no cofre: " + err.Error())
					return
				}
				apiKeyEntry.SetText("")
				feedbackLbl.SetText("API Key salva com segurança em " + backend)
				refreshStatusAsync()
				if onApply != nil {
					onApply()
				}
			})
		}()
	})

	disconnectBtn := widget.NewButton("Desconectar API Key", func() {
		feedbackLbl.SetText("Removendo API Key...")
		go func() {
			_ = vault.DeleteAPIKey()
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				feedbackLbl.SetText("API Key removida do cofre seguro.")
				refreshStatusAsync()
				if onApply != nil {
					onApply()
				}
			})
		}()
	})

	binEntry := widget.NewEntry()
	binEntry.SetPlaceHolder("Deixe vazio para detecção automática no PATH")
	binEntry.SetText(prefs.ClaudeBinary)

	modelOptions := []string{"Padrão", "sonnet", "opus", "haiku"}
	modelSelect := widget.NewSelect(modelOptions, nil)
	if prefs.DefaultModel == "" {
		modelSelect.SetSelected("Padrão")
	} else {
		modelSelect.SetSelected(prefs.DefaultModel)
	}

	allowedToolsEntry := widget.NewEntry()
	allowedToolsEntry.SetPlaceHolder("Ex: WebSearch, WebFetch, Read, Grep, Glob")
	allowedToolsEntry.SetText(strings.Join(prefs.AllowedTools, ", "))

	addWebToolsBtn := widget.NewButton("+ Permitir WebSearch & WebFetch", func() {
		merged := store.MergeAllowedTools(
			store.ParseAllowedToolsCSV(allowedToolsEntry.Text),
			[]string{"WebSearch", "WebFetch"},
		)
		allowedToolsEntry.SetText(strings.Join(merged, ", "))
	})
	addWebToolsBtn.Importance = widget.LowImportance

	applyCLIBtn := widget.NewButton("Aplicar CLI & Permissões", func() {
		prefs.ClaudeBinary = strings.TrimSpace(binEntry.Text)
		if modelSelect.Selected == "Padrão" {
			prefs.DefaultModel = ""
		} else {
			prefs.DefaultModel = modelSelect.Selected
		}
		prefs.AllowedTools = store.ParseAllowedToolsCSV(allowedToolsEntry.Text)
		allowedToolsEntry.SetText(strings.Join(prefs.AllowedTools, ", "))
		prov.SetCustomBinary(prefs.ClaudeBinary)
		_ = st.Save()
		refreshStatusAsync()
		feedbackLbl.SetText("Configurações do CLI e permissões salvas.")
		if onApply != nil {
			onApply()
		}
	})

	authTab := container.NewVScroll(container.NewPadded(container.NewVBox(
		authStatusTxt,
		vaultInfoTxt,
		container.NewHBox(loginBtn, testBtn),
		widget.NewSeparator(),
		widget.NewLabel("Autenticação alternativa via ANTHROPIC_API_KEY:"),
		apiKeyEntry,
		container.NewHBox(saveKeyBtn, disconnectBtn),
		widget.NewSeparator(),
		cliStatus,
		widget.NewForm(
			widget.NewFormItem("Binário Claude", binEntry),
			widget.NewFormItem("Modelo Padrão", modelSelect),
			widget.NewFormItem("Ferramentas Permitidas", allowedToolsEntry),
		),
		container.NewHBox(applyCLIBtn, addWebToolsBtn),
		feedbackLbl,
	)))

	// --- Tab 3: Geral ---
	editorEntry := widget.NewEntry()
	editorEntry.SetPlaceHolder("code, cursor, zed, subl...")
	editorEntry.SetText(prefs.ExternalEditor)

	saveGenBtn := widget.NewButton("Salvar", func() {
		prefs.ExternalEditor = strings.TrimSpace(editorEntry.Text)
		if prefs.ExternalEditor == "" {
			prefs.ExternalEditor = "code"
		}
		_ = st.Save()
		if onApply != nil {
			onApply()
		}
	})
	saveGenBtn.Importance = widget.HighImportance

	generalTab := container.NewPadded(container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Editor Externo", editorEntry),
		),
		saveGenBtn,
	))

	tabs := container.NewAppTabs(
		container.NewTabItem("Aparência", appearanceTab),
		container.NewTabItem("Claude Code & Auth", authTab),
		container.NewTabItem("Geral", generalTab),
	)

	d := dialog.NewCustom("Configurações — go-agents-go", "Fechar", tabs, win)
	d.SetOnClosed(func() {
		closed.Store(true)
	})
	d.Resize(fyne.NewSize(680, 560))
	d.Show()
	refreshStatusAsync()
}
