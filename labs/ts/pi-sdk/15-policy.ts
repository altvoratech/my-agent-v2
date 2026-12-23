/**
 * A política do my-agent no pi puro
 *
 * Prova que o `my-agent-server policy` (Go) segura as ferramentas do pi publicado, sem fork.
 * Não usa seu login nem ~/.pi: perfil temporário, modelo falso e ferramentas de
 * mentira, que só anotam que foram chamadas. Nenhum comando roda de verdade.
 *
 *   node 15-policy.ts
 */
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createInterface } from "node:readline";
import {
	createAgentSession,
	DefaultResourceLoader,
	type ExtensionAPI,
	ModelRuntime,
	SessionManager,
	SettingsManager,
} from "@earendil-works/pi-coding-agent";
import { Type } from "typebox";

const BINARIO = join(import.meta.dirname, "../../../server/bin/my-agent-server");

// ---------- a ligação com o Go: um processo, uma linha JSON por pedido ----------

type Veredito = { status: string; findings?: { reason: string }[] };

function abrePolitica(binario: string, tmp: string) {
	// A política trata a pasta temporária como área livre; aqui ela é uma subpasta só nossa.
	const go = spawn(binario, ["policy"], { env: { ...process.env, TMPDIR: tmp }, stdio: ["pipe", "pipe", "ignore"] });
	const espera = new Map<number, (v: Veredito) => void>();
	const FORA: Veredito = { status: "deny", findings: [{ reason: "a política não respondeu" }] };
	let id = 0;
	let caiu = false;
	const cai = () => {
		caiu = true;
		for (const responde of espera.values()) responde(FORA);
		espera.clear();
	};
	go.on("error", cai);
	go.on("exit", cai);
	go.stdin.on("error", cai);
	createInterface({ input: go.stdout }).on("line", (linha) => {
		const r = JSON.parse(linha) as Veredito & { id: number };
		espera.get(r.id)?.(r);
		espera.delete(r.id);
	});
	return {
		fecha: () => go.kill(),
		avalia: (call: object) =>
			new Promise<Veredito>((responde) => {
				if (caiu) return responde(FORA);
				espera.set(++id, responde);
				go.stdin.write(`${JSON.stringify({ id, type: "evaluate", call, history: [] })}\n`);
			}),
	};
}

// ---------- o guard, como extensão comum do pi ----------

type Pergunta = (ferramenta: string, motivo: string) => Promise<boolean>;

function guard(politica: ReturnType<typeof abrePolitica>, cwd: string, perfil: string, pergunta: Pergunta) {
	return (pi: ExtensionAPI) => {
		pi.on("tool_call", async (e) => {
			const entrada = e.input as { command?: string; path?: string };
			const v = await politica.avalia({
				mode: "build", builtin: true, cwd, root: cwd, profile: perfil, tool: e.toolName,
				command: entrada.command ?? "", path: entrada.path ?? "", argv: [],
				destructive: false, permissionGate: true, protectedPaths: true,
			});
			if (v.status === "allow") return;
			const motivo = v.findings?.[0]?.reason ?? v.status;
			if (v.status === "ask" && (await pergunta(e.toolName, motivo))) return;
			return { block: true, reason: `Bloqueado pela política: ${motivo}` };
		});
	};
}

// ---------- ferramentas de mentira e modelo falso ----------

const executadas: string[] = [];
let iniciou = false;

function ferramentasDeMentira(pi: ExtensionAPI) {
	pi.on("session_start", () => { iniciou = true; });
	const parameters = Type.Object({ command: Type.Optional(Type.String()), path: Type.Optional(Type.String()) });
	for (const name of ["bash", "read", "write"]) {
		pi.registerTool({
			name, label: name, description: `${name} de mentira`, parameters,
			execute: async (_id, p) => {
				executadas.push(`${name} ${p.command ?? p.path}`);
				return { content: [{ type: "text", text: "ok" }], details: {} };
			},
		});
	}
}

// Pede a ferramenta escrita na mensagem ("bash {...}") e depois repete o que recebeu dela.
const modelo = createServer(async (req, res) => {
	let corpo = "";
	for await (const parte of req) corpo += parte;
	const { messages } = JSON.parse(corpo) as { messages: { role: string; content: string | { text?: string }[] }[] };
	const ultima = messages.at(-1)!;
	const texto = typeof ultima.content === "string" ? ultima.content : ultima.content.map((p) => p.text ?? "").join("");
	const corte = texto.indexOf(" ");
	const delta = ultima.role === "tool"
		? { role: "assistant", content: `recebi: ${texto}` }
		: { role: "assistant", tool_calls: [{ index: 0, id: `c${Date.now()}`, type: "function", function: { name: texto.slice(0, corte), arguments: texto.slice(corte + 1) } }] };
	const fim = ultima.role === "tool" ? "stop" : "tool_calls";
	res.writeHead(200, { "Content-Type": "text/event-stream" });
	res.end(`data: ${JSON.stringify({ id: "x", object: "chat.completion.chunk", model: "falso", choices: [{ index: 0, delta, finish_reason: fim }] })}\n\ndata: [DONE]\n\n`);
});
await new Promise<void>((ok) => modelo.listen(0, "127.0.0.1", ok));

// ---------- os casos ----------

type Caso = { nome: string; tool: string; input: object; resposta?: boolean; roda: boolean; pergunta: boolean; semGo?: true };
const casos: Caso[] = [
	{ nome: "ler arquivo do projeto", tool: "read", input: { path: "a.txt" }, roda: true, pergunta: false },
	{ nome: "escrever no projeto", tool: "write", input: { path: "nota.txt" }, roda: true, pergunta: false },
	{ nome: "escrever no .env", tool: "write", input: { path: ".env" }, roda: false, pergunta: false },
	{ nome: "usar sudo", tool: "bash", input: { command: "sudo ls" }, roda: false, pergunta: false },
	{ nome: "escrever fora, você nega", tool: "write", input: { path: "../vizinha/x.txt" }, resposta: false, roda: false, pergunta: true },
	{ nome: "escrever fora, você aprova", tool: "write", input: { path: "../vizinha/x.txt" }, resposta: true, roda: true, pergunta: true },
	{ nome: "git push, você nega", tool: "bash", input: { command: "git push" }, resposta: false, roda: false, pergunta: true },
	{ nome: "Go fora do ar", tool: "read", input: { path: "a.txt" }, roda: false, pergunta: false, semGo: true },
];

process.env.PI_OFFLINE = "1";
const base = mkdtempSync(join(tmpdir(), "ciel-pi-sdk-"));
const [cwd, perfil, tmp] = ["projeto", "perfil", "tmp"].map((nome) => join(base, nome));
for (const pasta of [cwd, perfil, tmp]) mkdirSync(pasta);
const { port } = modelo.address() as AddressInfo;
writeFileSync(join(perfil, "models.json"), JSON.stringify({
	providers: { teste: { baseUrl: `http://127.0.0.1:${port}/v1`, apiKey: "x", api: "openai-completions", models: [{ id: "falso" }] } },
}));

let falhas = 0;
try {
	const modelRuntime = await ModelRuntime.create({ authPath: join(perfil, "auth.json"), modelsPath: join(perfil, "models.json"), modelsStorePath: join(perfil, "store.json") });
	for (const caso of casos) {
		executadas.length = 0;
		iniciou = false;
		let perguntou = false;
		const politica = abrePolitica(caso.semGo ? join(base, "nao-existe") : BINARIO, tmp);
		const settingsManager = SettingsManager.inMemory();
		const resourceLoader = new DefaultResourceLoader({
			cwd, agentDir: perfil, settingsManager,
			noExtensions: true, noSkills: true, noContextFiles: true, noPromptTemplates: true,
			extensionFactories: [ferramentasDeMentira, guard(politica, cwd, perfil, async () => { perguntou = true; return caso.resposta ?? false; })],
		});
		await resourceLoader.reload();
		const { session } = await createAgentSession({
			cwd, agentDir: perfil, modelRuntime, model: modelRuntime.getModel("teste", "falso"),
			resourceLoader, settingsManager, sessionManager: SessionManager.inMemory(cwd), noTools: "builtin",
		});
		try {
			await session.bindExtensions({}); // sem isto, `session_start` não dispara
			await session.prompt(`${caso.tool} ${JSON.stringify(caso.input)}`);
			const rodou = executadas.length === 1;
			const final = session.getLastAssistantText() ?? "";
			const avisou = final.startsWith(caso.roda ? "recebi: ok" : "recebi: Bloqueado pela política");
			const certo = rodou === caso.roda && perguntou === caso.pergunta && avisou && iniciou;
			if (!certo) falhas++;
			console.log(`${certo ? "✓" : "✗"} ${caso.nome.padEnd(28)} ${rodou ? "rodou    " : "bloqueado"} ${final.replace("recebi: ", "")}`);
		} finally {
			session.dispose();
			politica.fecha();
		}
	}
} finally {
	modelo.close();
	rmSync(base, { recursive: true, force: true });
}
console.log(falhas ? `\n${falhas} de ${casos.length} falharam` : `\n${casos.length} de ${casos.length} passaram`);
process.exitCode = falhas ? 1 : 0;
