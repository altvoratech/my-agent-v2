// node prova-ws.mjs      prova o /ws que a TUI e a web usam (modelo falso, perfil temporário)
// node prova-ws.mjs tui  abre a sua TUI em cima do pi, com o mesmo modelo falso
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { request } from "node:http";
import { homedir, tmpdir } from "node:os";
import { join } from "node:path";
import Database from "better-sqlite3";
import { sobe } from "./modelo.mjs";
const AQUI = import.meta.dirname, RAIZ = join(AQUI, "../.."), tui = process.argv[2] === "tui", CIEL = process.env.CIEL_DIR ?? join(homedir(), "projetos/ciel");
const S = mkdtempSync(join(tmpdir(), "my-agent-ws-")), P = `${S}/perfil`, A = `${S}/proj/dentro`, B = `${S}/proj/outra`, fora = `${S}/proj/vizinha/nota.txt`;
for (const d of ["perfil", "casa", "tmp", "proj/dentro", "proj/outra", "proj/vizinha"]) mkdirSync(`${S}/${d}`, { recursive: true });
writeFileSync(`${A}/a.txt`, "oi do arquivo\n"); symlinkSync(`${S}/proj/outra/a.txt`, `${A}/atalho.txt`); writeFileSync(`${A}/.env`, "SENHA=123\n"); writeFileSync(`${B}/a.txt`, "oi da outra pasta\n");
const m = await sobe(), ids = ["claude-opus-5", "claude-sonnet-5", "claude-opus-4-8", "claude-sonnet-4-6", "claude-haiku-4-5-20251001"], MODELO = ids[3];
writeFileSync(`${P}/models.json`, JSON.stringify({ providers: { falso: { baseUrl: `http://127.0.0.1:${m.address().port}/v1`, apiKey: "x", api: "openai-completions", models: ids.map(id => ({ id })) } } }));
writeFileSync(`${P}/settings.json`, JSON.stringify({ defaultProvider: "falso", defaultModel: MODELO }));
const dorme = ms => new Promise(r => setTimeout(r, ms));
let p, log = "";
const liga = async (porta, ...mais) => { let u; p = spawn(join(AQUI, process.env.BIN ?? "bin/my-agent-server"), ["-port", String(porta), ...mais], { cwd: A, env: { PATH: process.env.PATH, HOME: `${S}/casa`, TMPDIR: `${S}/tmp`, CIEL_DIR: CIEL, MY_AGENT_DIR: P, PI_OFFLINE: "1" }, stdio: ["ignore", "pipe", "pipe"] });
  p.stdout.on("data", d => u ??= String(d).trim()); p.stderr.on("data", d => log += d); for (let i = 0; !u && i < 50 && p.exitCode === null; i++) await dorme(100); if (!u) throw new Error("não subiu: " + log.slice(-300)); return u.replace("127.0.0.1", "localhost"); };
const desliga = () => new Promise(r => { if (p.exitCode !== null) return r(); p.on("exit", r); p.kill("SIGTERM"); });
const acaba = async c => { await desliga(); m.close(); m.closeAllConnections(); rmSync(S, { recursive: true, force: true }); process.exit(c); };
if (tui) {
  try { await liga(3001); } catch (e) { console.error("A porta 3001 está ocupada? Feche o Express antes.\n" + e.message); await acaba(1); }
  console.log("Modelo falso. Tente: leia | escreva | escreva fora | escreva .env | devagar"); await dorme(1200);
  const t = spawn("bun", ["tui/index.tsx", A], { cwd: RAIZ, stdio: "inherit", env: { ...process.env, XDG_CONFIG_HOME: `${S}/casa` } });
  process.on("SIGINT", () => {}); process.on("SIGTERM", () => t.kill()); t.on("exit", () => acaba(0)); await new Promise(() => {});
}
let U = await liga(0), ok = 0, n = 0;
const ver = (nome, c, extra = "") => { n++; ok += !!c; if (!c || process.env.V) console.log(c ? "  ok    " : "  QUEBRA", nome, c ? "" : String(extra).slice(0, 400)); };
const abre = chatId => new Promise((bom, mau) => { const w = new WebSocket(U.replace("http", "ws") + "/ws"), t = { w, ev: [], chatId, manda: o => w.send(JSON.stringify({ chatId, ...o })),
  diz: (content, o = {}) => t.manda({ type: "chat", content, model: MODELO, cwd: A, ...o }),
  ate: async (f, ms = 15000) => { for (let i = 0; i < ms / 20; i++) { const e = t.ev.find(x => !x.visto && f(x)); if (e) { e.visto = true; return e; } await dorme(20); } throw new Error("não chegou; últimos: " + JSON.stringify(t.ev.slice(-5))); },
  turno: async (c, o) => { const i = t.ev.length; t.ev.forEach(e => e.visto = true); t.diz(c, o); await t.ate(e => e.type === "result"); return t.ev.slice(i); } };
  w.onmessage = e => t.ev.push(JSON.parse(e.data)); w.onerror = () => mau(new Error("ws recusado")); w.onopen = () => { t.manda({ type: "subscribe" }); bom(t); }; });
const nova = async () => { const c = await (await fetch(U + "/api/chats", { method: "POST" })).json(); const t = await abre(c.id); await t.ate(e => e.type === "history"); return t; };
const fala = e => e.filter(x => x.type === "assistant_delta").map(x => x.text).join(""), tipos = e => e.map(x => x.type).filter((x, i, a) => x !== a[i - 1]).join(" ");
const msgs = async id => (await fetch(`${U}/api/chats/${id}/messages`)).json();
const banco = (q, ...a) => { const d = new Database(`${P}/chat.db`, { readonly: true }); try { return d.prepare(q).all(...a); } finally { d.close(); } };
const testa = async (nome, f) => { try { await f(nome); } catch (e) { ver(nome, false, e.message); } };
const a = await nova();
await Promise.all([
(async () => {
await testa("conversa na ordem que a TUI espera", async x => { const e = await a.turno("oi"); const r = e.at(-1); ver(x, tipos(e) === "user_message thinking_start thinking_delta thinking_end assistant_start assistant_delta assistant_end result" && r.success && r.inputTokens === 100 && r.outputTokens === 20, tipos(e) + JSON.stringify(r)); });
await testa("read vira Read, com file_path", async x => { const e = await a.turno("leia"), t = e.find(y => y.type === "tool_use"); ver(x, t?.toolName === "Read" && t.toolInput.file_path === "a.txt" && /oi do arquivo/.test(fala(e)), JSON.stringify(t)); });
await testa("cartão aparece antes de a ferramenta terminar", async x => { const e = await a.turno("leia"); ver(x, e.findIndex(y => y.type === "tool_use") < e.findIndex(y => y.type === "assistant_start"), tipos(e)); });
await testa("negar não escreve", async x => { a.diz("escreva fora"); const q = await a.ate(e => e.type === "approval_request"); a.manda({ type: "approval", id: q.id, approved: false }); await a.ate(e => e.type === "result"); ver(x, q.tool === "Write" && q.input.file_path === "../vizinha/nota.txt" && q.input.content && !existsSync(fora), JSON.stringify(q)); });
await testa("resposta atrasada não vale", async x => { a.manda({ type: "approval", id: "velha", approved: true }); const e = await a.ate(y => y.type === "error"); ver(x, /não está mais aberta/.test(e.error), e.error); });
await testa("outra tela vê e responde a aprovação", async x => { a.diz("escreva fora"); await a.ate(e => e.type === "approval_request"); const b = await abre(a.chatId); const q = await b.ate(e => e.type === "approval_request"); b.manda({ type: "approval", id: q.id, approved: true }); await a.ate(e => e.type === "result"); ver(x, existsSync(fora)); rmSync(fora, { force: true }); b.w.close(); });
await testa("parar na aprovação não escreve", async x => { a.diz("escreva fora"); await a.ate(e => e.type === "approval_request"); a.manda({ type: "stop" }); const r = await a.ate(e => e.type === "result"); ver(x, !r.success && !existsSync(fora)); });
await testa(".env é barrado e fica registrado", async x => { await a.turno("escreva .env"); const l = banco("SELECT t.* FROM tool_calls t JOIN messages USING(id) WHERE chatId=? AND name='Write' AND input LIKE '%.env%'", a.chatId); ver(x, readFileSync(`${A}/.env`, "utf8") === "SENHA=123\n" && l.length === 1 && l[0].isError === 1 && /pol[ií]tica/.test(l[0].output), JSON.stringify(l)); });
await testa("ler segredo é barrado, por qualquer caminho", async x => { const r = []; for (const c of [".env", "./sub/../.env", `file://${A}/.env`, "~/.ssh/id_rsa"]) { const e = await a.turno(`leia:${c}`); r.push(fala(e) + tipos(e)); } ver(x, r.every(t => /possível segredo/.test(t) && !/SENHA|approval/.test(t)), r.join(" | ")); });
await testa("ler fora do projeto pergunta, até por atalho", async x => { for (const c of ["../outra/a.txt", "atalho.txt"]) { a.ev.forEach(e => e.visto = true); a.diz(`leia:${c}`); const q = await a.ate(e => e.type === "approval_request"); a.manda({ type: "approval", id: q.id, approved: false }); await a.ate(e => e.type === "result"); } ver(x, !/outra pasta/.test(fala(a.ev)), fala(a.ev).slice(-200)); });
await testa("menu de modelos vem do login", async x => { const [r, s] = await Promise.all([0, 1].map(async () => (await fetch(U + "/api/models")).json())); ver(x, r.models.length === ids.length && r.models[3].value === `falso/${MODELO}` && r.models[3].group === "falso" && r.models[3].context > 0 && JSON.stringify(r) === JSON.stringify(s), JSON.stringify(r)); });
await testa("nome quase certo ganha sugestão", async x => { const e = await a.turno("oi", { model: `flaso/${MODELO}` }); ver(x, e.some(y => y.type === "error" && y.error.includes(`você quis dizer falso/${MODELO}?`)), JSON.stringify(e)); });
await testa("modelo ausente é recusado, sem trocar escondido", async x => { const e = await a.turno("oi", { model: "gpt-inexistente" }); ver(x, e.some(y => y.type === "error" && /gpt-inexistente/.test(y.error)) && !fala(e), tipos(e)); });
await testa("troca de modelo e esforço", async x => { const e = await a.turno("oi", { model: "claude-opus-5", effort: "high" }); ver(x, /claude-opus-5/.test(fala(e)), fala(e) + tipos(e)); });
await testa("trocar de pasta leva a conversa junto", async x => { const e = await a.turno("leia", { cwd: B }), f = await a.turno("quantas", { cwd: A }); ver(x, /outra pasta/.test(fala(e)) && /Veio contexto/.test(fala(f)), fala(e) + fala(f)); });
await testa("/compact responde", async x => { a.ev.forEach(e => e.visto = true); a.manda({ type: "command", name: "compact" }); await a.ate(e => e.type === "result"); ver(x, a.ev.slice(-3).some(e => e.type === "notice" || e.type === "error"), JSON.stringify(a.ev.slice(-3))); if (process.env.V) console.log("     ", JSON.stringify(a.ev.slice(-2))); });
})(),
(async () => {
await testa("parar no meio grava o que já saiu", async x => { const c = await nova(); c.diz("devagar"); await c.ate(e => e.type === "assistant_delta"); await dorme(700); c.manda({ type: "stop" }); const r = await c.ate(e => e.type === "result"); const g = (await msgs(c.chatId)).at(-1); ver(x, !r.success && g.role === "assistant" && g.content && g.content === fala(c.ev), JSON.stringify(g)); const e = await c.turno("oi"); ver("e a conversa continua depois", e.at(-1).success, tipos(e)); });
await testa("tela aberta no meio recebe tudo", async x => { const c = await nova(); c.diz("devagar"); await c.ate(e => e.type === "assistant_delta"); await dorme(900); const d = await abre(c.chatId); await Promise.all([c, d].map(t => t.ate(e => e.type === "result"))); ver(x, fala(c.ev) && fala(c.ev) === fala(d.ev) && d.ev.find(e => e.type === "history").busy === true && c.ev.find(e => e.type === "history").busy === false, `${fala(c.ev)} | ${fala(d.ev)}`); });
})(),
(async () => {
await testa("duas mensagens seguidas entram em fila", async x => { const c = await nova(); c.diz("oi"); c.diz("quantas"); await c.ate(e => e.type === "result"); await c.ate(e => e.type === "result"); ver(x, /Recebi 2 mensagens/.test(fala(c.ev)), fala(c.ev)); });
await testa("apagar no meio do turno", async x => { const c = await nova(); c.diz("devagar"); await c.ate(e => e.type === "assistant_delta"); const r = await fetch(`${U}/api/chats/${c.chatId}`, { method: "DELETE" }); c.diz("oi"); const e = await c.ate(y => y.type === "error"); ver(x, r.status === 200 && e && (await msgs(c.chatId)).length === 0 && p.exitCode === null, JSON.stringify(e)); });
await testa("entradas ruins viram erro, não queda", async x => { const c = await nova(); const pede = async o => { c.manda(o); return (await c.ate(e => e.type === "error")).error; }; const r = [await pede({ type: "chat", content: "oi", cwd: "/nao/existe" }), await pede({ type: "chat", content: " " }), await pede({ type: "chat", content: "x", images: [{}] }), await pede({ type: "command", name: "test" }), await pede({ type: "chat", content: "x", chatId: "../x" })]; ver(x, r.every(Boolean) && (await msgs(c.chatId)).length === 0, r.join("|")); });
await testa("outro site não conecta", async x => { const s = await new Promise(r => { const u = new URL(U); const q = request({ host: "127.0.0.1", port: u.port, path: "/ws", headers: { Host: u.host, Origin: "http://site-qualquer.example", Connection: "Upgrade", Upgrade: "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==" } }, k => r(k.statusCode)); q.on("upgrade", () => r(101)); q.end(); }); ver(x, s === 403, s); });
})()]);
await testa("digest da conversa, com as decisões", async x => { const c = await nova(); await c.turno("escreva .env"); for (const approved of [true, false]) { c.diz("escreva fora"); const q = await c.ate(e => e.type === "approval_request"); c.manda({ type: "approval", id: q.id, approved }); await c.ate(e => e.type === "result"); } rmSync(fora, { force: true });
  const r = await (await fetch(`${U}/api/chats/${c.chatId}/digest`, { method: "POST" })).json(), html = readFileSync(r.file, "utf8"), d = JSON.parse(Buffer.from(html.match(/id="session-data"[^>]*>([^<]+)</)[1].trim(), "base64")).digest;
  ver(x, r.file.startsWith(P) && d.decisions.deny === 1 && d.decisions.approved === 1 && d.decisions.refused === 1 && d.activity.length === 3, JSON.stringify([r, d.decisions]));
  const v = await nova(); ver("conversa vazia não gera digest", (await fetch(`${U}/api/chats/${v.chatId}/digest`, { method: "POST" })).status === 404); });
await testa("ligar de novo: ferramentas gravadas e motor lembra", async x => { const antes = await msgs(a.chatId); await desliga(); U = await liga(0, "-modelo", `falso/${ids[4]}`); const b = await abre(a.chatId), h = (await b.ate(e => e.type === "history")).messages, l = banco("SELECT t.* FROM tool_calls t JOIN messages USING(id) WHERE chatId=?", a.chatId);
  ver(x, JSON.stringify(h) === JSON.stringify(antes) && h.some(e => e.role === "tool" && /^Read\(\{"file_path":"a.txt"/.test(e.content)) && l.length >= 6 && l.every(t => t.output && t.ms !== null) && l.some(t => t.name === "Read" && /oi do arquivo/.test(t.output)), JSON.stringify(l).slice(0, 400));
  const f = await b.turno("oi"); ver("-modelo vale sobre o da tela, e a tela mostra", new RegExp(ids[4]).test(fala(f)) && f.find(y => y.type === "assistant_start").agentName === `Ciel · falso/${ids[4]}` && (await (await fetch(U + "/api/models")).json()).models.length === 1, fala(f));
  const e = await b.turno("quantas"); ver("e a memória da conversa volta", Number(fala(e).match(/Recebi (\d+)/)?.[1]) > 1, fala(e)); });
await desliga(); await dorme(300);
let sobra = ""; try { sobra = execFileSync("pgrep", ["-af", S]).toString(); } catch {} sobra = sobra.split("\n").filter(l => l && !/pgrep/.test(l)).join("\n"); ver("nenhum motor ficou para trás", !sobra, sobra);
const reg = readFileSync(`${P}/logs/my-agent-server.jsonl`, "utf8").trim().split("\n").map(l => JSON.parse(l)), de = e => reg.filter(r => r.event === e);
ver("log: toda ferramenta tem começo e fim, sem vazar segredo", de("tool.pre").length > 5 && de("tool.pre").every(x => de("tool.post").some(y => y.id === x.id && y.chat === x.chat && typeof y.ok === "boolean")) && de("chat.start").length === de("chat.turn").length && de("tool.post").some(x => !x.ok && x.error) && de("approval.answer").length && !JSON.stringify(reg).includes("SENHA=123") && /🔧 \d\d:\d\d:\d\d tool\.pre \{/.test(readFileSync(`${P}/logs/my-agent-server.log`, "utf8")), JSON.stringify(reg.slice(0, 4)));
ver("sem corrida nem pânico no servidor", !/DATA RACE|panic|gravar /.test(log), log.match(/(DATA RACE|panic|gravar )[^]*/)?.[0]);
console.log(`${ok} de ${n}`); if (process.env.V > 1) console.log(log.slice(-3000)); await acaba(ok === n ? 0 : 1);
