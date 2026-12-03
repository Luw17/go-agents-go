package main

import (
	"log"
	"os"

	"go-agents-go/internal/agent/claudecode"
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
	provider := claudecode.New(st.Data.Prefs.ClaudeBinary, vault)
	application := ui.New(st, vault, provider)
	application.Run()
}
