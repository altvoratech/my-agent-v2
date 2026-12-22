// Modelo falso, fala o protocolo da OpenAI. Segue um roteiro; não pensa.
import { createServer } from "node:http";
const espera = ms => new Promise(r => setTimeout(r, ms));
const roteiro = t => /leia:/.test(t) ? ["read", { path: t.match(/leia:(\S+)/)[1] }] : /leia/i.test(t) ? ["read", { path: "a.txt" }] : /fora/i.test(t) ? ["write", { path: "../vizinha/nota.txt", content: "escrito com permissão\n" }]
  : /\.env/i.test(t) ? ["write", { path: ".env", content: "X=1\n" }] : /escreva/i.test(t) ? ["write", { path: "nota.txt", content: "oi da bancada\n" }] : null;
// Vários passos numa mensagem só: "passos:[[ferramenta, argumentos], ...]", ou um destes prontos.
const plano = (rev, ...estados) => ["tasklist", { revision: rev, tasks: ["Achar os testes", "Rodar os testes", "Relatar"].map((content, i) => ({ ...(rev ? { id: i + 1 } : {}), content, status: estados[i] })) }];
const PERGUNTAS = ["ask_question", { questions: [{ question: "Qual cor?", options: [{ label: "Azul", description: "a do céu" }, { label: "Verde" }] }, { question: "Qual o nome?" }, { question: "Pode seguir?", options: [{ label: "Sim" }, { label: "Não" }] }] }];
const passos = t => { const m = t.match(/passos:(\[.*\])/s); if (m) return JSON.parse(m[1]);
  if (/validação completa/i.test(t)) return [plano(0, "in_progress", "pending", "pending"), ["bash", { command: "ls" }], plano(1, "completed", "in_progress", "pending"), ["bash", { command: "sleep 2; echo 3 testes, 0 falhas" }], plano(2, "completed", "completed", "in_progress")];
  return /pergunte/i.test(t) ? [PERGUNTAS] : /tarefas/i.test(t) ? [plano(0, "in_progress", "pending", "pending")] : /comando/i.test(t) ? [["bash", { command: "echo oi do bash" }]] : null; };
const txt = c => typeof c === "string" ? c : c.map(p => p.text ?? "").join("");
export const sobe = () => new Promise(ok => { const s = createServer(async (q, r) => {
  let b = ""; for await (const c of q) b += c; const p = JSON.parse(b), m = p.messages, u = m.map(x => x.role).lastIndexOf("user");
  const volta = m.slice(u).filter(x => x.role === "tool").at(-1), pedido = txt(m[u].content).split("\n]\n\n").at(-1), lista = passos(pedido), voltas = m.slice(u).filter(x => x.role === "tool"), f = lista ? lista[voltas.length] : volta ? null : roteiro(pedido);
  r.writeHead(200, { "Content-Type": "text/event-stream" });
  const manda = (delta, fim = null) => r.write(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: p.model, choices: [{ index: 0, delta, finish_reason: fim }] })}\n\n`);
  if (!volta) manda({ role: "assistant", reasoning_content: `Recebi: ${pedido}` });
  if (lista && f && !/calado/.test(pedido)) manda({ content: `Passo ${voltas.length + 1}.` });
  // juntos:[[ferramenta, argumentos], ...] pede todas na mesma mensagem.
  const juntos = !volta && pedido.match(/juntos:(\[.*\])/s);
  if (juntos) manda({ tool_calls: JSON.parse(juntos[1]).map(([name, args], index) => ({ index, id: `j${Date.now()}-${index}`, type: "function", function: { name, arguments: JSON.stringify(args) } })) }, "tool_calls");
  else if (f) manda({ tool_calls: [{ index: 0, id: "c" + Date.now(), type: "function", function: { name: f[0], arguments: JSON.stringify(f[1]) } }] }, "tool_calls");
  else { const fala = lista ? `**Voltou:** ${voltas.map(v => txt(v.content)).join(" ## ")}` : volta ? `**Voltou da ferramenta:** ${txt(volta.content)}` : /quantas/i.test(pedido) ? `Recebi ${m.filter(x => x.role === "user").length} mensagens suas. ${m.some(x => /Contexto da conversa/.test(txt(x.content ?? ""))) ? "Veio contexto." : ""}` : `Olá! Sou um modelo falso no lugar do **${p.model}**, atrás do pi puro.\n\nTente: \`leia\`, \`escreva\`, \`escreva fora\`, \`escreva .env\`, \`comando\`, \`pergunte\`, \`tarefas\` ou /test.`;
    for (const pal of fala.split(/(?<= )/)) { if (r.destroyed) return; manda({ content: pal }); await espera(/devagar/i.test(pedido) ? 400 : 25); } manda({}, "stop"); }
  r.write(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: p.model, choices: [], usage: { prompt_tokens: 100, completion_tokens: 20, total_tokens: 120 } })}\n\n`); r.end("data: [DONE]\n\n");
}).listen(0, "127.0.0.1", () => ok(s)); });
