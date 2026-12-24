// What a canvas's menus put in, in their order: "/" on an empty line lists all
// of it in groups — the basics, media, the messenger's own —, the bottom bar's
// + what isn't on the bar itself.
import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";

import * as I from "../icons";
import type { Word } from "../words";
import { isCode } from "./codeNames";
import { freshDay } from "./dates";
import { PLACES, type PlaceKind } from "./placeholderKinds";

/** A line of an insert menu: what it puts in, or the lines of the menu beside it. */
export type Insert = { key: string; word: Word; Icon: typeof I.Thread; run: (editor: Editor) => void; more?: Insert[] };
/** What is asked for before it is put in: a window or a file to choose; a placeholder's title, where it takes one. */
export type Asks = Record<"canvas" | "video" | "audio" | "image" | "file" | "workflow" | "list" | "person", () => void> & { place: (kind: PlaceKind) => void };

/** An empty table, its first row a header. */
export function table(rows: number, columns: number) {
  const cell = (type: string) => ({ type, content: [{ type: "paragraph" }] });
  return {
    type: "table",
    content: Array.from({ length: rows }, (_, row) => ({ type: "tableRow", content: Array.from({ length: columns }, () => cell(row === 0 ? "tableHeader" : "tableCell")) })),
  };
}

export const columns = (count: number) => ({ type: "columns", content: Array.from({ length: count }, () => ({ type: "column", content: [{ type: "paragraph" }] })) });

/** The line at the caret made what is put in, or it put in under it, or under the block that is chosen. */
export function putBlock(editor: Editor, block: Record<string, unknown>) {
  const { $from } = editor.state.selection;
  const depth = $from.depth > 0 ? 1 : 0;
  const empty = $from.depth >= 1 && $from.node(1).type.name === "paragraph" && $from.node(1).content.size === 0;
  const at = depth ? (empty ? { from: $from.before(1), to: $from.after(1) } : $from.node(1).type.name === "title" ? $from.after(1) : $from.after(1)) : editor.state.selection.to;
  const start = typeof at === "number" ? at : at.from;
  // A line to go on in follows what isn't one itself; what holds lines of its
  // own (a table, columns) is written from its first on.
  editor.chain().focus().insertContentAt(at, [block, { type: "paragraph" }]).run();
  const made = editor.state.doc.nodeAt(start);
  if (made?.childCount) editor.commands.focus(TextSelection.near(editor.state.doc.resolve(start + 1)).from);
}

/** A placeholder made what it kept the place for, under its ID, so what was said of it stays; gone meanwhile, that goes in at the caret. */
export function fillPlace(editor: Editor, id: string, block: { type: string; attrs: Record<string, unknown> }) {
  let at = -1;
  let size = 0;
  if (id) editor.state.doc.descendants((node, pos) => {
    if (at < 0 && node.type.name === "placeholder" && node.attrs.id === id) (at = pos), (size = node.nodeSize);
    return at < 0;
  });
  if (at < 0) return putBlock(editor, block);
  editor.chain().focus().insertContentAt({ from: at, to: at + size }, { ...block, attrs: { ...block.attrs, id } }).run();
}

/** A canvas or a list there is already: on a line with words named where the caret is, else its card or its table. */
export function putGiven(editor: Editor, file: string) {
  const { parent } = editor.state.selection.$from;
  const words = parent.isTextblock && parent.content.size > 0 && parent.type.name !== "title" && !isCode(parent);
  if (words) editor.chain().focus().insertContent({ type: "given", attrs: { file } }).run();
  else putBlock(editor, { type: "file", attrs: { file } });
}

/** A card made its address, as words that open it, under its ID. */
export const asUrl = (editor: Editor, at: number, url: string) => asLine(editor, at, [{ type: "text", text: url, marks: [{ type: "link", attrs: { href: url } }] }]);

/** A canvas's card made its name in a line, under its ID. */
export const asChip = (editor: Editor, at: number, file: string) => asLine(editor, at, [{ type: "given", attrs: { file } }]);

function asLine(editor: Editor, at: number, words: Record<string, unknown>[]) {
  const card = editor.state.doc.nodeAt(at);
  if (!card) return;
  editor.chain().focus().insertContentAt({ from: at, to: at + card.nodeSize }, { type: "paragraph", attrs: { id: card.attrs.id }, content: words }).run();
}

/** A card put in a callout of its own, or the callout it is in taken from around what it holds. */
export function boxCard(editor: Editor, at: number) {
  const { doc, schema, tr } = editor.state;
  const node = doc.nodeAt(at);
  if (!node) return;
  const around = doc.resolve(at);
  if (around.parent.type.name === "callout") tr.replaceWith(around.before(), around.after(), around.parent.content);
  else tr.replaceWith(at, at + node.nodeSize, schema.nodes.callout!.create(null, node));
  editor.view.dispatch(tr);
}

// Today, its month open to pick another day and when to be reminded; the
// title takes none, so it goes on a line under everything.
function putDay(editor: Editor) {
  const words = [freshDay(), { type: "text", text: " " }];
  if (editor.state.selection.$from.parent.type.name === "title") editor.chain().focus().insertContentAt(editor.state.doc.content.size, { type: "paragraph", content: words }).run();
  else editor.chain().focus().insertContent(words).run();
}

const quote: Insert = { key: "quote", word: "blockQuote", Icon: I.Quote, run: (editor) => void editor.chain().focus().toggleBlockquote().run() };
const callout: Insert = { key: "callout", word: "blockCallout", Icon: I.Info, run: (editor) => void editor.chain().focus().toggleWrap("callout").run() };
const divider: Insert = { key: "divider", word: "blockDivider", Icon: I.Divider, run: (editor) => putBlock(editor, { type: "horizontalRule" }) };
const date: Insert = { key: "date", word: "blockDate", Icon: I.Calendar, run: putDay };

export type Group = { word: Word | ""; lines: Insert[] };

/** The menu "/" opens, by its groups. */
export function slashMenu(ask: Asks): Group[] {
  return [
    { word: "insertBasics", lines: [
      { key: "canvas", word: "canvas", Icon: I.Canvas, run: ask.canvas },
      { key: "checklist", word: "blockChecklist", Icon: I.Checklist, run: (editor) => void editor.chain().focus().toggleTaskList().run() },
      { key: "h1", word: "blockH1", Icon: I.HeadingOne, run: (editor) => void editor.chain().focus().setHeading({ level: 1 }).run() },
      { key: "h2", word: "blockH2", Icon: I.HeadingTwo, run: (editor) => void editor.chain().focus().setHeading({ level: 2 }).run() },
      { key: "h3", word: "blockH3", Icon: I.HeadingThree, run: (editor) => void editor.chain().focus().setHeading({ level: 3 }).run() },
      { key: "paragraph", word: "blockParagraph", Icon: I.Paragraph, run: (editor) => void editor.chain().focus().setParagraph().run() },
      { key: "table", word: "blockTable", Icon: I.ListTable, run: (editor) => putBlock(editor, table(3, 3)) },
      divider,
      { key: "bullet", word: "blockBullet", Icon: I.BulletList, run: (editor) => void editor.chain().focus().toggleBulletList().run() },
      { key: "ordered", word: "blockOrdered", Icon: I.OrderedList, run: (editor) => void editor.chain().focus().toggleOrderedList().run() },
      quote,
      callout,
      { key: "code", word: "blockCode", Icon: I.CodeBlock, run: (editor) => void editor.chain().focus().toggleCodeBlock().run() },
      date,
      { key: "reminder", word: "reminder", Icon: I.Clock, run: putDay },
    ] },
    { word: "media", lines: [
      { key: "video", word: "clip", Icon: I.Video, run: ask.video },
      { key: "audio", word: "audioClip", Icon: I.Mic, run: ask.audio },
      { key: "image", word: "image", Icon: I.Picture, run: ask.image },
      { key: "file", word: "fileWord", Icon: I.Files, run: ask.file },
    ] },
    { word: "insertOwn", lines: [
      { key: "workflow", word: "wfWorkflowWord", Icon: I.Play, run: ask.workflow },
      { key: "list", word: "listWord", Icon: I.ListTable, run: ask.list },
    ] },
  ];
}

/** The bottom bar's + menu, by its parts. */
export function barMenu(ask: Asks): Group[] {
  return [
    { word: "", lines: [
      { key: "video", word: "clip", Icon: I.Video, run: ask.video },
      { key: "audio", word: "audioClip", Icon: I.Mic, run: ask.audio },
    ] },
    { word: "", lines: [
      divider,
      { key: "placeholder", word: "placeholder", Icon: I.Placeholder, run: () => undefined, more: PLACES.map(({ kind, word, Icon }) => ({ key: kind, word, Icon, run: () => ask.place(kind) })) },
    ] },
    { word: "", lines: [
      date,
      { key: "person", word: "profile", Icon: I.Person, run: ask.person },
      { key: "workflow", word: "wfWorkflowWord", Icon: I.Play, run: ask.workflow },
      callout,
      quote,
      { key: "list", word: "listWord", Icon: I.ListTable, run: ask.list },
      { key: "canvas", word: "canvas", Icon: I.Canvas, run: ask.canvas },
      { key: "image", word: "image", Icon: I.Picture, run: ask.image },
      { key: "file", word: "fileWord", Icon: I.Files, run: ask.file },
    ] },
  ];
}
