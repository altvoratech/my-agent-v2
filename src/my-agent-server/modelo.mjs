// Modelo falso, fala o protocolo da OpenAI. Segue um roteiro; não pensa.
import { createServer } from "node:http";
const espera = ms => new Promise(r => setTimeout(r, ms));
const roteiro = t => /leia:/.test(t) ? ["read", { path: t.match(/leia:(\S+)/)[1] }] : /leia/i.test(t) ? ["read", { path: "a.txt" }] : /fora/i.test(t) ? ["write", { path: "../vizinha/nota.txt", content: "escrito com permissão\n" }]
  : /\.env/i.test(t) ? ["write", { path: ".env", content: "X=1\n" }] : /escreva/i.test(t) ? ["write", { path: "nota.txt", content: "oi da bancada\n" }] : null;
const txt = c => typeof c === "string" ? c : c.map(p => p.text ?? "").join("");
export const sobe = () => new Promise(ok => { const s = createServer(async (q, r) => {
  let b = ""; for await (const c of q) b += c; const p = JSON.parse(b), m = p.messages, u = m.map(x => x.role).lastIndexOf("user");
  const volta = m.slice(u).filter(x => x.role === "tool").at(-1), pedido = txt(m[u].content).split("\n]\n\n").at(-1), f = volta ? null : roteiro(pedido);
  r.writeHead(200, { "Content-Type": "text/event-stream" });
  const manda = (delta, fim = null) => r.write(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: p.model, choices: [{ index: 0, delta, finish_reason: fim }] })}\n\n`);
  if (!volta) manda({ role: "assistant", reasoning_content: `Recebi: ${pedido}` });
  if (f) manda({ tool_calls: [{ index: 0, id: "c" + Date.now(), type: "function", function: { name: f[0], arguments: JSON.stringify(f[1]) } }] }, "tool_calls");
  else { const fala = volta ? `**Voltou da ferramenta:** ${txt(volta.content)}` : /quantas/i.test(pedido) ? `Recebi ${m.filter(x => x.role === "user").length} mensagens suas. ${m.some(x => /Contexto da conversa/.test(txt(x.content ?? ""))) ? "Veio contexto." : ""}` : `Olá! Sou um modelo falso no lugar do **${p.model}**, atrás do pi puro.\n\nTente: \`leia\`, \`escreva\`, \`escreva fora\` ou \`escreva .env\`.`;
    for (const pal of fala.split(/(?<= )/)) { if (r.destroyed) return; manda({ content: pal }); await espera(/devagar/i.test(pedido) ? 400 : 25); } manda({}, "stop"); }
  r.write(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: p.model, choices: [], usage: { prompt_tokens: 100, completion_tokens: 20, total_tokens: 120 } })}\n\n`); r.end("data: [DONE]\n\n");
}).listen(0, "127.0.0.1", () => ok(s)); });
