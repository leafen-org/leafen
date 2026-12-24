// A code block made one that holds names is another block in the shared
// document (codeNames.ts), made of the letters its maker's screen had. What
// somebody else was writing in it just then, or while their line was down,
// isn't among them, and goes with the block it was written in: so the block
// says how far each writer's letters went in (heard), and the screen they
// were written on puts those past it in the new one, where they stood, its
// caret where it was among them.
import type { Node } from "@tiptap/pm/model";
import { TextSelection, type EditorState } from "@tiptap/pm/state";
import type { EditorView } from "@tiptap/pm/view";
import { ySyncPluginKey } from "y-prosemirror";
import { ContentString, ContentType, isDeleted, XmlElement, XmlFragment, XmlText, type Doc, type Item, type Transaction } from "yjs";

export type Heard = Record<string, number>;
type Shared = { type: XmlFragment; doc: Doc };

const sharedOf = (state: EditorState): Shared | null => ((ySyncPluginKey.getState(state) as { binding?: Shared } | undefined)?.binding ?? null);

// What a shared type holds, deleted or not, in its order.
function* itemsOf(type: XmlFragment | XmlText): Generator<Item> {
  for (let item = type._start; item; item = item.right) yield item;
}
const elementOf = (item: Item) => (item.content instanceof ContentType && item.content.type instanceof XmlElement ? item.content.type : null);

/** The letters' items of a block, in their order. */
function* lettersOf(block: XmlElement): Generator<Item> {
  for (const held of itemsOf(block)) if (held.content instanceof ContentType && held.content.type instanceof XmlText) yield* itemsOf(held.content.type);
}

function blockOf(parent: XmlFragment, id: string): XmlElement | null {
  for (const one of parent.toArray()) {
    if (!(one instanceof XmlElement)) continue;
    if (one.getAttribute("id") === id) return one;
    const found = blockOf(one, id);
    if (found) return found;
  }
  return null;
}

/** How far each writer's letters go in a block as this screen has it. */
export function heardOf(state: EditorState, id: string): Heard | null {
  const shared = sharedOf(state);
  const block = id && shared ? blockOf(shared.type, id) : null;
  if (!block) return null;
  const heard: Heard = {};
  for (const { id: at, length } of lettersOf(block)) heard[at.client] = Math.max(heard[at.client] ?? 0, at.clock + length);
  return heard;
}

// A block made of a code block: the words it was made of, and this screen's that weren't among them.
type Made = { block: string; was: string; runs: { at: number; words: string }[] };

function madeIn(change: Transaction): Made[] {
  const all: Made[] = [];
  for (const parent of change.changed.keys()) {
    if (!(parent instanceof XmlFragment)) continue;
    const made = new Map<string, Heard>();
    const gone = new Map<string, XmlElement>();
    for (const item of itemsOf(parent)) {
      const block = elementOf(item);
      if (block && !item.deleted && item.id.clock >= (change.beforeState.get(item.id.client) ?? 0)) {
        const heard = block.getAttribute("heard") as unknown as Heard | undefined;
        if (heard) made.set(String(block.getAttribute("id")), heard);
      } else if (block?.nodeName === "codeBlock" && item.deleted && isDeleted(change.deleteSet, item.id)) {
        gone.set(String(block._map.get("id")?.content.getContent()[0]), block);
      }
    }
    for (const [id, heard] of made) {
      const block = gone.get(id);
      if (!block) continue;
      const runs: Made["runs"] = [];
      let was = "";
      for (const item of lettersOf(block)) {
        // Taken out before the block went, it was no part of it.
        if (!(item.content instanceof ContentString) || (item.deleted && !isDeleted(change.deleteSet, item.id))) continue;
        const { str } = item.content;
        const known = item.id.client === change.doc.clientID ? Math.max(0, Math.min(str.length, (heard[item.id.client] ?? 0) - item.id.clock)) : str.length;
        was += str.slice(0, known);
        const words = str.slice(known);
        const last = runs.at(-1);
        if (words && last?.at === was.length) last.words += words;
        else if (words) runs.push({ at: was.length, words });
      }
      all.push({ block: id, was, runs });
    }
  }
  return all;
}

/** Where a place in the words a block was made of is in what it holds now: by what is the same before it, else after it. */
function placeIn(was: string, now: string, at: number): number {
  let before = 0;
  while (before < Math.min(was.length, now.length) && was[before] === now[before]) before++;
  if (at <= before) return at;
  let after = 0;
  while (after < Math.min(was.length, now.length) - before && was[was.length - 1 - after] === now[now.length - 1 - after]) after++;
  return was.length - at <= after ? now.length - (was.length - at) : before;
}

/** A line's words as they read, what it names one sign each. */
const wordsIn = (line: Node) => line.textBetween(0, line.content.size, undefined, (leaf) => (leaf.type.name === "hardBreak" ? "\n" : "\ufffc"));

// Where the caret stood in a code block, and the words it had.
type Stood = { block: string; words: string; at: number } | null;

function putBack(view: EditorView, { block, was, runs }: Made, stood: Stood) {
  let at = -1;
  view.state.doc.descendants((node, pos) => {
    if (at < 0 && node.attrs.id === block) at = pos;
    return at < 0 && !node.isTextblock;
  });
  if (at < 0) return;
  const change = view.state.tr;
  const { schema } = view.state;
  const now = wordsIn(change.doc.nodeAt(at)!);
  // From the last, so the places before stay where they are.
  for (const run of [...runs].reverse())
    change.insert(at + 1 + placeIn(was, now, run.at), run.words.split("\n").flatMap((words, n) => [...(n ? [schema.nodes.hardBreak!.create()] : []), ...(words ? [schema.text(words)] : [])]));
  if (stood?.block === block && view.hasFocus())
    change.setSelection(TextSelection.create(change.doc, at + 1 + placeIn(stood.words, wordsIn(change.doc.nodeAt(at)!), stood.at)));
  if (change.docChanged || change.selectionSet) view.dispatch(change);
}

/** Puts back what this screen wrote in a code block as another made one of it that holds names. */
export function keepTyped(view: EditorView) {
  const doc = sharedOf(view.state)?.doc;
  let stood: Stood = null;
  const stand = () => {
    const { $from, empty } = view.state.selection;
    stood = empty && $from.parent.type.name === "codeBlock" ? { block: String($from.parent.attrs.id ?? ""), words: $from.parent.textContent, at: $from.parentOffset } : null;
  };
  stand();
  // The change comes to the editor before this hears of it: where the caret was is what it was before.
  let before: Stood = null;
  const begin = () => void (before = stood);
  const look = (change: Transaction) => {
    if (change.local) return;
    const made = madeIn(change), then = before;
    // Once the editor has taken the change in.
    if (made.length > 0) window.setTimeout(() => !view.isDestroyed && made.forEach((one) => putBack(view, one, then)));
  };
  doc?.on("beforeTransaction", begin);
  doc?.on("afterTransaction", look);
  return {
    update: stand,
    destroy: () => (doc?.off("beforeTransaction", begin), doc?.off("afterTransaction", look)),
  };
}
