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

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/proc"
	"go-agents-go/internal/attachments"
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

// Show opens the Settings & Multi-Agent Authentication modal dialog.
// If focusProvider is non-empty, it opens directly on the Agentes tab focused on that provider.
// onThemeApply is called ONLY when appearance/theme settings change; onConfigApply is called
// when provider/auth/general settings change (avoiding unnecessary full-app theme reloads).
func Show(win fyne.Window, st *store.Store, vault *secrets.Vault, reg *agent.Registry, focusProvider agent.ProviderID, onThemeApply, onConfigApply func()) {
	prefs := &st.Data.Prefs
	suppressApply := true
	onApply := onThemeApply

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

	// --- Tab 2: Agentes & Auth (Claude Code, ChatGPT/Codex, Google Gemini) ---
	var closed atomic.Bool
	var refreshCallbacks []func()

	agentTabs := container.NewAppTabs()
	var focusTabItem *container.TabItem

	for _, p := range reg.All() {
		prov := p
		meta := prov.Meta()
		tabContent, refreshFn := buildProviderTab(prov, meta, st, vault, &closed, onConfigApply)
		refreshCallbacks = append(refreshCallbacks, refreshFn)
		ti := container.NewTabItem(meta.Name, tabContent)
		agentTabs.Append(ti)
		if focusProvider != "" && meta.ID == focusProvider {
			focusTabItem = ti
		}
	}
	if focusTabItem != nil {
		agentTabs.Select(focusTabItem)
	}

	// Default agent selector at top of Agentes tab
	var defaultLabels []string
	labelToID := make(map[string]string)
	idToLabel := make(map[string]string)
	for _, p := range reg.All() {
		m := p.Meta()
		defaultLabels = append(defaultLabels, m.Name)
		labelToID[m.Name] = string(m.ID)
		idToLabel[string(m.ID)] = m.Name
	}
	suppressDefProv := true
	defProvSelect := widget.NewSelect(defaultLabels, func(sel string) {
		if suppressDefProv {
			return
		}
		if id, ok := labelToID[sel]; ok {
			prefs.DefaultProvider = id
			_ = st.Save()
			if onConfigApply != nil {
				onConfigApply()
			}
		}
	})
	if lbl, ok := idToLabel[prefs.DefaultProvider]; ok {
		defProvSelect.SetSelected(lbl)
	} else if len(defaultLabels) > 0 {
		defProvSelect.SetSelected(defaultLabels[0])
	}
	suppressDefProv = false

	defaultBar := container.NewPadded(container.NewBorder(
		nil, nil,
		widget.NewLabel("Agente padrão para novos chats:"),
		nil,
		defProvSelect,
	))

	agentsTab := container.NewBorder(defaultBar, nil, nil, nil, agentTabs)

	// --- Tab 3: Geral ---
	editorEntry := widget.NewEntry()
	editorEntry.SetPlaceHolder("code, cursor, zed, subl...")
	editorEntry.SetText(prefs.ExternalEditor)

	// Playwright MCP controls
	pwEnabledChk := widget.NewCheck("Ativar controle do navegador (Playwright MCP)", nil)
	pwEnabledChk.SetChecked(prefs.PlaywrightEnabled)

	pwHeadlessChk := widget.NewCheck("Executar navegador invisível (modo headless)", nil)
	pwHeadlessChk.SetChecked(prefs.PlaywrightHeadless)

	pwHint := widget.NewLabel("Permite que Claude, ChatGPT e Gemini abram páginas (localhost ou web), cliquem, preencham formulários, leiam erros do console e tirem prints. Requer Node.js/npx instalado.")
	pwHint.Wrapping = fyne.TextWrapWord

	// Attachment cache retention controls
	dayOptions := []struct {
		Label string
		Value int
	}{
		{"7 dias", 7},
		{"15 dias", 15},
		{"30 dias (padrão)", 30},
		{"90 dias", 90},
		{"Nunca apagar por tempo", -1},
	}
	dayLabels := make([]string, len(dayOptions))
	curDayLabel := dayOptions[2].Label
	for i, o := range dayOptions {
		dayLabels[i] = o.Label
		if o.Value == prefs.AttachmentMaxDays {
			curDayLabel = o.Label
		}
	}
	daySelect := widget.NewSelect(dayLabels, nil)
	daySelect.SetSelected(curDayLabel)

	mbOptions := []struct {
		Label string
		Value int
	}{
		{"50 MB", 50},
		{"100 MB", 100},
		{"200 MB (padrão)", 200},
		{"500 MB", 500},
		{"1 GB", 1024},
		{"Sem limite de tamanho", -1},
	}
	mbLabels := make([]string, len(mbOptions))
	curMBLabel := mbOptions[2].Label
	for i, o := range mbOptions {
		mbLabels[i] = o.Label
		if o.Value == prefs.AttachmentMaxMB {
			curMBLabel = o.Label
		}
	}
	mbSelect := widget.NewSelect(mbLabels, nil)
	mbSelect.SetSelected(curMBLabel)

	cacheStatsTxt := canvas.NewText("Calculando tamanho do cache...", uitheme.Muted)
	cacheStatsTxt.TextSize = uitheme.FontSizeUI - 1.5
	cacheStatsTxt.TextStyle = fyne.TextStyle{Bold: true}

	refreshCacheStats := func() {
		go func() {
			cnt, sz := attachments.Stats()
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				cacheStatsTxt.Text = fmt.Sprintf("Cache de prints colados: %d arquivo(s)  •  %s", cnt, attachments.FormatBytes(sz))
				cacheStatsTxt.Refresh()
			})
		}()
	}
	refreshCallbacks = append(refreshCallbacks, refreshCacheStats)

	cacheNotice := widget.NewLabel("Aviso: apenas prints colados com Ctrl+V ficam nesse cache e são limpos automaticamente. Se não quiser que uma imagem seja apagada, salve-a normalmente em uma pasta do seu PC e anexe pelo botão \"Anexar\" no chat.")
	cacheNotice.Wrapping = fyne.TextWrapWord

	genFeedback := widget.NewLabel("")
	genFeedback.Wrapping = fyne.TextWrapWord

	clearCacheBtn := widget.NewButton("Limpar cache agora", func() {
		genFeedback.SetText("Limpando cache de prints...")
		go func() {
			removed, freed := attachments.ClearAll()
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				genFeedback.SetText(fmt.Sprintf("Cache limpo: %d arquivo(s) removido(s) (%s liberados).", removed, attachments.FormatBytes(freed)))
				refreshCacheStats()
			})
		}()
	})
	clearCacheBtn.Importance = widget.LowImportance

	saveGenBtn := widget.NewButton("Salvar Configurações Gerais", func() {
		prefs.ExternalEditor = strings.TrimSpace(editorEntry.Text)
		if prefs.ExternalEditor == "" {
			prefs.ExternalEditor = "code"
		}
		prefs.PlaywrightEnabled = pwEnabledChk.Checked
		prefs.PlaywrightHeadless = pwHeadlessChk.Checked
		for _, o := range dayOptions {
			if o.Label == daySelect.Selected {
				prefs.AttachmentMaxDays = o.Value
				break
			}
		}
		for _, o := range mbOptions {
			if o.Label == mbSelect.Selected {
				prefs.AttachmentMaxMB = o.Value
				break
			}
		}
		_ = st.Save()
		genFeedback.SetText("Configurações gerais salvas.")
		go func() {
			attachments.Prune(prefs.AttachmentMaxDays, prefs.AttachmentMaxMB)
			refreshCacheStats()
		}()
		if onConfigApply != nil {
			onConfigApply()
		}
	})
	saveGenBtn.Importance = widget.HighImportance

	pwHdr := canvas.NewText("NAVEGADOR AUTOMATIZADO (PLAYWRIGHT MCP)", uitheme.Cyan)
	pwHdr.TextSize = uitheme.FontSizeUI - 1.5
	pwHdr.TextStyle = fyne.TextStyle{Bold: true}

	cacheHdr := canvas.NewText("CACHE DE PRINTS COLADOS (CTRL+V)", uitheme.Amber)
	cacheHdr.TextSize = uitheme.FontSizeUI - 1.5
	cacheHdr.TextStyle = fyne.TextStyle{Bold: true}

	generalTab := container.NewVScroll(container.NewPadded(container.NewVBox(
		widget.NewForm(
			widget.NewFormItem("Editor Externo", editorEntry),
		),
		widget.NewSeparator(),
		pwHdr,
		pwEnabledChk,
		pwHeadlessChk,
		pwHint,
		widget.NewSeparator(),
		cacheHdr,
		cacheStatsTxt,
		widget.NewForm(
			widget.NewFormItem("Apagar prints após", daySelect),
			widget.NewFormItem("Limite de tamanho", mbSelect),
		),
		cacheNotice,
		container.NewHBox(saveGenBtn, clearCacheBtn),
		genFeedback,
	)))

	agentsTabItem := container.NewTabItem("Agentes & Auth", agentsTab)
	tabs := container.NewAppTabs(
		container.NewTabItem("Aparência", appearanceTab),
		agentsTabItem,
		container.NewTabItem("Geral", generalTab),
	)
	if focusProvider != "" {
		tabs.Select(agentsTabItem)
	}

	d := dialog.NewCustom("Configurações — go-agents-go", "Fechar", tabs, win)
	d.SetOnClosed(func() {
		closed.Store(true)
	})
	d.Resize(fyne.NewSize(740, 620))
	d.Show()

	for _, fn := range refreshCallbacks {
		fn()
	}
}

func buildProviderTab(
	prov agent.Provider,
	meta agent.ProviderMeta,
	st *store.Store,
	vault *secrets.Vault,
	closed *atomic.Bool,
	onApply func(),
) (fyne.CanvasObject, func()) {
	prefs := &st.Data.Prefs
	pcfg := prefs.ProviderPrefs(string(meta.ID))

	descLbl := widget.NewLabel(meta.Description)
	descLbl.Wrapping = fyne.TextWrapWord

	cliStatus := canvas.NewText("Verificando CLI...", uitheme.Muted)
	cliStatus.TextSize = uitheme.FontSizeUI - 1
	cliStatus.TextStyle = fyne.TextStyle{Bold: true}

	authStatusTxt := canvas.NewText("Status: verificando...", uitheme.Muted)
	authStatusTxt.TextSize = uitheme.FontSizeUI - 0.5
	authStatusTxt.TextStyle = fyne.TextStyle{Bold: true}

	vaultInfoTxt := canvas.NewText("Armazenamento seguro: "+vault.BackendName(), uitheme.Muted)
	vaultInfoTxt.TextSize = uitheme.FontSizeUI - 2

	feedbackLbl := widget.NewLabel("")
	feedbackLbl.Wrapping = fyne.TextWrapWord

	var installBtn *widget.Button
	var refreshStatusAsync func()

	installBtn = widget.NewButton("Instalar CLI automaticamente (1 clique)", func() {
		installBtn.Disable()
		feedbackLbl.SetText(fmt.Sprintf("Instalando %s via npm...", meta.NPMPackage))
		go func() {
			err := proc.InstallNPMPackage(context.Background(), meta.NPMPackage, func(line string) {
				fyne.Do(func() {
					if !closed.Load() {
						feedbackLbl.SetText(line)
					}
				})
			})
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				installBtn.Enable()
				if err != nil {
					feedbackLbl.SetText("Erro na instalação: " + err.Error())
				} else {
					feedbackLbl.SetText(fmt.Sprintf("%s instalado com sucesso! Agora clique em %q ou informe sua API Key.", meta.Name, meta.LoginLabel))
				}
				refreshStatusAsync()
				if onApply != nil {
					onApply()
				}
			})
		}()
	})
	installBtn.Importance = widget.HighImportance
	installBtn.Hide()

	refreshStatusAsync = func() {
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
					installBtn.Hide()
				} else {
					cliStatus.Text = fmt.Sprintf("CLI não encontrado — clique em Instalar ou rode: npm i -g %s", meta.NPMPackage)
					cliStatus.Color = uitheme.Amber
					installBtn.Show()
				}
				cliStatus.Refresh()

				authStatusTxt.Text = "Status: " + string(auth)
				switch auth {
				case agent.AuthAccount, agent.AuthAPIKey:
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

	loginBtn := widget.NewButton(meta.LoginLabel, func() {
		feedbackLbl.SetText(fmt.Sprintf("Iniciando login do %s...", meta.Name))
		go func() {
			if _, ok := prov.Available(); !ok {
				fyne.Do(func() {
					if !closed.Load() {
						feedbackLbl.SetText(fmt.Sprintf("Instale o CLI do %s primeiro (clique em \"Instalar CLI automaticamente\" acima).", meta.Name))
					}
				})
				return
			}
			err := prov.StartInteractiveLogin(context.Background(), func(msg string) {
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
		feedbackLbl.SetText(fmt.Sprintf("Testando conexão com %s...", meta.Name))
		go func() {
			msg, err := prov.TestConnection(context.Background())
			fyne.Do(func() {
				if closed.Load() {
					return
				}
				if err != nil {
					if msg != "" {
						feedbackLbl.SetText(fmt.Sprintf("%s (%v)", msg, err))
					} else {
						feedbackLbl.SetText("Erro: " + err.Error())
					}
				} else {
					feedbackLbl.SetText(msg)
				}
				refreshStatusAsync()
			})
		}()
	})

	apiKeyEntry := widget.NewPasswordEntry()
	apiKeyEntry.SetPlaceHolder(meta.APIKeyPlaceholder)

	saveKeyBtn := widget.NewButton("Salvar API Key", func() {
		key := strings.TrimSpace(apiKeyEntry.Text)
		if key == "" {
			feedbackLbl.SetText("Informe uma API Key válida.")
			return
		}
		feedbackLbl.SetText("Salvando API Key no cofre seguro...")
		go func() {
			err := vault.SetSecret(meta.VaultKey, key)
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

	disconnectBtn := widget.NewButton("Remover API Key", func() {
		feedbackLbl.SetText("Removendo API Key...")
		go func() {
			_ = vault.DeleteSecret(meta.VaultKey)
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

	modelSelect := widget.NewSelect(meta.Models, nil)
	if pcfg.DefaultModel == "" {
		modelSelect.SetSelected("Padrão")
	} else {
		modelSelect.SetSelected(pcfg.DefaultModel)
	}

	binEntry := widget.NewEntry()
	binEntry.SetPlaceHolder("Deixe vazio para detecção automática no PATH")
	binEntry.SetText(pcfg.BinaryPath)

	advItems := []*widget.FormItem{
		widget.NewFormItem("Modelo Padrão", modelSelect),
		widget.NewFormItem("Binário customizado", binEntry),
	}

	var allowedToolsEntry *widget.Entry
	var addWebToolsBtn *widget.Button
	if meta.SupportsAllowedTools {
		allowedToolsEntry = widget.NewEntry()
		allowedToolsEntry.SetPlaceHolder("Ex: WebSearch, WebFetch, Read, Grep, Glob")
		allowedToolsEntry.SetText(strings.Join(pcfg.AllowedTools, ", "))
		advItems = append(advItems, widget.NewFormItem("Ferramentas Permitidas", allowedToolsEntry))

		addWebToolsBtn = widget.NewButton("+ Permitir WebSearch & WebFetch", func() {
			merged := store.MergeAllowedTools(
				store.ParseAllowedToolsCSV(allowedToolsEntry.Text),
				[]string{"WebSearch", "WebFetch"},
			)
			allowedToolsEntry.SetText(strings.Join(merged, ", "))
		})
		addWebToolsBtn.Importance = widget.LowImportance
	}

	applyCLIBtn := widget.NewButton("Salvar Configurações", func() {
		cfg := prefs.ProviderPrefs(string(meta.ID))
		cfg.BinaryPath = strings.TrimSpace(binEntry.Text)
		if modelSelect.Selected == "Padrão" {
			cfg.DefaultModel = ""
		} else {
			cfg.DefaultModel = modelSelect.Selected
		}
		if allowedToolsEntry != nil {
			cfg.AllowedTools = store.ParseAllowedToolsCSV(allowedToolsEntry.Text)
			allowedToolsEntry.SetText(strings.Join(cfg.AllowedTools, ", "))
		}
		prefs.SetProviderPrefs(string(meta.ID), cfg)
		prov.SetCustomBinary(cfg.BinaryPath)
		_ = st.Save()
		refreshStatusAsync()
		feedbackLbl.SetText("Configurações salvas para " + meta.Name + ".")
		if onApply != nil {
			onApply()
		}
	})

	advButtons := container.NewHBox(applyCLIBtn)
	if addWebToolsBtn != nil {
		advButtons.Add(addWebToolsBtn)
	}

	advContent := container.NewVBox(
		widget.NewForm(advItems...),
		advButtons,
	)

	content := container.NewVScroll(container.NewPadded(container.NewVBox(
		descLbl,
		cliStatus,
		authStatusTxt,
		vaultInfoTxt,
		installBtn,
		container.NewHBox(loginBtn, testBtn),
		widget.NewSeparator(),
		widget.NewLabel(fmt.Sprintf("Ou autentique via %s (opcional):", meta.APIKeyEnv)),
		apiKeyEntry,
		container.NewHBox(saveKeyBtn, disconnectBtn),
		widget.NewSeparator(),
		widget.NewAccordion(widget.NewAccordionItem("Modelo & Configurações Avançadas", advContent)),
		feedbackLbl,
	)))

	return content, refreshStatusAsync
}
