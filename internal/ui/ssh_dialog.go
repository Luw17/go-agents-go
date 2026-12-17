package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"go-agents-go/internal/remote"
	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
	uitheme "go-agents-go/internal/ui/theme"
)

func showSSHProjectDialog(
	win fyne.Window,
	mgr *remote.Manager,
	vault *secrets.Vault,
	existing *store.Project,
	onSave func(name string, cfg store.SSHConfig, secret string, secretChanged bool),
) {
	isEdit := existing != nil && existing.IsRemote()
	title := "Novo Projeto Remoto (SSH / SFTP)"
	if isEdit {
		title = "Configurar Projeto Remoto (SSH / SFTP)"
	}

	nameEntry := widget.NewEntry()
	nameEntry.SetPlaceHolder("Ex: Site Staging (Cliente X)")

	hostEntry := widget.NewEntry()
	hostEntry.SetPlaceHolder("Ex: cliente-dev (alias do ~/.ssh/config) ou 10.20.30.40")

	portEntry := widget.NewEntry()
	portEntry.SetPlaceHolder("22 (ou do ~/.ssh/config)")

	userEntry := widget.NewEntry()
	userEntry.SetPlaceHolder("Opcional — usa ~/.ssh/config ou usuário atual")

	keyEntry := widget.NewEntry()
	keyEntry.SetPlaceHolder("Opcional — usa ssh-agent / ~/.ssh/id_ed25519")

	passEntry := widget.NewPasswordEntry()
	passEntry.SetPlaceHolder("Senha SSH ou passphrase da chave (salva no cofre do SO)")
	secretDirty := false

	basePathEntry := widget.NewEntry()
	basePathEntry.SetPlaceHolder("Ex: /var/www/site")

	writePathsEntry := widget.NewMultiLineEntry()
	writePathsEntry.SetMinRowsVisible(3)
	writePathsEntry.SetPlaceHolder("Opcional — uma subpasta por linha onde o agente pode editar livremente.\nEx:\nwp-content/plugins/meu-plugin")

	allowExecCheck := widget.NewCheck("Permitir execução de comandos SSH (remote_exec)", nil)
	allowExecCheck.SetChecked(true)

	requireExecApprCheck := widget.NewCheck("Exigir aprovação explícita para remote_exec no modo padrão", nil)
	requireExecApprCheck.SetChecked(true)

	allowExecCheck.OnChanged = func(checked bool) {
		if checked {
			requireExecApprCheck.Enable()
		} else {
			requireExecApprCheck.Disable()
		}
	}

	var existingSecret string
	if isEdit {
		nameEntry.SetText(existing.Name)
		hostEntry.SetText(existing.SSH.Host)
		if existing.SSH.Port > 0 {
			portEntry.SetText(strconv.Itoa(existing.SSH.Port))
		}
		userEntry.SetText(existing.SSH.User)
		keyEntry.SetText(existing.SSH.KeyPath)
		basePathEntry.SetText(existing.SSH.BasePath)
		if len(existing.SSH.WritePaths) > 0 {
			writePathsEntry.SetText(strings.Join(existing.SSH.WritePaths, "\n"))
		}
		allowExecCheck.SetChecked(existing.SSH.AllowExec)
		requireExecApprCheck.SetChecked(existing.SSH.RequireExecApproval)
		if !existing.SSH.AllowExec {
			requireExecApprCheck.Disable()
		}
		if vault != nil {
			if sec, err := vault.GetSecret(secrets.SSHPasswordKey(existing.ID)); err == nil && sec != "" {
				existingSecret = sec
				passEntry.SetPlaceHolder("Senha já salva no cofre (digite nova para substituir)")
			}
		}
	}

	passEntry.OnChanged = func(s string) {
		secretDirty = true
	}

	// Optional quick-fill dropdown from ~/.ssh/config aliases.
	var sshConfigRow fyne.CanvasObject
	if aliases := remote.ListSSHConfigHosts(); len(aliases) > 0 {
		sel := widget.NewSelect(aliases, func(chosen string) {
			if chosen == "" {
				return
			}
			hostEntry.SetText(chosen)
			resolved := remote.ResolveSSHConfig(chosen, "", 0, "")
			if userEntry.Text == "" && resolved.User != "" {
				userEntry.SetText(resolved.User)
			}
			if portEntry.Text == "" && resolved.Port > 0 && resolved.Port != 22 {
				portEntry.SetText(strconv.Itoa(resolved.Port))
			}
			if nameEntry.Text == "" {
				nameEntry.SetText(chosen)
			}
		})
		sel.PlaceHolder = "Importar alias de ~/.ssh/config..."
		sshConfigRow = sel
	}

	buildCfg := func() (store.SSHConfig, string, error) {
		host := strings.TrimSpace(hostEntry.Text)
		if host == "" {
			return store.SSHConfig{}, "", fmt.Errorf("informe o Host ou alias do ~/.ssh/config")
		}
		port := 0
		if pStr := strings.TrimSpace(portEntry.Text); pStr != "" {
			p, err := strconv.Atoi(pStr)
			if err != nil || p <= 0 || p > 65535 {
				return store.SSHConfig{}, "", fmt.Errorf("porta SSH inválida: %q", pStr)
			}
			port = p
		}
		base := strings.TrimSpace(basePathEntry.Text)
		if base == "" {
			return store.SSHConfig{}, "", fmt.Errorf("informe a raiz remota (BasePath), ex.: /var/www/site")
		}
		var writePaths []string
		for _, line := range strings.Split(writePathsEntry.Text, "\n") {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				writePaths = append(writePaths, trimmed)
			}
		}
		cfg := store.SSHConfig{
			Host:                host,
			Port:                port,
			User:                strings.TrimSpace(userEntry.Text),
			KeyPath:             strings.TrimSpace(keyEntry.Text),
			BasePath:            base,
			WritePaths:          writePaths,
			AllowExec:           allowExecCheck.Checked,
			RequireExecApproval: requireExecApprCheck.Checked,
		}
		sec := passEntry.Text
		if !secretDirty {
			sec = existingSecret
		}
		return cfg, sec, nil
	}

	testStatus := canvas.NewText("Zero Footprint: o Claude Code roda 100% local e acessa o servidor via ponte MCP SSH/SFTP.", uitheme.Muted)
	testStatus.TextSize = 11.5

	var testBtn *widget.Button
	testBtn = widget.NewButton("Testar conexão", func() {
		cfg, sec, err := buildCfg()
		if err != nil {
			testStatus.Text = "Erro: " + err.Error()
			testStatus.Color = uitheme.Red
			testStatus.Refresh()
			return
		}
		testBtn.Disable()
		testStatus.Text = "Conectando via SSH/SFTP..."
		testStatus.Color = uitheme.Amber
		testStatus.Refresh()

		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
			defer cancel()
			msg, connErr := mgr.TestConfig(ctx, cfg, sec)
			fyne.Do(func() {
				testBtn.Enable()
				if connErr != nil {
					testStatus.Text = "Falha: " + connErr.Error()
					testStatus.Color = uitheme.Red
				} else {
					testStatus.Text = "OK: " + msg
					testStatus.Color = uitheme.Green
				}
				testStatus.Refresh()
			})
		}()
	})

	formItems := []*widget.FormItem{
		widget.NewFormItem("Nome do Projeto", nameEntry),
	}
	if sshConfigRow != nil {
		formItems = append(formItems, widget.NewFormItem("~/.ssh/config", sshConfigRow))
	}
	formItems = append(formItems,
		widget.NewFormItem("Host / Alias", hostEntry),
		widget.NewFormItem("Porta", portEntry),
		widget.NewFormItem("Usuário", userEntry),
		widget.NewFormItem("Chave Privada", keyEntry),
		widget.NewFormItem("Senha / Passphrase", passEntry),
		widget.NewFormItem("Raiz Remota (BasePath)", basePathEntry),
		widget.NewFormItem("Escopo de Escrita", writePathsEntry),
	)

	form := widget.NewForm(formItems...)

	var modal dialog.Dialog

	saveBtn := widget.NewButton("Salvar Projeto SSH", func() {
		cfg, sec, err := buildCfg()
		if err != nil {
			testStatus.Text = "Erro: " + err.Error()
			testStatus.Color = uitheme.Red
			testStatus.Refresh()
			return
		}
		if onSave != nil {
			onSave(strings.TrimSpace(nameEntry.Text), cfg, sec, secretDirty)
		}
		if modal != nil {
			modal.Hide()
		}
	})
	saveBtn.Importance = widget.HighImportance

	cancelBtn := widget.NewButton("Cancelar", func() {
		if modal != nil {
			modal.Hide()
		}
	})

	body := container.NewVBox(
		form,
		widget.NewSeparator(),
		allowExecCheck,
		requireExecApprCheck,
		widget.NewSeparator(),
		container.NewHBox(testBtn, layout.NewSpacer()),
		container.NewPadded(testStatus),
	)

	footer := container.NewHBox(layout.NewSpacer(), cancelBtn, saveBtn)
	content := container.NewBorder(nil, container.NewPadded(footer), nil, nil, container.NewVScroll(container.NewPadded(body)))

	modal = dialog.NewCustomWithoutButtons(title, content, win)
	modal.Resize(fyne.NewSize(580, 650))
	modal.Show()
}
