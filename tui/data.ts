import { createSignal } from "solid-js"

// Modelos e efforts — espelham o webchat (anthropic-sdk/web/client/components/chat/constants.ts)
// e o que o backend aceita no WSChatMessage.

export const MODELS = [
  { value: "claude-opus-5", label: "Opus 5", hint: "mais capaz" },
  { value: "claude-sonnet-5", label: "Sonnet 5", hint: "rápido · quase Opus" },
  { value: "claude-opus-4-8", label: "Opus 4.8", hint: "geração anterior" },
  { value: "claude-sonnet-4-6", label: "Sonnet 4.6", hint: "geração anterior" },
  { value: "claude-haiku-4-5-20251001", label: "Haiku 4.5", hint: "leve · barato" },
]

export const EFFORTS = [
  { value: "", label: "Padrão", hint: "default do SDK" },
  { value: "low", label: "Baixo" },
  { value: "medium", label: "Médio" },
  { value: "high", label: "Alto" },
  { value: "xhigh", label: "Máximo" },
]

export type ModelOption = { value: string; label: string; hint?: string; group?: string; context?: number }

// Lista em uso: MODELS até o servidor dizer quais modelos o login liberou.
const [models, setModels] = createSignal<ModelOption[]>(MODELS)
export { models }

// Só o my-agent-server tem /api/models; no Express (404) vale a lista fixa acima.
export async function loadModels(base = "http://localhost:3001"): Promise<void> {
  const res = await fetch(`${base}/api/models`)
  if (res.status === 404) return
  const body = await res.json()
  if (!res.ok) throw new Error(body.error ?? "Não foi possível listar os modelos")
  setModels(body.models)
}

// Modelo salvo que não está na lista não vira outro sozinho: poderia gerar cobrança.
// Na lista fixa mantém o padrão de sempre; na do servidor, "" pede uma escolha.
export function validModel(saved?: string): string {
  const list = models()
  if (list.some((m) => m.value === saved)) return saved!
  if (list === MODELS) return "claude-sonnet-4-6"
  return list.length === 1 ? list[0].value : ""
}

export function modelLabel(id: string): string {
  if (!id) return "escolha um modelo"
  return models().find((m) => m.value === id)?.label ?? id
}

export function effortLabel(id: string): string {
  return EFFORTS.find((e) => e.value === id)?.label ?? id
}

// Arquivos do projeto para o "@". `all` pede também os novos; o Express ignora e
// devolve só os que o git já conhece.
export async function loadFiles(cwd: string, base = "http://localhost:3001"): Promise<string[]> {
  const res = await fetch(`${base}/api/files?all=1&cwd=${encodeURIComponent(cwd)}`)
  if (!res.ok) throw new Error("Não consegui listar os arquivos")
  return (await res.json()).files ?? []
}
