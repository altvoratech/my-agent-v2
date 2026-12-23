#!/usr/bin/env node
// O comando my-agent: abre a TUI em Go na pasta atual e cuida do login. Quem liga o servidor é a TUI.
// Perfil próprio em ~/.my-agent, separado de ~/.pi e ~/.ciel.
import { spawn } from "node:child_process";
import { existsSync, mkdirSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { join, resolve } from "node:path";
const AQUI = import.meta.dirname, PERFIL = process.env.MY_AGENT_DIR ?? join(homedir(), ".my-agent"), PI = join(AQUI, "../../src/pi-sdk/node_modules/@earendil-works/pi-coding-agent/dist/cli.js");
const LOG_DIR = process.env.LOG_DIR ?? join(AQUI, "../../logs");
// O pi só recebe estas variáveis: uma chave de API esquecida no terminal geraria cobrança sem querer. A TUI filtra as do servidor.
const passa = ["PATH", "HOME", "USER", "LANG", "TERM", "COLORTERM", "DISPLAY", "WAYLAND_DISPLAY", "XAUTHORITY", "XDG_RUNTIME_DIR", "XDG_CURRENT_DESKTOP", "DBUS_SESSION_BUS_ADDRESS", "BROWSER", "TMPDIR"];
const env = { ...Object.fromEntries(passa.filter(k => process.env[k]).map(k => [k, process.env[k]])), PI_CODING_AGENT_DIR: PERFIL, PI_OFFLINE: "1" };
const roda = (cmd, args, o = {}) => new Promise(r => {
  const p = spawn(cmd, args, { stdio: "inherit", env, ...o }).on("exit", c => r(c ?? 1)).on("error", e => { console.error(e.message); r(1); });
  process.on("SIGINT", () => {}); process.on("SIGTERM", () => p.kill("SIGTERM"));
});
const [acao, ...resto] = process.argv.slice(2);
if (acao === "login" && resto[0]) { mkdirSync(PERFIL, { recursive: true, mode: 0o700 }); process.exit(await roda(process.execPath, [PI, "auth", "login", ...resto])); }
if (acao === "sair" && resto[0]) process.exit(await roda(process.execPath, [PI, "auth", "logout", resto[0]]));
if (acao === "modelos") process.exit(await roda(process.execPath, [PI, "--list-models", ...resto]));
if (["ajuda", "help", "-h", "--help"].includes(acao)) {
  console.log(`my-agent                         abre a TUI nesta pasta
my-agent ~/projeto               abre em outra pasta
my-agent provedor/modelo [pasta] abre com este modelo
my-agent modelos                 o que a sua conta liberou
my-agent login openai-codex      conta do ChatGPT, pelo navegador
my-agent login anthropic         conta do Claude; segundo o pi, gasta o "extra usage", pago por token
my-agent sair openai-codex       apaga o login deste perfil

Log: ${resolve(LOG_DIR)}/my-agent-server.log
MY_AGENT_TOOLS=read,ask_question,tasklist my-agent   só lê: sem escrever nem rodar comandos
MY_AGENT_PORT=3005 my-agent                          outra porta (padrão: 3001)`);
  process.exit(0);
}
// Caminho abre a pasta; "provedor/modelo" fixa o modelo.
const ehPasta = !acao || /^(\/|\.{1,2}(\/|$))/.test(acao) || existsSync(acao) && statSync(acao).isDirectory();
if (!ehPasta && !acao.includes("/")) { console.error(`Não conheço "${acao}". Veja: my-agent ajuda`); process.exit(1); }
if (!ehPasta && acao.startsWith("anthropic/")) { console.log("Aviso do pi: com a conta do Claude, o uso sai do \"extra usage\", cobrado por token, e não do limite do plano.\nConfira em https://claude.ai/settings/usage"); await new Promise(r => setTimeout(r, 2500)); }
const pasta = resolve((ehPasta ? acao : resto[0]) ?? "."), tela = join(AQUI, "../../src/tui-teste/bin/bubble");
if (!existsSync(tela)) { console.error("Compile antes, em src/tui-teste: go build -o bin/ ./bubble"); process.exit(1); }
process.exit(await roda(tela, ["-dir", pasta, ...(ehPasta ? [] : ["-model", acao]), ...(process.env.MY_AGENT_PORT ? ["-port", process.env.MY_AGENT_PORT] : [])], { env: { ...process.env, LOG_DIR } }));
