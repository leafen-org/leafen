// The words comments and reactions are on, marked in a canvas: those chosen, or the whole
// line. They are found by what was quoted in the block it was quoted from, so nothing is
// written in the canvas for a comment.
import type { Node } from "@tiptap/pm/model";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Decoration, DecorationSet } from "@tiptap/pm/view";

/** Words commented on: the block's ID, what was quoted, and the thread ("" for one not started yet); reacted on, or on whose thread isn't open (at rest), only underlined. */
export type Said = { anchor: string; quote: string; talk: string; reacted?: boolean; rest?: boolean };

export const saidKey = new PluginKey<{ said: Said[]; marks: DecorationSet }>("canvas-said");

// Where a quote stands in a block; all of it, once its words have changed.
function placeOf(block: Node, at: number, quote: string): [number, number] {
  const from = at + 1;
  let words = "";
  const places: number[] = [];
  block.descendants((node, pos) => {
    if (node.isTextblock && words) (words += " "), places.push(from + pos);
    if (node.isText) for (let i = 0; i < node.text!.length; i++) (words += node.text![i]), places.push(from + pos + i);
    else if (node.isLeaf && node.isInline) return false;
    return true;
  });
  const found = quote ? words.indexOf(quote) : -1;
  return found < 0 ? [from, from + block.content.size] : [places[found]!, places[found + quote.length - 1]! + 1];
}

function marksOf(doc: Node, said: Said[]): DecorationSet {
  if (said.length === 0) return DecorationSet.empty;
  const marks: Decoration[] = [];
  doc.descendants((node, at) => {
    if (node.isInline) return false;
    const id = node.attrs.id as string | undefined;
    if (id) for (const one of said) if (one.anchor === id) {
      const [from, to] = placeOf(node, at, one.quote);
      if (to > from) marks.push(Decoration.inline(from, to, { class: one.reacted ? "m-canvas-reacted" : one.rest ? "m-canvas-said m-canvas-said-rest" : "m-canvas-said", "data-talk": one.talk }));
    }
    return true;
  });
  return DecorationSet.create(doc, marks);
}

export function talkWords() {
  return new Plugin<{ said: Said[]; marks: DecorationSet }>({
    key: saidKey,
    state: {
      init: () => ({ said: [], marks: DecorationSet.empty }),
      apply(transaction, now) {
        const said = (transaction.getMeta(saidKey) as Said[] | undefined) ?? now.said;
        return said === now.said && !transaction.docChanged ? now : { said, marks: marksOf(transaction.doc, said) };
      },
    },
    props: { decorations: (state) => saidKey.getState(state)?.marks },
  });
}
