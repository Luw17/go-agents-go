# Roadmap — go-agents-go

Visão geral da evolução do **go-agents-go**, um cliente desktop em Go + Fyne para trabalhar com agentes de código via CLI no **Linux** e **Windows**.

> A arquitetura base já parte de uma interface comum (`agent.Provider` em `internal/agent/provider.go`), permitindo evoluir de um único agente na v1 para múltiplos agentes e orquestração sem reescrever o app.

---

## v1 — Fundação + Claude Code (Linux & Windows)
**Objetivo:** entregar um app bonito, estável e pronto para uso diário rodando **apenas Claude Code**, funcionando bem em Linux e Windows.

- **Especificação completa:** [docs/v1-requirements.md](docs/v1-requirements.md)
- **Destaques da v1:**
  - Suporte completo ao **Claude Code** em Linux e Windows (detecção do CLI, streaming de eventos, retomada de sessão, modos de execução e métricas).
  - **Autenticação integrada no app** (reconhecer login já existente no PC + fluxo de login/API key direto pelo app com armazenamento seguro no cofre do SO).
  - **Interface caprichada e personalizável** (temas, cor de destaque, tamanho de fonte, painéis redimensionáveis/ocultáveis).
  - **Organização em Grupos → Projetos → Chats** (ex.: `Cliente X` → projetos → chats).
  - **Modo Global vs. Modo Isolado por Projeto** (navegar entre todos os projetos ou isolar um projeto na mesma tela com botão de voltar, ou abrir em nova aba/janela; mais atalho para abrir no editor externo).
  - **Edição manual de código (faseada):** editor simples embutido opcional na v1 para ajustes rápidos, deixando recursos avançados (syntax highlighting, diff viewer, múltiplas abas) para v1.1+.

---

## v2 — Multi-Provider (Codex & Gemini) com Escolha Clara
**Objetivo:** adicionar novos agentes mantendo uma distinção visual e funcional clara entre eles.

- **Novos Providers (`agent.Provider`):**
  - **Codex (OpenAI / ChatGPT)** — integração com Codex CLI, modelos e modos equivalentes.
  - **Gemini CLI** — integração com Gemini CLI, modelos e modos equivalentes.
  - Metadados e **capabilities** por provider (modelos suportados, suporte a plan mode, resume de sessão, status de instalação/autenticação).
- **Distinção e escolha na UI:**
  - Seletor explícito de agente ao criar uma nova sessão, exibindo status (`disponível`, `não autenticado`, `não instalado`).
  - **Identidade visual clara** por agente (cor de destaque, ícone/badge na sidebar, header e mensagens) para deixar óbvio qual agente está respondendo.
  - Configurações e credenciais isoladas por provider (modelo padrão, flags, modo de aprovação).
  - **Handoff manual:** opção de continuar uma conversa em outro agente levando um resumo do contexto atual.

---

## v3 — Orquestração entre Agentes
**Objetivo:** permitir que um agente acione outro automaticamente para subtarefas em que o outro se destaca (ex.: Claude implementa e pede revisão para o Codex; Gemini analisa contexto extenso e repassa para o Claude executar).

- **Camada de Orquestração (`internal/orchestrator`):**
  - Exposição dos outros agentes como ferramentas chamáveis — via **MCP server local embutido** no `go-agents-go` (ex.: `ask_agent(provider, prompt, mode)`), aproveitando o suporte nativo a MCP dos CLIs.
  - Regras e permissões configuráveis pelo usuário: quais agentes podem ser chamados e em qual modo (somente leitura/análise vs. edição).
- **Guardrails e Controle:**
  - Limite de profundidade/recursão (evitar loops entre agentes).
  - Timeout, limite de custo por delegação e cancelamento individual de sub-chamadas sem encerrar a sessão principal.
- **Visibilidade na UI:**
  - Exibição das delegações no chat e no inspector como blocos aninhados com a identidade visual do agente chamado, streaming ao vivo e custo separado por provider.
  - Presets de fluxos combinados (ex.: *Implementar + Revisar*, *Explorar + Executar*).
