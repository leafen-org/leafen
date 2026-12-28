import type { EditorState } from "@tiptap/pm/state";
import type { ContentGraph } from "@/contentGraph";
import { chosenDrawn, drawnOrder, walkable } from "./drawnBlockOrder";
import { projectedBlocks, type NativeProjectedBlock } from "./nativeTiptapBinding";
import { nativeTiptapTextFields } from "./nativeTiptapTextFields";

/**
 * The text fields chosen words run over: a line's, a caption's, a simple
 * table's cells. With `touching`, those the words only come up to as well,
 * as an empty line at their end.
 */
export function fieldsOfChosenWords({ doc, selection }: EditorState, touching = false) {
  const edge = touching ? 1 : 0;
  return nativeTiptapTextFields(projectedBlocks(doc)).filter(field => field.contentFrom < selection.to + edge
    && field.contentFrom + field.node.content.size > selection.from - edge);
}

/**
 * The blocks chosen for words that run from the line drawn at `from` to the
 * one drawn at `to` (occurrences, blockOccurrences): the lines, whatever
 * stands between them, a divider or a picture too, and the blocks around
 * them they run over whole. What is shown chosen is so what a key then
 * takes: the lines alone, without what holds them, left an empty table where
 * they were, and pasted a table's rows bare and a column list's lines without
 * their columns.
 *
 * A block with words of its own (`worded`: a toggle, a quote) is one of the
 * lines. One with none that holds others — a column list, a synced block or a
 * copy of one, a callout of blocks — is chosen when the words come into it or
 * go out of it and run over everything it shows; over a part of it, those
 * lines alone are, the rest staying in it. A tabs block shows one of its tabs at a time, so the words
 * can't be seen to leave one out: it is chosen whole as they come in or go
 * out. A table's rows stand in no choice without it: words over any of its
 * cells choose the table.
 */
export function blocksWordsRunOver(graph: ContentGraph, from: string, to: string, worded: ReadonlySet<string>, rootId: string | null, pageId: string) {
  const { shown: { order, places }, parents } = drawnOrder(graph, rootId, pageId);
  const start = places.get(from), end = places.get(to);
  if (start === undefined || end === undefined || start > end) return chosenDrawn([]);
  const around = (at: string) => {
    const holders = new Set<string>();
    for (let holder = parents.get(at); holder && !holders.has(holder); holder = parents.get(holder)) holders.add(holder);
    return holders;
  };
  const aroundEnd = around(to), aroundStart = [...around(from)];
  const stayedIn = new Set(aroundStart.filter(at => aroundEnd.has(at)));
  const first = Math.min(start, ...aroundStart.map(at => places.get(at) ?? start));
  // From the last block back, so that what a block holds is settled before it.
  const taken = new Set<string>(), holdsTaken = new Set<string>(), holdsLeft = new Set<string>();
  for (let index = order.length - 1; index >= first; index -= 1) {
    const { at, block, parent } = order[index]!;
    const holds = !worded.has(at) && (holdsTaken.has(at) || holdsLeft.has(at));
    const whole = block.type === "table" ? holdsTaken.has(at)
      : holds ? !stayedIn.has(at) && holdsTaken.has(at) && (block.type === "tab" || !holdsLeft.has(at))
        : index >= start && index <= end;
    if (whole) taken.add(at);
    if (parent !== null) (whole ? holdsTaken : holdsLeft).add(parent);
  }
  return chosenDrawn(order.slice(first).filter(entry => taken.has(entry.at) && walkable(entry)));
}

/**
 * The blocks chosen for the editor's chosen words (blocksWordsRunOver), each
 * with where it is drawn. A line in a closed toggle's or a button's content,
 * which isn't drawn, counts as the block that holds it.
 */
export function blocksOfChosenWords(state: EditorState, { graph, pageId }: { graph: ContentGraph; pageId: string }, rootId: string | null = null, touching = false) {
  const fields = fieldsOfChosenWords(state, touching);
  if (!fields.length) return chosenDrawn([]);
  const { places } = drawnOrder(graph, rootId, pageId).shown;
  const drawnAt = (line: NativeProjectedBlock) => {
    if (places.has(line.id)) return line.id;
    const byId = new Map(projectedBlocks(state.doc).map(block => [block.id, block]));
    let at: string | null = line.id;
    for (let steps = byId.size; at && !places.has(at) && steps > 0; steps -= 1) at = byId.get(at)?.projectionParentId ?? null;
    return at ?? line.id;
  };
  const worded = new Set(nativeTiptapTextFields(projectedBlocks(state.doc)).map(({ block }) => block.id));
  return blocksWordsRunOver(graph, drawnAt(fields[0]!.block), drawnAt(fields.at(-1)!.block), worded, rootId, pageId);
}
