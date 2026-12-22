import { describe, expect, it } from "vitest"
import { describeTool, duration, parseTool } from "./toolLine"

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
