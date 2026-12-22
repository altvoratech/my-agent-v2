import { describe, expect, it } from "vitest"
import { describeTool, duration, parseTool, shorten, toolDetail } from "./toolLine"

const show = (name: string, input: any, cwd = "/p") => Object.values(describeTool({ name, input }, cwd)).filter(Boolean).join(" ")

describe("linha da ferramenta", () => {
  it.each([
    ["Read", { file_path: "README.md", limit: 220 }, "Ler README.md 1–220"],
    ["Read", { file_path: "/p/a.ts", offset: 10, limit: 5 }, "Ler a.ts 10–14"],
    ["Read", { file_path: "/outra/a.ts" }, "Ler /outra/a.ts"],
    ["Bash", { command: "npm test\necho oi" }, "$ npm test +1 linha"],
    ["Write", { file_path: "a", content: "1\n2\n" }, "Escrever a 2 linhas"],
    ["Edit", { file_path: "a", old_string: "", new_string: "1\n2" }, "Editar a +2 −0"],
    ["mcp__recall__search", { query: "pi" }, "recall · search pi"],
    ["Nova", {}, "Nova"],
  ])("%s %j", (name, input, line) => expect(show(name, input)).toBe(line))

  it("duração só aparece a partir de 1 s", () => {
    expect([undefined, 999, 3200, 125_000].map(duration)).toEqual(["", "", "3.2s", "2min 5s"])
  })

  it("lê a linha gravada; cortada no meio, desiste", () => {
    expect(parseTool('Read({"file_path":"a"})')).toEqual({ name: "Read", input: { file_path: "a" } })
    expect(parseTool('Read({"file_path":"a')).toBeUndefined()
  })
})

describe("ferramenta aberta", () => {
  const texts = (call: any) => toolDetail(call).map((l) => `${l.kind}:${l.text}`)

  it("bash mostra o comando e a saída, sem cores nem barra de progresso", () => {
    expect(texts({ name: "Bash", input: { command: "npm test" }, ok: true, output: "\x1b[32mok\x1b[0m\n10%\r100%\r\n\tfim\n\n" })).toEqual([
      "cmd:npm test", "out:ok", "out:100%", "out:  fim",
    ])
  })

  it("escrita mostra o conteúdo; a que falhou mostra também o motivo", () => {
    const input = { file_path: "a", old_string: "x", new_string: "y\nz" }
    expect(texts({ name: "Edit", input, ok: true, output: "Successfully replaced" })).toEqual(["del:x", "add:y", "add:z"])
    expect(texts({ name: "Edit", input, ok: false, output: "não achei" }).at(-1)).toBe("out:não achei")
  })

  it("diz quando não há o que mostrar", () => {
    const last = (o: any) => texts({ name: "Bash", input: { command: "true" }, ...o }).at(-1)
    expect(last({ running: true })).toBe("note:ainda rodando")
    expect(last({ ok: true, output: "" })).toBe("note:sem saída")
    expect(last({})).toBe("note:o servidor não guardou o resultado")
  })

  it("o resumo guarda o fim no bash e o começo no resto, sem perder a conta", () => {
    const list = Array.from({ length: 30 }, (_, i) => ({ text: String(i), kind: "out" as const }))
    const head = shorten(list, false).map((l) => l.text)
    const tail = shorten(list, true).map((l) => l.text)
    expect([head.length, head[9], head[10]]).toEqual([11, "9", "… +20 linhas (clique para abrir)"])
    expect([tail.length, tail[0], tail[1], tail.at(-1)]).toEqual([11, "0", "… +20 linhas (clique para abrir)", "29"])
    expect(shorten(list.slice(0, 11), true)).toHaveLength(11)
  })
})
