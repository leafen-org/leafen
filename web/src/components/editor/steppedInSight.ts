import type { Doc } from "yjs";
import type { GraphOperation } from "@/contentGraphWire.generated";
import { afterNextPaint } from "@/lib/afterPress";
import { BLOCK_TEXT_ROOT_PREFIX } from "@/lib/blockTextEditing";
import { placeInScrollBox } from "@/lib/scrollBoxPlace";
import { scrollIntoViewNearest } from "@/lib/scrollIntoViewNearest";
import { CHOSEN_BLOCK_ROOM, chosenBlockDrawn } from "./chosenBlockShown";
import { keepCaretClear } from "./nativeTiptapCaretClear";

// What ⌘Z or ⌘⇧Z changes in a page is shown: a line typed in, scrolled away
// from and taken back from there — or after a press on something else of the
// page's, its star or its menu — lost its words out of sight, with nothing to
// say so.

/** The blocks a step changed and left in the page, by the texts it changed and what it published. */
export function steppedBlocks(document: Doc, texts: ReadonlySet<unknown>, published: readonly GraphOperation[]) {
  const ids = new Set<string>();
  for (const op of published) {
    if (op.kind === "upsertBlock") ids.add(op.block.id);
    else if (op.kind === "moveBlock") ids.add(op.move.blockId);
  }
  if (texts.size) for (const [name, text] of document.share) if (texts.has(text) && name.startsWith(BLOCK_TEXT_ROOT_PREFIX)) ids.add(name.slice(BLOCK_TEXT_ROOT_PREFIX.length));
  return [...ids];
}

/** The most of a step's blocks looked for: one of a whole page's shows by its first. */
const MOST_LOOKED_FOR = 200;
/** How much of a block tells that it is in sight: less than a line isn't read. */
const IN_SIGHT = 16;

/**
 * Shows, once the step is painted, a block it changed where none of them is in
 * sight: the caret's own, at the caret, if the step gave the caret back there,
 * or the first. A block of a closed toggle's isn't drawn, and nothing moves.
 */
export function showStepped(root: HTMLElement, changed: readonly string[], caret: boolean) {
  afterNextPaint(() => {
    let scroller = root.parentElement;
    while (scroller && !(scroller.scrollHeight > scroller.clientHeight && /(auto|scroll)/u.test(getComputedStyle(scroller).overflowY))) scroller = scroller.parentElement;
    if (!scroller) return;
    const box = scroller, held = caret ? caretBlock(root) : null;
    const inSight = (element: Element) => {
      const { top, bottom, height, boxHeight } = placeInScrollBox(element, box), least = Math.min(IN_SIGHT, height);
      return bottom >= least && top <= boxHeight - least;
    };
    if (held && (!changed.length || changed.includes(held.dataset.blockId!))) {
      // One taller than the window may stand in sight with its caret out of it.
      if (!inSight(held) || held.offsetHeight > box.clientHeight) keepCaretClear(root);
      if (inSight(held)) return;
    }
    const drawn = changed.slice(0, MOST_LOOKED_FOR).flatMap((id) => chosenBlockDrawn(root, id) ?? []);
    if (!drawn.length || drawn.some(inSight)) return;
    scrollIntoViewNearest(drawn.reduce((first, one) => one.compareDocumentPosition(first) & Node.DOCUMENT_POSITION_FOLLOWING ? one : first), CHOSEN_BLOCK_ROOM);
  });
}

function caretBlock(root: HTMLElement) {
  const node = root.ownerDocument.getSelection()?.anchorNode, at = node instanceof Element ? node : node?.parentElement;
  return at && root.contains(at) ? at.closest<HTMLElement>("[data-block-id]") : null;
}
