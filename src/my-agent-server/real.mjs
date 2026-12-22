#!/usr/bin/env node
// Modelo de verdade. Perfil próprio em ~/.my-agent, separado de ~/.pi e ~/.ciel.
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { join, resolve } from "node:path";
const AQUI = import.meta.dirname, RAIZ = join(AQUI, "../.."), PERFIL = process.env.MY_AGENT_DIR ?? join(homedir(), ".my-agent"), PI = join(AQUI, "../pi-sdk/node_modules/@earendil-works/pi-coding-agent/dist/cli.js");
// Só estas variáveis passam: uma chave de API esquecida no terminal geraria cobrança sem querer.
const passa = ["PATH", "HOME", "USER", "LANG", "TERM", "COLORTERM", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "XDG_CURRENT_DESKTOP", "DBUS_SESSION_BUS_ADDRESS", "BROWSER", "TMPDIR", "CIEL_DIR"];
const env = { ...Object.fromEntries(passa.filter(k => process.env[k]).map(k => [k, process.env[k]])), PI_CODING_AGENT_DIR: PERFIL, MY_AGENT_DIR: PERFIL, MY_AGENT_TOOLS: process.env.MY_AGENT_TOOLS ?? "read,ask_question,tasklist", PI_OFFLINE: "1", LOG_DIR: process.env.LOG_DIR ?? join(RAIZ, "logs") };
const roda = (cmd, args, o = {}) => new Promise(r => spawn(cmd, args, { stdio: "inherit", env, ...o }).on("exit", c => r(c ?? 1)).on("error", e => { console.error(e.message); r(1); }));
const [acao, ...resto] = process.argv.slice(2);
if (acao === "login" && resto[0]) { mkdirSync(PERFIL, { recursive: true, mode: 0o700 }); process.exit(await roda(process.execPath, [PI, "auth", "login", ...resto])); }
if (acao === "sair" && resto[0]) process.exit(await roda(process.execPath, [PI, "auth", "logout", resto[0]]));
if (acao === "modelos") process.exit(await roda(process.execPath, [PI, "--list-models", ...resto]));
// Caminho abre a pasta; "provedor/modelo" fixa o modelo.
const ehPasta = /^(\/|\.{1,2}(\/|$))/.test(acao ?? "") || !!acao && existsSync(acao) && statSync(acao).isDirectory();
if (!ehPasta && !acao?.includes("/")) { console.log(`my-agent .                       abre a TUI nesta pasta (ou em outra: my-agent ~/projeto)
my-agent provedor/modelo [pasta] abre a TUI com um modelo só
my-agent modelos                 o que a sua conta liberou
my-agent login openai-codex      conta do ChatGPT, pelo navegador
my-agent login anthropic         conta do Claude; segundo o pi, gasta o "extra usage", pago por token
my-agent sair openai-codex       apaga o login deste perfil`); process.exit(acao ? 1 : 0); }
if (!ehPasta && acao.startsWith("anthropic/")) { console.log("Aviso do pi: com a conta do Claude, o uso sai do \"extra usage\", cobrado por token, e não do limite do plano.\nConfira em https://claude.ai/settings/usage"); await new Promise(r => setTimeout(r, 2500)); }
const pasta = resolve(ehPasta ? acao : resto[0] ?? "."), bin = join(AQUI, "bin/my-agent-server");
if (!existsSync(pasta)) { console.error("Pasta não encontrada: " + pasta); process.exit(1); }
if (!existsSync(bin)) { console.error("Compile antes: go build -o bin/my-agent-server ."); process.exit(1); }
if (await fetch("http://localhost:3001/api/chats").then(() => true, () => false)) { console.error("A porta 3001 está em uso. Feche o outro servidor antes."); process.exit(1); }
let log = ""; const s = spawn(bin, ["-port", "3001", ...(ehPasta ? [] : ["-modelo", acao])], { cwd: pasta, env, stdio: ["ignore", "pipe", "pipe"] });
s.stderr.on("data", d => log = (log + d).slice(-4000));
if (!await new Promise(r => { s.stdout.once("data", () => r(true)); s.once("exit", () => r(false)); })) { console.error(log); process.exit(1); }
for (const x of ["SIGINT", "SIGTERM"]) process.on(x, () => {});
const c = await roda("bun", ["tui/index.tsx", pasta], { cwd: RAIZ });
console.log(`Log do servidor: ${env.LOG_DIR}/my-agent-server.log (e .jsonl)`);
s.kill("SIGTERM"); await new Promise(r => s.exitCode !== null ? r() : s.once("exit", r));
if (c) console.error(log); process.exit(c);
