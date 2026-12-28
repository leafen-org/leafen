import { requestEditorBlockSelection } from "@/components/editor/editorCommands";
import { openTogglesAroundBlock } from "@/components/editor/foldedBlocks";
import { viewsWaiting } from "@/components/editor/NativeEditorContent";
import { flashBlock } from "@/lib/blockFlash";
import type { NativeComment } from "@/lib/commentService";
import { motionSafeScrollBehavior } from "@/lib/motion";
import { pageScrollOf } from "@/lib/phoneLineInSight";
import { commentBlockElement } from "./commentBlockElement";
import { commentPropertyId } from "./commentModel";
import { openComments } from "./commentPanelEvents";
import { unfoldAround, whenBlockDrawn } from "./foldedDiscussions";
import { focusReplyBox } from "./replyRowCaret";

// A discussion opened from away from it — at its address (commentLinks.ts),
// from the bar's list or its line in the page's updates — opens where it
// stands: the closed toggles around its block open, its card opens beside its
// block or under it, and the page goes to the two of them.

const PLACE_WAIT_MS = 3_000;
// How long the page waits for the card to be drawn before it goes to the block without it.
const CARD_WAIT_MS = 600;
// How far a card brought into sight keeps from the ends of what shows of the page.
const CARD_EDGE = 8;
// Frames a card beside the text is looked for: its toggles open and its place is measured first.
const REPLY_FRAMES = 60;

export type DiscussionPlace = {
  blockId?: string | null;
  /** The database page's property it was left on. */
  propertyId?: string | null;
  /** The discussion whose card opens there; none where no card of its own does. */
  threadId?: string;
};

const seen = (element: HTMLElement | null) => (element && element.getClientRects().length > 0
  && getComputedStyle(element).visibility !== "hidden" ? element : null);

/** The discussion's own card open beside the text, once it has its place. */
function openMarginCard(threadId: string) {
  return seen(document.querySelector<HTMLElement>(`[data-margin-discussion="${CSS.escape(threadId)}"][data-open]`));
}

/** Where the discussion stands: its block, or its property's line. */
function placeElement({ blockId, propertyId }: DiscussionPlace) {
  return blockId ? commentBlockElement(blockId)
    : propertyId ? document.querySelector<HTMLElement>(`[data-row-property-id="${CSS.escape(propertyId)}"]`) : null;
}

/**
 * Opens the closed toggles a discussion's block sits in and waits until it is
 * drawn; false, at once, when it sits in none. A block a closed toggle's
 * lines hold isn't drawn: its toggles are the page's editor's
 * (foldedBlocks.ts).
 */
export function unfoldDiscussionBlock(blockId: string): false | Promise<true> {
  const block = commentBlockElement(blockId);
  if (!(block ? unfoldAround(block) : openTogglesAroundBlock(blockId))) return false;
  return new Promise((done) => whenBlockDrawn(blockId, () => done(true)));
}

/**
 * Scrolls the page to where a discussion stands: its block — its words, in a
 * block over half as tall as what shows of the page — in the middle, and its
 * card beside the text whole, the page going on as far as the card needs
 * while the block stays in sight. On a touch screen the middle is of what the
 * discussion's half sheet leaves.
 */
function bringIntoSight(place: HTMLElement, threadId: string | undefined) {
  const behavior = motionSafeScrollBehavior(), scroller = pageScrollOf(place);
  const view = scroller?.getBoundingClientRect();
  const words = threadId && view && place.getBoundingClientRect().height > view.height / 2
    ? seen(place.querySelector<HTMLElement>(`[data-comment-id~="${CSS.escape(threadId)}"]`)) : null;
  const stands = words ?? place;
  const sheet = document.querySelector<HTMLElement>("[data-touch-discussion-sheet]");
  const card = threadId ? openMarginCard(threadId)?.getBoundingClientRect() : undefined;
  if (scroller && view && (sheet || card)) {
    const over = sheet ? window.innerHeight - sheet.offsetHeight : view.bottom;
    // A phone's sheet covers the page whole: it goes to the block under it all the same.
    const foot = over - view.top > view.height / 4 ? Math.min(view.bottom, over) : view.bottom;
    const box = stands.getBoundingClientRect(), middle = (box.top + box.bottom - view.top - foot) / 2;
    const room = Math.min(box.top, card?.top ?? box.top) - view.top - CARD_EDGE;
    const by = Math.max(middle, Math.min(room, (card?.bottom ?? 0) + CARD_EDGE - foot));
    if (by !== middle || foot !== view.bottom) {
      scroller.scrollTo({ top: scroller.scrollTop + by, behavior });
      return;
    }
  }
  stands.scrollIntoView({ behavior, block: "center", inline: "nearest" });
}

/** Washes a block as chosen for a moment once the page has it in sight (lib/blockFlash.ts). */
function flashInSight(blockId: string) {
  let frames = 90;
  const look = () => {
    const box = commentBlockElement(blockId)?.getBoundingClientRect();
    if (box && box.bottom > 0 && box.top < window.innerHeight) flashBlock(blockId);
    else if (--frames > 0) window.requestAnimationFrame(look);
  };
  window.requestAnimationFrame(look);
}

/**
 * Brings where a discussion stands into sight, and its card with it
 * (bringIntoSight), once both are drawn. The block may be drawn after the
 * discussion opens; one drawn then inside closed toggles has them opened,
 * once (`unfolded`: opened again before they are drawn open, they would
 * close). `choose` leaves its block chosen. Gives what stops it.
 */
export function revealDiscussion(place: DiscussionPlace, { choose = false, unfolded = false }: { choose?: boolean; unfolded?: boolean } = {}) {
  const since = Date.now();
  let timer: ReturnType<typeof setTimeout> | undefined, drawnAt = 0, opened = unfolded;
  const later = (wait: number) => { timer = setTimeout(look, wait); };
  function look() {
    const element = placeElement(place);
    if (element?.getClientRects().length) {
      drawnAt ||= Date.now();
      // Its card, wherever it opens: beside the text, under the block or in a touch screen's sheet.
      const card = !place.threadId || openMarginCard(place.threadId) || seen(document.querySelector<HTMLElement>('[data-comments-mode="block-card"]'));
      if (!card && Date.now() - drawnAt < CARD_WAIT_MS) { later(16); return; }
      bringIntoSight(element, place.threadId);
      // A table row's discussion scrolls to its row's cells; the row is no block to choose.
      if (choose && place.blockId && !element.hasAttribute("data-table-cell")) requestEditorBlockSelection(place.blockId, false, element);
      return;
    }
    if (!opened && place.blockId) opened = element ? unfoldAround(element) > 0 : openTogglesAroundBlock(place.blockId);
    // A long toggle's lines are drawn a part a frame as it opens.
    if (Date.now() - since < PLACE_WAIT_MS || viewsWaiting()) later(100);
  }
  look();
  return () => clearTimeout(timer);
}

let stopLast: (() => void) | undefined;

/**
 * Goes to a discussion pressed in a list — the bar's "토론", a line of the
 * page's updates: where it stands comes into sight, its block lit for a
 * moment, and its card opens there whole with the caret in its reply field —
 * beside the text where the page has room, else under its block. One on a
 * property with no room beside its line, and one whose words or block were
 * taken out, open among all the page's discussions; the page's own opens
 * under its title. A resolved one has no card beside the text: its card opens
 * under its block.
 */
export function goToDiscussion(pageId: string, root: NativeComment) {
  stopLast?.();
  stopLast = undefined;
  const blockId = root.blockId || null, propertyId = blockId ? null : commentPropertyId(root.body) || null;
  const asked = { pageId, activeCommentId: root.id };
  if (root.originalGone) { openComments({ ...asked, all: true }); return; }
  if (!blockId && !propertyId) { openComments({ ...asked, blockId: null }); return; }
  const open = (unfolded: boolean) => {
    const beside = openComments({ ...asked, blockId, ...(root.resolved ? {} : { linkedThreadId: root.id }) });
    if (propertyId && !beside) { openComments({ ...asked, all: true }); return; }
    if (beside) focusReplyBox(() => openMarginCard(root.id), { frames: REPLY_FRAMES, orComment: true });
    stopLast = revealDiscussion({ blockId, propertyId, threadId: root.id }, { unfolded });
    if (blockId) flashInSight(blockId);
  };
  const unfolding = blockId ? unfoldDiscussionBlock(blockId) : false;
  if (unfolding) void unfolding.then(open); else open(false);
}
