// Fica entre o my-agent-server e o pi puro. Traduz só o que o pi não tem.
import { spawn } from "node:child_process"; import { createInterface } from "node:readline"; import { join } from "node:path";
const PI = join(import.meta.dirname, "../node_modules/@earendil-works/pi-coding-agent/dist/rpc-entry.js");
// O próprio servidor é a política, em outro processo: "my-agent-server policy".
const POL = process.env.MY_AGENT_BIN;
if (!POL) throw new Error("MY_AGENT_BIN ausente: sem o servidor não há política");
import { existsSync, realpathSync } from "node:fs"; import { sep } from "node:path";
// Resolve o caminho como o próprio read do pi (~, file://, acentos), para a trava olhar o mesmo arquivo.
const { readCandidates } = await import(join(PI, "../core/tools/path-utils.js"));
// Os níveis de raciocínio mudam por modelo; quem sabe quais valem é o pi.
const { getSupportedThinkingLevels } = await import(join(PI, "../../../pi-ai/dist/models.js"));
const FERRAMENTAS = process.env.MY_AGENT_TOOLS ?? "read,write,bash,ask_question,tasklist";
if (!/^[a-z_]+(,[a-z_]+)*$/.test(FERRAMENTAS)) throw new Error("MY_AGENT_TOOLS inválida");
const SEGREDO = /(^|\/)(\.env(\.(?!example$|sample$|template$)[^/]*)?|\.?credentials(\.json)?|auth\.json|\.(npmrc|netrc|pgpass|git-credentials)|id_(rsa|dsa|ecdsa|ed25519)|[^/]+\.(pem|key|p12|pfx))$|\/\.(ssh|aws|gnupg|kube)(\/|$)/i;
// A política libera toda leitura, mas o que é lido vai para o provedor do modelo.
const leitura = (path, cwd) => {
  if (typeof path !== "string") return { outcome: "deny", reason: "caminho inválido" };
  const raiz = realpathSync(cwd); let fora = false;
  for (const { absolutePath: p } of readCandidates(path, cwd)) {
    const real = existsSync(p) ? realpathSync(p) : p;
    if (SEGREDO.test(p) || SEGREDO.test(real)) return { outcome: "deny", reason: "arquivo com possível segredo" };
    if (existsSync(p) && real !== raiz && !real.startsWith(raiz + sep)) fora = true;
  }
  return fora ? { outcome: "ask", reason: "leitura fora do projeto; o conteúdo vai para o modelo" } : null;
};
// Trava contra descuido, não contra malícia: um comando pode montar o nome aos pedaços.
const citaSegredo = cmd => String(cmd).replace(/["'\\]/g, "").split(/[\s;|&<>()=:@`{},]+/).some(t => SEGREDO.test(t) || /(^|\/)\.env[*?[]/.test(t));
// No Tester (/test) quem autoriza os comandos é a pessoa, ao rodar /test.
const TESTER = process.env.MY_AGENT_TESTER === "1";
const comando = (cmd, d) => {
  if (d.outcome === "deny") return d;
  if (citaSegredo(cmd)) return { outcome: "deny", reason: "o comando cita um arquivo com possível segredo" };
  if (d.outcome !== "allow") return { outcome: "ask", reason: d.reason, risco: true };
  return TESTER ? d : { outcome: "ask", reason: "comando no seu computador" };
};
const perfil = process.env.MY_AGENT_DIR;
if (!perfil) throw new Error("MY_AGENT_DIR ausente: o pi abriria o perfil real");
const pi = spawn(process.execPath, [PI, ...process.argv.slice(2), "-e", `${import.meta.dirname}/ponte.ts`, "--tools", FERRAMENTAS, "--no-approve", "--no-skills", "--no-context-files"], { env: { ...process.env, PI_CODING_AGENT_DIR: perfil }, stdio: ["pipe", "pipe", "inherit"] });
const pol = spawn(POL, ["policy"], { stdio: ["pipe", "pipe", "inherit"] });
const linhas = (s, f) => createInterface({ input: s, crlfDelay: Infinity }).on("line", l => l && f(JSON.parse(l)));
const go = o => process.stdout.write(JSON.stringify(o) + "\n"), motor = o => pi.stdin.write(JSON.stringify(o) + "\n");
let estado = null; const consultas = new Map(), perguntas = new Map(), questoes = new Set(), fila = [];
const liberada = p => go({ type: "ciel_tool_checked", toolCallId: p.id, toolName: p.tool, args: p.input }); let n = 0, vivo = true;
pol.on("exit", () => { vivo = false; while (fila.length) fila.shift()({ outcome: "deny", reason: "política indisponível" }); }); pol.stdin.on("error", () => {});
linhas(pol.stdout, r => fila.shift()?.({ outcome: r.status, reason: r.findings?.[0]?.Reason ?? r.findings?.[0]?.reason }));
const decide = c => new Promise(ok => { if (!vivo) return ok({ outcome: "deny", reason: "política indisponível" }); fila.push(ok); pol.stdin.write(JSON.stringify({ id: ++n, type: "evaluate", call: c }) + "\n"); });
linhas(process.stdin, c => {
  if (c.type === "get_web_state") { const id = `ciel-${++n}`; consultas.set(id, c.id); return motor({ id, type: "get_available_models" }); }
  if (c.type === "prompt" && !estado) return go({ type: "response", id: c.id, command: "prompt", success: false, error: "a ponte do Ciel não respondeu; nada foi enviado ao modelo" });
  if (c.type === "extension_ui_response" && questoes.delete(c.id)) return motor({ type: c.type, id: c.id, value: JSON.stringify(c.answers ?? {}) });
  if (c.type === "extension_ui_response" && perguntas.has(c.id)) { if (c.decision === "approve") liberada(perguntas.get(c.id)); perguntas.delete(c.id); }
  if (c.type === "extension_ui_response") return motor({ type: c.type, id: c.id, value: c.decision === "approve" ? "approved" : "Você negou esta ação." });
  motor(c);
}).on("close", () => pi.stdin.end());
linhas(pi.stdout, async r => {
  if (r.type === "response" && consultas.has(r.id)) { const id = consultas.get(r.id); consultas.delete(r.id);
    if (!r.success || !estado) return go({ type: "response", id, command: "get_web_state", success: false, error: r.error ?? "ponte ausente" });
    return go({ type: "response", id, command: "get_web_state", success: true, data: { mode: estado.modo, models: r.data.models.map(m => ({ provider: m.provider, id: m.id, name: m.name, contextWindow: m.contextWindow, thinking: getSupportedThinkingLevels(m) })), tools: estado.tools.map(t => ({ ...t, active: estado.ativas.includes(t.name), mayRequireApproval: t.name !== "read" })) } }); }
  if (r.type === "extension_ui_request" && r.method === "setStatus" && r.statusKey === "ciel") { estado = JSON.parse(r.statusText); return; }
  if (r.type === "extension_ui_request" && r.method === "input" && r.title === "ciel:question") { questoes.add(r.id); return go({ type: r.type, id: r.id, method: "question", args: { questions: JSON.parse(r.placeholder) } }); }
  if (r.type === "extension_ui_request" && r.method === "input" && r.title === "ciel:tool_call") {
    const p = JSON.parse(r.placeholder), cwd = process.cwd();
    let d = await decide({ mode: p.modo === "analise" ? "ask" : p.modo, builtin: true, cwd, root: cwd, profile: perfil, tool: p.tool, command: p.tool === "bash" ? String(p.input.command ?? "") : "", path: p.input.path ?? "", argv: [], destructive: false, permissionGate: true, protectedPaths: true });
    if (p.tool === "read" && d.outcome === "allow") d = leitura(p.input.path, cwd) ?? d;
    if (p.tool === "bash") d = comando(p.input.command, d);
    if (d.outcome === "allow") liberada(p);
    if (d.outcome === "allow") return motor({ type: "extension_ui_response", id: r.id, value: "allow" });
    if (d.outcome === "ask") perguntas.set(r.id, p);
    if (d.outcome === "ask") return go({ type: "extension_ui_request", id: r.id, method: "approval", toolCallId: p.id, toolName: p.tool, args: p.input, risk: d.risco, title: `${p.tool} ${p.input.path ?? p.input.command ?? ""}\n${d.reason ?? ""}`, timeout: 120000 });
    return motor({ type: "extension_ui_response", id: r.id, value: `Bloqueado pela política: ${d.reason ?? "sem motivo"}` });
  }
  if (r.type === "message_end" && estado?.cobranca) r.billing = estado.cobranca;
  go(r);
});
pi.on("exit", c => { pol.kill(); process.exit(c ?? 1); });
