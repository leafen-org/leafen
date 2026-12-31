import type { TFunction } from "i18next";
import { authErrorCodes } from "@/authWire.generated";
import { authLine, type AuthLine, type AuthText } from "@/lib/authLine";
import { isPageBusyRefusal } from "@/lib/pageBusy";
import { errorField } from "@/lib/errorField";
import { joinSentences } from "@/lib/sentenceGap";
import { rootPagesPath } from "@/lib/pagesAddressSpace.mjs";

const INVITATION_IN_HASH = /(?:^#|&)invitation=([^&]+)/u;
const JOIN_PATH = /^\/join\/?$/u;

/** Whether the address is where a workspace's or teamspace's invite link opens, under the pages' own /pages/ or at the root's. */
export function isJoinPath(pathname: string): boolean {
  return JOIN_PATH.test(rootPagesPath(pathname));
}

/**
 * The invitation the address carries for sign-up, where sign-up is closed
 * (2026-10-18): an email invitation's link ends in "#invitation=<token>",
 * and a workspace's or teamspace's invite link opens /join#<key> — or
 * /join#invitation=<key>, as "앱에서 열기" hands the sign-in's invitation on
 * (AuthGate.tsx; 2026-11-12: the app read "invitation=<key>" as the key).
 */
export function readSignupInvitation(): string {
  if (typeof window === "undefined") return "";
  try {
    const { pathname, hash } = window.location;
    const match = INVITATION_IN_HASH.exec(hash);
    if (match) return decodeURIComponent(match[1]).trim();
    return isJoinPath(pathname) ? decodeURIComponent(hash.slice(1)).trim() : "";
  } catch {
    return "";
  }
}

const INVITATION_CUT = /(?:^#|&)invitation=(?:&|$)/u;

/**
 * Whether the address is an invite link that lost what follows its "#" — a
 * workspace's or teamspace's /join with no key, or "#invitation=" with
 * nothing after it — as a chat that keeps only the part before "#" pastes
 * it. The key never reaches the server (it is after "#"), so only the page
 * itself can tell. A link cut at the "#" of an email invitation leaves the
 * server's bare address, which tells nothing.
 */
export function invitationLinkCut(): boolean {
  if (typeof window === "undefined") return false;
  const { pathname, hash } = window.location;
  return INVITATION_CUT.test(hash) || (isJoinPath(pathname) && !readSignupInvitation());
}

/** An invitation of a service beside the documents, to an address or a link many may use (the server's service_invitations.go). */
export function isServiceInvitation(token: string): boolean {
  return token.startsWith("svi_");
}

/**
 * Whether an invitation opens as a page's or a person's — an email's, a
 * name's, a guest invite link to pages, or a service's own — rather than as a workspace's or
 * teamspace's invite link, whatever address carries it.
 */
export function personalInvitation(token: string): boolean {
  return token.startsWith("inv_") || token.startsWith("nin_") || token.startsWith("pgl_") || isServiceInvitation(token);
}

/**
 * An address (a path with its search and hash) without its email
 * invitation's token; an invite link's key stays, in the join page's own
 * form, as its join page reads it.
 */
export function withoutSignupInvitation(path: string): string {
  const cut = path.indexOf("#");
  if (cut < 0) return path;
  const before = path.slice(0, cut);
  const match = INVITATION_IN_HASH.exec(path.slice(cut));
  if (!match) return path;
  return isJoinPath(before.split("?")[0] ?? "") ? `${before}#${match[1]}` : before;
}

/** An email invitation's token leaves the address once its account is made, or it was taken or said (withoutSignupInvitation). */
export function dropSignupInvitationFromAddress() {
  if (typeof window === "undefined") return;
  const { pathname, search, hash } = window.location;
  const address = `${pathname}${search}${hash}`;
  const left = withoutSignupInvitation(address);
  if (left !== address) window.history.replaceState(window.history.state, "", left);
}

// Why an invitation lets no one in, as the server says it beside the
// invitation's code (invitation_ended.go), each kind in its own words: a
// guest invite link used by its one person, past its end, turned off, not
// found, with no page left to share, or made before the account was taken
// out; an invitation by name used, withdrawn, past its seven days, not found
// or made before that; a workspace's or teamspace's
// invite link turned off or not found (made anew, say); its workspace
// deleted, or the server no longer letting workspaces add members; a
// service's invite link past its time. An email invitation says every way it
// may have ended, a service's too, whose time is the service's to give.
const INVITATION_ENDED: Record<string, string> = {
  guestLinkUsed: "authGate:guestLinkUsed", guestLinkExpired: "authGate:guestLinkExpired", guestLinkOff: "authGate:guestLinkOff",
  guestLinkUnknown: "authGate:guestLinkUnknown", guestLinkNoPages: "authGate:guestLinkNoPages",
  guestLinkTakenOut: "authGate:guestLinkTakenOut", nameInvitationTakenOut: "authGate:nameInvitationTakenOut",
  nameInvitationUsed: "authGate:nameInvitationUsed", nameInvitationWithdrawn: "authGate:nameInvitationWithdrawn",
  nameInvitationExpired: "authGate:nameInvitationExpired", nameInvitationUnknown: "authGate:nameInvitationUnknown",
  inviteLinkOff: "authGate:inviteLinkOff", inviteLinkUnknown: "authGate:inviteLinkUnknown", inviteLinkExpired: "authGate:inviteLinkExpired",
  serviceInvitationUnusable: "authGate:serviceInvitationUnusable",
  invitationWorkspaceDeleted: "authGate:invitationWorkspaceDeleted", invitationMemberAddsStopped: "authGate:invitationMemberAddsStopped",
};

// A guest invite link or an invitation by name that let its person in opens
// still where they are signed in (the server's pageGuestLinkTakenBefore and
// nameInvitationJoinedBy); at sign-in it says how they come back, before
// asking for a new one, which is for who never came in by it (2026-12-28: a
// guest on a new device went to ask for one).
const ENDED_SIGNED_OUT: Record<string, string> = {
  guestLinkUsed: "authGate:guestLinkUsedSignedOut", guestLinkExpired: "authGate:guestLinkExpiredSignedOut",
  nameInvitationUsed: "authGate:nameInvitationUsedSignedOut",
};

/** Why an invitation can't be used, said at sign-in: the cause the server named, else every way an email invitation ends. */
export function invitationInvalidText(caught: unknown, t: TFunction): string {
  const cause = errorField(caught, "causeKey");
  const signedOut = typeof cause === "string" ? ENDED_SIGNED_OUT[cause] : undefined;
  return (signedOut ? t(signedOut) : invitationEndedText(caught, t)) || t("authGate:signupInvitationInvalid");
}

/** The cause the server named for an invitation that ended, "" where it named none. */
export function invitationEndedText(caught: unknown, t: TFunction): string {
  // The API error's typed cause (apiTransport.ts), never its prose.
  const cause = errorField(caught, "causeKey");
  const key = typeof cause === "string" ? INVITATION_ENDED[cause] : undefined;
  return key ? t(key) : "";
}

// What holds a page of a guest invite link taken meanwhile, as the server
// names it (page_guest_link_held.go): its blocks moved, its copy, a wiki's
// change, or a move of it stuck on its way back.
const GUEST_LINK_PAGE_HELD = new Set(["moving", "copying", "wiki", "movingBack", "workspaceMovingBack", "databaseMovingBack"]);

/**
 * A guest invite link refused because an operation holds one of its pages a
 * while (the server's 423): what holds it, that the link wasn't used, and to
 * open it again once that's done (2026-11-23: a one-person link taken then
 * was spent without the page); "" for any other failure.
 */
export function guestLinkHeldText(caught: unknown, t: TFunction): string {
  if (!isPageBusyRefusal(caught)) return "";
  const cause = errorField(caught, "causeKey");
  return t(`authGate:guestLinkPageHeld.${typeof cause === "string" && GUEST_LINK_PAGE_HELD.has(cause) ? cause : "other"}`);
}

/**
 * The page a guest invite link no longer lets this account into, as another
 * took the account's access away after the link was made (the server's
 * workspace_taken_out.go): access to it is asked for in the link's place; ""
 * for any other failure.
 */
export function guestLinkTakenOutPage(caught: unknown): string {
  const page = errorField(caught, "targetId");
  return errorField(caught, "causeKey") === "guestLinkTakenOut" && typeof page === "string" ? page : "";
}

/** That an invitation by name was made before its account was taken out of the workspace; "" for any other failure. */
export function nameInvitationTakenOutText(caught: unknown, t: TFunction): string {
  return errorField(caught, "causeKey") === "nameInvitationTakenOut" ? t("authGate:nameInvitationTakenOut") : "";
}

/**
 * An invitation left unused because the service it is to doesn't say now
 * whether it still waits (the server's service_invitations_asked.go): to
 * open its link again in a while; "" for any other failure.
 */
export function invitationServiceAwayText(caught: unknown, t: TFunction): string {
  return errorField(caught, "causeKey") === "invitationServiceAway" ? t("authGate:invitationServiceAway") : "";
}

/**
 * Whether an invitation was refused because an account here uses its address
 * without having proven it (the server's invited_address_said.go): it may be
 * the person's own, or someone else's.
 */
export function invitedAddressSaid(caught: unknown): boolean {
  return errorField(caught, "causeKey") === "invitedAddressSaid";
}

/** Where sign-up is closed: why, and whom to ask if the administrator named someone. */
export function signupClosedNotice(t: TFunction, contact: string, mail: boolean): string {
  // Without mail an invited address can't be proven; only the invitation's link lets its person in.
  const notice = t(mail ? "authGate:signupRestricted" : "authGate:signupRestrictedNoMail");
  return contact ? joinSentences([notice, t("authGate:signupContact", { contact })]) : notice;
}

/**
 * The sign-up step where sign-up is closed: who may still make an account
 * (an invited address, or a company address the administrator allows) and
 * whom to ask; one refused hears signupClosedNotice.
 */
export function signupClosedStepNotice(t: TFunction, contact: string, mail: boolean): string {
  const notice = t(mail ? "authGate:signupClosedWhoMay" : "authGate:signupClosedWhoMayNoMail");
  return contact ? joinSentences([notice, t("authGate:signupContact", { contact })]) : notice;
}

/**
 * A refusal of sign-up said in the person's words, or "" for any other
 * failure, held as what to say (lib/authLine.ts). Mail the server couldn't
 * send stops sign-up too and sends the person to the administrator, so it
 * names whom to ask, as a closed server's refusal does (2026-11-07).
 */
export function signupRefusal(
  caught: unknown,
  contact: string,
  mail: boolean,
  failure: () => AuthLine,
): AuthText {
  const code = errorField(caught, "code");
  if (code === authErrorCodes.signupRestricted) return authLine((t) => signupClosedNotice(t, contact, mail));
  if (code === authErrorCodes.signupInvitationInvalid) return authLine((t) => invitationInvalidText(caught, t));
  if (isPageBusyRefusal(caught)) return authLine((t) => guestLinkHeldText(caught, t));
  if (errorField(caught, "causeKey") === "invitationServiceAway") return authLine((t) => invitationServiceAwayText(caught, t));
  if (code === authErrorCodes.emailDeliveryFailed && contact) {
    // Whom to ask goes with what to do, before the reference's own line.
    const failed = failure();
    return authLine((t) => {
      const [said, ...reference] = failed.say(t).split("\n");
      return [joinSentences([said, t("authGate:signupContact", { contact })]), ...reference].join("\n");
    });
  }
  return "";
}
