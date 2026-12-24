import i18next from "i18next";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { signOutAsks } from "@/lib/signOutWayBack";
import { thisWindowKey } from "@/lib/thisWindowWords";
import type { Session } from "@/types";

/**
 * Whether "로그아웃" under a first step goes on: at once, or, where the account
 * has no way back in without this window, once its person says so, as every
 * other sign-out asks (components/product/useProductSignOut.ts). An account an
 * invitation has just made has none yet, and an invitation for one person is
 * spent on it.
 */
export async function stepSignOutAgreed(session: Session): Promise<boolean> {
  const wayBack = await signOutAsks(session, session.user.email);
  if (!wayBack) return true;
  return confirmAction({
    message: i18next.t("sidebar:logOutNoEmailTitle"),
    detail: wayBack === "none" ? i18next.t("authGate:signOutOnlyWayBody")
      : i18next.t(thisWindowKey("sidebar:logOutWayBackUnreadBody", "sidebar:logOutWayBackUnreadBodyApp")),
    confirmLabel: i18next.t("sidebar:logOut"),
  });
}
