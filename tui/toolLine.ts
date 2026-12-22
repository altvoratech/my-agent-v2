// Traduz uma chamada de ferramenta em uma linha curta: verbo, alvo e detalhe.
export type ToolCall = {
  name: string
  input: Record<string, any>
  running?: boolean
  ok?: boolean // undefined = o servidor não informa (Express)
  ms?: number
  error?: string
  output?: string // começo (ou fim, no bash) do resultado; só o my-agent-server manda
}

const VERB: Record<string, string> = {
  Read: "Ler", Write: "Escrever", Edit: "Editar", MultiEdit: "Editar", NotebookEdit: "Editar",
  Grep: "Buscar", Glob: "Achar", LS: "Listar", WebFetch: "Abrir", WebSearch: "Pesquisar", Task: "Delegar", Agent: "Delegar",
}

const count = (v: unknown) => (v ? String(v).replace(/\n$/, "").split("\n").length : 0)
const lines = (n: number) => `${n} linha${n === 1 ? "" : "s"}`

export function describeTool(call: ToolCall, cwd = ""): { verb: string; target: string; meta: string } {
  const i = call.input ?? {}
  const rel = (p: unknown) => {
    const path = String(p ?? "")
    return cwd && path.startsWith(cwd + "/") ? path.slice(cwd.length + 1) : path
  }
  const verb = VERB[call.name]
  switch (call.name) {
    case "Bash": {
      const [first = "", ...rest] = String(i.command ?? "").trim().split("\n")
      return { verb: "$", target: first, meta: rest.length ? `+${lines(rest.length)}` : "" }
    }
    case "Read": {
      const from = Number(i.offset) || 1
      const limit = Number(i.limit) || 0
      return { verb, target: rel(i.file_path), meta: limit ? `${from}–${from + limit - 1}` : from > 1 ? `desde ${from}` : "" }
    }
    case "Write":
      return { verb, target: rel(i.file_path), meta: lines(count(i.content)) }
    case "Edit":
      return { verb, target: rel(i.file_path), meta: `+${count(i.new_string)} −${count(i.old_string)}` }
    case "MultiEdit":
      return { verb, target: rel(i.file_path), meta: `${i.edits?.length ?? 0} trechos` }
    case "Grep":
    case "Glob":
      return { verb, target: String(i.pattern ?? ""), meta: i.path ? `em ${rel(i.path)}` : "" }
  }
  // Demais (MCP e novas): o primeiro argumento de texto costuma dizer o alvo.
  const name = call.name.startsWith("mcp__") ? call.name.slice(5).replace("__", " · ") : call.name
  const target = i.file_path ?? i.path ?? i.url ?? i.query ?? i.description ?? Object.values(i).find((v) => typeof v === "string") ?? ""
  return { verb: verb ?? name, target: rel(String(target).split("\n")[0]), meta: "" }
}

export const duration = (ms?: number) =>
  ms == null || ms < 1000 ? "" : ms < 60_000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.floor(ms / 60_000)}min ${Math.round((ms % 60_000) / 1000)}s`

// Mensagem gravada como "Read({...})", sem os dados à parte. Cortada no meio, não dá para ler.
export function parseTool(content: string): ToolCall | undefined {
  const m = content.match(/^([\w-]+)\((\{.*\})\)$/s)
  try {
    return m ? { name: m[1], input: JSON.parse(m[2]) } : undefined
  } catch {
    return undefined
  }
}

export type DetailLine = { text: string; kind: "cmd" | "add" | "del" | "out" | "note" }

// Cores, títulos de janela e barras de progresso sujam a tela: fica só o texto final da linha.
const clean = (s: string) =>
  s
    .replace(/\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\)?|[@-_])/g, "")
    .replace(/\r\n/g, "\n")
    .replace(/[^\n]*\r(?=[^\n])/g, "")
    .replace(/\t/g, "  ")
    .replace(/[\x00-\x09\x0b-\x1f\x7f]/g, "")

const split = (v: unknown, kind: DetailLine["kind"]): DetailLine[] =>
  v ? clean(String(v)).replace(/\s+$/, "").split("\n").map((text) => ({ text, kind })) : []

/** O que aparece ao abrir a ferramenta: o que foi pedido e o que voltou. */
export function toolDetail(call: ToolCall): DetailLine[] {
  const i = call.input ?? {}
  const asked =
    call.name === "Bash" ? split(i.command, "cmd")
    : call.name === "Write" ? split(i.content, "add")
    : call.name === "Edit" ? [...split(i.old_string, "del"), ...split(i.new_string, "add")]
    : call.name === "MultiEdit" ? (i.edits ?? []).flatMap((e: any) => [...split(e.old_string, "del"), ...split(e.new_string, "add")])
    : []
  // Escrita que deu certo só devolve "ok"; o conteúdo acima já diz tudo.
  const wrote = asked.length > 0 && call.name !== "Bash" && call.ok
  const back = wrote ? [] : split(call.output, "out")
  if (back.length || wrote) return [...asked, ...back]
  const note = call.running ? "ainda rodando" : call.output === undefined ? "o servidor não guardou o resultado" : "sem saída"
  return [...asked, { text: note, kind: "note" }]
}

/** Resumo de n linhas. No bash ficam o comando e o fim da saída; no resto, o começo. */
export function shorten(list: DetailLine[], bash: boolean, n = 10): DetailLine[] {
  if (list.length <= n + 1) return list
  const more = (count: number): DetailLine => ({ text: `… +${count} linhas (clique para abrir)`, kind: "note" })
  if (!bash) return [...list.slice(0, n), more(list.length - n)]
  return [list[0], more(list.length - n), ...list.slice(list.length - n + 1)]
}
