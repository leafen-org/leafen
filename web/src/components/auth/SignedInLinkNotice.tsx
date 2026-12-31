import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { ConfirmCard } from "@/components/ConfirmActionDialog";
import { authErrorLine, sayAuthLine } from "@/lib/authErrorPresentation";
import { copyText } from "@/lib/copyText";
import { askInPlaceOfLink } from "@/lib/linkTakenOut";
import { useProductToast } from "@/lib/productToast";
import { serverUrl } from "@/lib/serverOrigin";
import {
  dropSignupInvitationFromAddress, guestLinkHeldText, guestLinkTakenOutPage, invitationEndedText, invitationServiceAwayText,
  invitedAddressSaid, nameInvitationTakenOutText,
} from "@/lib/signupInvitation";
import { thisWindowKey } from "@/lib/thisWindowWords";
import { useAfterTyping } from "@/lib/typingHold";
import { useWindowBesideProduct } from "@/lib/windowsBesideProduct";
import type { Session } from "@/types";
import { signInAddress } from "./commonSignIn";
import type { LinkLeftWhileSignedIn } from "./initialAuthEntry";
import { openTakenInvitation, takeSignupInvitation } from "./takeSignupInvitation";

/**
 * Someone else's invitation or device link opened in a browser signed in to
 * an account (initialAuthEntry.ts) — an invitation for an address the account
 * holds (or for any address, by an account holding none), or by the account's name, is taken instead (takeSignupInvitation.ts): it isn't used here, and the app says
 * whose link it is, which account this browser holds, and where to open it —
 * the invited person's device, or another browser — with the link to copy.
 * A browser holds one account a server, so it offers no second one here.
 * A guest invite link is any signed-in account's to take, so it shows here
 * only when it couldn't be taken: a guest link's card, saying why where the
 * server says, with nothing to copy (2026-11-23: it had the card of an
 * invitation that makes a new account). A service's own invitation goes on at
 * the service's place once taken; one it doesn't say waits or not, the
 * service away, is kept to open again. One whose address another account only
 * says is its own asks first: an account with no address may take it here,
 * once its person says that account isn't theirs. A guest invite link made
 * before this account's access was taken away shows no card: its page's own
 * screen says so, where access is asked for (PageNoAccess.tsx). In Leafen's own app the card says
 * the app stays signed in, not "this browser".
 */
export function SignedInLinkNotice({ session, link, onClose }: {
  session: Session;
  link: LinkLeftWhileSignedIn;
  onClose(): void;
}) {
  const { t } = useTranslation("authGate");
  const { notify } = useProductToast();
  // Whom an invitation is for, "" for none named, null when it can't be used.
  const [invited, setInvited] = useState<string | null | undefined>(link.kind === "invitation" ? undefined : "");
  // Why it can't be used, where the server says (a guest invite link used, ended or turned off).
  const [ended, setEnded] = useState("");
  // Nobody can use it any more: its card's head says so, not that it makes an account.
  const [over, setOver] = useState(false);
  // A service's place the invitation leads to, which its copied link names again.
  const [place, setPlace] = useState("");
  // Its address is one another account uses, which the person is asked about before it is taken here.
  const [used, setUsed] = useState(false);
  const [taking, setTaking] = useState(false);
  const closeCard = useRef(onClose);
  closeCard.current = onClose;
  // What the product opens by itself meanwhile, as the window asking someone
  // without a workspace to make one, waits for it, so it isn't hidden under it.
  useWindowBesideProduct(true);

  useEffect(() => {
    if (link.kind !== "invitation") return undefined;
    dropSignupInvitationFromAddress();
    let current = true;
    // One for an address this account holds is its own: taken, the app opens
    // again where it leads, with what it let the account into.
    // A guest invite link one of whose pages is held a while isn't taken, and says so (lib/signupInvitation.ts),
    // nor one whose service doesn't answer.
    let held = "", said = false, takenOutOf = "", outText = "";
    void takeSignupInvitation(session, link.token, (caught) => {
      held = guestLinkHeldText(caught, t) || invitationServiceAwayText(caught, t);
      takenOutOf = guestLinkTakenOutPage(caught);
      outText = nameInvitationTakenOutText(caught, t);
      said = invitedAddressSaid(caught);
    }).then((taken) => {
      if (!current) return;
      setUsed(said);
      if (taken) {
        openTakenInvitation(taken);
        return;
      }
      if (takenOutOf) {
        askInPlaceOfLink(takenOutOf);
        closeCard.current();
        return;
      }
      if (held || outText) {
        setEnded(held || outText);
        setOver(Boolean(outText));
        setInvited(null);
        return;
      }
      void api.signupInvitation(link.token).then(
        (invitation) => { if (current) { setPlace(invitation.place ?? ""); setInvited(invitation.name || invitation.email || ""); } },
        (caught: unknown) => { if (current) { setEnded(invitationEndedText(caught, t)); setOver(true); setInvited(null); } },
      );
    });
    return () => { current = false; };
  }, [link, session, t]);

  const clear = useAfterTyping(invited !== undefined);
  if (invited === undefined || !clear) return null;
  const account = session.user.name || session.user.email;
  const address = link.kind === "device"
    ? serverUrl(`/device/${encodeURIComponent(link.code)}`)
    : serverUrl(`${place ? signInAddress(place) : "/"}#invitation=${encodeURIComponent(link.token)}`);
  const guestLink = link.kind === "invitation" && link.token.startsWith("pgl_");
  // Only a link another account or device may still use is offered to copy.
  const closeOnly = invited === null || guestLink;
  const message = t(link.kind === "device" ? "signedInLink.deviceTitle" : used ? "signedInLink.addressUsedTitle" : guestLink ? "signedInLink.guestLinkTitle" : over ? "signedInLink.invitationOverTitle" : "signedInLink.invitationTitle");
  // What stays signed in is the window it shows in: this browser, or Leafen's own app (lib/thisWindowWords.ts).
  const ofWindow = (key: "deviceBody" | "stillSignedIn" | "invitationUnusable" | "invitationBodyFor" | "invitationBody", values: Record<string, string>) =>
    t(thisWindowKey(`signedInLink.${key}`, `signedInLink.${key}App`), values);
  const detail = link.kind === "device" ? ofWindow("deviceBody", { account })
    : used ? t("signedInLink.addressUsedBody", { account })
    : invited === null ? ended ? `${ended} ${ofWindow("stillSignedIn", { account })}` : ofWindow("invitationUnusable", { account })
      : guestLink ? t("signedInLink.guestLinkNotTaken", { account })
        : invited ? ofWindow("invitationBodyFor", { account, invited }) : ofWindow("invitationBody", { account });
  const takeHere = () => {
    if (link.kind !== "invitation") return;
    setTaking(true);
    void takeSignupInvitation(session, link.token, (caught) => notify(sayAuthLine(authErrorLine(caught, "auth.signUp"))), true).then((taken) => {
      onClose();
      if (taken) openTakenInvitation(taken);
    });
  };
  return createPortal((
    <ConfirmCard message={message} detail={detail} busy={taking}
      confirmLabel={used ? t("signedInLink.takeHere") : closeOnly ? t("signedInLink.close") : t("signedInLink.copy")}
      cancelLabel={closeOnly && !used ? null : t("signedInLink.close")}
      markers={{ dialog: { "data-signed-in-link": link.kind } }}
      onAnswer={(answer) => {
        if (used && answer !== null) return takeHere();
        onClose();
        if (answer === null || closeOnly) return;
        void copyText(address).then((copied) => { if (copied) notify(t("signedInLink.copied")); });
      }} />
  ), document.body);
}
