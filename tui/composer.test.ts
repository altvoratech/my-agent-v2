import { describe, expect, it } from "vitest"
import { mention, mentionAt, Pastes, pickFiles } from "./composer"

describe("menção a arquivo", () => {
  it.each([
    ["@", ""],
    ["veja @src/se", "src/se"],
    ["linha\n@a", "a"],
    ["fulano@exemplo", null],
    ["@pronto e segui", null],
    ["nada", null],
  ])("%j", (text, want) => expect(mentionAt(text)).toBe(want))

  it("o nome do arquivo vale mais que a pasta", () => {
    const files = ["web/server/chat-store.ts", "src/my-agent-server/README.md", "web/server/server.ts", "docs/a.md"]
    expect(pickFiles(files, "server")[0]).toBe("web/server/server.ts")
    expect(pickFiles(files, "agent/read")).toEqual(["src/my-agent-server/README.md"])
    expect(pickFiles(files, "zzz")).toEqual([])
    expect(pickFiles(files, "")).toEqual(files)
  })

  it("caminho com espaço ganha aspas", () => {
    expect([mention("a.md"), mention("meu doc.md")]).toEqual(["@a.md ", '@"meu doc.md" '])
  })
})

describe("colagem", () => {
  it("pequena entra como está, com as quebras de linha", () => {
    expect(new Pastes().add("a\r\nb\rc")).toEqual({ insert: "a\nb\nc", marker: false })
  })

  it("grande vira marcador e volta inteira no envio", () => {
    const p = new Pastes()
    const code = Array.from({ length: 12 }, (_, i) => `linha ${i} $& $1`).join("\n")
    const a = p.add(code).insert
    const b = p.add("x".repeat(1500)).insert
    expect([a, b]).toEqual(["[colado #1 +12 linhas]", "[colado #2 1500 letras]"])
    expect(p.expand(`veja ${a} e ${b}`)).toBe(`veja ${code} e ${"x".repeat(1500)}`)
    expect(p.expand("[colado #9 +12 linhas]")).toBe("[colado #9 +12 linhas]")
  })
})
