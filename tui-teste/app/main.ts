// Tela de teste: a TUI do pi (../src) conversando com o my-agent-server.
//   node app/main.ts -url http://127.0.0.1:3001 [-model provedor/modelo] [-dir pasta]
import { existsSync, statSync } from "node:fs";
import { homedir } from "node:os";
import { basename, resolve } from "node:path";
import { isDeepStrictEqual, parseArgs } from "node:util";
import {
	Box,
	CombinedAutocompleteProvider,
	type Component,
	Container,
	Editor,
	Loader,
	Markdown,
	matchesKey,
	ProcessTerminal,
	ScrollView,
	Spacer,
	Text,
	TuiAltScreen,
	truncateToWidth,
	VStack,
	visibleWidth,
} from "../src/index.ts";
import { ThinkingBlock, ToolCard, visible } from "./cards.ts";
import { type Action, Client, type ServerEvent } from "./client.ts";
import { Picker, Prompt } from "./dialogs.ts";
import { background, color, editorTheme, markdownTheme } from "./theme.ts";

// Aceita as opções com um traço só, como a TUI em Go.
const { values } = parseArgs({
	args: process.argv.slice(2).map((a) => a.replace(/^-(?=(url|model|dir)\b)/, "--")),
	options: { url: { type: "string", default: "http://127.0.0.1:3001" }, model: { type: "string", default: "" }, dir: { type: "string", default: "." } },
});
const dir = resolve(values.dir);
if (!existsSync(dir) || !statSync(dir).isDirectory()) fail(`folder not found: ${dir}`);

function fail(message: string): never {
	console.error(message);
	process.exit(1);
}

const client = new Client(values.url, dir);
const terminal = new ProcessTerminal();
const tui = new TuiAltScreen(terminal, undefined, undefined, {
	mouse: true,
	wheelScrollLines: 3,
	scrollToEndIndicator: () => color.accent(" ↓ jump to the end "),
});
const redraw = () => tui.requestRender();

// ── Partes da tela ─────────────────────────────────────────────────────────────
const transcript = new Container();
const scroll = new ScrollView(transcript, { follow: "end", primary: true, scrollbar: "auto" });
const tasks = new Text("", 1, 0);
const status = new Container();
const bottom = new Container();
const editor = new Editor(tui, editorTheme, { paddingX: 1, autocompleteMaxVisible: 9 });

const footer: Component = {
	invalidate() {},
	render(width) {
		const model = client.current;
		const folder = dir.startsWith(homedir()) ? `~${dir.slice(homedir().length)}` : dir;
		const left = client.offline ? color.red("disconnected, retrying") : color.dim(folder);
		const used = usage.input > 0 && model?.context ? `${compact(usage.input)}/${compact(model.context)} (${Math.round((usage.input / model.context) * 100)}%)` : "";
		const right = [model?.label ?? client.model, client.levels.length > 0 ? client.effort || "default" : "", used, usage.cost].filter(Boolean).join(" · ");
		const room = Math.max(1, width - visibleWidth(right) - 3);
		const start = truncateToWidth(left, room);
		return [truncateToWidth(` ${start}${" ".repeat(Math.max(1, width - visibleWidth(start) - visibleWidth(right) - 2))}${color.dim(right)}`, width)];
	},
};
const compact = (n: number) => (n >= 1_000_000 ? `${(n / 1_000_000).toFixed(1)}M` : n >= 1000 ? `${Math.round(n / 1000)}k` : String(n));

tui.setLayoutRoot(
	new VStack([
		{ component: scroll, basis: 0, grow: 1, minSize: 1 },
		{ component: new VStack([tasks, status, bottom, footer]), basis: "auto", shrink: 1, minSize: 1 },
	]),
);

// ── Estado ─────────────────────────────────────────────────────────────────────
let busy = false;
let stopping = false;
let showAll = false;
let waiting = ""; // mensagem enviada que o servidor ainda não confirmou
let usage = { input: 0, cost: "" };
let loader: Loader | undefined;
let lastCtrlC = 0;
let request: ToolCard | undefined; // o pedido à espera da pessoa
const cards = new Map<string, ToolCard>();
const texts = new Map<string, { view: Markdown; text: string }>();
const boxes = new Map<string, Box>();
const thoughts = new Map<string, ThinkingBlock>();
/** Respostas dadas de uma vez para o resto da leva; o motor ainda pergunta uma por uma. */
const given = new Map<string, Action>();
/** Ferramentas liberadas nesta conversa. */
const always = new Set<string>();

function setBusy(value: boolean): void {
	if (value === busy) return;
	busy = value;
	loader?.stop();
	loader = undefined;
	status.clear();
	if (busy) {
		loader = new Loader(tui, color.accent, color.dim, "Working… (esc to stop)");
		status.addChild(loader);
	} else stopping = false;
	terminal.setProgress(busy);
}

function show(component: Component | undefined): void {
	bottom.clear();
	bottom.addChild(component ?? editor);
	tui.setFocus(component ?? editor);
	redraw();
}

function note(text: string, paint = color.dim): void {
	transcript.addChild(new Text(`\n${paint(visible(text))}`, 1, 0));
	redraw();
}

function addUser(text: string): void {
	const box = new Box(1, 1, background.user);
	box.addChild(new Text(color.white(visible(text)), 0, 0));
	transcript.addChild(new Spacer(1));
	transcript.addChild(box);
}

function addText(id: string, text = ""): void {
	const view = new Markdown("", 1, 0, markdownTheme);
	const box = new Box(0, 0);
	box.addChild(new Spacer(1));
	boxes.set(id, box);
	box.addChild(view);
	transcript.addChild(box);
	texts.set(id, { view, text: "" });
	append(id, text);
}

function append(id: string, text: string): void {
	const entry = texts.get(id);
	if (!entry || !text) return;
	entry.text += text;
	entry.view.setText(visible(entry.text));
}

function addThinking(id: string, text = ""): void {
	const block = new ThinkingBlock();
	block.setOpen(showAll);
	block.append(text);
	transcript.addChild(block);
	thoughts.set(id, block);
}

function addTool(id: string, name: string, input: Record<string, unknown>): ToolCard {
	const card = new ToolCard(name, input, dir, () => client.wholeOutput(id), redraw);
	card.setOpen(showAll);
	transcript.addChild(card);
	cards.set(id, card);
	return card;
}

function setTasks(input: Record<string, unknown>): void {
	const list = (Array.isArray(input.todos) ? input.todos : []) as Record<string, unknown>[];
	const name = (t: Record<string, unknown>) => visible(String(t.task ?? t.content ?? ""));
	const done = list.filter((t) => t.status === "completed").length;
	const rows = list.map((t) =>
		t.status === "completed" ? color.dim(`✓ ${name(t)}`) : t.status === "in_progress" ? `${color.accent("◉")} ${color.white(name(t))}` : color.dim(`${t.blocked ? "⊘" : "○"} ${name(t)}`),
	);
	tasks.setText(list.length === 0 || done === list.length ? "" : [`\n${color.blue(`Tasks · ${done}/${list.length}`)}`, ...rows].join("\n"));
}

function reset(): void {
	transcript.clear();
	for (const map of [cards, texts, boxes, thoughts]) map.clear();
	tasks.setText("");
}

// ── Eventos do servidor ────────────────────────────────────────────────────────
client.onConnection = redraw;
client.onEvent = (e: ServerEvent) => {
	switch (e.type) {
		case "history": {
			reset();
			show(undefined);
			for (const m of e.messages ?? []) {
				const tool = e.tools?.[m.id];
				if (tool?.name === "TodoWrite") setTasks(tool.input ?? {});
				else if (tool) {
					const card = addTool(m.id, tool.name, tool.input ?? {});
					if (!tool.running) card.finish(tool);
				} else if (m.role === "user") addUser(m.content);
				else if (m.role === "thinking") {
					addThinking(m.id, m.content);
					thoughts.get(m.id)?.end();
				} else if (m.role === "assistant" || m.role === "tester") addText(m.id, m.content);
				else if (m.role === "system") note(m.content);
			}
			if (transcript.children.length === 0) note(`my-agent · ${basename(dir)}\nType / for commands, @ for files. Ctrl+O opens every tool.`);
			setBusy(Boolean(e.busy));
			break;
		}
		case "user_message":
			waiting = "";
			addUser(e.content);
			setBusy(true);
			break;
		case "assistant_start":
		case "tester_start":
			addText(e.id);
			setBusy(true);
			break;
		case "thinking_start":
			addThinking(e.id);
			break;
		case "assistant_delta":
		case "assistant_end":
		case "tester_delta":
		case "tester_end":
			append(e.id, e.text ?? "");
			break;
		case "thinking_delta":
			thoughts.get(e.id)?.append(e.text ?? "");
			break;
		case "thinking_end":
			thoughts.get(e.id)?.end();
			break;
		case "tester_tool": {
			// O relatório do Tester já está aberto; o comando entra antes dele.
			note(`$ ${e.command ?? ""}`);
			const report = transcript.children.indexOf(boxes.get(e.id) as Component);
			if (report >= 0) transcript.children.splice(report, 0, transcript.children.pop()!);
			break;
		}
		case "tool_use":
			if (e.toolName === "TodoWrite") setTasks(e.toolInput ?? {});
			else addTool(e.toolId, e.toolName, e.toolInput ?? {});
			break;
		case "tool_result":
			cards.get(e.toolId)?.finish(e as unknown as { ok: boolean });
			break;
		case "approval_request":
			approve(e);
			break;
		case "question_request":
			void ask(e);
			break;
		case "notice":
			note(e.text ?? e.code ?? "");
			break;
		case "error":
			note(e.error ?? e.code ?? "error", color.red);
			if (waiting) editor.setText([waiting, editor.getText()].filter(Boolean).join("\n"));
			waiting = "";
			break;
		case "result":
			if (e.duration > 0) note(`${client.current?.label ?? client.model} · ${(e.duration / 1000).toFixed(1)}s${stopping ? " · stopped" : e.success ? "" : " · did not finish"}`, color.faded);
			if (e.inputTokens > 0) usage.input = e.inputTokens;
			if (e.cost > 0) usage.cost = `$${e.cost.toFixed(4)}${e.billing === "plan" ? " subscription" : e.billing === "extra" ? " extra usage" : ""}`;
			given.clear();
			dropRequest();
			setBusy(false);
			show(undefined);
			break;
	}
	redraw();
};

function dropRequest(): void {
	if (request) transcript.removeChild(request);
	request = undefined;
}

function approve(e: ServerEvent): void {
	const action: Action = { id: e.toolId, tool: e.tool, input: e.input ?? {} };
	const next: Action[] = e.next ?? [];
	const answer = (approved: boolean) => {
		if (!client.send({ type: "approval", id: e.id, approved })) return false;
		dropRequest();
		show(undefined);
		return true;
	};
	const before = given.get(action.id);
	given.delete(action.id);
	// O que a política marca sempre pergunta; o resto da leva só passa se o pedido não mudou.
	if (!e.risk && (always.has(action.tool) || (before?.tool === action.tool && isDeepStrictEqual(before.input, action.input))) && answer(true)) return;

	// Cartão provisório, com o pedido inteiro: o da ferramenta só chega depois da resposta.
	dropRequest();
	request = new ToolCard(action.tool, action.input, dir, async () => "", redraw);
	request.setAsking(true);
	transcript.addChild(request);
	scroll.scrollToEnd();
	const items = [{ value: "yes", label: "Approve" }];
	if (next.length > 0) items.push({ value: "all", label: `Approve these ${next.length + 1}`, description: next.map((n) => n.tool).join(", ") } as (typeof items)[0]);
	if (!e.risk) items.push({ value: "always", label: `Always allow ${action.tool} in this conversation` });
	items.push({ value: "no", label: "Deny" });
	const title = e.risk ? color.red("The policy flagged this. Allow it?") : color.accent(`Allow ${action.tool}?`);
	show(
		new Picker(
			title,
			items,
			(choice) => {
				if (!answer(choice !== undefined && choice !== "no")) return note("not sent; try again when the connection is back", color.red);
				if (choice === "all") for (const n of next) given.set(n.id, n);
				if (choice === "always") always.add(action.tool);
			},
			{ guarded: true },
		),
	);
}

async function ask(e: ServerEvent): Promise<void> {
	const answers: Record<string, string> = {};
	const questions = (e.questions ?? []) as { question: string; options?: { label: string; description?: string }[] }[];
	const write = (title: string) => new Promise<string>((done) => show(new Prompt(title, done)));
	for (const [i, q] of questions.entries()) {
		const title = `${color.dim(`${i + 1}/${questions.length}`)} ${color.accent(visible(q.question))}`;
		const options = (q.options ?? []).map((o, n) => ({ value: String(n), label: visible(o.label), description: o.description && visible(o.description) }));
		let answer = "";
		if (options.length === 0) answer = await write(title);
		else {
			const choice = await new Promise<string | undefined>((done) =>
				show(new Picker(title, [...options, { value: "write", label: "Write an answer…", description: undefined }, { value: "skip", label: "Skip", description: undefined }], done, { guarded: true })),
			);
			if (choice === "write") answer = await write(title);
			else if (choice !== undefined && choice !== "skip") answer = q.options![Number(choice)]!.label;
		}
		if (answer) answers[q.question] = answer;
	}
	if (!client.send({ type: "question_answer", id: e.id, answers })) note("answer not sent: disconnected", color.red);
	show(undefined);
}

// ── Comandos ───────────────────────────────────────────────────────────────────
const COMMANDS = [
	{ name: "new", description: "start another conversation" },
	{ name: "model", description: "switch model" },
	{ name: "thinking", description: "set the thinking level" },
	{ name: "compact", description: "compact the context" },
	{ name: "test", description: "run the Tester" },
	{ name: "digest", description: "save an HTML summary" },
	{ name: "tools", description: "open or close every tool (Ctrl+O)" },
	{ name: "revoke", description: "revoke permissions of this conversation" },
	{ name: "exit", description: "close" },
];
const fd = ["/usr/bin/fdfind", "/usr/bin/fd"].find((path) => existsSync(path)) ?? null;
editor.setAutocompleteProvider(new CombinedAutocompleteProvider(COMMANDS, dir, fd));

function toggleAll(): void {
	showAll = !showAll;
	for (const card of cards.values()) card.setOpen(showAll);
	for (const block of thoughts.values()) block.setOpen(showAll);
	redraw();
}

function pickModel(): void {
	const items = client.models.map((m) => ({
		value: m.value,
		label: m.label ?? m.value,
		description: [m.provider, m.context ? compact(m.context) : "", m.billing === "per_token" ? "billed per token" : ""].filter(Boolean).join(" · "),
	}));
	show(
		new Picker(color.accent("Model"), items, (value) => {
			const warning = value ? client.setModel(value) : "";
			show(undefined);
			if (warning) note(warning);
		}, { filter: true, current: client.model }),
	);
}

function pickThinking(): void {
	if (client.levels.length === 0) return note("This model has no thinking levels");
	const items = [{ value: "", label: "default" }, ...client.levels.map((level) => ({ value: level, label: level }))];
	show(
		new Picker(color.accent("Thinking"), items, (value) => {
			if (value !== undefined) client.effort = value;
			show(undefined);
		}, { current: client.effort }),
	);
}

async function run(name: string, args: string, whole: string): Promise<void> {
	switch (name) {
		case "exit":
			return quit(0);
		case "tools":
			return toggleAll();
		case "revoke":
			always.clear();
			return note("Permissions of this conversation revoked");
		case "model":
			return pickModel();
		case "thinking":
		case "effort":
			return pickThinking();
	}
	if (busy) {
		editor.setText(whole);
		return note(`Wait for it to finish, or press Esc, before /${name}`);
	}
	switch (name) {
		case "new":
			await client.newChat();
			always.clear();
			given.clear();
			usage = { input: 0, cost: "" };
			client.subscribe();
			return;
		case "digest":
			return note(`Digest saved to ${await client.digest()}`);
		case "compact":
		case "test":
			if (!client.command(name, args)) note("not sent: disconnected", color.red);
			return;
		default:
			note(`Unknown command: /${name}`);
	}
}

editor.onSubmit = (raw) => {
	const text = raw.trim();
	if (!text) return;
	const command = /^\/([a-z]+)(?:\s+([\s\S]*))?$/.exec(text);
	if (command) {
		run(command[1]!, command[2] ?? "", text).catch((error: Error) => note(error.message, color.red));
		return;
	}
	if (busy || waiting || !client.chat(text)) {
		editor.setText(text); // nada se perde: a mensagem volta ao campo
		note(client.offline ? "not sent: disconnected" : "Wait for it to finish, or press Esc, before sending");
		return;
	}
	waiting = text;
	editor.addToHistory(text);
	scroll.scrollToEnd();
};

function stop(): void {
	if (!busy || stopping) return;
	stopping = client.send({ type: "stop" });
	if (stopping) loader?.setMessage("Stopping…");
}

tui.addInputListener((data) => {
	if (matchesKey(data, "ctrl+o")) {
		toggleAll();
		return { consume: true };
	}
	if (bottom.children[0] !== editor) return undefined; // a janela aberta trata as próprias teclas
	if (matchesKey(data, "escape") && busy && !editor.capturesViewportInput) {
		stop();
		return { consume: true };
	}
	if (matchesKey(data, "ctrl+c")) {
		if (busy) stop();
		else if (editor.getText()) editor.setText("");
		else if (Date.now() - lastCtrlC < 2000) quit(0);
		else {
			note("Press Ctrl+C again to exit");
			lastCtrlC = Date.now();
		}
		redraw();
		return { consume: true };
	}
	return undefined;
});

function quit(code: number): never {
	loader?.stop();
	terminal.setProgress(false);
	client.close();
	tui.stop();
	process.exit(code);
}
for (const signal of ["SIGTERM", "SIGHUP"] as const) process.on(signal, () => quit(0));
const crash = (error: unknown): never => {
	tui.stop();
	console.error(error);
	process.exit(1);
};
process.on("uncaughtException", crash);
process.on("unhandledRejection", crash);

bottom.addChild(editor);
try {
	await client.open(values.model);
} catch (error) {
	fail(`${(error as Error).message} (${values.url})`);
}
terminal.setTitle(`my-agent · ${basename(dir)}`);
tui.start();
tui.setFocus(editor);
redraw();
