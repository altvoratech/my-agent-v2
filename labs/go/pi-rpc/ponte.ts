// A única parte em TypeScript: antes de cada ferramenta, pergunta ao Go e obedece.
import type { ExtensionAPI } from "../../../src/pi-sdk/node_modules/@earendil-works/pi-coding-agent/dist/index.js";
export default (pi: ExtensionAPI) => {
	pi.on("tool_call", async (e, ctx) => {
		const pedido = JSON.stringify({ tool: e.toolName, input: e.input });
		const resposta = await ctx.ui.input("ciel:tool_call", pedido, { signal: ctx.signal });
		if (resposta === "allow") return;
		return { block: true, reason: resposta || "Bloqueado pelo Ciel: sem resposta." };
	});
};
