# Roadmap — go-agents-go

Visão geral da evolução do **go-agents-go**, um cliente desktop em Go + Fyne para trabalhar com agentes de código via CLI no **Linux** e **Windows**.

> A arquitetura base já parte de uma interface comum (`agent.Provider` em `internal/agent/provider.go`), permitindo evoluir de um único agente na v1 para múltiplos agentes e orquestração sem reescrever o app.

---

## v1 — Fundação + Multi-Provider (Claude Code, ChatGPT/Codex & Gemini) (Linux & Windows)
**Objetivo:** entregar um app bonito, estável, fácil de usar e pronto para uso diário rodando **Claude Code**, **ChatGPT (OpenAI Codex CLI)** e **Google Gemini (Gemini CLI)** com experiência unificada em Linux e Windows.

- **Especificação completa:** [docs/v1-requirements.md](docs/v1-requirements.md)
- **Destaques da v1:**
  - **Multi-Provider nativo (Claude Code, ChatGPT/Codex & Gemini):**
    - Detecção automática de CLIs instalados e login existente no PC (zero-config).
    - Instalação guiada com 1 clique pelo app e login simplificado via conta no navegador (Anthropic, ChatGPT, Google) ou API key no cofre seguro do SO.
    - Streaming de eventos em tempo real, retomada de sessão, seleção dinâmica de modelos e modos de operação por agente.
    - **Identidade visual clara** por agente (cor de destaque, ícone/badge na sidebar, header e mensagens) e **handoff manual** para continuar uma conversa em outro agente levando o resumo do contexto.
  - **Interface caprichada e personalizável** (temas, cor de destaque, tamanho de fonte, painéis redimensionáveis/ocultáveis).
  - **Organização em Grupos → Projetos → Chats** (ex.: `Cliente X` → projetos → chats).
  - **Modo Global vs. Modo Isolado por Projeto** (navegar entre todos os projetos ou isolar um projeto na mesma tela com botão de voltar, ou abrir em nova aba/janela; mais atalho para abrir no editor externo).
  - **Projetos Remotos via SSH/SFTP (Zero Footprint no servidor):** agentes rodam 100% locais, acessando servidores dev (ex.: via VPN) através de ponte SSH/SFTP embutida (MCP local), sem instalar nada no servidor compartilhado e com proteções para trabalho em equipe.
  - **Edição manual de código (faseada):** editor simples embutido opcional na v1 para ajustes rápidos, deixando recursos avançados (syntax highlighting, diff viewer, múltiplas abas) para v1.1+.

---

## v2 — Orquestração entre Agentes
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
