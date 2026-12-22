import { createStore, produce } from "solid-js/store"
import { onCleanup } from "solid-js"

const WS_URL = "ws://localhost:3001/ws"
const BASE = "http://localhost:3001"

import { parseTool, type ToolCall } from "./toolLine"

export type UIMessage = {
  id: string
  role: "user" | "assistant" | "thinking" | "tool" | "tester" | "system"
  content: string
  streaming: boolean
  duration?: number    // duração do thinking em ms (só nos blocos role="thinking")
  tool?: ToolCall      // só nos blocos role="tool"
  agentName?: string   // nome de exibição do agente (ex: "Ciel"); null = legado
}

// Plano multi-step do agente (tool nativa TodoWrite). O agente emite a lista
// COMPLETA a cada update — substituímos, não acumulamos.
export type Todo = {
  content: string
  status: "pending" | "in_progress" | "completed"
  activeForm?: string
}

export type PendingApproval = { id: string; tool: string; input: any }
export type PendingQuestion = {
  id: string
  questions: Array<{
    question: string
    header: string
    options?: Array<{ label: string; description?: string }>
  }>
}

export type Toast = { id: string; text: string; variant: "info" | "success" | "error" }

type WsStore = {
  messages: UIMessage[]
  todos: Todo[]
  status: "idle" | "streaming" | "thinking"
  lastResult: { cost?: number; billing?: string; inputTokens?: number; outputTokens?: number } | null
  pendingApproval: PendingApproval | null
  pendingQuestion: PendingQuestion | null
  // "ready" só depois do histórico: antes disso ele apagaria a mensagem recém-enviada
  connection: "connecting" | "ready" | "lost"
  draft: string | null // texto que não chegou ao servidor e volta para o input
  toast: Toast | null
}

export function createWsClient(chatId: string) {
  const [store, setStore] = createStore<WsStore>({
    messages: [],
    todos: [],
    status: "idle",
    lastResult: null,
    pendingApproval: null,
    pendingQuestion: null,
    connection: "connecting",
    draft: null,
    toast: null,
  })

  let ws: WebSocket

  // Rastreia o timestamp de início de cada bloco de thinking (por id de mensagem)
  // para calcular a duração ao receber thinking_end.
  const thinkingStart = new Map<string, number>()

  // tools que o usuário marcou como "sempre" -> auto-aprovadas no resto da sessão
  const alwaysApprove = new Set<string>()

  const send = (msg: any): boolean => {
    if (ws?.readyState !== WebSocket.OPEN) return false
    ws.send(JSON.stringify(msg))
    return true
  }

  // Mensagem enviada que o servidor ainda não ecoou (user_message). `before` = quantas
  // iguais já havia, para reconhecê-la no histórico se a conexão cair nesse meio.
  let unconfirmed: { id: string; text: string; before: number } | null = null
  const countSame = (list: { role: string; content: string }[], text: string) =>
    list.filter((m) => m.role === "user" && m.content === text).length

  const giveBack = () => {
    if (!unconfirmed) return
    const { id, text } = unconfirmed
    unconfirmed = null
    setStore(produce((s) => {
      s.messages = s.messages.filter((m) => m.id !== id)
      s.draft = text
      s.status = "idle"
    }))
  }

  let toastTimer: ReturnType<typeof setTimeout> | undefined
  const showToast = (text: string, variant: Toast["variant"] = "info") => {
    setStore("toast", { id: String(Date.now()), text, variant })
    clearTimeout(toastTimer)
    toastTimer = setTimeout(() => setStore("toast", null), 4000)
  }

  const handleMsg = (msg: any) => {
    switch (msg.type) {
      case "connected":
        break // pronto mesmo só quando o histórico chega

      case "user_message":
        if (unconfirmed?.text === msg.content) unconfirmed = null
        break

      case "history":
        setStore("messages", (msg.messages ?? []).map((m: any) => ({
          id: m.id,
          role: m.role,
          content: m.content,
          streaming: false,
          agentName: m.agentName ?? undefined,
          tool: m.role === "tool" ? (msg.tools?.[m.id] ?? parseTool(m.content)) : undefined,
        })))
        // o my-agent-server avisa se há turno em andamento; o Express não manda o campo
        setStore({ connection: "ready", status: msg.busy ? "streaming" : "idle" })
        if (unconfirmed) {
          if (countSame(msg.messages ?? [], unconfirmed.text) > unconfirmed.before) unconfirmed = null
          else giveBack()
        }
        break

      case "assistant_start":
        setStore(produce((s) => {
          s.status = "streaming"
          s.messages.push({ id: msg.id, role: "assistant", agentName: msg.agentName, content: "", streaming: true })
        }))
        break

      case "assistant_delta":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          if (m) m.content += msg.text
        }))
        break

      case "assistant_end":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          // fim de um bloco, não do turno: ainda pode vir ferramenta. Quem encerra é "result".
          if (m) m.streaming = false
        }))
        break

      case "assistant_message":
        setStore("messages", (msgs) => [
          ...msgs,
          { id: String(Date.now()), role: "assistant", content: msg.content, streaming: false },
        ])
        break

      case "thinking_start":
        thinkingStart.set(msg.id, Date.now())
        setStore(produce((s) => {
          s.status = "thinking"
          s.messages.push({ id: msg.id, role: "thinking", content: "", streaming: true })
        }))
        break

      case "thinking_delta":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          if (m) m.content += msg.text
        }))
        break

      case "thinking_end":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          if (m) {
            m.streaming = false
            const start = thinkingStart.get(msg.id)
            if (start != null) m.duration = Date.now() - start
          }
          s.status = "streaming"
        }))
        thinkingStart.delete(msg.id)
        break

      case "tool_use":
        // TodoWrite = plano multi-step do agente → vai pro painel de Tarefas
        // (substitui a lista inteira), não vira mensagem de tool no fluxo.
        if (msg.toolName === "TodoWrite") {
          setStore("todos", msg.toolInput?.todos ?? [])
          break
        }
        setStore("status", "streaming")
        setStore("messages", (msgs) => [
          ...msgs,
          {
            id: msg.toolId,
            role: "tool",
            content: `${msg.toolName}(${JSON.stringify(msg.toolInput ?? {}).slice(0, 100)})`,
            streaming: false,
            // tracked: o servidor vai avisar quando a ferramenta terminar (o Express não avisa)
            tool: { name: msg.toolName, input: msg.toolInput ?? {}, running: !!msg.tracked },
          },
        ])
        break

      case "tool_result":
        setStore(produce((s) => {
          const t = s.messages.find((m) => m.id === msg.toolId)?.tool
          if (t) Object.assign(t, { running: false, ok: msg.ok, ms: msg.ms, error: msg.error, output: msg.output })
        }))
        break

      case "approval_request":
        setStore("status", "streaming")
        // tool marcada como "sempre" -> auto-aprova sem mostrar o card
        // (risk: a política pediu esta confirmação; o "sempre" não vale para ela)
        if (alwaysApprove.has(msg.tool) && !msg.risk) {
          send({ type: "approval", chatId, id: msg.id, approved: true })
        } else {
          setStore("pendingApproval", { id: msg.id, tool: msg.tool, input: msg.input })
        }
        break

      case "question_request":
        setStore("pendingQuestion", { id: msg.id, questions: msg.questions })
        break

      case "result":
        setStore(produce((s) => {
          s.status = "idle"
          s.pendingApproval = null
          s.pendingQuestion = null
          s.lastResult = {
            cost: msg.cost,
            billing: msg.billing,
            inputTokens: msg.inputTokens,
            outputTokens: msg.outputTokens,
          }
        }))
        break

      case "error":
        // Antes do eco, a mensagem foi recusada: volta para o input. Depois dele, o
        // servidor ainda manda "result", que encerra o turno.
        giveBack()
        setStore(produce((s) => {
          s.messages.push({
            id: String(Date.now()),
            role: "system",
            content: `⚠ ${msg.error}`,
            streaming: false,
          })
        }))
        showToast(msg.error, "error")
        break

      case "notice":
        showToast(msg.text, msg.level === "success" ? "success" : "info")
        break

      case "tester_start":
        setStore("messages", (msgs) => [
          ...msgs,
          { id: msg.id, role: "tester", content: "", streaming: true },
        ])
        // No my-agent-server o Tester ocupa a vez (e Ctrl+C o para); no Express corre ao lado.
        if (msg.turn) setStore("status", "streaming")
        break

      case "tester_tool":
        showToast(`$ ${String(msg.command ?? "").slice(0, 60)}`)
        break

      case "tester_delta":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          if (m) m.content += msg.text
        }))
        break

      case "tester_end":
        setStore(produce((s) => {
          const m = s.messages.find((m) => m.id === msg.id)
          if (m) m.streaming = false
        }))
        break
    }
  }

  // Reconecta sozinho, com espera crescente (até 10s). Nada é reenviado: o histórico
  // do servidor diz o que chegou, e o que não chegou volta para o input.
  let closed = false
  let attempts = 0
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  const connect = () => {
    const sock = new WebSocket(WS_URL)
    ws = sock
    sock.onopen = () => sock.send(JSON.stringify({ type: "subscribe", chatId }))
    sock.onmessage = (e: MessageEvent) => {
      if (closed || ws !== sock) return
      attempts = 0
      handleMsg(JSON.parse(e.data as string))
    }
    sock.onclose = () => {
      if (closed || ws !== sock) return
      if (store.connection === "ready") showToast("A conexão caiu; tentando de novo", "error")
      setStore(produce((s) => {
        s.connection = "lost"
        s.status = "idle"
        s.pendingApproval = null
        s.pendingQuestion = null
        for (const m of s.messages) m.streaming = false
      }))
      retryTimer = setTimeout(connect, Math.min(10_000, 500 * 2 ** attempts++))
    }
  }
  connect()

  onCleanup(() => {
    closed = true
    clearTimeout(retryTimer)
    ws.close()
  })

  // Devolve false se não enviou; quem chama mantém o texto no input.
  const sendMessage = (
    content: string,
    opts?: { cwd?: string; model?: string; effort?: string },
  ): boolean => {
    const sent = store.connection === "ready" && send({
      type: "chat",
      chatId,
      content,
      cwd: opts?.cwd,
      model: opts?.model,
      // effort "" (Padrão) é omitido para o backend usar o default do SDK
      effort: opts?.effort || undefined,
    })
    if (!sent) {
      showToast("Sem conexão com o servidor; o texto ficou no campo", "error")
      return false
    }
    const id = String(Date.now())
    unconfirmed = { id, text: content, before: countSame(store.messages, content) }
    setStore(produce((s) => {
      s.status = "streaming"
      s.messages.push({ id, role: "user", content, streaming: false })
    }))
    return true
  }

  const stopAgent = () => send({ type: "stop", chatId })

  const sendCommand = (name: "compact" | "test", args?: string, cwd?: string, model?: string) =>
    send({ type: "command", chatId, name, args, cwd, model })

  // Resumo da conversa em HTML (só o my-agent-server tem).
  const saveDigest = async () => {
    try {
      const res = await fetch(`${BASE}/api/chats/${chatId}/digest`, { method: "POST" })
      const body = await res.json().catch(() => null)
      if (!body?.file) {
        return showToast(body?.error ?? "Este servidor não gera digest", "error")
      }
      setStore(produce((s) => {
        s.messages.push({
          id: String(Date.now()),
          role: "system",
          content: `Digest salvo em ${body.file}`,
          streaming: false,
        })
      }))
    } catch {
      showToast("Sem conexão com o servidor", "error")
    }
  }

  const respondApproval = (id: string, approved: boolean) => {
    send({ type: "approval", chatId, id, approved })
    setStore("pendingApproval", null)
  }

  // aprova agora E memoriza a tool para auto-aprovar as próximas (✓ Sempre)
  const respondApprovalAlways = (id: string, tool: string) => {
    alwaysApprove.add(tool)
    send({ type: "approval", chatId, id, approved: true })
    setStore("pendingApproval", null)
  }

  const respondQuestion = (id: string, answers: Record<string, string>) => {
    send({ type: "question_answer", chatId, id, answers })
    setStore("pendingQuestion", null)
  }

  const takeDraft = () => {
    const text = store.draft
    setStore("draft", null)
    return text
  }

  return {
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
  }
}
