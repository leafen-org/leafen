import i18next from "i18next";
import { writeRefusalText } from "@/lib/settingsErrors";
import { errorField } from "@/lib/errorField";
import { commentErrorCodes } from "@/commentWire.generated";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";

// commentReadGone holds for a read the server refused because the page is no
// longer the reader's: its screen turns to the card saying so, which a
// failure notice over it would contradict.
export function commentReadGone(error: unknown): boolean {
  const status = errorField(error, "status");
  return status === 403 || status === 404;
}

// commentChangeRefusal says in the reader's words why the server refused a
// change to a discussion: not allowed, the discussion changed meanwhile, or
// the comment or the discussion a reply is for deleted elsewhere since the
// screen read it — which its service reads the page's comments again for
// (commentService.ts), so nothing is left to try again.
// A sensitive term the organization keeps out says so and what to do; any
// other failure reads as the change not made, or the server not reached.
/** Whether a new comment was refused for its block not being on the page any more. */
export const commentBlockGone = (error: unknown) => errorField(error, "code") === commentErrorCodes.blockScope;

export function commentChangeRefusal(error: unknown): string {
  const status = errorField(error, "status");
  if (status === 403) return i18next.t("commentsPanel:errors.notAllowed");
  // The page or the database item sent to the trash, or locked, since: said as that, not as the discussion changing.
  const held = heldRefusalReason(error);
  if (held) return held;
  if (status === 409) return i18next.t("commentsPanel:errors.changed");
  if (errorField(error, "code") === commentErrorCodes.notFound) return i18next.t("commentsPanel:errors.gone");
  return writeRefusalText(error, i18next.t("commentsPanel:errors.failed"));
}
