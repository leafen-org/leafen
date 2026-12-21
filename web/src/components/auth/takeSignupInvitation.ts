import { api } from "@/api";
import { pageHref } from "@/lib/navigation";
import { PAGES_PATH, pagesInPlaceOfRoot } from "@/lib/pagesEntrance";
import { replaceRoute } from "@/lib/router";
import { dropSignupInvitationFromAddress, personalInvitation, withoutSignupInvitation } from "@/lib/signupInvitation";
import { requestWorkspaceOpen, type AskedStart } from "@/lib/startAsks";
import type { Session } from "@/types";
import { isServicePlace, openServicePlace } from "./commonSignIn";
import { leaveLinkAtSignIn, releaseSignInAddress, settleLinkLeftWhileSignedIn } from "./initialAuthEntry";

/**
 * What an invitation taken opens next: the page a page's invitation shares, a
 * service's place, or the workspace it let the account into.
 */
export type TakenInvitation = { pageId?: string; workspaceId?: string; place?: string };

/**
 * A guest invite link (pgl_, page_guest_links.go) taken by any account signed
 * in, which it lets into its pages; an email invitation's link taken by the
 * signed-in account that holds its address (2026-11-11: an account made before a page was shared with its
 * address met "사용 권한 없음") or holds none, which takes it: the server proves the address by the link's token and lets the
 * account into what the address was invited to; an invitation by name (nin_)
 * taken by the signed-in account it names, its name holding the invitation's or held by it, which joins its workspace
 * (2026-12-02: an account on the server had no way to use one); a service's own (svi_), one to an address
 * by the rules of an email's, a link by any account. Says where to
 * go — the page a page's invitation shares; a service's place; the workspace it let the account
 * into otherwise, which the app then opens on (openTakenInvitation) — or
 * null where the invitation isn't the account's, which is then said as before
 * (SignedInLinkNotice.tsx); refused hears why the take was refused, for a
 * link whose page is held a while. withoutEmail is the person's word, given
 * there, that the account using the invitation's address isn't theirs.
 */
export async function takeSignupInvitation(
  session: Session, token: string, refused?: (caught: unknown) => void, withoutEmail = false,
): Promise<TakenInvitation | null> {
  if (!personalInvitation(token)) return null;
  try {
    const taken = await api.takeSignupInvitation(session, token, withoutEmail);
    dropSignupInvitationFromAddress();
    return taken;
  } catch (caught) {
    refused?.(caught);
    return null;
  }
}

/** Asks the start to open the workspace an invitation let the account into, where it names no page or place (lib/startAsks.ts). */
function askForItsWorkspace(taken: TakenInvitation, start: AskedStart): void {
  if (taken.workspaceId && !taken.pageId && !taken.place) requestWorkspaceOpen(taken.workspaceId, start);
}

/**
 * Goes on where an invitation taken leads, the app opening again with what
 * it let the account into: a service's place, the page it shares, or the
 * workspace, not the page shown before.
 */
export function openTakenInvitation(taken: TakenInvitation): void {
  askForItsWorkspace(taken, "next");
  if (taken.place) {
    openServicePlace(taken.place, true);
    return;
  }
  window.location.assign(taken.pageId ? pageHref(taken.pageId)
    : taken.workspaceId ? PAGES_PATH : `${window.location.pathname}${window.location.search}`);
}

/**
 * An invitation left in a signed-in browser taken before its card has its
 * turn (SignedInLinkNotice.tsx), where the question about a restored server's
 * copies comes first: the account's own goes on to the page it leads to, which
 * asks once, rather than asking here and again there. Says whether it went.
 */
export async function goOnByLeftInvitation(session: Session, token: string): Promise<boolean> {
  const taken = await takeSignupInvitation(session, token);
  if (!taken) return false;
  settleLinkLeftWhileSignedIn();
  openTakenInvitation(taken);
  return true;
}

/**
 * takeSignupInvitation as an account signs in with the invitation's link in
 * the address (AuthGate.tsx) — through any way of signing in, a device
 * code's link whose page carried it too — saying where the app goes on:
 * returnPath, without the invitation once it was taken. One the account
 * couldn't take — another address's email invitation, one by name written
 * for another name or used meanwhile, a guest invite link one of whose pages
 * an operation holds a while, one that ended — the signed-in app says at
 * once, in place, as it says one opened while signed in
 * (SignedInLinkNotice.tsx): whose it is, why it ended, or to open it again
 * once that's done (2026-11-23: signing in through a held guest link went in
 * without the page and without a word; a device code's sign-in had its card
 * only once the page was loaded again). One of a service's goes on at the
 * service's place once taken; not taken, at the app's start, which says it:
 * the service's place is a page of its own and says nothing of it.
 */
export async function takeSignupInvitationSigningIn(session: Session, token: string, returnPath: string): Promise<string> {
  const taken = await takeSignupInvitation(session, token);
  if (taken) {
    askForItsWorkspace(taken, "here");
    return taken.place ?? withoutSignupInvitation(returnPath);
  }
  leaveLinkAtSignIn({ kind: "invitation", token });
  return isServicePlace(returnPath) ? "/" : returnPath;
}

/**
 * An invitation at the sign-in's or sign-up's own address, as a service's
 * link opens, in a browser signed in already: taken at once — before the
 * documents draw, or ask an account new to them its language — and gone on
 * with where it leads, the service's place or the workspace, which it says
 * (true). One that isn't this account's to take leaves the address for the
 * start page, where it is said over the documents as any other
 * (SignedInLinkNotice.tsx).
 */
export async function goOnByInvitationSignedIn(session: Session, token: string): Promise<boolean> {
  if (await goOnByLeftInvitation(session, token)) return true;
  releaseSignInAddress();
  replaceRoute("/");
  return false;
}

/**
 * Where a sign-in goes on (AuthGate.tsx), for an account an invitation's link
 * made (`madeByInvitation`): the server let it into what it was invited to as
 * it made it, so a link that names no place of its own — a workspace's email
 * invitation or one by name, at the root — opens its pages
 * (lib/pagesEntrance.ts); a page's opens that page. Any other goes on at `returnPath`.
 */
export function invitedAccountGoesOnAt(returnPath: string, madeByInvitation: boolean): string {
  return madeByInvitation ? pagesInPlaceOfRoot(returnPath) : returnPath;
}
