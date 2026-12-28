import type * as Y from "yjs";
import { BLOCK_TEXT_ROOT_PREFIX, leavingBlockTexts } from "./blockTextEditing";

// Blocks the server copies onto the open page come with their words, which
// reach the page as a peer's typing does: the text history here has no step
// that wrote them. Taken back, a block whose words are still those it came
// with goes with them, and done again it comes with them. Read as a peer's,
// they kept the copies of lines on the page once a ⌘Z had taken away the
// database copied with them, and no further ⌘Z took them.

type Delta = ReturnType<Y.Text["toDelta"]>;
type CopiedWords = { plain: string; words: Delta; taken: boolean };
const copied = new WeakMap<Y.Doc, Map<string, CopiedWords>>();
const textOf = (document: Y.Doc, blockId: string) => document.getText(BLOCK_TEXT_ROOT_PREFIX + blockId);

/** The words blocks came with: those of the block each was copied from. */
export function noteServerCopiedWords(document: Y.Doc, copies: readonly { sourceId: string; copyId: string }[]) {
  const known = copied.get(document) ?? new Map<string, CopiedWords>();
  copied.set(document, known);
  for (const { sourceId, copyId } of copies) {
    const source = textOf(document, sourceId);
    if (source.length && !known.has(copyId)) known.set(copyId, { plain: source.toString(), words: source.toDelta() as Delta, taken: false });
  }
}

/** Whether a block's words are still those the server copied it with: nobody's typing. */
export function holdsServerCopiedWords(document: Y.Doc, blockId: string) {
  const known = copied.get(document)?.get(blockId);
  return known !== undefined && textOf(document, blockId).toString() === known.plain;
}

/**
 * The words follow their blocks through a step of the page's history: gone
 * with the blocks it took from the page, back in those it brought back. No
 * step of the text's history, whose steps are the person's typing.
 */
export function stepServerCopiedWords(document: Y.Doc, blocks: readonly { id: string }[]) {
  const known = copied.get(document);
  if (!known?.size) return;
  const onPage = new Set(blocks.map((block) => block.id));
  document.transact((transaction) => {
    transaction.meta.set(leavingBlockTexts, true);
    for (const [blockId, words] of known) {
      const text = textOf(document, blockId);
      if (onPage.has(blockId)) {
        if (words.taken && !text.length) text.applyDelta(words.words);
        words.taken = false;
      } else if (!words.taken && (!text.length || text.toString() === words.plain)) {
        // As they stand: the copy's own names in them.
        if (text.length) { words.words = text.toDelta() as Delta; text.delete(0, text.length); }
        words.taken = true;
      }
    }
  }, stepServerCopiedWords);
}
