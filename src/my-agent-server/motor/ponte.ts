// Roda dentro do pi: guarda o modo na sessão, pergunta antes de cada ferramenta e
// traz o que o pi não tem (perguntas ao dono e plano de tarefas).
import { spawnSync } from "node:child_process";
import { createBashToolDefinition } from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";

const texto = (n: number) => Type.String({ minLength: 1, maxLength: n });
const responde = (details: any, text = JSON.stringify(details)) => ({ content: [{ type: "text" as const, text }], details });

const perguntar = {
	name: "ask_question", label: "Pergunta", executionMode: "sequential" as const,
	description: "Ask the user 1-5 related questions and wait for the answers. Give 2-6 options when the choices are known; omit options for free text. The user can always write another answer or skip. Never request secrets or use an answer as tool approval.",
	promptSnippet: "Ask the user when the available context leaves multiple plausible interpretations that would change what you do",
	promptGuidelines: ["If a question is skipped, leave the choice open and continue independent work without repeating it."],
	parameters: Type.Object({ questions: Type.Array(Type.Object({
		question: texto(600), header: Type.Optional(texto(40)),
		options: Type.Optional(Type.Array(Type.Object({ label: texto(120), description: Type.Optional(texto(200)) }), { minItems: 2, maxItems: 6 })),
	}), { minItems: 1, maxItems: 5 }) }),
	async execute(_id: string, args: any, signal: any, _u: any, ctx: any) {
		const perguntas = args.questions.map((q: any) => q.question);
		if (new Set(perguntas).size !== perguntas.length) throw new Error("Provide distinct questions.");
		const r = JSON.parse((await ctx.ui.input("ciel:question", JSON.stringify(args.questions), { signal })) || "{}");
		signal?.throwIfAborted();
		return responde({ answers: perguntas.map((question: string) => r[question] ? { question, answer: r[question] } : { question, skipped: true }) });
	},
};

const linha = texto(240), ids = Type.Array(Type.Integer({ minimum: 1 }), { maxItems: 30 });
const tarefas = {
	name: "tasklist", label: "Tarefas", executionMode: "sequential" as const,
	description: "Omit tasks to read the plan. To update, send the current revision (initially 0) and the full list. Keep existing IDs, omit id for new tasks. Name removed open IDs in cancel. Blocked tasks need blockReason or blockedBy IDs. Start or resume before completing.",
	promptSnippet: "Track meaningful steps for nontrivial multi-step work",
	promptGuidelines: ["Keep tasks short and update them as work changes. Mark outcomes completed only after verification."],
	parameters: Type.Object({
		tasks: Type.Optional(Type.Array(Type.Object({ id: Type.Optional(Type.Integer({ minimum: 1 })), content: linha,
			status: Type.Union(["pending", "in_progress", "completed", "blocked"].map((s) => Type.Literal(s))),
			blockedBy: Type.Optional(ids), blockReason: Type.Optional(linha) }), { maxItems: 30 })),
		revision: Type.Optional(Type.Integer({ minimum: 0 })), cancel: Type.Optional(ids),
	}),
	async execute(_id: string, args: any, _s: any, _u: any, ctx: any) {
		// O plano vive no ramo da sessão: vale o último resultado aceito.
		const antes = ctx.sessionManager.getBranch().findLast((e: any) => e.type === "message" && e.message.role === "toolResult" && e.message.toolName === "tasklist" && !e.message.isError && e.message.details);
		let state = antes?.message.details ?? { revision: 0, lastId: 0, tasks: [] };
		if (args.tasks) {
			// As regras (revisão, ordem dos estados, dependências) ficam em internal/tasklist.
			const r = spawnSync(process.env.MY_AGENT_BIN ?? "", ["tasklist"], { input: JSON.stringify({ state, change: { revision: args.revision ?? 0, tasks: args.tasks, cancel: args.cancel } }), encoding: "utf8", timeout: 5000 });
			if (r.status !== 0) throw new Error(r.stderr?.trim() || "plano de tarefas indisponível");
			state = JSON.parse(r.stdout);
		}
		return responde(state, JSON.stringify({ revision: state.revision, tasks: state.tasks.map(({ id, content, status, blockedBy, blockReason }: any) => ({ id, content, status, blockedBy, blockReason })) }));
	},
};

// O que o comando imprime vai para o modelo: ele não recebe as chaves do servidor.
const SENHA = /(KEY|TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIALS?)$/i;
const spawnHook = (s: any) => ({ ...s, env: Object.fromEntries(Object.entries(s.env).filter(([k]) => !SENHA.test(k))) });

// Quem paga o modelo atual: "plan" (assinatura), "extra" ou nada (chave, paga por uso).
// O pi avisa que o login do Claude fora do Claude Code gasta o uso extra, por token, e não o plano.
const cobranca = ({ model, modelRegistry: r }: any) => {
	if (model?.provider === "kimi-coding") return "plan";
	if (!model || !r.isUsingOAuth(model) || !r.getProvider(model.provider)?.auth.oauth?.isSubscription) return undefined;
	return model.provider === "anthropic" ? "extra" : "plan";
};

export default (pi: any) => {
	let modo = "build";
	pi.registerTool(createBashToolDefinition(process.cwd(), { spawnHook }));
	pi.registerTool(perguntar);
	pi.registerTool(tarefas);
	const conta = (ctx: any) => ctx.ui.setStatus("ciel", JSON.stringify({ modo, cobranca: cobranca(ctx), ativas: pi.getActiveTools(), tools: pi.getAllTools().map(({ name, description }: any) => ({ name, description })) }));
	pi.on("session_start", (_: any, ctx: any) => {
		for (const e of ctx.sessionManager.getBranch()) if (e.type === "custom" && e.customType === "ciel-modo") modo = e.data.modo;
		conta(ctx);
	});
	pi.on("agent_start", (_: any, ctx: any) => conta(ctx)); // o modelo pode ter mudado
	pi.registerCommand("ciel", { description: "Troca o modo", handler: async (args: string, ctx: any) => {
		const m = args.match(/^modo (analise|plan|build)$/)?.[1];
		if (!m) return;
		pi.appendEntry("ciel-modo", { modo: (modo = m) });
		conta(ctx);
	} });
	pi.on("tool_call", async (e: any, ctx: any) => {
		const r = await ctx.ui.input("ciel:tool_call", JSON.stringify({ id: e.toolCallId, tool: e.toolName, input: e.input, modo }), { signal: ctx.signal });
		// O digest conta estas decisões; o que passou sem pergunta não vira registro.
		const status = r === "approved" ? "approved" : /^Você negou/.test(r ?? "") ? "refused" : /^Bloqueado pela política/.test(r ?? "") ? "deny" : null;
		if (status) pi.appendEntry("ciel-decisao", { tool: e.toolName, toolCallId: e.toolCallId, status });
		if (r !== "allow" && r !== "approved") return { block: true, reason: r || "Bloqueado pelo Ciel: sem resposta." };
	});
};
