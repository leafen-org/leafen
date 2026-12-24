// What a canvas holds, as the editor knows it: a title line, then blocks —
// the same names and settings the server writes and reads
// (internal/messenger/canvasdoc), kept in one shared document.
import { Extension, mergeAttributes, Node, type Extensions, type NodeConfig } from "@tiptap/core";
import { TaskItem, TaskList } from "@tiptap/extension-list";
import { UniqueID } from "@tiptap/extension-unique-id";
import { Link } from "@tiptap/extension-link";
import { ReactNodeViewRenderer } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { ySyncPluginKey } from "y-prosemirror";

import { BookmarkCard, EmojiMark, FileCard, ImageBlock, Mention, ChannelMark, MessageCard, UserCard } from "./blocks";
import { newID } from "./blockIDs";
import { CodeCommands, CodeNames } from "./codeNames";
import { DateNode } from "./dates";
import { GivenMark, nameOf } from "./GivenMark";
import { PlaceholderBlock } from "./PlaceholderBlock";
import { OwnWay } from "./ownWay";
import { isRemote } from "./remote";
import { tableCells, tableResizing } from "./tableSides";
import { Variable } from "./variable";

// The blocks with an ID of their own: what a section's link and the Web
// API's edits name them by.
const SECTIONS = [
  "paragraph", "heading", "bulletList", "orderedList", "listItem", "taskList", "taskItem", "blockquote", "callout", "codeBlock",
  "horizontalRule", "table", "columns", "image", "file", "userCard", "message", "bookmark", "placeholder",
];

const Title = Node.create({
  name: "title",
  content: "inline*",
  marks: "",
  defining: true,
  isolating: true,
  addAttributes: () => ({ cover: { default: null } }),
  parseHTML: () => [{ tag: "h1[data-title]" }],
  renderHTML: ({ HTMLAttributes }) => ["h1", mergeAttributes(HTMLAttributes, { "data-title": "" }), 0],
  addKeyboardShortcuts() {
    return {
      // Enter in the title goes on to the first line under it.
      Enter: ({ editor }) => {
        const { $from } = editor.state.selection;
        if ($from.parent.type.name !== "title") return false;
        const after = $from.after();
        const next = editor.state.doc.nodeAt(after);
        if (next?.type.name === "paragraph" && next.content.size === 0) return editor.commands.setTextSelection(after + 1);
        return editor.chain().insertContentAt(after, { type: "paragraph" }).setTextSelection(after + 1).run();
      },
      // The title is always there: what is under it never joins into it.
      Backspace: ({ editor }) => {
        const { $from, empty } = editor.state.selection;
        return empty && $from.parentOffset === 0 && $from.parent.type.name === "title";
      },
    };
  },
});

const Canvas = Node.create({ name: "doc", topNode: true, content: "title block+" });

const Callout = Node.create({
  name: "callout",
  group: "block",
  content: "(paragraph | heading | codeBlock | bulletList | orderedList | taskList | bookmark)+",
  defining: true,
  parseHTML: () => [{ tag: "div[data-callout]" }],
  renderHTML: ({ HTMLAttributes }) => ["div", mergeAttributes(HTMLAttributes, { "data-callout": "" }), 0],
});

const Columns = Node.create({
  name: "columns",
  group: "block",
  content: "column{1,3}",
  isolating: true,
  parseHTML: () => [{ tag: "div[data-columns]" }],
  renderHTML: ({ HTMLAttributes }) => ["div", mergeAttributes(HTMLAttributes, { "data-columns": "" }), 0],
});
const Column = Node.create({
  name: "column",
  content: "(paragraph | heading | codeBlock | bulletList | orderedList | taskList | blockquote | callout | image | file | userCard | message | bookmark | placeholder | horizontalRule)+",
  isolating: true,
  parseHTML: () => [{ tag: "div[data-column]" }],
  renderHTML: ({ HTMLAttributes }) => ["div", mergeAttributes(HTMLAttributes, { "data-column": "" }), 0],
});

// Tables, as prosemirror-tables has them.
const cell = {
  content: "(paragraph | bulletList | orderedList | taskList | image | file | userCard | message)+",
  isolating: true,
  addAttributes: () => ({ colspan: { default: 1 }, rowspan: { default: 1 }, colwidth: { default: null } }),
} satisfies Partial<NodeConfig>;
const ROLES: Record<string, string> = { table: "table", tableRow: "row", tableHeader: "header_cell", tableCell: "cell" };
const TableRoles = Extension.create({
  name: "tableRoles",
  extendNodeSchema: (extension) => (ROLES[extension.name] ? { tableRole: ROLES[extension.name] } : {}),
  addProseMirrorPlugins() {
    return [...(this.editor.isEditable ? [tableResizing()] : []), tableCells()];
  },
});
const Table = Node.create({
  name: "table",
  group: "block",
  content: "tableRow+",
  isolating: true,
  parseHTML: () => [{ tag: "table" }],
  renderHTML: ({ HTMLAttributes }) => ["div", { class: "m-canvas-table" }, ["table", HTMLAttributes, ["tbody", 0]]],
});
const TableRow = Node.create({ name: "tableRow", content: "(tableHeader | tableCell)*", parseHTML: () => [{ tag: "tr" }], renderHTML: () => ["tr", 0] });
const TableHeader = Node.create({ ...cell, name: "tableHeader", parseHTML: () => [{ tag: "th" }], renderHTML: ({ HTMLAttributes }) => ["th", HTMLAttributes, 0] });
const TableCell = Node.create({ ...cell, name: "tableCell", parseHTML: () => [{ tag: "td" }], renderHTML: ({ HTMLAttributes }) => ["td", HTMLAttributes, 0] });

// What stands on its own as a card, and what stands in a line: each shown by
// a component of blocks.tsx, its settings its attributes.
function card(name: string, settings: Record<string, unknown>, view: Parameters<typeof ReactNodeViewRenderer>[0]) {
  return Node.create({
    name,
    group: "block",
    atom: true,
    draggable: true,
    addAttributes: () => Object.fromEntries(Object.entries(settings).map(([key, value]) => [key, { default: value }])),
    parseHTML: () => [{ tag: `div[data-canvas-${name.toLowerCase()}]` }],
    renderHTML: ({ HTMLAttributes }) => ["div", mergeAttributes(HTMLAttributes, { [`data-canvas-${name.toLowerCase()}`]: "" })],
    addNodeView: () => (props) => {
      // Its ID on the element, as any block has: where its comments and reactions stand, and a link to it leads.
      const named = { attrs: ({ node }: { node: { attrs: Record<string, unknown> } }) => ({ "data-id": String(node.attrs.id ?? "") }) };
      const drawn = ReactNodeViewRenderer(view, named)(props) as ReturnType<ReturnType<typeof ReactNodeViewRenderer>> & { stopEvent: (event: Event) => boolean };
      // A list stands in it to be worked with: its presses, keys and clipboard are its own, the canvas hears none of them.
      const stop = drawn.stopEvent.bind(drawn);
      drawn.stopEvent = (event) => (event.target instanceof Element && event.target.closest(".m-canvas-live") !== null) || stop(event);
      return drawn;
    },
  });
}
function inline(name: string, setting: string, view: Parameters<typeof ReactNodeViewRenderer>[0], words: (value: string) => string) {
  return Node.create({
    name,
    group: "inline",
    inline: true,
    atom: true,
    addAttributes: () => ({ [setting]: {
      default: "",
      parseHTML: (element: HTMLElement) => element.getAttribute(`data-${setting}`),
      renderHTML: (kept: Record<string, unknown>) => ({ [`data-${setting}`]: kept[setting] }),
    } }),
    parseHTML: () => [{ tag: `span[data-canvas-${name.toLowerCase()}]` }],
    renderHTML: ({ HTMLAttributes }) => ["span", mergeAttributes(HTMLAttributes, { [`data-canvas-${name.toLowerCase()}`]: "" })],
    renderText: ({ node }) => words(String(node.attrs[setting] ?? "")),
    addNodeView: () => ReactNodeViewRenderer(view, { as: "span" }),
  });
}

// Among those, one a person made there just now: not the document drawn
// whole as the editor opens (binding), nor this screen's own undo.
export const isOthers = (transaction: { getMeta: (key: typeof ySyncPluginKey) => unknown }): boolean => {
  const meta = transaction.getMeta(ySyncPluginKey) as { isChangeOrigin?: boolean; binding?: unknown; isUndoRedoOperation?: boolean } | undefined;
  return meta?.isChangeOrigin === true && !meta.binding && !meta.isUndoRedoOperation;
};

// The canvas's keys where the editor's own differ: ⇧⌘X strikethrough, ⇧⌘C
// inline code, ⇧⌘> block quote, ⌥⇧⌘C code block (its ⌘⇧S, ⌘E, ⌘⇧B and ⌘⌥C stay
// too).
const SlackKeys = Extension.create({
  name: "slackKeys",
  addKeyboardShortcuts() {
    const quote = () => this.editor.commands.toggleBlockquote();
    return {
      "Mod-Shift-x": () => this.editor.commands.toggleStrike(),
      "Mod-Shift-c": () => this.editor.commands.toggleCode(),
      "Mod-Shift->": quote,
      "Mod->": quote,
      "Mod-Shift-.": quote,
      "Mod-Alt-Shift-c": () => this.editor.commands.toggleCodeBlock(),
    };
  },
});

export function canvasExtensions(editable: boolean): Extensions {
  return [
    Canvas,
    Title,
    SlackKeys,
    CodeNames,
    CodeCommands,
    // The shared document undoes and keeps its own end; links are ours.
    StarterKit.configure({ document: false, undoRedo: false, trailingNode: false, link: false, heading: { levels: [1, 2, 3] } }),
    Link.extend({ addAttributes: () => ({ href: { default: null } }) }).configure({ openOnClick: false, autolink: true, protocols: ["http", "https", "mailto"] }),
    TaskList,
    // Its box is named by the line it stands before.
    TaskItem.configure({ nested: true, a11y: { checkboxLabel: (node) => node.textContent } }),
    Callout,
    Columns,
    Column,
    TableRoles,
    Table,
    TableRow,
    TableHeader,
    TableCell,
    card("image", { file: null, src: null, alt: null, width: null }, ImageBlock),
    card("file", { file: null }, FileCard),
    card("userCard", { user: null }, UserCard),
    card("message", { channel: null, ts: null }, MessageCard),
    card("bookmark", { url: null }, BookmarkCard),
    card("placeholder", { kind: null, title: null }, PlaceholderBlock),
    inline("mention", "user", Mention, (id) => `<@${id}>`),
    inline("channel", "channel", ChannelMark, (id) => `<#${id}>`),
    inline("emoji", "name", EmojiMark, (name) => `:${name}:`),
    inline("given", "file", GivenMark, nameOf),
    DateNode,
    Variable,
    OwnWay,
    UniqueID.configure({ types: SECTIONS, attributeName: "id", generateID: newID, updateDocument: editable, filterTransaction: (transaction) => !isRemote(transaction) }),
  ];
}
