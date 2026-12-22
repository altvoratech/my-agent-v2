// Regras do campo de mensagem, sem tela: menção a arquivo (@) e colagem grande.
import { fuzzyFilter, fuzzyMatch } from "./fuzzy"

// O "@..." que está sendo digitado logo antes do cursor, ou null.
export function mentionAt(before: string): string | null {
  return before.match(/(?:^|\s)@([^\s"@]*)$/)?.[1] ?? null
}

// Melhores arquivos primeiro; acertar o nome vale mais que acertar a pasta.
export function pickFiles(files: string[], query: string, limit = 50): string[] {
  const name = query.split("/").at(-1) ?? ""
  return fuzzyFilter(files, query, (f) => f, (f) => {
    const base = f.slice(f.lastIndexOf("/") + 1)
    return f.length * 0.05 - (name && fuzzyMatch(name, base).matches ? 20 : 0)
  }).slice(0, limit)
}

// Caminho com espaço vai entre aspas, para o modelo saber onde termina.
export const mention = (file: string) => (/\s/.test(file) ? `@"${file}" ` : `@${file} `)

const PASTE_LINES = 10
const PASTE_CHARS = 1000

// Colagem grande aparece como "[colado #1 +123 linhas]"; o texto vai inteiro no envio.
export class Pastes {
  private texts = new Map<number, string>()

  /** O que deve entrar no campo: o próprio texto ou o marcador dele. */
  add(raw: string): { insert: string; marker: boolean } {
    const text = raw.replace(/\r\n?/g, "\n")
    const lines = text.split("\n").length
    if (lines <= PASTE_LINES && text.length <= PASTE_CHARS) return { insert: text, marker: false }
    const id = this.texts.size + 1
    this.texts.set(id, text)
    const size = lines > PASTE_LINES ? `+${lines} linhas` : `${text.length} letras`
    return { insert: `[colado #${id} ${size}]`, marker: true }
  }

  expand(text: string): string {
    return text.replace(/\[colado #(\d+) (?:\+\d+ linhas|\d+ letras)\]/g, (all, id) => this.texts.get(Number(id)) ?? all)
  }
}
