<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/brand/gag-logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/brand/gag-logo-light.svg">
    <img alt="Go Agents Go!" src="assets/brand/gag-logo-light.svg" width="380">
  </picture>
</p>

# Go Agents Go!

> Cliente desktop nativo em Go + Fyne (sem Electron, sem WebView) para trabalhar com agentes de código via CLI no **Linux** e **Windows** — começando com suporte completo ao **Claude Code**.

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-%3E%3D1.24-blue)](https://golang.org/)
[![Platforms](https://img.shields.io/badge/platforms-Linux%20%7C%20Windows-informational)](#build-e-execução)

**Go Agents Go! (`go-agents-go`)** oferece uma interface desktop rápida, leve e nativa para gerenciar múltiplos projetos e sessões de agentes de código em um único lugar, mantendo a eficiência de recursos do Go.

---

## Principais recursos (v1 — Claude Code)

- **100% nativo e leve (Go + Fyne):** renderização acelerada por GPU sem Chromium/WebView.
- **Organização hierárquica:** **Grupos → Projetos → Chats** com persistência local em `~/.config/go-agents-go/state.json` (Linux) e `%AppData%\go-agents-go\state.json` (Windows).
- **Modos de navegação:**
  - **Visão Global** (todos os projetos e chats na sidebar).
  - **Modo Foco** (isola um projeto na mesma janela com botão de retorno rápido).
  - **Nova Janela** (abre um projeto dedicado em paralelo).
  - Presets rápidos de layout na barra superior (**Chat** / **Dividido** / **Código**).
- **Integração completa com Claude Code (Linux & Windows):**
  - Streaming em tempo real (`stream-json`) com blocos colapsáveis de **Pensamento** e **Tool Calls**, seleção de modelo (`sonnet`, `opus`, `haiku`), modo (`Auto-Edit`, `Plan`, `Padrão`) e retomada automática de sessão (`--resume`).
  - **Importação de sessões existentes** criadas tanto no **Claude Code CLI** quanto na **extensão do VS Code** (`~/.claude/projects/`).
  - Encerramento limpo da árvore de processos ao cancelar (`Setpgid` no Linux, `CREATE_NO_WINDOW` + `taskkill /T /F` no Windows).
- **Autenticação integrada & cofre seguro:**
  - Detecta login existente do Claude Code, suporta login via conta Anthropic (navegador) ou `ANTHROPIC_API_KEY` armazenada no cofre nativo do SO (`zalando/go-keyring` — Keyring / Windows Credential Manager, com fallback criptografado AES-256-GCM `0600`).
- **Anexos e Preview:**
  - Anexe imagens ou arquivos pelo botão **Anexar** ou colando direto com **`Ctrl+V`** (prints e arquivos do clipboard), com modal de **Preview** antes e depois do envio.
- **Inspector de Código & Git:**
  - **Diff** virtualizado em tempo real com números de linha e destaque de cores.
  - **Arquivos** com árvore de pastas, busca rápida, editor leve com `Ctrl+S`, abertura direta de arquivos citados no chat e atalho para editor externo (`code`, `cursor`, `zed`, etc.).
  - **Terminal** com métricas acumuladas da sessão (tools, tokens, custo e duração) e log de execução.
- **Aparência editável:** 6 paletas de cores (escuro e claro), 8 cores de destaque, cor dos ícones configurável e sliders de tamanho de fonte para Interface e Código/Diff.

---

## Build e execução

### Pré-requisitos
- **Go 1.24+**
- **Linux:** bibliotecas de desenvolvimento OpenGL/X11/Wayland e GCC (`base-devel` / `build-essential`).
- **Windows:** MinGW-w64 (nativo) ou cross-compile a partir do Linux com `x86_64-w64-mingw32-gcc`.
- **Claude Code CLI** instalado (`npm i -g @anthropic-ai/claude-code`) — ou autenticado via conta/API key nas Configurações do app.

### Comandos (`Makefile`)

```sh
# Rodar em desenvolvimento
make run

# Compilar binário Linux (gera bin/go-agents-go)
make build

# Instalar no Linux (~/.local/bin + ícone + atalho .desktop no menu de apps)
make install

# Cross-compile para Windows 64-bit a partir do Linux (gera bin/go-agents-go.exe)
make build-windows

# Rodar testes unitários com race detector
make test
```

---

## Estrutura do projeto

```text
go-agents-go/
├── cmd/go-agents-go/          # Entrypoint da aplicação
├── docs/v1-requirements.md    # Especificação detalhada da v1
├── ROADMAP.md                 # Roadmap v1 → v2 (Multi-Provider) → v3 (Orquestração)
└── internal/
    ├── agent/                 # Interface comum agent.Provider
    │   └── claudecode/        # CLI runner, stream-json parser, auth e importador de sessões
    ├── secrets/               # Cofre seguro (OS Keyring + fallback AES-256-GCM 0600)
    ├── store/                 # Persistência de grupos, projetos, chats e preferências
    ├── workspace/             # Árvore de arquivos, leitura/escrita e git diff/status/branch
    └── ui/                    # Tema editável, ícones SVG dinâmicos, sidebar, chat, inspector e settings
```

## Roadmap

Consulte [ROADMAP.md](ROADMAP.md) e [docs/v1-requirements.md](docs/v1-requirements.md) para acompanhar a evolução planejada para v2 (Codex + Gemini CLI) e v3 (Orquestração entre agentes).

## Licença

Distribuído sob a licença [Apache 2.0](LICENSE).
