import type { RefObject } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import type { PendingSignOutPrompt } from "@/lib/productSignOut";
import { giveFocusBack } from "@/lib/focusGiveBack";
import { joinSentences } from "@/lib/sentenceGap";
import { thisWindowKey } from "@/lib/thisWindowWords";
import { useWindowBesideProduct } from "@/lib/windowsBesideProduct";

// The preserved sidebar's discard confirmation: sign-out waits here while
// this device still holds unsynced changes, or cannot tell whether it does,
// or the account has no way back in. The app's one confirmation card;
// cancelling goes back to the workspace button. The sign-out's own address
// (components/auth/SignOutPage.tsx) asks here too. It names the account it
// would sign out: several are signed in beside each other. Asked as a page
// starts — another account's, signed out of from here — it stays in front of
// any window opened after it, and what the page opens by itself waits for the
// answer (windowsBesideProduct.ts).
export function SidebarPendingSignOut({
  pending,
  account,
  besidePages = false,
  returnFocusRef,
}: {
  pending: PendingSignOutPrompt;
  account: string;
  /** Asked for an app beside the pages, whose menu names the account's settings otherwise (SignOutPage.tsx). */
  besidePages?: boolean;
  returnFocusRef: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation(["sidebar", "common"]);
  useWindowBesideProduct(true);
  const readFailed = pending.count === null;
  // Asked with nothing waiting: only the way back is the question.
  const nothingWaiting = pending.count === 0;
  // The way back in it says: none, as the server answered, or unread
  // (offline), said as a condition, not as a fact. The way in it names is
  // the window it is read in: this browser, or Leafen's own app (thisWindowWords.ts).
  const wayBack = pending.wayBack;
  const wayBackBody = wayBack === "none" ? t(besidePages
    ? thisWindowKey("sidebar:logOutNoEmailBodyService", "sidebar:logOutNoEmailBodyServiceApp")
    : thisWindowKey("sidebar:logOutNoEmailBody", "sidebar:logOutNoEmailBodyApp"))
    : wayBack === "unread" ? t(thisWindowKey("sidebar:logOutWayBackUnreadBody", "sidebar:logOutWayBackUnreadBodyApp")) : "";
  const dialog = (
    <ConfirmCard above danger={!nothingWaiting}
      message={nothingWaiting ? t("sidebar:logOutNoEmailTitle")
        : readFailed ? t("sidebar:pendingSignOutReadFailedTitle") : t("sidebar:pendingSignOutTitle")}
      detail={nothingWaiting ? wayBackBody || account
        : pending.count === null
          ? joinSentences([t("sidebar:pendingSignOutReadFailedDescription", { account }), wayBackBody])
          : joinSentences([t("sidebar:pendingSignOutCount", { count: pending.count, account }), t("sidebar:pendingSignOutDescription"), wayBackBody])}
      confirmLabel={nothingWaiting ? t("sidebar:logOut") : t("sidebar:pendingSignOutConfirm")} cancelLabel={t("common:actions.cancel")}
      markers={{ dialog: { "data-sidebar-pending-sign-out": "" } }}
      onAnswer={(answer) => {
        if (answer !== null) {
          pending.onDiscard();
          return;
        }
        pending.onCancel();
        giveFocusBack({ to: returnFocusRef.current });
      }} />
  );
  return typeof document === "undefined" ? dialog : createPortal(dialog, document.body);
}
