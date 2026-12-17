// What a canvas's insert menu puts in — by "/" on an empty line, the bottom
// bar's + and its own buttons — in Slack's order and words.
import type { Editor } from "@tiptap/core";
import { TextSelection } from "@tiptap/pm/state";

import * as I from "../icons";
import type { Word } from "../words";

export type Insert = { key: string; word: Word; group: "basics" | "media"; Icon: typeof I.Thread; run: (editor: Editor) => void };

const today = () => {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;
};

/** An empty table, its first row a header. */
export function table(rows: number, columns: number) {
  const cell = (type: string) => ({ type, content: [{ type: "paragraph" }] });
  return {
    type: "table",
    content: Array.from({ length: rows }, (_, row) => ({ type: "tableRow", content: Array.from({ length: columns }, () => cell(row === 0 ? "tableHeader" : "tableCell")) })),
  };
}

export const columns = (count: number) => ({ type: "columns", content: Array.from({ length: count }, () => ({ type: "column", content: [{ type: "paragraph" }] })) });

/** The line at the caret made what is put in, or it put in under it. */
export function putBlock(editor: Editor, block: Record<string, unknown>) {
  const { $from } = editor.state.selection;
  const depth = $from.depth > 0 ? 1 : 0;
  const empty = $from.depth >= 1 && $from.node(1).type.name === "paragraph" && $from.node(1).content.size === 0;
  const at = depth ? (empty ? { from: $from.before(1), to: $from.after(1) } : $from.node(1).type.name === "title" ? $from.after(1) : $from.after(1)) : editor.state.doc.content.size;
  const start = typeof at === "number" ? at : at.from;
  // A line to go on in follows what isn't one itself; what holds lines of its
  // own (a table, columns) is written from its first on.
  editor.chain().focus().insertContentAt(at, [block, { type: "paragraph" }]).run();
  const made = editor.state.doc.nodeAt(start);
  if (made?.childCount) editor.commands.focus(TextSelection.near(editor.state.doc.resolve(start + 1)).from);
}

export const INSERTS: Insert[] = [
  { key: "checklist", word: "blockChecklist", group: "basics", Icon: I.Checklist, run: (editor) => void editor.chain().focus().toggleTaskList().run() },
  { key: "h1", word: "blockH1", group: "basics", Icon: I.Formatting, run: (editor) => void editor.chain().focus().setHeading({ level: 1 }).run() },
  { key: "h2", word: "blockH2", group: "basics", Icon: I.Formatting, run: (editor) => void editor.chain().focus().setHeading({ level: 2 }).run() },
  { key: "h3", word: "blockH3", group: "basics", Icon: I.Formatting, run: (editor) => void editor.chain().focus().setHeading({ level: 3 }).run() },
  { key: "paragraph", word: "blockParagraph", group: "basics", Icon: I.Paragraph, run: (editor) => void editor.chain().focus().setParagraph().run() },
  { key: "table", word: "blockTable", group: "basics", Icon: I.ListTable, run: (editor) => putBlock(editor, table(3, 3)) },
  { key: "divider", word: "blockDivider", group: "basics", Icon: I.Divider, run: (editor) => putBlock(editor, { type: "horizontalRule" }) },
  { key: "bullet", word: "blockBullet", group: "basics", Icon: I.BulletList, run: (editor) => void editor.chain().focus().toggleBulletList().run() },
  { key: "ordered", word: "blockOrdered", group: "basics", Icon: I.OrderedList, run: (editor) => void editor.chain().focus().toggleOrderedList().run() },
  { key: "quote", word: "blockQuote", group: "basics", Icon: I.Quote, run: (editor) => void editor.chain().focus().toggleBlockquote().run() },
  { key: "callout", word: "blockCallout", group: "basics", Icon: I.Info, run: (editor) => void editor.chain().focus().toggleWrap("callout").run() },
  { key: "code", word: "blockCode", group: "basics", Icon: I.CodeBlock, run: (editor) => void editor.chain().focus().toggleCodeBlock().run() },
  { key: "columns", word: "blockColumns", group: "basics", Icon: I.Board, run: (editor) => putBlock(editor, columns(2)) },
  { key: "date", word: "blockDate", group: "basics", Icon: I.Calendar, run: (editor) => void editor.chain().focus().insertContent([{ type: "date", attrs: { date: today() } }, { type: "text", text: " " }]).run() },
];
