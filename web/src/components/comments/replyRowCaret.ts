import { focusOpenedField } from "@/components/editor/openedFieldCaret";
import { keepKeyboardUpInTap } from "@/lib/keyboardInTap";

/** How many frames a reply box drawn only once its thread is read is looked for, about a second. */
export const REPLY_BOX_FRAMES = 60;

/**
 * A thread's reply box a press opens — its "↩", the thread pressed or
 * reopened in "모든 토론" or in its own view, its card pressed open beside its
 * block — takes the caret at its end once it is drawn, and what is typed from
 * the press until then goes in there (focusOpenedField), whose
 * box is there at the press. The box is
 * the one in `within` — a thread's card, a margin card — the page left where
 * it is. Called in the press itself; gives what calls it off.
 * On a phone its keyboard comes with the caret at the first tap: an iPhone's
 * is kept up from the tap (keepKeyboardUpInTap) — focused a frame on, the box
 * took the caret with the keyboard down, a second tap needed.
 * A box drawn only once its thread is read is looked for each frame up to
 * `frames` frames, what is typed held all the while. With `orComment` a card
 * without a box, for one who may only read, gives its comment the focus.
 */
export function focusReplyBox(within: () => Element | null | undefined, { frames = 1, orComment = false }: { frames?: number; orComment?: boolean } = {}): () => void {
  const keyboard = keepKeyboardUpInTap();
  const stop = focusOpenedField(() => within()?.querySelector<HTMLElement>("[data-comment-reply-input]")
    ?? (orComment ? within()?.querySelector<HTMLElement>("article[data-comment-id][tabindex]") : null), { scroll: false, frames });
  // Let go once the box has had its frame to take the focus (focusOpenedField looks one frame on).
  let frame = window.requestAnimationFrame(() => { frame = window.requestAnimationFrame(() => { frame = 0; keyboard(); }); });
  return () => {
    stop();
    if (frame) { window.cancelAnimationFrame(frame); frame = 0; keyboard(); }
  };
}
