// node bancada.mjs bubble               modelo falso, perfil temporário, nada sai daqui
// node bancada.mjs bubble real [pasta]   modelo de verdade, com o seu login (gasta da sua conta)
// node bancada.mjs pi [real [pasta]]     o mesmo, com a TUI do pi (../../tui-teste)
import { spawn } from "node:child_process"; import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http"; import { homedir, tmpdir } from "node:os"; import { join, resolve } from "node:path";
const [qual, real, pasta = "."] = process.argv.slice(2), AQUI = import.meta.dirname, pi = qual === "pi";
const bin = pi ? process.execPath : join(AQUI, "bin", qual ?? ""), antes = pi ? [join(AQUI, "../../tui-teste/app/main.ts")] : [];
if (qual !== "bubble" && !pi) { console.log("node bancada.mjs bubble|pi [real [pasta]]"); process.exit(1); }
let tela;
const abre = (args, pasta) => new Promise(r => { tela = spawn(bin, [...antes, ...args], { cwd: pasta, stdio: "inherit" }).on("exit", r); });
if (real) {
  const D = resolve(pasta), PERFIL = join(homedir(), ".my-agent");
  if (!existsSync(D)) { console.log("Pasta não encontrada: " + D); process.exit(1); }
  const S = mkdtempSync(join(tmpdir(), "tui-teste-real-"));
  // Só estas variáveis passam, como no real.mjs: chave de API esquecida no terminal geraria cobrança.
  const env = Object.fromEntries(["PATH", "HOME", "USER", "LANG", "TMPDIR", "CIEL_DIR"].filter(k => process.env[k]).map(k => [k, process.env[k]]));
  Object.assign(env, { PI_CODING_AGENT_DIR: PERFIL, MY_AGENT_DIR: PERFIL, PI_OFFLINE: "1", LOG_DIR: S, MY_AGENT_TOOLS: process.env.MY_AGENT_TOOLS ?? "read,ask_question" });
  const s = spawn(join(AQUI, "../my-agent-server/bin/my-agent-server"), ["-port", "0", "-db", join(S, "chat.db")], { cwd: D, env, stdio: ["ignore", "pipe", "ignore"] });
  process.on("SIGINT", () => {}); process.on("SIGHUP", () => tela?.kill("SIGHUP"));
  const url = await new Promise(ok => { s.stdout.once("data", d => ok(String(d).trim())); s.once("exit", () => ok("")); s.once("error", () => ok("")); });
  const codigo = url ? await abre(["-url", url, "-dir", D], D) : (console.log("O servidor não subiu."), 1);
  s.kill("SIGTERM"); await new Promise(r => s.exitCode === null && s.signalCode === null && url ? s.once("exit", r) : r()); rmSync(S, { recursive: true, force: true }); process.exit(codigo ?? 0);
}

const AMOSTRA = `## O que encontrei

O arquivo **real.mjs** abre a pasta dada. Veja [real.mjs](src/my-agent-server/real.mjs) e \`prova-ws.mjs\`.

- P1: a segunda tela não mostra a pergunta feita na outra, e este item é comprido de propósito para quebrar a linha
- P2: *migração* do banco antigo
  1. copiar o banco
  2. abrir no Go

| Lib | Linguagem | Estável |
|---|---|---|
| OpenTUI | TypeScript | sim |
| Bubble Tea | Go | sim |

\`\`\`go
func main() {
	fmt.Println("olá, ação") // comentário
}
\`\`\`

> Uma citação curta.

Fim.`;
const { sobe } = await import("../my-agent-server/modelo.mjs"), falso = await sobe();
// Na frente do modelo falso: "markdown" devolve a amostra aos pedaços; "longo" repete 15 vezes.
const m = createServer(async (q, r) => { let b = ""; for await (const c of q) b += c; const ult = JSON.parse(b).messages.at(-1), t = JSON.stringify(ult.content);
  if (ult.role === "user" && /markdown|longo/i.test(t)) { r.writeHead(200, { "Content-Type": "text/event-stream" }); const manda = (delta, fim = null, mais = {}) => r.write(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: "falso", choices: [{ index: 0, delta, finish_reason: fim }], ...mais })}\n\n`);
    for (const p of (/longo/i.test(t) ? Array(15).fill(AMOSTRA).join("\n\n") : AMOSTRA).match(/[^]{1,12}/g)) { if (r.destroyed) return; manda({ content: p }); await new Promise(k => setTimeout(k, 15)); }
    manda({}, "stop", { usage: { prompt_tokens: 100, completion_tokens: 20, total_tokens: 120 } }); return r.end("data: [DONE]\n\n"); }
  const f = await fetch(`http://127.0.0.1:${falso.address().port}${q.url}`, { method: "POST", body: b }); r.writeHead(f.status, { "Content-Type": f.headers.get("content-type") }); for await (const c of f.body) r.write(c); r.end(); });
await new Promise(r => m.listen(0, "127.0.0.1", r));
const S = mkdtempSync(join(tmpdir(), "tui-teste-")), P = `${S}/perfil`, D = `${S}/projeto`; for (const d of [P, D, `${S}/casa`, `${S}/tmp`]) mkdirSync(d);
writeFileSync(`${D}/a.txt`, "oi do arquivo\n");
const nomes = ["Aurora", "Brisa", "Cometa", "Duna", "Eclipse", "Farol", "Granito", "Horizonte"]; // só para encher o seletor
const outros = Object.fromEntries(["ficticia", "imaginaria", "inventada"].map(p => [p, { baseUrl: `http://127.0.0.1:${m.address().port}/v1`, apiKey: "x", api: "openai-completions", models: nomes.map((n, i) => ({ id: `${n.toLowerCase()}-${i + 1}`, name: `${n} ${i + 1}`, reasoning: i % 2 === 0 })) }]));
writeFileSync(`${P}/models.json`, JSON.stringify({ providers: { ...outros, falso: { baseUrl: `http://127.0.0.1:${m.address().port}/v1`, apiKey: "x", api: "openai-completions", models: [{ id: "bancada", reasoning: true, thinkingLevelMap: { off: null, xhigh: "x" }, cost: { input: 100, output: 100, cacheRead: 0, cacheWrite: 0 } }, { id: "outro" }] } } }));
writeFileSync(`${P}/settings.json`, JSON.stringify({ defaultProvider: "falso", defaultModel: "bancada" }));
const s = spawn(join(AQUI, "../my-agent-server/bin/my-agent-server"), ["-port", "0"], { cwd: D, env: { PATH: process.env.PATH, HOME: `${S}/casa`, TMPDIR: `${S}/tmp`, CIEL_DIR: process.env.CIEL_DIR ?? join(homedir(), "projetos/ciel"), MY_AGENT_DIR: P, PI_OFFLINE: "1" }, stdio: ["ignore", "pipe", "ignore"] });
process.on("SIGINT", () => {}); // a tela trata o Ctrl+C; a limpeza vem depois
process.on("SIGHUP", () => tela?.kill("SIGHUP")); // janela fechada: encerra a tela e limpa
const url = await new Promise((ok, mau) => { s.stdout.once("data", d => ok(String(d).trim())); s.once("exit", () => mau(new Error("o servidor não subiu"))); });
console.log("Modelo falso. Tente: markdown | longo | leia | comando | escreva fora | pergunte | tarefas | /"); await new Promise(r => setTimeout(r, 900));
const codigo = await abre(["-url", url, "-model", "falso/bancada"], D);
s.kill("SIGTERM"); await new Promise(r => s.exitCode === null && s.signalCode === null ? s.on("exit", r) : r()); for (const x of [m, falso]) { x.close(); x.closeAllConnections(); } rmSync(S, { recursive: true, force: true }); process.exit(codigo ?? 0);
