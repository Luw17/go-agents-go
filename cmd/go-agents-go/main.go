package main

import (
	"log"
	"os"

	"go-agents-go/internal/agent"
	"go-agents-go/internal/agent/claudecode"
	"go-agents-go/internal/agent/codex"
	"go-agents-go/internal/agent/gemini"
	"go-agents-go/internal/secrets"
	"go-agents-go/internal/store"
	"go-agents-go/internal/ui"
)

func main() {
	cwd, _ := os.Getwd()
	st, err := store.Open(cwd)
	if err != nil {
		log.Fatalf("erro ao abrir estado local: %v", err)
	}

	vault := secrets.New()
	prefs := &st.Data.Prefs

	reg := agent.NewRegistry(
		claudecode.New(prefs.ProviderPrefs(string(agent.ProviderClaude)).BinaryPath, vault),
		codex.New(prefs.ProviderPrefs(string(agent.ProviderCodex)).BinaryPath, vault),
		gemini.New(prefs.ProviderPrefs(string(agent.ProviderGemini)).BinaryPath, vault),
	)

	application := ui.New(st, vault, reg)
	application.Run()
}
