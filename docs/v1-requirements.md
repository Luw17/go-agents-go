# Requisitos — v1 (Claude Code | Linux & Windows)

Documento de especificação para o desenvolvimento da **v1** do `go-agents-go`.
Escopo da v1: foco exclusivo em **Claude Code** funcionando com qualidade em **Linux** e **Windows**, já mantendo a arquitetura limpa para os próximos providers da v2.

---

## 1. Provider Claude Code (Linux & Windows)

- **Detecção automática do CLI:**
  - Localizar o executável do Claude Code no `PATH` e em locais comuns de instalação no Linux e Windows (`claude`, `claude.cmd`, `claude.exe`).
  - Permitir configurar manualmente o caminho do binário caso o usuário tenha instalado em local customizado.
  - Quando não encontrado, exibir aviso claro na UI com orientação de instalação (sem quebrar o app).
- **Execução cross-platform confiável:**
  - **Windows:** evitar abertura/piscada de janela de console ao executar subprocessos (`CREATE_NO_WINDOW`), tratar caminhos com espaços e garantir encerramento da árvore de processos ao cancelar uma geração.
  - **Linux:** garantir encerramento limpo do grupo de processos (`SIGTERM`/`SIGKILL` no process group) ao cancelar.
- **Streaming e Sessões:**
  - Streaming em tempo real dos eventos normalizados (`init`, `thinking`, `text`, `tool_call`, `tool_result`, `result`, `error`).
  - Retomada de sessão (`SessionID`), seleção de modelo do Claude e modo de operação (`default`, `plan`, `acceptEdits`).
  - Exibição de métricas básicas no inspector (tools chamadas, duração, tokens/custo quando disponível).

---

## 2. Autenticação Integrada e Segurança de Credenciais

Nem todos os usuários têm o Claude Code autenticado no terminal (muitos usam apenas pela extensão do VS Code). O app precisa resolver os dois cenários:

- **Detecção de autenticação existente:**
  - Verificar automaticamente se o Claude Code CLI já está autenticado no ambiente do usuário e usar diretamente sem pedir login novamente.
- **Autenticação direto pelo app:**
  - **Login com conta Anthropic (OAuth / fluxo interativo):** botão na tela de configuração/onboarding que dispara o fluxo de login do Claude Code, abre o navegador padrão do sistema para autenticar e acompanha a conclusão no app.
  - **Chave de API (`ANTHROPIC_API_KEY`):** opção alternativa para o usuário informar sua API key diretamente no app.
  - Exibir status claro na interface (`Autenticado via Conta`, `Autenticado via API Key`, `Não autenticado`) com ações de **Conectar**, **Testar conexão** e **Desconectar**.
- **Armazenamento seguro (requisito obrigatório):**
  - Nunca salvar tokens ou API keys em texto puro em arquivos JSON de configuração, banco local ou logs.
  - Utilizar o **cofre nativo do sistema operacional**:
    - **Windows:** Windows Credential Manager.
    - **Linux:** Secret Service (`libsecret` / GNOME Keyring / KWallet).
    - *(Ex.: biblioteca Go compatível como `zalando/go-keyring`.)*
  - **Fallback seguro:** caso o keyring do SO não esteja disponível (ex.: ambientes Linux minimalistas), armazenar em arquivo criptografado com permissão restrita (`0600`) no diretório de dados do app.
  - Injetar credenciais apenas no ambiente do subprocesso (`cmd.Env`) no momento da execução, sem vazar em logs ou mensagens de erro.

---

## 3. Organização: Grupos de Projetos → Projetos → Chats

A hierarquia de navegação na sidebar deve suportar 3 níveis:

```text
├── Grupo: Cliente X
│   ├── Projeto A  (/caminho/para/projeto-a)
│   │   ├── Chat: Refatorar autenticação
│   │   └── Chat: Corrigir bug no build
│   └── Projeto B  (/caminho/para/projeto-b)
│       └── Chat: Criar testes
├── Grupo: Pessoal
│   └── go-agents-go
│       └── Chat: Layout v1
└── Sem grupo
    └── Projeto avulso
```

- **Grupos:**
  - Criar, renomear, reordenar (se simples) e excluir grupos.
  - Excluir um grupo **não** apaga projetos nem arquivos do disco — apenas move os projetos para *Sem grupo* (ou pede confirmação).
  - Expandir e recolher grupos e projetos, lembrando o estado entre sessões.
- **Projetos:**
  - Associados a um diretório local (`WorkDir`), com nome amigável editável e associação opcional a um grupo.
  - Possibilidade de mover um projeto de um grupo para outro.
  - Ação rápida para **abrir o projeto em um editor externo** (ex.: VS Code, Cursor ou comando configurável pelo usuário).
- **Chats (Sessões):**
  - Cada projeto mantém sua lista própria de chats persistidos localmente (histórico, `SessionID`, modelo/modo escolhido, data da última interação).
  - Criar novo chat, renomear e excluir chat.

---

## 4. Modos de Navegação e Isolamento por Projeto

O usuário deve poder alternar com facilidade entre trabalhar em vários projetos juntos ou focar em um projeto isolado:

- **Modo Padrão (Visão Global):**
  - Sidebar exibe todos os grupos, projetos e seus chats.
  - Clicar em qualquer chat de qualquer projeto abre a conversa imediatamente no painel principal.
- **Modo Foco / Projeto Isolado (na mesma tela):**
  - A partir de um projeto (botão/menu de contexto), o usuário pode escolher **"Focar neste projeto"**.
  - A interface filtra a sidebar e o contexto para exibir **apenas aquele projeto e seus chats/arquivos**.
  - Exibir um botão claro e fixo no topo (ex.: `← Voltar para todos os projetos`) para retornar instantaneamente ao Modo Padrão.
- **Abrir Projeto em Nova Aba (ou Nova Janela):**
  - Ação no projeto para **"Abrir em nova aba"** (ou nova janela dedicada no Fyne, priorizando o que ficar mais fluido e estável).
  - A aba/janela dedicada fica isolada naquele projeto e nos chats dele, permitindo trabalhar em paralelo em mais de um projeto sem perder o contexto da visão principal.

---

## 5. Interface Bonita e Editável

- **Acabamento visual:**
  - Visual moderno, limpo e consistente em Fyne, com boa hierarquia visual entre sidebar, área de chat (mensagens do usuário, respostas em Markdown/blocos de código, chamadas de ferramentas) e painel inspector.
  - Estados claros de carregamento/streaming, erro e vazio (empty states úteis com ações diretas).
- **Customização pelo usuário (salva em preferências):**
  - **Tema:** Claro / Escuro (e opção de seguir o sistema, se suportado).
  - **Paleta / Cor de destaque (Accent):** conjunto curado de cores (ex.: âmbar/laranja, azul, verde, roxo, neutro) aplicadas no tema customizado do Fyne.
  - **Tipografia:** ajuste de tamanho de fonte (ex.: Pequeno / Médio / Grande) para leitura confortável no chat e na UI.
  - **Layout:** painéis redimensionáveis (`HSplit`), toggles rápidos para recolher/expandir sidebar e inspector, persistindo as preferências ao reabrir o app.

---

## 6. Edição Manual de Código no App (Estratégia Faseada)

Como o Fyne não oferece um editor de código completo nativamente (LSP, syntax highlighting avançado, minimap), este item deve seguir uma abordagem incremental para não atrasar a entrega da v1:

- **Fase 1 (v1 — MVP leve, opcional/simples):**
  - Explorador simples de arquivos do projeto ativo + visualizador/editor básico em fonte monoespaçada para edições pontuais (abrir arquivo, editar texto, indicador de modificado `*`, salvar com `Ctrl+S`).
  - Se a implementação comprometer estabilidade ou prazo da v1, priorizar o botão de **Abrir no editor externo** (VS Code/etc.) e mover o editor embutido para a v1.1.
- **Fase 2 (v1.1 / v2):**
  - Syntax highlighting, múltiplas abas de arquivo, visualização de diff das alterações feitas pelo agente e busca por arquivo/texto no projeto.

---

## 7. Ordem Sugerida de Implementação (v1)

1. **Core & Storage:** modelo de dados (`Group`, `Project`, `Chat`, `Preferences`), persistência local e cofre seguro de credenciais.
2. **Claude Code Provider + Auth:** detecção de CLI/auth, fluxo de login no app (OAuth/API key), execução segura em Linux e Windows com streaming estável.
3. **UI Base & Tema Editável:** tema customizado do Fyne (claro/escuro, accent, tamanho de fonte), layout com splits e painéis colapsáveis.
4. **Sidebar Hierárquica & Modos de Projeto:** grupos → projetos → chats, modo foco na mesma tela (com botão de voltar), abrir projeto em nova aba/janela e atalho de editor externo.
5. **Editor Manual Leve (ou v1.1):** árvore de arquivos do projeto + edição básica com `Ctrl+S` (conforme complexidade).
6. **Polimento & Empacotamento:** testes em Linux e Windows, build reproduzível via `Makefile` / `fyne-cross`.
