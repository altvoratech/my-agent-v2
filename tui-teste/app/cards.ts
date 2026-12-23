import { Box, type Component, Container, Text, truncateToWidth, type TuiMouseEvent, type TuiMouseEventResult, wrapTextWithAnsi } from "../src/index.ts";
import { background, color } from "./theme.ts";

type Input = Record<string, unknown>;

/** Troca códigos de terminal por símbolos: a saída de uma ferramenta não pode comandar a tela. */
export function visible(text: string): string {
	return text
		.replace(/\r\n/g, "\n")
		.replace(/\t/g, "   ")
		.replace(/[\x00-\x09\x0b-\x1f]/g, (c) => String.fromCharCode(0x2400 + c.charCodeAt(0)))
		.replace(/[\x7f-\x9f\u202a-\u202e\u2066-\u2069]/g, "\ufffd");
}

const str = (input: Input, key: string): string => (typeof input[key] === "string" ? (input[key] as string) : "");
const lines = (text: string): string[] => (text === "" ? [] : visible(text).replace(/\n+$/, "").split("\n"));

const VERBS: Record<string, string> = { Bash: "$", MultiEdit: "Edit", Grep: "Search", Glob: "Find", LS: "List" };
/** Estas mostram só o título quando dão certo: o conteúdo interessa ao modelo, não à pessoa. */
const QUIET = new Set(["Read", "Grep", "Glob", "LS"]);

/** Título e corpo do que a ferramenta vai fazer. Nada é cortado aqui: a aprovação usa isto inteiro. */
export function describe(tool: string, input: Input, dir: string): { title: string; body: string[] } {
	const verb = VERBS[tool] ?? tool;
	const short = (text: string) => (text.startsWith(`${dir}/`) ? text.slice(dir.length + 1) : text);
	const path = short(str(input, "file_path") || str(input, "path"));
	const command = str(input, "command").trimEnd();
	const [first = "", ...rest] = lines(command);
	const title = tool === "Bash" ? first : [visible(str(input, "pattern")), visible(path)].filter(Boolean).join(" in ");
	let body: string[] = [];
	if (tool === "Bash") body = rest.map(color.white);
	else if (tool === "Write") body = lines(str(input, "content")).map((l) => color.green(`+ ${l}`));
	else if (tool === "Edit" || tool === "MultiEdit") {
		const edits = Array.isArray(input.edits) ? (input.edits as Input[]) : [input];
		for (const edit of edits) {
			body.push(...lines(str(edit, "old_string")).map((l) => color.red(`- ${l}`)));
			body.push(...lines(str(edit, "new_string")).map((l) => color.green(`+ ${l}`)));
		}
	} else if (!QUIET.has(tool)) body = lines(JSON.stringify(input, null, 2)).map(color.dim);
	return { title: `${color.bold(color.accent(verb))} ${color.white(title)}`, body };
}

const FOLDED_BASH = 5;
const FOLDED_OTHER = 10;

/** Cartão de uma ferramenta: prévia recolhida; clique ou Ctrl+O mostra tudo. */
export class ToolCard implements Component {
	readonly tool: string;
	private readonly dir: string;
	private readonly input: Input;
	private open = false;
	/** Enquanto a pessoa decide, o pedido fica todo à vista. */
	private asking = false;
	private state: "running" | "ok" | "failed" = "running";
	private output = "";
	private info = "";
	private cut = false;
	private loading = false;
	private readonly load: () => Promise<string>;
	private readonly redraw: () => void;
	private cache: { width: number; lines: string[] } | undefined;

	constructor(tool: string, input: Input, dir: string, load: () => Promise<string>, redraw: () => void) {
		this.tool = tool;
		this.input = input;
		this.dir = dir;
		this.load = load;
		this.redraw = redraw;
	}

	finish(result: { ok: boolean; output?: string; error?: string; denied?: string; ms?: number; lines?: number; more?: number; cut?: boolean }): void {
		this.state = result.ok ? "ok" : "failed";
		this.output = result.output || result.error || "";
		this.cut = result.cut ?? false;
		const parts: string[] = [];
		if (result.ok && QUIET.has(this.tool) && result.lines) {
			parts.push(result.more ? `${result.lines} of ${result.lines + result.more} lines` : `${result.lines} ${result.lines === 1 ? "line" : "lines"}`);
		}
		if ((result.ms ?? 0) >= 1000) parts.push(`${((result.ms ?? 0) / 1000).toFixed(1)}s`);
		if (!result.ok) parts.push(result.denied === "user" ? "denied" : result.denied === "policy" ? "blocked by policy" : "failed");
		this.info = parts.join(" · ");
		this.changed();
	}

	setAsking(asking: boolean): void {
		this.asking = asking;
		this.changed();
	}

	setOpen(open: boolean): void {
		this.open = open;
		this.changed();
		if (open && this.cut && !this.loading) void this.loadWhole();
	}

	private async loadWhole(): Promise<void> {
		this.loading = true;
		this.changed();
		try {
			this.output = await this.load();
			this.cut = false;
		} catch {
			// continua no trecho; o cartão diz que está incompleto e abrir de novo tenta outra vez
		}
		this.loading = false;
		this.changed();
	}

	private changed(): void {
		this.cache = undefined;
		this.redraw();
	}

	handleMouse(event: TuiMouseEvent): TuiMouseEventResult | undefined {
		if (event.type !== "click" || event.button !== "left") return undefined;
		this.setOpen(!this.open);
		return { handled: true };
	}

	invalidate(): void {
		this.cache = undefined;
	}

	render(width: number): string[] {
		if (this.cache?.width === width) return this.cache.lines;
		const { title, body } = describe(this.tool, this.input, this.dir);
		const inner = Math.max(1, width - 2);
		const wrap = (list: string[]) => list.flatMap((line) => wrapTextWithAnsi(line, inner));
		const all = this.open || this.asking;
		const head = `${title}${this.info ? color.dim(` · ${this.info}`) : ""}`;
		const out = all ? wrap([head]) : [truncateToWidth(head, inner)];
		out.push(...this.fold(wrap(body), all, false));

		const paint = this.state === "failed" ? color.red : color.dim;
		const result = wrap(lines(this.output).map(paint));
		if (this.state === "running") {
			if (!this.asking) out.push(color.faded("running…"));
		} else if (!all && this.state === "ok" && QUIET.has(this.tool)) {
			// só o título
		} else if (result.length > 0) {
			if (body.length > 0) out.push("");
			out.push(...this.fold(result, all, this.tool === "Bash"));
		} else if (this.tool === "Bash") out.push(color.faded("(no output)"));
		if (all && this.cut) out.push(color.accent(this.loading ? "loading the whole output…" : "this is only part of the output"));

		const box = new Box(1, 0, background[this.state]);
		for (const line of out) box.addChild(new Text(line, 0, 0));
		const rendered = ["", ...box.render(width)];
		this.cache = { width, lines: rendered };
		return rendered;
	}

	/** Bash mostra o fim, que é onde está o resultado; o resto mostra o começo. */
	private fold(list: string[], all: boolean, tail: boolean): string[] {
		const limit = this.tool === "Bash" ? FOLDED_BASH : FOLDED_OTHER;
		if (all || list.length <= limit) return list;
		const hint = color.faded(`… ${list.length - limit} ${tail ? "earlier" : "more"} lines (click or ctrl+o)`);
		return tail ? [hint, ...list.slice(-limit)] : [...list.slice(0, limit), hint];
	}
}

/** Raciocínio: uma linha quando termina; clique abre. */
export class ThinkingBlock extends Container {
	private text = "";
	private live = true;
	private open = false;

	append(text: string): void {
		this.text += text;
		this.rebuild();
	}

	end(): void {
		this.live = false;
		this.rebuild();
	}

	setOpen(open: boolean): void {
		this.open = open;
		this.rebuild();
	}

	override handleMouse(event: TuiMouseEvent) {
		if (event.type !== "click") return undefined;
		this.setOpen(!this.open);
		return { handled: true } as ReturnType<Container["handleMouse"]>;
	}

	private rebuild(): void {
		this.clear();
		const text = visible(this.text).trim();
		if (!text) return;
		if (this.live || this.open) this.addChild(new Text(`\n${color.dim(color.italic(text))}`, 1, 0));
		else {
			const first = text.split("\n")[0]!;
			this.addChild(new Text(`\n${color.faded(`▸ Thought · ${truncateToWidth(first, 60)}`)}`, 1, 0));
		}
	}
}
