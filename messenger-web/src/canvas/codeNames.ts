// Code in a canvas that names people and channels or has links in it. A code
// block (codeBlock) holds words alone, and a screen that knows no more of
// code takes a block it can't hold out of the canvas for everyone: so code
// with anything else in it is kept as a paragraph said to be code — to such a
// screen a paragraph with all its names —, its lines parted by breaks as a
// paragraph's are. Both are drawn and written in alike. A code block is made
// one as the first name comes into it, letter for letter where it was, under
// its ID; it stays one when they go.
import { Extension, InputRule, type RawCommands } from "@tiptap/core";
import { DOMParser, Fragment, type Node, type Schema } from "@tiptap/pm/model";
import { Plugin, TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";

import { heardOf, keepTyped } from "./codeShared";
import { isRemote } from "./remote";

/** Whether a block is code that holds more than words. */
export const isNamedCode = (node: Node) => node.type.name === "paragraph" && node.attrs.code === true;
export const isCode = (node: Node) => node.type.name === "codeBlock" || isNamedCode(node);

/** The lines of words chosen, or the one the caret is in; a title is none. */
function linesIn(state: Pick<EditorState, "doc" | "selection">): { at: number; node: Node }[] {
  const lines: { at: number; node: Node }[] = [];
  for (const { $from, $to } of state.selection.ranges)
    state.doc.nodesBetween($from.pos, $to.pos, (node, at) => {
      if (!node.isTextblock) return true;
      if (node.type.name !== "title") lines.push({ at, node });
      return false;
    });
  return lines;
}

/** Whether what is chosen, or the line the caret is in, is code. */
export const inCode = (state: Pick<EditorState, "doc" | "selection">): boolean => {
  const lines = linesIn(state);
  return lines.length > 0 && lines.every(({ node }) => isCode(node));
};

/** Words as a line holds them, each end of a line a break. */
const lined = (schema: Schema, words: string): Node[] =>
  words.split("\n").flatMap((line, at) => [...(at ? [schema.nodes.hardBreak!.create()] : []), ...(line ? [schema.text(line)] : [])]);

// A link is the one format code keeps.
const bare = (node: Node) => node.mark(node.marks.filter((mark) => mark.type.name === "link"));

/** What a line holds as code has it: its words without their formats, but its links. */
function asCode(schema: Schema, content: Fragment): Node[] {
  const parts: Node[] = [];
  content.forEach((node) => parts.push(...(node.isText && node.text!.includes("\n") ? lined(schema, node.text!).map((one) => (one.isText ? one.mark(node.marks) : one)) : [node])));
  return parts.map(bare);
}

/** Its words where they are all it holds, each break a new line; null where it names or links anything. */
function wordsAlone(parts: Node[]): string | null {
  let words = "";
  for (const one of parts) {
    if (one.isText && one.marks.length === 0) words += one.text!;
    else if (one.type.name === "hardBreak") words += "\n";
    else return null;
  }
  return words;
}

// Puts a line in another's place, no longer and no shorter: what was chosen stays chosen.
function put(tr: Transaction, at: number, line: Node) {
  const { anchor, head } = tr.selection;
  tr.replaceWith(at, at + tr.doc.nodeAt(at)!.nodeSize, line);
  tr.setSelection(TextSelection.create(tr.doc, anchor, head));
}

const isText = (tr: Transaction) => tr.selection instanceof TextSelection;

/** The code block at a place made one that holds names too. */
export function holdNames(tr: Transaction, at: number, state: EditorState) {
  const node = tr.doc.nodeAt(at);
  if (node?.type.name !== "codeBlock") return;
  const { schema } = state;
  const { id, language } = node.attrs;
  put(tr, at, schema.nodes.paragraph!.create({ id, language, code: true, heard: heardOf(state, String(id ?? "")) }, lined(schema, node.textContent)));
}

function madeCode(tr: Transaction, at: number, language: string | null, id?: unknown) {
  const node = tr.doc.nodeAt(at)!;
  const { schema } = node.type;
  const parts = asCode(schema, node.content);
  const words = wordsAlone(parts);
  const named = { id: node.attrs.id ?? id, language };
  put(tr, at, words === null ? schema.nodes.paragraph!.create({ ...named, code: true }, parts) : schema.nodes.codeBlock!.create(named, words ? schema.text(words) : null));
}

const code: RawCommands["setCodeBlock"] = (attributes) => ({ tr, dispatch, commands }) => {
  if (!isText(tr)) return false;
  const lines = linesIn(tr);
  // A table's cell holds no code.
  if (lines.length === 0 || lines.some(({ at }) => tr.doc.resolve(at).parent.type.spec.tableRole)) return false;
  if (!dispatch) return true;
  // The first line of a list's item is no code: it comes out of the list.
  const { codeBlock } = tr.doc.type.schema.nodes;
  if (lines.some(({ at }) => { const { parent, index } = placed(tr, at); return !parent.canReplaceWith(index, index + 1, codeBlock!); })) commands.clearNodes();
  // Out of its list a line is made anew: its ID stays its own.
  const now = linesIn(tr);
  for (const [n, { at, node }] of [...now.entries()].reverse())
    if (!isCode(node)) madeCode(tr, at, (attributes?.language as string | undefined) ?? null, now.length === lines.length ? lines[n]!.node.attrs.id : null);
  return true;
};
const placed = (tr: Transaction, at: number) => ({ parent: tr.doc.resolve(at).parent, index: tr.doc.resolve(at).index() });

const plain: RawCommands["toggleCodeBlock"] = () => ({ tr, dispatch }) => {
  if (!isText(tr)) return false;
  if (!dispatch) return true;
  for (const { at, node } of linesIn(tr).reverse()) {
    const { paragraph } = node.type.schema.nodes;
    if (isCode(node)) put(tr, at, paragraph!.create({ id: node.attrs.id }, node.type.name === "codeBlock" ? lined(node.type.schema, node.textContent) : node.content));
  }
  return true;
};

/** The editor's commands of code, ours in the place of the code block's own: theirs come before. */
export const CodeCommands = Extension.create({
  name: "codeCommands",
  priority: 50,
  addCommands: () => ({
    setCodeBlock: code,
    toggleCodeBlock: (attributes) => (given) => (inCode(given.tr) ? plain!() : code!(attributes))(given),
  }),
});

const FENCES = [/^```([a-z]+)?[\s\n]$/, /^~~~([a-z]+)?[\s\n]$/];
// Letters put in code make no link of an address.
const WORDS = "preventAutolink";

export const CodeNames = Extension.create({
  name: "codeNames",
  // Before the editor's own keys and rules: in code a line is written as it is.
  priority: 2000,
  addGlobalAttributes: () => [{
    types: ["paragraph"],
    attributes: {
      code: { default: null, parseHTML: (element) => (element.hasAttribute("data-code") ? true : null), renderHTML: (kept) => (kept.code ? { "data-code": "" } : {}) },
      language: { default: null, rendered: false },
      // How far each writer's letters went in the code block it was made of (codeShared.ts).
      heard: { default: null, rendered: false },
    },
  }],
  addInputRules: () =>
    FENCES.map((find) => new InputRule({
      find,
      handler: ({ state, range, match }) => {
        const $start = state.doc.resolve(range.from);
        if (!$start.node(-1).canReplaceWith($start.index(-1), $start.indexAfter(-1), state.schema.nodes.codeBlock!)) return null;
        state.tr.delete(range.from, range.to);
        madeCode(state.tr, $start.before(), match[1] ?? null);
      },
    })),
  addKeyboardShortcuts() {
    const here = () => {
      const { $from, $to, empty } = this.editor.state.selection;
      return isNamedCode($from.parent) && $from.sameParent($to) ? { $from, empty, end: $from.parentOffset === $from.parent.content.size } : null;
    };
    const after = (tr: Transaction, at: number) => {
      const line = tr.insert(at, tr.doc.type.schema.nodes.paragraph!.create());
      this.editor.view.dispatch(line.setSelection(TextSelection.create(line.doc, at + 1)).scrollIntoView());
      return true;
    };
    return {
      // A new line of the code; after two empty ones at its end, out of it.
      Enter: () => {
        const at = here();
        if (!at) return false;
        const { tr, schema } = this.editor.state;
        const held = at.$from.parent;
        const breaks = held.childCount > 2 && [1, 2].every((back) => held.child(held.childCount - back).type.name === "hardBreak");
        if (at.empty && at.end && breaks) return after(tr.delete(at.$from.pos - 2, at.$from.pos), at.$from.after() - 2);
        this.editor.view.dispatch(tr.replaceSelectionWith(schema.nodes.hardBreak!.create(), false).setMeta(WORDS, true).scrollIntoView());
        return true;
      },
      "Mod-Enter": () => {
        const at = here();
        return at ? after(this.editor.state.tr, at.$from.after()) : false;
      },
      ArrowDown: () => {
        const at = here();
        return at?.empty && at.end && at.$from.after() === this.editor.state.doc.content.size ? after(this.editor.state.tr, at.$from.after()) : false;
      },
      Backspace: () => {
        const at = here();
        return at?.empty && at.$from.parent.content.size === 0 ? this.editor.commands.toggleCodeBlock() : false;
      },
    };
  },
  addProseMirrorPlugins: () => [
    new Plugin({
      // Whatever way something comes into it, code has no formats but links.
      appendTransaction(transactions, _before, now) {
        if (!transactions.some((one) => one.docChanged && !isRemote(one))) return null;
        const change = now.tr;
        const lines = now.selection.$from.depth === 0 ? [] : linesIn(now);
        for (const { at, node } of lines) {
          if (!isNamedCode(node)) continue;
          const parts = Fragment.from(asCode(now.schema, node.content));
          if (!parts.eq(node.content)) put(change, at, node.copy(parts));
        }
        return change.docChanged ? change : null;
      },
      props: {
        handleTextInput(view, from, _to, _words, usual) {
          if (!isNamedCode(view.state.doc.resolve(from).parent)) return false;
          view.dispatch(usual().setMeta(WORDS, true));
          return true;
        },
        // Pasted in code: names and links where they come of a canvas, else the words as they are.
        handlePaste(view, event) {
          const { $from, $to, from, to } = view.state.selection;
          if (!isCode($from.parent) || !$from.sameParent($to)) return false;
          const { schema } = view.state;
          // Read here: in a code block the editor reads what is pasted as words.
          const copied = event.clipboardData?.getData("text/html") ?? "";
          const page = copied.includes("data-pm-slice") ? new window.DOMParser().parseFromString(copied, "text/html").body : null;
          const held = page && inLines(DOMParser.fromSchema(schema).parseSlice(page, { preserveWhitespace: true }).content);
          if ($from.parent.type.name === "codeBlock" && (!held || wordsAlone(held) !== null)) return false;
          const parts = held ?? lined(schema, (event.clipboardData?.getData("text/plain") ?? "").replace(/\r\n?/g, "\n"));
          if (parts.length === 0) return false;
          const change = view.state.tr;
          holdNames(change, $from.before(), view.state);
          const size = parts.reduce((all, one) => all + one.nodeSize, 0);
          change.replaceWith(from, to, parts).setSelection(TextSelection.create(change.doc, from + size));
          view.dispatch(change.setMeta(WORDS, true).setMeta("paste", true).scrollIntoView());
          return true;
        },
      },
      view: keepTyped,
    }),
  ],
});

/** What was copied, line after line as code has it; null where a card or a picture is among it. */
function inLines(content: Fragment): Node[] | null {
  const parts: Node[] = [];
  let whole = true;
  let lines = 0;
  const line = (schema: Schema, held: Fragment) => {
    if (lines++) parts.push(schema.nodes.hardBreak!.create());
    parts.push(...asCode(schema, held));
  };
  if (content.firstChild?.isInline) return asCode(content.firstChild.type.schema, content);
  content.descendants((node) => {
    if (node.isTextblock) return line(node.type.schema, node.content), false;
    if (node.isLeaf) whole = false;
    return true;
  });
  return whole && lines > 0 ? parts : null;
}
