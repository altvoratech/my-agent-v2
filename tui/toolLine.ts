// Traduz uma chamada de ferramenta em uma linha curta: verbo, alvo e detalhe.
export type ToolCall = {
  name: string
  input: Record<string, any>
  running?: boolean
  ok?: boolean // undefined = o servidor não informa (Express)
  ms?: number
  error?: string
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
