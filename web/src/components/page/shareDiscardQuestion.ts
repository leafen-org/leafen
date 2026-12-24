import type { TFunction } from "i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";

/**
 * The question before an invite not yet sent goes: a chosen address's chip alone or with a
 * message, closed by Escape or by a press outside alike, asks, its "버리기"
 * solid red under light words over a plain "취소", 324 wide. True when the
 * invite is to go. The phone's invite screen asks it the same way.
 */
export function askDiscardInvite(t: TFunction): Promise<boolean> {
  return confirmAction({
    message: t("topBar:discardInviteTitle"), confirmLabel: t("topBar:discardInvite"), cancelLabel: t("topBar:keepInvite"),
    danger: "filled",
  });
}
