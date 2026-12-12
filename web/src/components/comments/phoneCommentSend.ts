import { noteFieldLeft } from "@/components/editor/focusLeavingKeys";
import { phoneScreen } from "@/lib/screenKind";

/**
 * On a phone a comment sent by its button leaves its box, the keyboard going
 * down with the caret. On a desktop the box keeps
 * or takes back the caret. Call it once the send has begun, so an answer
 * that would give the caret back finds the box left (caretMayComeBack).
 */
export function leaveCommentBoxOnPhone(send: HTMLElement) {
  if (!phoneScreen()) return;
  noteFieldLeft();
  // The box's field, or the button itself where a press gives it the focus.
  const box = send.closest("[data-comment-reply-box], [data-comments-composer]");
  const active = document.activeElement;
  if (!box || !(active instanceof HTMLElement) || !box.contains(active)) return;
  window.getSelection()?.removeAllRanges();
  active.blur();
}

/**
 * On a phone a press on a comment box's send keeps the caret in the box until
 * the send has begun (leaveCommentBoxOnPhone takes it out then): a press that
 * took the focus from the field as the finger came down brought back the
 * page's floating foot (PhoneFoot.tsx) under that finger where no keyboard was
 * seen to stay up, and its new page took the press from the send (2026-12-02,
 * a phone browser without a keyboard reported: the reply unsent, the new page
 * menu open). A desktop's press goes on as before.
 */
export function keepCommentBoxOnPress(event: { preventDefault(): void }) {
  if (phoneScreen()) event.preventDefault();
}
