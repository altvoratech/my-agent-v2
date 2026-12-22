// Roda dentro do pi: guarda o modo na sessão e pergunta antes de cada ferramenta.
export default (pi: any) => {
	let modo = "build";
	const conta = (ctx: any) => ctx.ui.setStatus("ciel", JSON.stringify({ modo, ativas: pi.getActiveTools(), tools: pi.getAllTools().map(({ name, description }: any) => ({ name, description })) }));
	pi.on("session_start", (_: any, ctx: any) => {
		for (const e of ctx.sessionManager.getBranch()) if (e.type === "custom" && e.customType === "ciel-modo") modo = e.data.modo;
		conta(ctx);
	});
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
