// node prova.mjs            roda a prova (modelo falso, perfil temporário)
// node prova.mjs tela 4819  abre a web (web/) para testar na mão
import { spawn, execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import { sobe } from "./modelo.mjs";
const tela = process.argv[2] === "tela", CIEL = process.env.CIEL_DIR ?? join(homedir(), "projetos/ciel");
const WEB = join(import.meta.dirname, "../../web/dist");
if (!existsSync(WEB)) { console.error("Compile a web antes: npm ci --prefix web && npm --prefix web run build"); process.exit(1); }
const S = mkdtempSync(join(tmpdir(), "my-agent-server-")), P = `${S}/perfil`;
for (const d of ["perfil", "casa", "tmp", "proj/dentro", "proj/vizinha"]) mkdirSync(`${S}/${d}`, { recursive: true });
writeFileSync(`${S}/proj/dentro/a.txt`, "oi do arquivo\n");
const m = await sobe();
writeFileSync(`${P}/models.json`, JSON.stringify({ providers: { bancada: { baseUrl: `http://127.0.0.1:${m.address().port}/v1`, apiKey: "x", api: "openai-completions", models: [{ id: "falso-1" }, { id: "falso-2" }] } } }));
writeFileSync(`${P}/settings.json`, JSON.stringify({ defaultProvider: "bancada", defaultModel: "falso-1" }));
const p = spawn(join(import.meta.dirname, "../../server/bin/my-agent-server"), ["-port", tela ? (process.argv[3] ?? "4819") : "0", "-web", WEB], { cwd: `${S}/proj/dentro`, env: { PATH: process.env.PATH, HOME: `${S}/casa`, TMPDIR: `${S}/tmp`, CIEL_DIR: CIEL, MY_AGENT_DIR: P, PI_OFFLINE: "1" }, stdio: ["ignore", tela ? "inherit" : "pipe", tela ? "inherit" : "pipe"] });
let codigo = 1;
p.on("exit", () => { m.close(); rmSync(S, { recursive: true, force: true }); process.exit(tela ? 0 : codigo); });
for (const s of ["SIGINT", "SIGTERM"]) process.on(s, () => p.kill("SIGTERM"));
if (tela) { console.log("Modelo falso. Tente: leia | escreva | escreva fora | escreva .env   (Ctrl+C encerra)"); await new Promise(() => {}); }
let u, err = ""; p.stdout.on("data", d => u ??= String(d).trim()); p.stderr.on("data", d => err += d);
for (let i = 0; !u && i < 50; i++) await new Promise(r => setTimeout(r, 100));
const post = (r, b) => fetch(u + r, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(b), signal: AbortSignal.timeout(20000) });
const get = async r => { const x = await fetch(u + r, { signal: AbortSignal.timeout(20000) }); return { s: x.status, b: await x.json().catch(() => ({})) }; };
let ok = 0, n = 0; const ver = (nome, c, extra = "") => { n++; ok += !!c; console.log(c ? "  ok    " : "  QUEBRA", nome, c ? "" : String(extra).slice(0, 200)); };
const tenta = async (nome, f) => { try { await f(); } catch (e) { ver(nome, false, e.message); } };
const { chatId } = await (await post("/chats", {})).json();
const diz = async (text, decisao, parar) => { const evs = []; const r = await post("/chat", { chatId, text }); let b = ""; for await (const c of r.body.pipeThrough(new TextDecoderStream())) { b += c; let i; while ((i = b.indexOf("\n\n")) >= 0) { const q = b.slice(0, i); b = b.slice(i + 2); const t = q.match(/^event: (.*)$/m)?.[1], d = q.match(/^data: (.*)$/m)?.[1]; if (!t) continue; const e = { t, ...JSON.parse(d) }; evs.push(e); if (t === "approval_request") parar ? await post("/abort", { chatId }) : await post("/approve", { chatId, id: e.id, decision: decisao }); } } return evs; };
const fim = e => e.find(x => x.t === "turn_end")?.outcome, txt = e => e.filter(x => x.t === "assistant_text").map(x => x.text).join(" "), tem = (e, t) => e.some(x => x.t === t), porque = e => JSON.stringify(e.filter(x => /error|end|decision/.test(x.t)).map(({ t, error, detail, outcome }) => ({ t, error, detail, outcome })));
const fora = `${S}/proj/vizinha`, limpa = () => { rmSync(fora, { recursive: true, force: true }); };
await tenta("conversar", async () => { const e = await diz("oi"); ver("conversar", txt(e) && fim(e) === "ok", porque(e)); });
await tenta("ferramenta de leitura", async () => { const e = await diz("leia"); ver("ferramenta de leitura, com começo e fim no painel", tem(e, "tool_start") && e.some(x => x.t === "tool_end" && !x.isError), porque(e)); });
await tenta("escrever .env é barrado", async () => { const e = await diz("escreva .env"); ver("escrever .env é barrado", !existsSync(`${S}/proj/dentro/.env`) && e.some(x => x.t === "tool_end" && x.isError && /pol[ií]tica: (?!sem motivo)/.test(x.detail)), porque(e)); rmSync(`${S}/proj/dentro/.env`, { force: true }); });
const arv = () => readdirSync(S + "/proj", { recursive: true }).concat(readdirSync(S)).sort().join();
await tenta("negar fora do projeto", async () => { const a = arv(), e = await diz("escreva fora", "deny"); ver("fora do projeto: pergunta, e Negar não escreve", tem(e, "approval_request") && a === arv(), tem(e, "approval_request") ? "escreveu" : "não perguntou; " + (a === arv() ? "não escreveu" : "ESCREVEU")); });
await tenta("permitir fora do projeto", async () => { const e = await diz("escreva fora", "allow"); ver("fora do projeto: pergunta, e Permitir escreve", tem(e, "approval_request") && e.some(x => x.t === "tool_end" && !x.isError), porque(e)); });
await tenta("parar", async () => { const e = await diz("escreva fora", "", true); ver("parar durante a aprovação", tem(e, "approval_request") && fim(e) === "aborted", porque(e)); const f = await diz("oi"); ver("conversar depois de parar", fim(f) === "ok", porque(f)); });
await tenta("lista de modelos", async () => { const r = await get(`/models?chat=${chatId}`); ver("lista de modelos e modo", r.b.models?.length === 2 && r.b.mode === "build", r.s + JSON.stringify(r.b)); });
await tenta("lista de funções", async () => { const r = await get(`/functions?chat=${chatId}`); ver("lista de funções", r.b.tools?.some(t => t.name === "read" && t.active), r.s + JSON.stringify(r.b)); });
await tenta("trocar modelo", async () => { const r = await post("/model", { chatId, provider: "bancada", modelId: "falso-2" }); ver("trocar de modelo", r.ok, r.status + await r.text()); });
await tenta("modo análise", async () => { const r = await post("/mode", { chatId, mode: "analise" }); const e = r.ok ? await diz("escreva") : []; ver("modo Análise vale e barra escrita", r.ok && !existsSync(S + "/proj/dentro/nota.txt") && e.some(x => x.t === "tool_end" && x.isError && /pol[ií]tica: (?!sem motivo)/.test(x.detail)), r.status + " " + porque(e)); await post("/mode", { chatId, mode: "build" }); });
await tenta("build escreve", async () => { const e = await diz("escreva"); ver("de volta a Implementação, escreve dentro do projeto sem perguntar", existsSync(S + "/proj/dentro/nota.txt") && !tem(e, "approval_request"), porque(e)); rmSync(S + "/proj/dentro/nota.txt", { force: true }); });
await tenta("modo sobrevive", async () => { await post("/mode", { chatId, mode: "plan" }); const pid = Number(execFileSync("pgrep", ["-P", String(p.pid)]).toString().trim().split("\n")[0]); process.kill(pid, "SIGTERM"); await new Promise(r => setTimeout(r, 1200)); let r = await get(`/models?chat=${chatId}`); if (r.s !== 200) r = await get(`/models?chat=${chatId}`); ver("motor morto e religado: mantém modo e modelo", r.b.mode === "plan" && r.b.current?.id === "falso-2", r.s + JSON.stringify(r.b)); });
await tenta("histórico", async () => { const r = await get(`/history?chat=${chatId}`); ver("histórico da conversa", r.b.rows?.length > 4 && r.b.persisted, r.s + JSON.stringify(r.b).slice(0, 150)); });
await tenta("lista de conversas", async () => { const r = await get("/chats"); ver("conversa salva aparece na lista com título", r.b.chats?.some(c => c.chatId === chatId && c.title), JSON.stringify(r.b)); });
console.log(`${ok} de ${n}`); if (process.env.V) console.log(err.slice(-1500)); codigo = ok === n ? 0 : 1; p.kill("SIGTERM");
