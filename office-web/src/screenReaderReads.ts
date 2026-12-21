// What a screen reader is told of where the person is in a file (screenReader.tsx), read from each
// engine: the paragraph the caret is in and what a move of it passed over, the cell chosen and what
// it shows, the slide and the text being written on it. Each read is given the one before, and says
// only what changed; nothing is said of a paragraph being typed in, whose letters the keys say.
import type { Kind } from "./engine";
import { t } from "./i18n";
import type { Control } from "./menus/context/place";

/** What was read: what the region holds, a key for where it was, and what to say now (empty: nothing). */
export type Read = { holds: string; at: string; text: string; caret: number; selected: string; say: string };
export const nothingRead: Read = { holds: "", at: "", text: "", caret: 0, selected: "", say: "" };

/** At most this much is said at once: a long paragraph or selection is cut there. */
const longest = 600;
const cut = (text: string) => (text.length > longest ? `${text.slice(0, longest)}…` : text);
/** An object in a paragraph stands as one character the reader skips. */
const plain = (text: string) => text.replace(/￼/gu, "").trim();

/** What a caret moved over in the same text, or what is selected, or a new place's whole text. */
function saying(before: Read, now: Omit<Read, "say" | "holds">, blank: string): string {
  if (now.selected && now.selected !== before.selected) return t("reader.selected", { text: cut(plain(now.selected)) });
  if (now.at !== before.at) return cut(plain(now.text)) || blank;
  if (now.text !== before.text || now.caret === before.caret || now.selected) return "";
  const passed = [...now.text].slice(Math.min(now.caret, before.caret), Math.max(now.caret, before.caret)).join("");
  return passed.trim() ? cut(plain(passed)) || t("reader.object") : t("reader.space");
}

/** What the Hangul studio's frame tells of the paragraph the caret is in (studio-menus.js), and what is said of it. */
export function inHangul(now: Pick<Read, "at" | "text" | "caret" | "selected">, before: Read): Read {
  return { ...now, holds: plain(now.text), say: saying(before, now, t("reader.blankLine")) };
}

const encoder = new TextEncoder();
const decoder = new TextDecoder();
/** The characters before a byte offset of the word processor's, which counts UTF-8 bytes. */
const charsBefore = (text: string, bytes: number) => [...decoder.decode(encoder.encode(text).slice(0, bytes))].length;

type Spot = { story?: unknown; path: number[]; off: number };

async function inWord(control: Control, before: Read): Promise<Read> {
  const { focus, text: selected = "" } = (await control.execute("document.selection")) as { focus: Spot; text?: string };
  const { paragraph } = (await control.execute("document.paragraph", { path: focus.path, ...(focus.story ? { story: focus.story } : {}) })) as { paragraph: { text: string } };
  const now = { at: JSON.stringify([focus.story, focus.path]), text: paragraph.text, caret: charsBefore(paragraph.text, focus.off), selected };
  return { ...now, holds: plain(paragraph.text), say: saying(before, now, t("reader.blankLine")) };
}

async function inSheets(control: Control, before: Read): Promise<Read> {
  // A cell being typed in: its letters are the keys' to say.
  if (((await control.uiInspect().catch(() => null)) as { editor?: unknown } | null)?.editor) return { ...before, say: "" };
  const { activeSheet, sheets, selection } = (await control.execute("document.inspect")) as { activeSheet: number; sheets: { name: string }[]; selection: string };
  const { cell, text = "" } = (await control.execute("cell.get")) as { cell: string; text?: string };
  const sheet = sheets[activeSheet]?.name ?? "";
  const holds = `${cell} ${text || t("reader.blankCell")}`;
  const at = JSON.stringify([sheet, cell]);
  const chosen = selection && selection !== cell ? selection : "";
  const changed = at !== before.at || text !== before.text;
  const say = chosen && chosen !== before.selected ? t("reader.selected", { text: chosen })
    : changed ? `${sheet !== JSON.parse(before.at || "[]")[0] ? `${sheet}, ` : ""}${cut(holds)}` : "";
  return { holds, at, text, caret: 0, selected: chosen, say };
}

type SlideSelection = { slide: number; shapes: number[]; text: { anchor: [number, number]; caret: [number, number]; notes: boolean; shape: number } | null };

async function inSlides(control: Control, before: Read): Promise<Read> {
  const { selection, slides } = (await control.execute("document.inspect")) as { selection: SlideSelection; slides: { title: string; notes: string }[] };
  const slide = t("reader.slide", { n: selection.slide + 1, count: slides.length });
  const writing = selection.text;
  if (writing) {
    const paragraphs = writing.notes ? (slides[selection.slide]?.notes ?? "").split("\n")
      : ((await control.execute("text.get", { id: writing.shape })) as { paragraphs: { text: string }[] }).paragraphs.map((one) => one.text);
    const [p, c] = writing.caret;
    const text = paragraphs[p] ?? "";
    const [from, to] = [writing.anchor, writing.caret].map(([q, d]) => (q === p ? d : q < p ? 0 : [...text].length));
    const now = { at: JSON.stringify([selection.slide, writing.shape, writing.notes, p]), text, caret: c, selected: from === to ? "" : [...text].slice(Math.min(from, to), Math.max(from, to)).join("") };
    return { ...now, holds: text, say: saying(before, now, t("reader.blankLine")) };
  }
  const at = JSON.stringify([selection.slide, selection.shapes]);
  if (at === before.at) return { ...before, say: "" };
  const shapes = ((await control.execute("slide.inspect", { index: selection.slide })) as { shapes: { id: number; text?: string }[] }).shapes;
  const chosen = shapes.filter((shape) => selection.shapes.includes(shape.id));
  const words = (chosen.length ? chosen : shapes).map((shape) => shape.text?.trim() ?? "").filter(Boolean).join(". ");
  const holds = chosen.length ? words || t("reader.object") : [slide, slides[selection.slide]?.title, words].filter(Boolean).join(". ");
  const newSlide = JSON.parse(before.at || "[null]")[0] !== selection.slide;
  return { holds, at, text: "", caret: 0, selected: "", say: cut(newSlide && chosen.length ? `${slide}. ${holds}` : holds) };
}

export const reads: Record<Kind, (control: Control, before: Read) => Promise<Read>> = { docx: inWord, xlsx: inSheets, pptx: inSlides };
