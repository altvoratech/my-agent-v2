// Sobe o Express e o my-agent-server lado a lado, com bancos de teste iguais,
// e exige a mesma resposta dos dois em cada rota. node prova-api.mjs
import { spawn, execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { isDeepStrictEqual } from "node:util";
import Database from "better-sqlite3";
const AQUI = import.meta.dirname, RAIZ = join(AQUI, "../.."), S = mkdtempSync(join(tmpdir(), "my-agent-api-")), R = `${S}/repo`;
for (const d of ["casa", "perfil", "logs", "repo/sub", "solta/Beta", "solta/alfa", "solta/água", "solta/zeta", "solta/.oculta", "solta/a-b", "solta/a_b", "solta/ab", "solta/item 10", "solta/item 2"]) mkdirSync(`${S}/${d}`, { recursive: true });
symlinkSync(`${S}/repo`, `${S}/solta/atalho`);
const git = (...a) => execFileSync("git", ["-c", "user.name=t", "-c", "user.email=t@t", ...a], { cwd: R, stdio: "pipe", env: { PATH: process.env.PATH, HOME: `${S}/casa`, GIT_COMMITTER_DATE: "2026-01-01T12:00:00Z" } }); // data fixa: "N seconds ago" mudava entre as duas chamadas
git("init", "-qb", "principal"); writeFileSync(`${R}/a.txt`, "um\n"); writeFileSync(`${R}/sub/ção.txt`, "x\n"); git("add", "a.txt", "sub"); git("commit", "-qm", "c");
writeFileSync(`${R}/a.txt`, "um\ndois\n"); writeFileSync(`${R}/novo.txt`, "n\n");
const env = { PATH: process.env.PATH, HOME: `${S}/casa`, LOG_DIR: `${S}/logs` }, filhos = [];
const liga = (cmd, args, extra) => { const p = spawn(cmd, args, { cwd: R, env: { ...env, ...extra }, stdio: ["ignore", "pipe", "pipe"] }); p.txt = ""; p.stdout.on("data", d => p.txt += d); p.stderr.on("data", d => p.txt += d); filhos.push(p); return p; };
const espera = async (p, re) => { for (let i = 0; i < 150; i++) { const m = p.txt.match(re); if (m) return m[1]; if (p.exitCode !== null) break; await new Promise(r => setTimeout(r, 100)); } throw new Error("não subiu: " + p.txt.slice(-600)); };
let falhas = 0, n = 0;
try {
  const porta = 20000 + Math.floor(Math.random() * 20000);
  const E = await espera(liga(join(RAIZ, "node_modules/.bin/tsx"), [join(RAIZ, "anthropic-sdk/web/server/server.ts")], { PORT: String(porta), CHAT_DB: `${S}/a.db`, DATABASE_URL: "postgres://x:x@127.0.0.1:1/x" }), /(http:\/\/localhost:\d+)/);
  const db = new Database(`${S}/a.db`), u = i => `00000000-0000-4000-8000-00000000000${i}`;
  for (let i = 1; i < 4; i++) db.prepare("INSERT INTO chats(id,title,createdAt,updatedAt,cwd) VALUES(?,?,?,?,?)").run(u(i), `Conversa ${i}`, "2026-01-01T00:00:00.000Z", `2026-01-0${i}T00:00:00.000Z`, i === 2 ? null : R);
  const msg = db.prepare("INSERT INTO messages(id,chatId,role,content,timestamp,images,agentName) VALUES(?,?,?,?,?,?,?)");
  msg.run("m1", u(1), "user", "olá <b>&", "2026-01-01T00:00:01.000Z", '["/uploads/x.png"]', null); msg.run("z", u(1), "thinking", "pensa", "2026-01-01T00:00:02.000Z", null, null); msg.run("b", u(1), "assistant", "oi", "2026-01-01T00:00:02.000Z", null, "Ciel");
  for (const [p, t] of [[R, "3"], [`${S}/solta`, "4"], [`${S}/sumiu`, "5"]]) db.prepare("INSERT INTO recent_projects VALUES(?,?)").run(p, `2026-01-0${t}T00:00:00.000Z`);
  db.exec(`VACUUM INTO '${S}/b.db'`); db.close();
  const G = await espera(liga(join(AQUI, "../../server/bin/my-agent-server"), ["-db", `${S}/b.db`], { MY_AGENT_DIR: `${S}/perfil` }), /(http:\/\/\S+)/);
  const pede = async (base, metodo, rota, corpo) => { const r = await fetch(base + rota, { method: metodo, headers: corpo ? { "Content-Type": "application/json" } : {}, body: corpo && JSON.stringify(corpo), signal: AbortSignal.timeout(15000) }); return { status: r.status, corpo: await r.json() }; };
  // Só o que é aleatório ou mensagem de erro do sistema fica de fora da comparação.
  const novo = r => { const c = structuredClone(r); if (c.status === 200 && c.corpo?.error) c.corpo.error = "(erro)"; for (const o of [c.corpo].flat()) if (o?.updatedAt > "2026-02") { o.updatedAt = "(agora)"; if (o.createdAt > "2026-02") { o.createdAt = "(agora)"; o.id = "(novo)"; } } return c; };
  const q = o => "?" + new URLSearchParams(o);
  const casos = [["GET", "/api/chats"], ["GET", `/api/chats/${u(1)}`], ["GET", `/api/chats/${u(9)}`], ["GET", `/api/chats/${u(1)}/messages`], ["GET", `/api/chats/${u(9)}/messages`],
    ["GET", "/api/projects"], ["GET", "/api/browse"], ...[`${S}/solta`, `${S}/solta/al`, `${R}/a.txt`, "/nao/existe/mesmo"].map(path => ["GET", "/api/browse" + q({ path })]),
    ...["", R, `${R}/sub`, `${R}/a.txt`, `${S}/solta`, `${S}/sumiu`].flatMap(cwd => ["files", "project/info", "git/diff"].map(r => ["GET", `/api/${r}` + q({ cwd })])),
    ["POST", "/api/chats", {}], ["POST", "/api/chats", { title: "Título" }], ["PATCH", `/api/chats/${u(1)}`, { title: "  " + "é".repeat(100) + "  " }], ["PATCH", `/api/chats/${u(1)}`, { title: " " }], ["PATCH", `/api/chats/${u(9)}`, { title: "x" }],
    ["DELETE", `/api/chats/${u(1)}`], ["DELETE", `/api/chats/${u(1)}`], ["GET", `/api/chats/${u(1)}/messages`], ["GET", "/api/chats"]];
  for (const [m, r, c] of casos) { const [a, b] = (await Promise.all([pede(E, m, r, c), pede(G, m, r, c)])).map(novo); n++; const nome = `${m} ${decodeURIComponent(r).replaceAll(S, "").slice(0, 60)}`;
    if (isDeepStrictEqual(a, b)) { if (process.env.V) console.log("  igual ", nome); } else { falhas++; console.log("  DIFERE", nome, "\n    express", JSON.stringify(a).replaceAll(S, "").slice(0, 330), "\n    go     ", JSON.stringify(b).replaceAll(S, "").slice(0, 330)); } }
  const fora = await fetch(G + "/api/chats", { headers: { Origin: "http://site-qualquer.example" } }); n++; if (fora.status !== 403) { falhas++; console.log("  FALHA: outro site conseguiu ler as conversas"); }
  const local = await fetch(G.replace("127.0.0.1", "localhost") + "/api/chats"); n++; if (local.status !== 200) { falhas++; console.log("  FALHA: a TUI usa localhost e foi recusada", local.status); }
  console.log(`${n - falhas} de ${n}`);
} catch (e) { falhas++; console.log(e.message); }
for (const p of filhos) p.kill("SIGTERM"); await Promise.all(filhos.map(p => p.exitCode !== null || new Promise(r => { p.on("exit", r); setTimeout(() => { p.kill("SIGKILL"); r(); }, 6000).unref(); })));
rmSync(S, { recursive: true, force: true }); process.exit(falhas ? 1 : 0);
