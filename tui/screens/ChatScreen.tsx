import { createSignal, createEffect, createMemo, on, onCleanup, For, Show } from "solid-js"
import { describeTool, duration, shorten, toolDetail, type DetailLine } from "../toolLine"
import { useKeyboard, useRenderer, useTerminalDimensions } from "@opentui/solid"
import { decodePasteBytes, stripAnsiSequences } from "@opentui/core"
import type { InputRenderable, KeyBinding, PasteEvent, ScrollBoxRenderable, TextareaRenderable } from "@opentui/core"
import { mention, mentionAt, Pastes, pickFiles } from "../composer"
import { fuzzyFilter } from "../fuzzy"
import { createWsClient } from "../createWsClient"
import type { UIMessage, Todo } from "../createWsClient"
import { COLOR, syntaxStyle, THEMES, setTheme, themeName } from "../theme"
import { DialogSelect, type SelectOption } from "../components/DialogSelect"
import { EFFORTS, models, loadModels, loadFiles, validModel, modelLabel, effortLabel } from "../data"
import { getConfig, updateConfig } from "../config"

// Enter envia. Shift+Enter depende do terminal; Alt+Enter e Ctrl+J funcionam em todos.
const COMPOSER_KEYS: KeyBinding[] = [
  { name: "return", action: "submit" },
  { name: "kpenter", action: "submit" },
  { name: "return", shift: true, action: "newline" },
  { name: "return", meta: true, action: "newline" },
  { name: "linefeed", action: "newline" },
  { name: "j", ctrl: true, action: "newline" },
]

type DialogKind = null | "model" | "effort" | "theme" | "commands"

const ROLE_LABEL: Record<string, string> = {
  user: "You",
  assistant: "Ciel",
  thinking: "Thinking",
  tool: "Tool",
  tester: "Tester",
  system: "System",
}

const SPINNER = ["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"]

function MessageItem(props: { msg: UIMessage; spinner: string; showThinking: boolean }) {
  // Lê COLOR direto (store reativo): trocar o tema recolore os labels/bordas ao vivo.
  // As chaves da Palette batem com os roles (user/assistant/thinking/tool/tester/system).
  const color = () => COLOR[props.msg.role as Exclude<keyof typeof COLOR, "thinkingOpacity">] ?? COLOR.text
  // agentName (ex: "Ciel") tem prioridade sobre ROLE_LABEL — permite multi-provider no futuro
  const label = () => props.msg.agentName ?? ROLE_LABEL[props.msg.role] ?? props.msg.role
  // Markdown (com highlight) só pro agente; demais papéis em texto plano.
  const isMarkdown = () => props.msg.role === "assistant" || props.msg.role === "tester"
  const isThinking = () => props.msg.role === "thinking"
  const isUser = () => props.msg.role === "user"

  // Thinking colapsa quando TERMINA (some o conteúdo, fica só um resumo de 1 linha),
  // a menos que showThinking (Ctrl+R). Enquanto streama, mostra ao vivo o raciocínio.
  const collapsed = () => isThinking() && !props.msg.streaming && !props.showThinking
  // Duração formatada: >=1s → "1.2s", <1s → "776ms"
  const durationStr = () => {
    const d = props.msg.duration
    if (d == null) return null
    return d >= 1000 ? `${(d / 1000).toFixed(1)}s` : `${d}ms`
  }
  const summary = () => {
    const first = props.msg.content.split("\n").find((l) => l.trim())?.trim() ?? "raciocínio"
    return first.length > 64 ? first.slice(0, 63) + "…" : first
  }

  return (
    <box
      flexDirection="column"
      marginBottom={1}
      paddingLeft={1}
      border={["left"]}
      borderColor={color()}
      backgroundColor={isUser() ? COLOR.element : undefined}
      opacity={isThinking() ? COLOR.thinkingOpacity : 1}
    >
      {/* Label em badge (chip): fundo = cor do papel, texto = cor do fundo do app */}
      <box flexDirection="row">
        <box backgroundColor={color()} paddingX={1}>
          <text fg={COLOR.bg}>
            <b>{label()}</b>
          </text>
        </box>
        <Show when={props.msg.streaming}>
          <text fg={color()}> {props.spinner}</text>
        </Show>
        <Show when={collapsed()}>
          <text fg={COLOR.dim}>
            {" ▸ "}
            {durationStr() ? `Thought · ${durationStr()}` : summary()}
          </text>
        </Show>
      </box>

      {/* Conteúdo — oculto quando o thinking está colapsado */}
      <Show when={!collapsed()}>
        <Show
          when={isMarkdown() && props.msg.content}
          fallback={
            <text paddingLeft={1} wrapMode="word" fg={COLOR.text}>
              {props.msg.content || (props.msg.streaming ? "…" : "")}
            </text>
          }
        >
          <box paddingLeft={1}>
            <markdown
              content={props.msg.content}
              syntaxStyle={syntaxStyle()}
              streaming={props.msg.streaming}
              conceal={true}
            />
          </box>
        </Show>
      </Show>
    </box>
  )
}

// Uma linha por ferramenta; as seguidas ficam juntas, sem espaço entre elas.
function ToolItem(props: { msg: UIMessage; spinner: string; cwd: string; last: boolean; showAll: boolean }) {
  const renderer = useRenderer()
  const call = () => props.msg.tool!
  const line = () => describeTool(call(), props.cwd)
  const failed = () => call().ok === false
  const meta = () => [line().meta, duration(call().ms)].filter(Boolean).join(" · ")
  // Ctrl+O mostra um resumo de todas; o clique abre ou fecha só esta, inteira.
  const [own, setOwn] = createSignal<boolean | undefined>()
  createEffect(on(() => props.showAll, () => setOwn(undefined)))
  const full = () => own() === true
  const open = () => own() ?? props.showAll
  const detail = createMemo(() => {
    if (!open()) return []
    const list = toolDetail(call())
    return full() ? list : shorten(list, call().name === "Bash")
  })
  const click = () => {
    if (renderer.getSelection()?.getSelectedText()) return // estava copiando texto
    setOwn(!full())
  }
  const color = (kind: DetailLine["kind"]) =>
    kind === "add" ? COLOR.assistant : kind === "del" ? COLOR.system : kind === "cmd" ? COLOR.tool : kind === "note" ? COLOR.muted : COLOR.dim
  const mark = (kind: DetailLine["kind"]) => (kind === "add" ? "+ " : kind === "del" ? "- " : kind === "cmd" ? "$ " : "  ")
  return (
    <box
      flexDirection="column"
      flexShrink={0}
      marginBottom={props.last ? 1 : 0}
      paddingLeft={1}
      border={["left"]}
      borderColor={failed() ? COLOR.system : COLOR.tool}
      onMouseUp={click}
    >
      <box flexDirection="row" gap={1} height={1} width="100%">
        <text flexShrink={0} fg={failed() ? COLOR.system : call().ok ? COLOR.assistant : COLOR.dim}>
          {call().running ? props.spinner : failed() ? "✗" : call().ok ? "✓" : "·"}
        </text>
        <text flexShrink={0} fg={COLOR.tool}>
          <b>{line().verb}</b>
        </text>
        <box flexGrow={1} flexBasis={0} maxWidth={line().target.length} height={1} overflow="hidden">
          <text height={1} wrapMode="none" fg={COLOR.text}>{line().target}</text>
        </box>
        <text flexShrink={0} fg={COLOR.dim}>{[meta(), open() ? "▾" : "▸"].filter(Boolean).join(" ")}</text>
      </box>
      <Show when={!open() && failed() && call().error}>
        <box paddingLeft={2}>
          <text wrapMode="word" fg={COLOR.system}>{call().error}</text>
        </box>
      </Show>
      <For each={detail()}>
        {(l) => (
          <box paddingLeft={2} flexDirection="row" width="100%">
            <text flexShrink={0} fg={color(l.kind)}>{mark(l.kind)}</text>
            <box flexGrow={1} flexBasis={0} height={full() ? undefined : 1} overflow="hidden">
              <text wrapMode={full() ? "char" : "none"} fg={color(l.kind)}>{l.text || " "}</text>
            </box>
          </box>
        )}
      </For>
    </box>
  )
}

// Painel de tarefas: renderiza o plano multi-step do agente (tool nativa TodoWrite)
// ao vivo, encostado acima do input. Concluídas esmaecem; a em andamento destaca.
const TASKS_MAX = 6
function TaskPanel(props: { todos: Todo[] }) {
  const dims = useTerminalDimensions()
  const done = () => props.todos.filter((t) => t.status === "completed").length
  // Janela baixa mostra menos linhas, a partir da primeira que falta fazer.
  const rows = () => Math.max(1, Math.min(TASKS_MAX, dims().height - 18))
  const from = () => {
    const open = props.todos.findIndex((t) => t.status !== "completed")
    return Math.max(0, Math.min(open < 0 ? 0 : open, props.todos.length - rows()))
  }
  const icon = (s: Todo["status"]) => (s === "completed" ? "☑" : s === "in_progress" ? "◐" : "☐")
  const color = (s: Todo["status"]) =>
    s === "completed" ? COLOR.assistant : s === "in_progress" ? COLOR.user : COLOR.muted
  const text = (t: Todo) => (t.status === "in_progress" && t.activeForm ? t.activeForm : t.content)
  return (
    <box flexDirection="column" flexShrink={0} paddingX={1} border={["top"]} borderColor={COLOR.border} backgroundColor={COLOR.surface}>
      <text fg={COLOR.dim} height={1}>
        <b>Tarefas</b> · {done()}/{props.todos.length}
      </text>
      <For each={props.todos.slice(from(), from() + rows())}>
        {(t) => (
          <text fg={color(t.status)} opacity={t.status === "completed" ? 0.6 : 1} height={1}>
            {icon(t.status)} {text(t)}
          </text>
        )}
      </For>
      <Show when={props.todos.length > rows()}>
        <text fg={COLOR.dim} height={1}>  … +{props.todos.length - rows()}</text>
      </Show>
    </box>
  )
}

// ── Sidebar de contexto ────────────────────────────────────────────────────────
// Aparece à direita quando largura > 110. Mostra tokens usados, % do context
// window e custo acumulado da sessão. Barra de progresso muda de cor perto do limite.
const SIDEBAR_W = 30
// Fonte: docs Anthropic "Context windows" (jul/2026) — Opus 4.6+ e Sonnet 4.6
// são 1M por padrão; Haiku 4.5 é 200k. Default conservador p/ modelo desconhecido.
const MODEL_CTX: Record<string, number> = {
  "claude-opus-5": 1_000_000,
  "claude-sonnet-5": 1_000_000,
  "claude-opus-4-8": 1_000_000,
  "claude-sonnet-4-6": 1_000_000,
  "claude-haiku-4-5-20251001": 200_000,
}

// Na assinatura o valor é só uma estimativa: nada é cobrado por token.
const BILLING: Record<string, string> = { plan: " · assinatura", extra: " · uso extra" }
const costText = (r: { cost?: number; billing?: string } | null) =>
  r?.cost ? `${r.billing === "plan" ? "≈" : ""}$${r.cost.toFixed(4)}${BILLING[r.billing ?? ""] ?? ""}` : ""

function ContextSidebar(props: {
  lastResult: { cost?: number; billing?: string; inputTokens?: number; outputTokens?: number } | null
  model: string
}) {
  const maxCtx = () =>
    models().find((m) => m.value === props.model)?.context ?? MODEL_CTX[props.model] ?? 200_000
  const inp = () => props.lastResult?.inputTokens ?? 0
  const out = () => props.lastResult?.outputTokens ?? 0
  const pct = () => Math.min(100, Math.round((inp() / maxCtx()) * 100))
  const fmt = (n: number) => (n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n))

  // Barra de 10 chars: ■ = usado, ░ = livre
  const bar = () => {
    const filled = Math.round(pct() / 10)
    return `[${"■".repeat(filled)}${"░".repeat(10 - filled)}] ${pct()}%`
  }
  const barColor = () =>
    pct() > 80 ? COLOR.system : pct() > 60 ? COLOR.tool : COLOR.dim

  const hasCost = () => !!props.lastResult?.cost
  const hasTokens = () => inp() > 0

  return (
    <box
      width={SIDEBAR_W}
      flexDirection="column"
      border={["left"]}
      borderColor={COLOR.border}
      paddingX={1}
    >
      <text fg={COLOR.dim}>
        <b>⊙ Contexto</b>
      </text>
      <box height={1} />
      <Show
        when={hasTokens()}
        fallback={<text fg={COLOR.muted}>sem dados ainda</text>}
      >
        <text fg={COLOR.text}>↓ {fmt(inp())} tokens</text>
        <text fg={COLOR.dim}>↑ {fmt(out())} output</text>
        <box height={1} />
        <text fg={barColor()}>{bar()}</text>
      </Show>
      <Show when={hasCost()}>
        <box height={1} />
        <text fg={COLOR.muted}>{costText(props.lastResult)}</text>
      </Show>
    </box>
  )
}

// Verbo de ação por tool — o header diz O QUE será feito, não só "aprovar".
const APPROVAL_VERB: Record<string, string> = {
  Bash: "Executar comando",
  Write: "Escrever arquivo",
  Edit: "Editar arquivo",
  MultiEdit: "Editar arquivo",
  Read: "Ler arquivo",
  Glob: "Buscar arquivos",
  Grep: "Buscar no código",
  WebFetch: "Buscar URL",
}
const APPROVAL_MAX = 8 // linhas de preview de conteúdo antes de truncar
const DIFF_MAX = 5 // linhas por lado do diff (− / +) antes de truncar

function ApprovalCard(props: {
  approval: { id: string; tool: string; input: any }
  onRespond: (id: string, approved: boolean) => void
  onAlways: (id: string, tool: string) => void
}) {
  const dims = useTerminalDimensions()

  useKeyboard((k) => {
    // Responder devolve o foco ao input; sem isto a mesma tecla ("y") cairia nele.
    if (["y", "n", "a", "return", "escape"].includes(k.name)) k.preventDefault()
    if (k.name === "y" || k.name === "return") props.onRespond(props.approval.id, true)
    else if (k.name === "n" || k.name === "escape") props.onRespond(props.approval.id, false)
    else if (k.name === "a") props.onAlways(props.approval.id, props.approval.tool)
  })

  const tool = () => props.approval.tool
  const input = () => props.approval.input ?? {}
  // O cartão não encolhe; em janela baixa ele mostra menos linhas e diz quantas faltam.
  const diffMax = () => Math.max(1, Math.min(DIFF_MAX, Math.floor((dims().height - 15) / 2)))
  const argMax = () => Math.max(1, Math.min(APPROVAL_MAX, dims().height - 14))
  // Quebrado à mão para contar as linhas de verdade e não empurrar os botões para fora.
  const commandLines = () => {
    const width = Math.max(20, dims().width - 8)
    return String(input().command ?? "").trim().split("\n")
      .flatMap((l) => l.match(new RegExp(`.{1,${width}}`, "gu")) ?? [""])
  }
  const commandMax = () => Math.max(1, dims().height - 15)
  const verb = () => APPROVAL_VERB[tool()] ?? `Usar ${tool()}`

  const isFile = () => tool() === "Write" || tool() === "Edit" || tool() === "MultiEdit"
  const isEdit = () => tool() === "Edit" || tool() === "MultiEdit"
  const isKnown = () => isFile() || tool() === "Bash"

  // trunca uma linha à largura interna do card (estilo editor, sem wrap)
  const trunc = (s: string) => {
    const max = Math.max(16, dims().width - 6)
    return s.length > max ? s.slice(0, max - 1) + "…" : s
  }
  const linesOf = (v: unknown) => String(v ?? "").split("\n")
  const editOld = () => linesOf(input().old_string)
  const editNew = () => linesOf(input().new_string)
  const writeLines = () => linesOf(input().content)

  // tools desconhecidas: args como "chave: valor"
  const argLines = () =>
    Object.entries(input()).map(
      ([k, v]) => `${k}: ${typeof v === "string" ? v : JSON.stringify(v)}`,
    )

  return (
    <box
      flexShrink={0}
      flexDirection="column"
      borderStyle="rounded"
      borderColor={COLOR.accent}
      backgroundColor={COLOR.surface}
      paddingX={1}
      marginX={1}
      gap={0}
    >
      {/* Cabeçalho: verbo de ação + nome da tool à direita */}
      <box flexDirection="row" gap={1}>
        <text fg={COLOR.accent}>
          <b>⚠ {verb()}</b>
        </text>
        <box flexGrow={1} />
        <text fg={COLOR.dim}>{tool()}</text>
      </box>

      {/* Bash: o comando inteiro, com quebra de linha; o que não couber é avisado */}
      <Show when={tool() === "Bash"}>
        <box marginTop={1}>
          <For each={commandLines().slice(0, commandMax())}>
            {(ln) => <text fg={COLOR.text} height={1}>{ln || " "}</text>}
          </For>
          <Show when={commandLines().length > commandMax()}>
            <text fg={COLOR.system} height={1}>
              <b>… +{commandLines().length - commandMax()} linhas do comando não cabem aqui</b>
            </text>
          </Show>
        </box>
      </Show>

      {/* Write/Edit: caminho do arquivo em destaque */}
      <Show when={isFile()}>
        <box marginTop={1}>
          <text fg={COLOR.user}>{trunc(String(input().file_path ?? ""))}</text>
        </box>
      </Show>

      {/* Edit: mini-diff (− removido / + adicionado) */}
      <Show when={isEdit()}>
        <box flexDirection="column">
          <For each={editOld().slice(0, diffMax())}>
            {(ln) => (
              <text fg={COLOR.system} wrapMode="none">
                {trunc("- " + ln)}
              </text>
            )}
          </For>
          <Show when={editOld().length > diffMax()}>
            <text fg={COLOR.muted}>  … +{editOld().length - diffMax()}</text>
          </Show>
          <For each={editNew().slice(0, diffMax())}>
            {(ln) => (
              <text fg={COLOR.assistant} wrapMode="none">
                {trunc("+ " + ln)}
              </text>
            )}
          </For>
          <Show when={editNew().length > diffMax()}>
            <text fg={COLOR.muted}>  … +{editNew().length - diffMax()}</text>
          </Show>
        </box>
      </Show>

      {/* Write: preview do conteúdo a ser gravado */}
      <Show when={tool() === "Write"}>
        <box flexDirection="column">
          <For each={writeLines().slice(0, argMax())}>
            {(ln) => (
              <text fg={COLOR.dim} wrapMode="none">
                {trunc("  " + ln)}
              </text>
            )}
          </For>
          <Show when={writeLines().length > argMax()}>
            <text fg={COLOR.muted}>  … +{writeLines().length - argMax()} linhas</text>
          </Show>
        </box>
      </Show>

      {/* Tools desconhecidas: args como chave: valor */}
      <Show when={!isKnown()}>
        <box flexDirection="column" marginTop={1}>
          <For each={argLines().slice(0, argMax())}>
            {(ln) => (
              <text fg={COLOR.dim} wrapMode="none">
                {trunc(ln)}
              </text>
            )}
          </For>
          <Show when={argLines().length > argMax()}>
            <text fg={COLOR.muted}>  … +{argLines().length - argMax()} linhas</text>
          </Show>
        </box>
      </Show>

      {/* Ações */}
      <box flexDirection="row" gap={2} marginTop={1}>
        <text fg={COLOR.assistant}>
          <b>Y</b> aprovar
        </text>
        <text fg={COLOR.system}>
          <b>N</b> recusar
        </text>
        <text fg={COLOR.tool}>
          <b>A</b> sempre
        </text>
        <box flexGrow={1} />
        <text fg={COLOR.dim}>↵ sim · esc não</text>
      </box>
    </box>
  )
}

const OUTRA = "Escrever outra resposta"

// Uma pergunta por vez; as respostas só vão quando a última for respondida ou pulada.
function AskCard(props: {
  question: {
    id: string
    questions: Array<{
      question: string
      header?: string
      options?: Array<{ label: string; description?: string }>
    }>
  }
  onRespond: (id: string, answers: Record<string, string>) => void
}) {
  const [step, setStep] = createSignal(0)
  const [optIdx, setOptIdx] = createSignal(0)
  const [writing, setWriting] = createSignal(false)
  const answers: Record<string, string> = {}
  const total = () => props.question.questions.length
  const q = () => props.question.questions[step()]
  const options = () => q()?.options ?? []
  const typing = () => writing() || options().length === 0
  let field: InputRenderable | undefined
  const dims = useTerminalDimensions()
  // Lista maior que a janela vira uma fatia que acompanha a seleção.
  const items = (): Array<{ label: string; description?: string }> => [...options(), { label: OUTRA }]
  const rows = () => Math.max(1, Math.min(items().length, dims().height - 13))
  const from = () => Math.max(0, Math.min(optIdx() - rows() + 1, items().length - rows()))

  const next = (value?: string) => {
    if (value) answers[q().question] = value
    if (step() + 1 >= total()) return props.onRespond(props.question.id, answers)
    if (field) field.value = ""
    setOptIdx(0)
    setWriting(false)
    setStep((i) => i + 1)
  }

  useKeyboard((k) => {
    if (k.name === "escape") {
      if (writing()) return setWriting(false)
      return next()
    }
    if (typing()) return
    if (k.name === "up") setOptIdx((i) => Math.max(0, i - 1))
    if (k.name === "down") setOptIdx((i) => Math.min(options().length, i + 1))
    if (k.name === "return") {
      // Sem isto, o mesmo Enter chegaria ao campo que acabou de abrir.
      k.preventDefault()
      if (optIdx() === options().length) setWriting(true)
      else next(options()[optIdx()].label)
    }
  })

  return (
    <box
      flexDirection="column"
      flexShrink={0}
      borderStyle="rounded"
      borderColor={COLOR.accent}
      backgroundColor={COLOR.surface}
      paddingX={1}
      marginX={1}
      gap={0}
    >
      <text fg={COLOR.accent} wrapMode="word">
        <b>{`? ${total() > 1 ? `(${step() + 1}/${total()}) ` : ""}${q()?.question}`}</b>
      </text>
      <Show
        when={!typing()}
        fallback={
          <box flexDirection="row" gap={1} height={1}>
            <text fg={COLOR.muted}>›</text>
            <input
              ref={(r: InputRenderable) => (field = r)}
              flexGrow={1}
              onSubmit={((v: string) => v.trim() && next(v.trim())) as any}
              focused={true}
              placeholder="resposta..."
            />
          </box>
        }
      >
        <For each={items().slice(from(), from() + rows())}>
          {(opt, i) => (
            <text fg={from() + i() === optIdx() ? COLOR.accent : COLOR.text} height={1}>
              {`${from() + i() === optIdx() ? "▸" : " "} ${opt.label}${opt.description ? ` — ${opt.description}` : ""}`}
            </text>
          )}
        </For>
      </Show>
      <text fg={COLOR.dim} height={1}>
        {typing()
          ? `Enter envia · Esc ${writing() ? "volta" : "pula"}`
          : "↑↓ navegar · Enter escolher · Esc pula"}
      </text>
    </box>
  )
}

function Toast(props: { toast: { text: string; variant: "info" | "success" | "error" } }) {
  const color = () =>
    props.toast.variant === "error"
      ? COLOR.system
      : props.toast.variant === "success"
      ? COLOR.assistant
      : COLOR.user
  return (
    <box
      position="absolute"
      top={2}
      right={2}
      zIndex={4000}
      borderStyle="rounded"
      borderColor={color()}
      backgroundColor={COLOR.surface}
      paddingX={1}
    >
      <text fg={color()}>{props.toast.text}</text>
    </box>
  )
}

export function ChatScreen(props: { chatId: string; cwd: string; onBack: () => void }) {
  const dims = useTerminalDimensions()
  const renderer = useRenderer()
  const {
    store,
    takeDraft,
    sendMessage,
    stopAgent,
    sendCommand,
    saveDigest,
    respondApproval,
    respondApprovalAlways,
    respondQuestion,
    showToast,
  } = createWsClient(props.chatId)

  let scroll: ScrollBoxRenderable
  let input: TextareaRenderable | undefined
  const pastes = new Pastes()
  const setField = (text: string) => {
    if (!input) return
    input.setText(text)
    input.gotoBufferEnd()
  }
  const [inputFocused, setInputFocused] = createSignal(true)

  // Modelo/effort do chat (enviados em cada mensagem; backend recria a sessão ao trocar).
  // Inicializa do config salvo, validando contra a lista atual (ignora valor obsoleto).
  const cfg = getConfig()
  const [model, setModel] = createSignal(validModel(cfg.model))
  let picked = false // escolha feita no menu enquanto a lista carregava
  loadModels()
    .then(() => {
      if (!picked) setModel(validModel(getConfig().model))
      if (!models().length) showToast("Nenhum modelo liberado: falta fazer login", "error")
    })
    .catch((e) => showToast((e as Error).message, "error"))
  const [effort, setEffort] = createSignal(
    EFFORTS.some((e) => e.value === cfg.effort) ? cfg.effort! : "",
  )

  // Dialog ativo (model/effort/theme/commands) — null = nenhum.
  const [dialog, setDialog] = createSignal<DialogKind>(null)
  // tema ativo antes de abrir o dialog de temas (para reverter no cancelar)
  let themeBefore = themeName()
  const openTheme = () => {
    themeBefore = themeName()
    setDialog("theme")
  }

  // Spinner: cicla enquanto o agente trabalha (streaming/thinking).
  const [spinFrame, setSpinFrame] = createSignal(0)
  const timer = setInterval(() => setSpinFrame((f) => (f + 1) % SPINNER.length), 90)
  onCleanup(() => clearInterval(timer))
  const spinner = () => SPINNER[spinFrame()]

  // Mostrar/ocultar o raciocínio (thinking) já concluído — toggle global (Ctrl+R).
  // Enquanto o agente pensa, o bloco aparece ao vivo; ao terminar, colapsa num resumo.
  const [showThinking, setShowThinking] = createSignal(false)
  const [showTools, setShowTools] = createSignal(false) // resultado das ferramentas (Ctrl+O)

  // Histórico de mensagens enviadas, navegável com ↑/↓ quando o input está vazio.
  let sent: string[] = []
  let histIdx = -1

  // Foco imperativo no input. No OpenTUI o foco é imperativo: mudar só o prop
  // `focused` não desfoca — sem blur() o input nativo continua capturando teclas
  // (era por isso que o "y" de aprovar vazava e ficava no input). Então damos
  // blur() ao bloquear (approval/question/dialog) e refocamos ao liberar.
  createEffect(() => {
    const blocked = store.pendingApproval || store.pendingQuestion || dialog()
    setInputFocused(!blocked)
    if (blocked) input?.blur()
    else if (input && !input.focused) input.focus()
  })

  // Mensagem que não chegou ao servidor: volta para o input, antes do que já foi digitado.
  createEffect(() => {
    if (!store.draft || !input) return
    const text = [takeDraft(), input.plainText].filter(Boolean).join(" ")
    setField(text)
    setInputText(text)
    showToast("A mensagem não chegou ao servidor e voltou para o campo", "error")
  })

  const recall = (dir: -1 | 1) => {
    if (!input || !sent.length) return false
    // Texto próprio ou editado: ↑/↓ andam pelas linhas dele.
    const text = input.plainText
    if (!text.trim()) histIdx = sent.length
    else if (text !== sent[histIdx]) return false
    histIdx = Math.max(0, Math.min(sent.length, histIdx + dir))
    setField(sent[histIdx] ?? "")
    return true
  }

  // Registry de comandos do palette (Ctrl+P).
  const commands: SelectOption[] = [
    { value: "model", label: "Trocar modelo", hint: "Ctrl+M" },
    { value: "effort", label: "Trocar effort", hint: "Ctrl+E" },
    { value: "theme", label: "Trocar tema", hint: "Ctrl+T" },
    { value: "compact", label: "Compactar contexto", hint: "/compact" },
    { value: "test", label: "Rodar tester", hint: "/test" },
    { value: "digest", label: "Salvar digest da conversa", hint: "/digest" },
    { value: "thinking", label: "Mostrar/ocultar raciocínio", hint: "Ctrl+R" },
    { value: "tools", label: "Mostrar/ocultar resultado das ferramentas", hint: "Ctrl+O" },
    { value: "back", label: "Voltar à lista de chats", hint: "ESC" },
    { value: "exit", label: "Sair do my-agent", hint: "/exit" },
  ]

  // Encerra o app. PRIMEIRO desliga o mouse-tracking de forma síncrona e explícita:
  // `renderer.useMouse = false` chama lib.disableMouse() na hora, mandando as
  // sequências ANSI de disable. É o que conserta o "35;43;15M..." vazando no shell —
  // porque o destroy() ADIA a finalização quando há frame em curso (60fps), e no
  // caminho adiado o OpenTUI NÃO chama disableMouse (só zera o flag interno).
  // Desligar antes garante o mouse off independente do timing do teardown.
  // Depois destroy() restaura o resto (alternate screen, cursor); no FIM do
  // teardown o hook onDestroy (index.tsx) chama process.exit, matando o processo
  // (WebSocket + setInterval do spinner manteriam o event loop vivo).
  const quit = () => {
    renderer.useMouse = false
    renderer.destroy()
  }

  const runCommand = (value: string) => {
    setDialog(null)
    switch (value) {
      case "model":
        setDialog("model")
        break
      case "effort":
        setDialog("effort")
        break
      case "theme":
        openTheme()
        break
      case "compact":
        sendCommand("compact")
        showToast("Compactando contexto...", "info")
        break
      case "digest":
        void saveDigest()
        break
      case "test":
        sendCommand("test", undefined, props.cwd, model() || undefined)
        showToast("Rodando tester...", "info")
        break
      case "thinking":
        setShowThinking((v) => !v)
        showToast(showThinking() ? "Raciocínio visível" : "Raciocínio oculto", "info")
        break
      case "tools":
        setShowTools((v) => !v)
        break
      case "back":
        props.onBack()
        break
      case "exit":
        quit()
        break
    }
  }

  // ── Slash autocomplete: digitar "/" abre um popup de comandos sobre o input ──
  const SLASH: SelectOption[] = [
    { value: "model", label: "/model", hint: "trocar modelo" },
    { value: "effort", label: "/effort", hint: "trocar effort" },
    { value: "theme", label: "/theme", hint: "trocar tema" },
    { value: "compact", label: "/compact", hint: "compactar contexto" },
    { value: "test", label: "/test", hint: "rodar tester" },
    { value: "digest", label: "/digest", hint: "salvar resumo em HTML" },
    { value: "thinking", label: "/thinking", hint: "mostrar/ocultar raciocínio" },
    { value: "tools", label: "/tools", hint: "mostrar/ocultar resultados (Ctrl+O)" },
    { value: "back", label: "/back", hint: "voltar à lista" },
    { value: "exit", label: "/exit", hint: "encerrar e fechar" },
  ]
  // Largura fixa da coluna de labels p/ alinhar os hints (não pula ao filtrar).
  const SLASH_LABEL_W = Math.max(...SLASH.map((c) => c.label.length)) + 1
  const [inputText, setInputText] = createSignal("")
  const [before, setBefore] = createSignal("") // o que vem antes do cursor
  const typed = () => {
    if (!input) return
    if (input.plainText !== inputText()) setSlashIdx(0)
    setInputText(input.plainText)
    setBefore(input.getTextRange(0, input.cursorOffset))
    setLines(input.virtualLineCount)
  }
  const [slashIdx, setSlashIdx] = createSignal(0)
  // Um caminho ("/home/...") ou "/algo com texto" é mensagem, não comando.
  const slashMode = () => /^\/[^\s/]*[ \t]*$/.test(inputText())
  const slashItems = (): SelectOption[] => {
    return fuzzyFilter(SLASH, inputText().slice(1), (c) => c.value)
  }

  // ── "@" abre a lista de arquivos do projeto, no mesmo menu do "/" ──
  const [files, setFiles] = createSignal<string[]>([])
  const [dismissed, setDismissed] = createSignal(false) // Esc fecha até o próximo "@"
  const token = () => (slashMode() ? null : mentionAt(before()))
  const mentioning = createMemo(() => token() !== null)
  createEffect(() => {
    if (!mentioning()) return void setDismissed(false)
    loadFiles(props.cwd).then(setFiles).catch((e) => showToast((e as Error).message, "error"))
  })
  const fileItems = createMemo((): SelectOption[] => {
    const q = token()
    return q === null || dismissed() ? [] : pickFiles(files(), q).map((f) => ({ value: f, label: f }))
  })
  const complete = () => {
    const file = fileItems()[slashIdx()]?.value
    if (!file || !input) return
    for (const _ of `@${token()}`) input.deleteCharBackward()
    input.insertText(mention(file))
    typed()
  }

  const menuItems = () => (slashMode() ? slashItems() : fileItems())
  // O campo cresce com o texto, até um terço da janela; depois rola por dentro.
  const inputMax = () => Math.max(1, Math.min(8, Math.floor(dims().height / 3) - 2))
  const [lines, setLines] = createSignal(1) // já contando a linha que quebra sozinha
  const inputRows = () => Math.min(inputMax(), lines())
  // Janela baixa: mostra só as linhas que cabem, acompanhando o item marcado.
  const slashRows = () => Math.min(slashMode() ? 99 : 8, Math.max(1, dims().height - 11 - (inputRows() - 1)))
  const slashFrom = () =>
    Math.max(0, Math.min(slashIdx() - Math.floor(slashRows() / 2), menuItems().length - slashRows()))
  const slashOpen = () => menuItems().length > 0 && !dialog() && !store.pendingApproval && !store.pendingQuestion

  // executa o slash selecionado (ou o exato digitado) e limpa o input
  const runSlash = () => {
    const items = slashItems()
    const pick = items[slashIdx()] ?? items[0]
    if (!pick) return false
    setField("")
    typed()
    runCommand(pick.value)
    return true
  }

  let lastStop = 0
  useKeyboard((k) => {
    // Card pendente (aprovação/pergunta) ou dialog: eles são donos do teclado.
    // Sem isso, ESC/Ctrl+M/etc vazariam e derrubariam a aprovação em andamento.
    // Só o Ctrl+C passa pelo card: uma pergunta não expira, e parar é a saída.
    const card = store.pendingApproval || store.pendingQuestion
    if (dialog() || (card && !(k.ctrl && k.name === "c"))) return
    typed() // o aviso de mudança do campo chega atrasado; a tecla decide com o texto de agora

    if (k.ctrl && k.name === "c") {
      // Se o servidor não confirmar a parada, um segundo Ctrl+C ainda consegue sair.
      if (store.status === "idle" || Date.now() - lastStop < 3000) return quit()
      lastStop = Date.now()
      stopAgent()
      showToast("Parando... Ctrl+C de novo para sair", "info")
      return
    }
    if (k.name === "escape") {
      // Slash aberto: ESC fecha o menu (limpa o input) em vez de voltar à lista.
      if (slashOpen()) {
        if (!slashMode()) return setDismissed(true)
        setField("")
        return typed()
      }
      props.onBack()
      return
    }
    // Atalhos de dialog
    if (k.ctrl && k.name === "m") return setDialog("model")
    if (k.ctrl && k.name === "e") return setDialog("effort")
    if (k.ctrl && k.name === "t") return openTheme()
    if (k.ctrl && k.name === "p") return setDialog("commands")
    if (k.ctrl && k.name === "r") return setShowThinking((v) => !v)
    if (k.ctrl && k.name === "o") return setShowTools((v) => !v)
    // Slash autocomplete aberto: ↑↓ navegam o popup, Tab completa o nome.
    if (slashOpen()) {
      const plain = !k.shift && !k.meta && !k.ctrl
      const enter = plain && (k.name === "return" || k.name === "kpenter")
      if (k.name === "up" || k.name === "down" || k.name === "tab" || (enter && !slashMode())) k.preventDefault()
      if (k.name === "up") return setSlashIdx((i) => Math.max(0, i - 1))
      if (k.name === "down")
        return setSlashIdx((i) => Math.min(menuItems().length - 1, i + 1))
      if (!slashMode() && (k.name === "tab" || enter)) return complete()
      if (k.name === "tab") {
        const pick = slashItems()[slashIdx()]
        if (pick) setField(pick.label)
        return typed()
      }
      // Enter cai no onSubmit do input (runSlash); demais teclas seguem a digitação.
    }
    // Scrollback da conversa
    if (k.name === "pageup") scroll?.scrollBy(-Math.floor(scroll.height / 2))
    if (k.name === "pagedown") scroll?.scrollBy(Math.floor(scroll.height / 2))
    // Histórico de input (só quando o input tem foco e sem slash)
    if (input?.focused && !slashOpen()) {
      if (k.name === "up" && recall(-1)) k.preventDefault()
      if (k.name === "down" && recall(1)) k.preventDefault()
    }
  })

  // Quebras de linha sobrevivem à colagem; texto grande vira um marcador (ver composer.ts).
  const paste = (e: PasteEvent) => {
    e.preventDefault()
    if (!input) return
    const { insert, marker } = pastes.add(stripAnsiSequences(decodePasteBytes(e.bytes)))
    const start = input.cursorOffset
    input.insertText(insert)
    // virtual: o cursor pula o marcador, e apagar leva ele inteiro
    if (marker) input.extmarks.create({ start, end: start + insert.length, virtual: true })
    typed()
  }

  const submit = () => {
    typed()
    const v = inputText()
    // "/comando" → executa em vez de enviar como mensagem
    if (slashMode() && runSlash()) return
    const text = v.trim()
    if (!text || store.status !== "idle") return
    if (!model()) {
      setDialog("model")
      return // o texto continua no input
    }
    if (!sendMessage(pastes.expand(text), { model: model(), effort: effort(), cwd: props.cwd })) return
    sent.push(text)
    histIdx = -1
    setField("")
    typed()
  }

  // Opções dos dialogs (com ● no item atual)
  const modelOpts = (): SelectOption[] =>
    models().map((m) => ({ ...m, current: m.value === model() }))
  const effortOpts = (): SelectOption[] =>
    EFFORTS.map((e) => ({ ...e, current: e.value === effort() }))
  const themeOpts = (): SelectOption[] =>
    Object.keys(THEMES).map((name) => ({ value: name, label: name, current: name === themeName() }))

  const statusColor = () =>
    store.status === "streaming" ? COLOR.accent : store.status === "thinking" ? COLOR.tool : COLOR.muted

  const statusLabel = () =>
    store.status === "streaming"
      ? `${spinner()} streaming`
      : store.status === "thinking"
      ? `${spinner()} thinking`
      : "idle"

  // basename do cwd (cross-platform), com ~ pro home — onde o agente opera
  const cwdLabel = () => {
    const home = process.env.HOME || process.env.USERPROFILE || ""
    if (home && props.cwd === home) return "~"
    const base = props.cwd.replace(/[/\\]+$/, "").split(/[/\\]/).pop()
    return base ? `📁 ${base}` : props.cwd
  }

  const costLabel = () =>
    costText(store.lastResult)
  const tokensLabel = () => {
    const r = store.lastResult
    if (!r?.inputTokens && !r?.outputTokens) return ""
    const fmt = (n?: number) => (n && n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n ?? 0))
    return `↓${fmt(r?.inputTokens)} ↑${fmt(r?.outputTokens)}`
  }

  return (
    <box flexDirection="column" width={dims().width} height={dims().height}>
      {/* Header bar — identidade e config da sessão */}
      <box flexShrink={0} flexDirection="row" gap={2} paddingX={1} border={["bottom"]} borderColor={COLOR.border}>
        <text fg={COLOR.user}>
          <b>my-agent</b>
        </text>
        <text fg={COLOR.dim}>{cwdLabel()}</text>
        <text fg={COLOR.accent}>{modelLabel(model())}</text>
        <Show when={effort()}>
          <text fg={COLOR.tool}>{effortLabel(effort())}</text>
        </Show>
      </box>

      {/* Content row: messages + sidebar de contexto (quando width > 110) */}
      <box flexDirection="row" flexGrow={1} flexShrink={1} minHeight={0}>
        <scrollbox ref={(r: any) => (scroll = r)} stickyScroll={true} stickyStart="bottom" flexGrow={1}>
          <box height={1} />
          <For each={store.messages}>
            {(msg, i) => (
              <Show
                when={msg.tool}
                fallback={<MessageItem msg={msg} spinner={spinner()} showThinking={showThinking()} />}
              >
                <ToolItem msg={msg} spinner={spinner()} cwd={props.cwd} last={!store.messages[i() + 1]?.tool} showAll={showTools()} />
              </Show>
            )}
          </For>
          <Show when={store.messages.length === 0}>
            <box paddingLeft={2} paddingTop={1}>
              <text fg={COLOR.dim}>Nenhuma mensagem ainda. Ctrl+P abre o menu de comandos.</text>
            </box>
          </Show>
          <box height={1} />
        </scrollbox>
        <Show when={dims().width > 110}>
          <ContextSidebar lastResult={store.lastResult} model={model()} />
        </Show>
      </box>

      {/* Painel de tarefas (plano TodoWrite do agente) */}
      <Show when={store.todos.length > 0 && (dims().height >= 30 || !(store.pendingApproval || store.pendingQuestion))}>
        <TaskPanel todos={store.todos} />
      </Show>

      {/* Approval */}
      <Show when={store.pendingApproval}>
        {(a) => (
          <ApprovalCard approval={a()} onRespond={respondApproval} onAlways={respondApprovalAlways} />
        )}
      </Show>

      {/* AskUserQuestion */}
      <Show when={store.pendingQuestion}>
        {(q) => <AskCard question={q()} onRespond={respondQuestion} />}
      </Show>

      {/* Slash menu (estilo OpenCode: trilha lateral + linha selecionada com fundo,
          encostado no input — sem caixa de popup) */}
      <Show when={slashOpen()}>
        <box flexDirection="column" flexShrink={0} paddingX={1} border={["left"]} borderColor={COLOR.accent}>
          <box paddingX={1}>
            <text fg={COLOR.dim}>{menuItems().length > slashRows() ? `${slashIdx() + 1}/${menuItems().length}` : slashMode() ? "comandos" : "arquivos"} · ↑↓ navega · enter {slashMode() ? "executa" : "escolhe"} · esc fecha</text>
          </box>
          <For each={menuItems().slice(slashFrom(), slashFrom() + slashRows())}>
            {(c, i) => (
              <box
                flexDirection="row"
                paddingX={1}
                backgroundColor={
                  slashFrom() + i() === slashIdx() ? (c.value === "exit" ? COLOR.system : COLOR.accent) : undefined
                }
              >
                <text
                  fg={
                    slashFrom() + i() === slashIdx() ? COLOR.bg : c.value === "exit" ? COLOR.system : COLOR.text
                  }
                >
                  {c.label.padEnd(SLASH_LABEL_W)}
                </text>
                <text fg={slashFrom() + i() === slashIdx() ? COLOR.bg : COLOR.dim}>{c.hint}</text>
              </box>
            )}
          </For>
        </box>
      </Show>

      {/* Input bar */}
      <box flexDirection="row" flexShrink={0} gap={1} paddingX={1} border={["top"]} borderColor={COLOR.border}>
        <text fg={slashMode() ? COLOR.accent : store.status !== "idle" ? COLOR.accent : COLOR.muted} height={1}>
          {slashMode() ? "/" : ">"}
        </text>
        <textarea
          ref={(r: TextareaRenderable) => (input = r)}
          flexGrow={1}
          minHeight={1}
          maxHeight={inputMax()}
          wrapMode="word"
          keyBindings={COMPOSER_KEYS}
          onContentChange={typed}
          onCursorChange={typed}
          onPaste={paste}
          onSubmit={submit}
          focused={inputFocused()}
          placeholder={
            store.status !== "idle"
              ? "aguardando... (Ctrl+C para parar)"
              : "mensagem... · / comandos · @ arquivos · Ctrl+P palette"
          }
        />
      </box>

      {/* Footer — métricas ao vivo da sessão */}
      <box flexDirection="row" flexShrink={0} gap={2} paddingX={1} border={["top"]} borderColor={COLOR.border}>
        <text fg={store.connection === "ready" ? statusColor() : COLOR.system}>
          {store.connection !== "ready" || store.status !== "idle" ? spinner() : "●"}
        </text>
        <text fg={store.connection === "ready" ? statusColor() : COLOR.system}>
          {store.connection === "connecting"
            ? "conectando"
            : store.connection === "lost"
            ? "desconectado · tentando de novo"
            : store.status === "idle"
            ? "pronto"
            : store.status}
        </text>
        <box flexGrow={1} />
        <Show when={tokensLabel()}>
          <text fg={COLOR.dim}>{tokensLabel()}</text>
        </Show>
        <Show when={costLabel()}>
          <text fg={COLOR.muted}>{costLabel()}</text>
        </Show>
      </box>

      {/* Toast */}
      <Show when={store.toast}>{(t) => <Toast toast={t()} />}</Show>

      {/* Dialogs */}
      <Show when={dialog() === "model"}>
        <DialogSelect
          title="Trocar modelo"
          options={modelOpts()}
          onSelect={(v) => {
            picked = true
            setModel(v)
            updateConfig({ model: v })
            setDialog(null)
            showToast(`Modelo: ${modelLabel(v)}`, "success")
          }}
          onCancel={() => setDialog(null)}
        />
      </Show>

      <Show when={dialog() === "effort"}>
        <DialogSelect
          title="Trocar effort (raciocínio)"
          options={effortOpts()}
          onSelect={(v) => {
            setEffort(v)
            updateConfig({ effort: v })
            setDialog(null)
            showToast(`Effort: ${effortLabel(v)}`, "success")
          }}
          onCancel={() => setDialog(null)}
        />
      </Show>

      <Show when={dialog() === "theme"}>
        <DialogSelect
          title="Trocar tema"
          options={themeOpts()}
          onMove={(v) => setTheme(v)}
          onSelect={(v) => {
            setTheme(v)
            updateConfig({ theme: v })
            setDialog(null)
            showToast(`Tema: ${v}`, "success")
          }}
          onCancel={() => {
            setTheme(themeBefore) // reverte o preview ao vivo
            setDialog(null)
          }}
        />
      </Show>

      <Show when={dialog() === "commands"}>
        <DialogSelect
          title="Comandos"
          options={commands}
          onSelect={runCommand}
          onCancel={() => setDialog(null)}
        />
      </Show>
    </box>
  )
}
