// Fala com o my-agent-server por /api e /ws. Não sabe nada de terminal.

export interface Model {
	value: string;
	provider: string;
	id: string;
	label?: string;
	billing?: string;
	context?: number;
	thinking?: string[];
}

export interface Action {
	id: string;
	tool: string;
	input: Record<string, unknown>;
}

// biome-ignore lint/suspicious/noExplicitAny: o formato de cada evento depende do tipo
export type ServerEvent = { type: string; chatId?: string } & Record<string, any>;

const DEADLINE = 5000;

export class Client {
	models: Model[] = [];
	model = "";
	effort = "";
	chatId = "";
	offline = false;
	onEvent: (event: ServerEvent) => void = () => {};
	onConnection: () => void = () => {};
	private ws: WebSocket | undefined;
	private closed = false;
	private readonly base: string;
	readonly dir: string;

	constructor(base: string, dir: string) {
		this.base = base.replace(/\/$/, "");
		this.dir = dir;
	}

	async open(model: string): Promise<void> {
		this.models = ((await this.call("GET", "/api/models")) as { models: Model[] }).models ?? [];
		if (this.models.length === 0) throw new Error("no models available; sign in first: my-agent login openai-codex");
		if (model && !this.models.some((m) => m.value === model)) throw new Error(`model not found: ${model}`);
		// Sem pedido, o primeiro que não cobra por token.
		this.model = model || (this.models.find((m) => !m.billing) ?? this.models[0]!).value;
		await this.newChat();
		await this.connect();
	}

	get current(): Model | undefined {
		return this.models.find((m) => m.value === this.model);
	}

	/** Níveis de raciocínio que o modelo em uso aceita. */
	get levels(): string[] {
		const levels = this.current?.thinking ?? [];
		return levels.length === 1 && levels[0] === "off" ? [] : levels;
	}

	/** Troca o modelo; devolve um aviso se o nível de raciocínio não servir para ele. */
	setModel(value: string): string {
		this.model = value;
		if (!this.effort || this.levels.includes(this.effort)) return "";
		const lost = this.effort;
		this.effort = "";
		return `${this.current?.label ?? value} does not support ${lost} thinking; using the default`;
	}

	async newChat(): Promise<void> {
		this.chatId = ((await this.call("POST", "/api/chats")) as { id: string }).id;
	}

	subscribe(): void {
		this.send({ type: "subscribe" });
	}

	/** Devolve false se a mensagem não saiu. */
	send(message: Record<string, unknown>): boolean {
		if (this.ws?.readyState !== WebSocket.OPEN) return false;
		this.ws.send(JSON.stringify({ ...message, chatId: this.chatId }));
		return true;
	}

	chat(content: string): boolean {
		return this.send({ type: "chat", content, model: this.model, effort: this.effort, cwd: this.dir });
	}

	command(name: string, args: string): boolean {
		return this.send({ type: "command", name, args, model: this.model, cwd: this.dir });
	}

	async wholeOutput(toolId: string): Promise<string> {
		return ((await this.call("GET", `/api/tools/${encodeURIComponent(toolId)}`)) as { output: string }).output;
	}

	async digest(): Promise<string> {
		return ((await this.call("POST", `/api/chats/${this.chatId}/digest`)) as { file: string }).file;
	}

	close(): void {
		this.closed = true;
		this.ws?.close();
	}

	private connect(): Promise<void> {
		return new Promise((resolve, reject) => {
			const ws = new WebSocket(`${this.base.replace(/^http/, "ws")}/ws`);
			this.ws = ws;
			let opened = false;
			const timer = setTimeout(() => ws.close(), DEADLINE);
			ws.onopen = () => {
				opened = true;
				clearTimeout(timer);
				this.offline = false;
				this.onConnection();
				this.subscribe();
				resolve();
			};
			ws.onmessage = ({ data }) => {
				const event = JSON.parse(String(data)) as ServerEvent;
				if (!event.chatId || event.chatId === this.chatId) this.onEvent(event);
			};
			ws.onclose = () => {
				clearTimeout(timer);
				if (!opened) reject(new Error("could not connect to my-agent-server"));
				else if (!this.closed) {
					this.offline = true;
					this.onConnection();
					void this.reconnect();
				}
			};
		});
	}

	private async reconnect(): Promise<void> {
		for (let wait = 250; !this.closed; wait = Math.min(wait * 2, DEADLINE)) {
			await new Promise((r) => setTimeout(r, wait));
			try {
				return await this.connect();
			} catch {
				// a tela já mostra "disconnected"; tenta de novo
			}
		}
	}

	private async call(method: string, path: string): Promise<unknown> {
		const response = await fetch(this.base + path, {
			method,
			headers: { "Content-Type": "application/json" },
			body: method === "GET" ? undefined : "{}",
			signal: AbortSignal.timeout(DEADLINE),
		});
		if (!response.ok) throw new Error(`${method} ${path}: HTTP ${response.status}`);
		return response.json();
	}
}
