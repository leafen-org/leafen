import type { Node } from "@tiptap/pm/model";
import { TextSelection, type EditorState, type Transaction } from "@tiptap/pm/state";
import { ReplaceStep } from "@tiptap/pm/transform";
import { projectedBlocks, type NativeProjectedBlock } from "./nativeTiptapBinding";
import { nativeOffsetAt } from "./nativeTiptapInline";

/** Words of a line that stays, as its offsets count them. */
export type ChosenLineWords = { block: NativeProjectedBlock; start: number; end: number };

/** What words chosen from one line on into another take while suggesting. */
export type ChosenOverLines = {
  /** The blocks taken whole, by the page's ids, in its order. */
  whole: string[];
  /** The lines some of whose words are taken, or that were suggested in and stay for that. */
  parts: ChosenLineWords[];
  /** Those and the whole ones, in the page's order. */
  order: string[];
  /** What was chosen and can't be suggested away with the rest: an empty line suggested in, words in a table or a caption. */
  left: { suggested: boolean; inside: boolean };
};

/** Whether words are chosen over more than one line, which one line's suggestions don't take (nativeTiptapSuggestions). */
export function chosenOverLines(state: EditorState) {
  const { selection } = state;
  return selection instanceof TextSelection && !selection.$from.sameParent(selection.$to);
}

/** Whether a change only takes words or blocks out, putting no words in. */
export function takesWordsOut(transaction: Transaction) {
  return transaction.steps.length > 0 && transaction.steps.every(step => {
    if (!(step instanceof ReplaceStep) || step.from === step.to) return false;
    let words = false;
    step.slice.content.descendants(node => { words ||= node.isInline; return !words; });
    return !words;
  });
}

/** Whether a stretch of the document holds anything of its own: words, a block without words, or a whole line, empty too. */
function holds(doc: Node, from: number, to: number) {
  let found = false;
  if (from < to) doc.nodesBetween(from, to, (node, pos) => {
    if (found) return false;
    if (node.isText || node.isLeaf) found = Math.max(from, pos) < Math.min(to, pos + node.nodeSize);
    else if (node.isTextblock) found = pos >= from && pos + node.nodeSize <= to;
    return !found;
  });
  return found;
}

/**
 * What the words chosen take, as the keys that delete them read it: each
 * block they run over whole goes, with all inside it — a line from its first
 * word to its last, or a table, a divider or a picture they begin before —
 * and of the lines at their ends the chosen words alone. A line they only
 * come up to (its start, or the first one's end) is not among them. Typed
 * over (`typed`), the line they begin in stays for what is typed there. A
 * table's or a caption's words are not suggested away with the lines round
 * it: that is said (`left`).
 */
export function suggestedRemovalOver(state: EditorState, options: { suggestedIn(blockId: string): boolean; typed: boolean }): ChosenOverLines {
  const { doc, selection: { from, to } } = state;
  const chosen: ChosenOverLines = { whole: [], parts: [], order: [], left: { suggested: false, inside: false } };
  let taken = 0, first = true;
  for (const block of projectedBlocks(doc)) {
    const at = block.contentFrom - 2, end = at + block.container.nodeSize;
    if (at >= to) break;
    if (end <= from || at < taken) continue;
    const line = block.node.isTextblock && block.node.type.name !== "nativeCaption" ? block.node : null;
    const wordsEnd = block.contentFrom + (line?.content.size ?? 0);
    const begins = line ? from <= block.contentFrom : from <= at, ends = !holds(doc, to, end);
    if (line) {
      const typedHere = options.typed && first && from >= block.contentFrom;
      first = false;
      if (to <= block.contentFrom) break;
      const suggested = options.suggestedIn(block.nativeId);
      if (begins && ends && !typedHere && !suggested) {
        chosen.whole.push(block.nativeId); chosen.order.push(block.nativeId);
        taken = end;
        continue;
      }
      const start = Math.max(from, block.contentFrom), stop = Math.min(to, wordsEnd);
      if (start < stop) {
        chosen.parts.push({ block, start: nativeOffsetAt(line.content, start - block.contentFrom), end: nativeOffsetAt(line.content, stop - block.contentFrom) });
        chosen.order.push(block.nativeId);
      } else if (suggested && begins) chosen.left.suggested = true;
      continue;
    }
    // A row or a column is a piece of the block round it, which goes whole or not at all.
    const kind = block.container.attrs.kind, piece = kind === "table_row" || kind === "column";
    if (begins && ends && !piece) {
      chosen.whole.push(block.nativeId); chosen.order.push(block.nativeId);
      taken = end;
    } else if (kind !== "column" && holds(doc, Math.max(from, at), Math.min(to, end)) && ownWords(block)) {
      chosen.left.inside = true;
    }
  }
  return chosen;
}

/** The words chosen in each line they run over, for formatting, and whether some are in a table or a caption, whose are not among them. */
export function chosenWordsOver(state: EditorState) {
  const { doc, selection: { from, to } } = state, parts: ChosenLineWords[] = [];
  let inside = false;
  for (const block of projectedBlocks(doc)) {
    const at = block.contentFrom - 2, end = at + block.container.nodeSize;
    if (at >= to) break;
    if (end <= from) continue;
    if (!block.node.isTextblock || block.node.type.name === "nativeCaption") {
      inside ||= ownWords(block) && doc.textBetween(Math.max(from, at), Math.min(to, end)) !== "";
      continue;
    }
    const start = Math.max(from, block.contentFrom), stop = Math.min(to, block.contentFrom + block.node.content.size);
    if (start < stop) {
      parts.push({ block, start: nativeOffsetAt(block.node.content, start - block.contentFrom), end: nativeOffsetAt(block.node.content, stop - block.contentFrom) });
    }
  }
  return { parts, inside };
}

/** Whether a block's words are a caption's or a table's cells', no line of text. */
function ownWords(block: NativeProjectedBlock) {
  let own = false;
  block.container.forEach(node => { own ||= node.isTextblock || node.type.name === "nativeTableCells"; });
  return own;
}
