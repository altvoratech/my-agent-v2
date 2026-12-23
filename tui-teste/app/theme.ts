import { getTerminalColorMode, type EditorTheme, type MarkdownTheme, parseColor, type SelectListTheme, styleText } from "../src/index.ts";

type Paint = (text: string) => string;
const mode = getTerminalColorMode();
const ink = (hex: string): Paint => {
	const fg = parseColor(hex);
	return (text) => styleText(text, { fg }, mode);
};
const fill = (hex: string): Paint => {
	const bg = parseColor(hex);
	return (text) => styleText(text, { bg }, mode);
};

// As mesmas cores da TUI em Go; os fundos dos cartões são os do pi.
export const color = {
	dim: ink("#7a7f94"),
	faded: ink("#4a4e5e"),
	accent: ink("#fbbf24"),
	green: ink("#86efac"),
	red: ink("#f87171"),
	blue: ink("#7dd3fc"),
	violet: ink("#c4b5fd"),
	white: ink("#d5d9e6"),
	bold: (text: string) => styleText(text, { bold: true }, mode),
	italic: (text: string) => styleText(text, { italic: true }, mode),
};

export const background = {
	user: fill("#22242e"),
	running: fill("#282832"),
	ok: fill("#22302a"),
	failed: fill("#3a2828"),
};

export const listTheme: SelectListTheme = {
	selectedPrefix: color.accent,
	selectedText: color.accent,
	description: color.dim,
	scrollInfo: color.dim,
	noMatch: color.dim,
};

export const editorTheme: EditorTheme = { borderColor: color.faded, selectList: listTheme };

export const markdownTheme: MarkdownTheme = {
	heading: (text) => color.bold(color.accent(text)),
	link: color.blue,
	linkUrl: color.dim,
	code: color.accent,
	codeBlock: color.green,
	codeBlockBorder: color.faded,
	quote: color.dim,
	quoteBorder: color.faded,
	hr: color.faded,
	listBullet: color.blue,
	bold: color.bold,
	italic: color.italic,
	strikethrough: (text) => styleText(text, { strikethrough: true }, mode),
	underline: (text) => styleText(text, { underline: true }, mode),
};
