import { type Component, fuzzyFilter, Input, matchesKey, type SelectItem, SelectList, Text, type TuiMouseEvent, truncateToWidth } from "../src/index.ts";
import { color, listTheme } from "./theme.ts";

/** Logo que a janela aparece, uma tecla já a caminho não pode responder por acidente. */
const GRACE_MS = 500;

/** Título, filtro opcional e lista. Ocupa o lugar do campo de texto. */
export class Picker implements Component {
	/** Na aprovação, PgUp e PgDn continuam rolando a conversa, onde está o pedido inteiro. */
	readonly capturesViewportInput: boolean;
	private readonly title: Text;
	private readonly filter: Input | undefined;
	private readonly items: SelectItem[];
	private list: SelectList;
	private readonly rows: number;
	private readonly done: (value: string | undefined) => void;
	private readonly shown = Date.now();
	private readonly guarded: boolean;

	constructor(title: string, items: SelectItem[], done: (value: string | undefined) => void, options: { filter?: boolean; guarded?: boolean; current?: string; rows?: number } = {}) {
		this.title = new Text(title, 1, 0);
		this.items = items;
		this.done = done;
		this.rows = options.rows ?? 10;
		this.guarded = options.guarded ?? false;
		this.capturesViewportInput = !this.guarded;
		this.filter = options.filter ? new Input() : undefined;
		if (this.filter) this.filter.focused = true;
		this.list = this.build(items);
		this.list.setSelectedIndex(Math.max(0, items.findIndex((i) => i.value === options.current)));
	}

	private build(items: SelectItem[]): SelectList {
		const list = new SelectList(items, this.rows, listTheme, { maxPrimaryColumnWidth: 48 });
		list.onSelect = (item) => this.done(item.value);
		list.onCancel = () => this.done(undefined);
		return list;
	}

	private get locked(): boolean {
		return this.guarded && Date.now() - this.shown < GRACE_MS;
	}

	handleInput(data: string): void {
		if (this.locked) return;
		const navigation = ["up", "down", "pageUp", "pageDown", "enter", "escape", "ctrl+c"] as const;
		if (!this.filter || navigation.some((key) => matchesKey(data, key))) return this.list.handleInput(data);
		this.filter.handleInput(data);
		const query = this.filter.getValue();
		this.list = this.build(query ? fuzzyFilter(this.items, query, (i) => `${i.value} ${i.label}`) : this.items);
	}

	handleMouse(event: TuiMouseEvent) {
		if (this.locked) return undefined;
		const top = this.header(event.width).length;
		return event.y < top ? undefined : this.list.handleMouse({ ...event, y: event.y - top, height: event.height - top });
	}

	private header(width: number): string[] {
		return [color.accent("─".repeat(width)), ...this.title.render(width), ...(this.filter?.render(width) ?? [])];
	}

	render(width: number): string[] {
		return [...this.header(width), ...this.list.render(width)];
	}

	invalidate(): void {
		this.title.invalidate();
		this.list.invalidate();
	}
}

/** Resposta escrita a uma pergunta do modelo. */
export class Prompt implements Component {
	readonly capturesViewportInput = true;
	private readonly title: Text;
	private readonly input = new Input();
	private readonly shown = Date.now();

	constructor(title: string, done: (value: string) => void) {
		this.title = new Text(title, 1, 0);
		this.input.focused = true;
		this.input.onSubmit = (value) => done(value.trim());
		this.input.onEscape = () => done("");
	}

	handleInput(data: string): void {
		if (Date.now() - this.shown >= GRACE_MS) this.input.handleInput(data);
	}

	render(width: number): string[] {
		const hint = color.faded(truncateToWidth(" enter to send · esc to skip", width));
		return [color.accent("─".repeat(width)), ...this.title.render(width), ...this.input.render(width), hint];
	}

	invalidate(): void {
		this.title.invalidate();
	}
}
