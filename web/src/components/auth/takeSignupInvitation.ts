import { api } from "@/api";
import { pagesInPlaceOfRoot } from "@/lib/pagesEntrance";
import { requestWorkspaceOpen } from "@/lib/profileRegistry";
import { dropSignupInvitationFromAddress, withoutSignupInvitation } from "@/lib/signupInvitation";
import type { Session } from "@/types";
import { leaveLinkAtSignIn } from "./initialAuthEntry";

/**
 * A guest invite link (pgl_, page_guest_links.go) taken by any account signed
 * in, which it lets into its pages; an email invitation's link taken by the
 * signed-in account that holds its address (2026-11-11: an account made before a page was shared with its
 * address met "사용 권한 없음") or holds none, which takes it: the server proves the address by the link's token and lets the
 * account into what the address was invited to; an invitation by name (nin_)
 * taken by the signed-in account it names, its name holding the invitation's or held by it, which joins its workspace
 * (2026-12-02: an account on the server had no way to use one). Says where to
 * go — the page a page's invitation shares; the workspace it let the account
 * into otherwise, which the app then opens on (lib/profileRegistry.ts) — or
 * null where the invitation isn't the account's, which is then said as before
 * (SignedInLinkNotice.tsx); refused hears why the take was refused, for a
 * link whose page is held a while.
 */
export async function takeSignupInvitation(
  session: Session, token: string, refused?: (caught: unknown) => void,
): Promise<{ pageId?: string; workspaceId?: string } | null> {
  if (!token.startsWith("inv_") && !token.startsWith("pgl_") && !token.startsWith("nin_")) return null;
  try {
    const taken = await api.takeSignupInvitation(session, token);
    dropSignupInvitationFromAddress();
    // Asked for, as a switch asks: the next start opens it once the list holds it, whatever it showed before.
    if (taken.workspaceId && !taken.pageId) requestWorkspaceOpen(taken.workspaceId);
    return taken;
  } catch (caught) {
    refused?.(caught);
    return null;
  }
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
 * only once the page was loaded again).
 */
export async function takeSignupInvitationSigningIn(session: Session, token: string, returnPath: string): Promise<string> {
  if (await takeSignupInvitation(session, token)) return withoutSignupInvitation(returnPath);
  leaveLinkAtSignIn({ kind: "invitation", token });
  return returnPath;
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
