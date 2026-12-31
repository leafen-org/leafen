import { APP_COMPUTER_MARK_PARAM } from "@/lib/appComputerMark";
import { consumeAuthCallbackCredential } from "@/lib/authCallbackCredential";
import { appServerEntry } from "@/lib/appServerEntry";
import { PAGES_PATH } from "@/lib/pagesEntrance";
import { dropSignupInvitationFromAddress, isJoinPath, readSignupInvitation } from "@/lib/signupInvitation";
import { isSignupAddress } from "./signupAddress";
import { isSignInAddress } from "./commonSignIn";

// The link the address carries as the page loads — a sign-in's return, a
// link from mail, a setup or device code — taken from the address at once
// and held for the sign-in screen (AuthGate.tsx), or for the signed-in app
// to say what became of it.

export type InitialAuthEntry = {
  pathname: string; credential: string; organization: string; failure?: { code: string; reference: string };
  /** A device code's link that carries a sign-in on from another address of this server, naming the page to go on at. */
  carried?: boolean;
};

/** A code in the address as it was typed, or none where its escapes don't read. */
function typedPathCode(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return "";
  }
}

const SETUP_LINK_CODE_KEY = "leafen:v2:setup-link-code";

function keepSetupLinkCode(code: string) {
  try {
    window.sessionStorage.setItem(SETUP_LINK_CODE_KEY, code);
  } catch {
    // Without storage a reload asks for the code, which the link gives again.
  }
}

function keptSetupLinkCode(): string {
  try {
    return window.sessionStorage.getItem(SETUP_LINK_CODE_KEY) ?? "";
  } catch {
    return "";
  }
}

/** The setup is done: its code has nothing left to open. */
export function forgetSetupLinkCode() {
  try {
    window.sessionStorage.removeItem(SETUP_LINK_CODE_KEY);
  } catch {
    // Nothing was kept.
  }
}

function consumeInitialAuthEntry(): InitialAuthEntry {
  if (typeof window === "undefined") return { pathname: "", credential: "", organization: "" };
  const pathname = window.location.pathname;
  if (pathname === "/auth/callback") {
    // A provider step the server refused comes back with its code and reference.
    const url = new URL(window.location.href);
    const code = url.searchParams.get("error") ?? "";
    if (/^LEAFEN_[A-Z0-9_]{1,58}$/u.test(code)) {
      const reference = url.searchParams.get("reference") ?? "";
      window.history.replaceState(window.history.state, "", "/");
      return { pathname, credential: "", organization: "", failure: { code, reference } };
    }
    return { pathname, credential: consumeAuthCallbackCredential("code"), organization: "" };
  }
  if (pathname === "/verify-email" || pathname === "/reset-password") {
    return { pathname, credential: consumeAuthCallbackCredential("token"), organization: "" };
  }
  if (pathname === "/auth/saml/callback") {
    return { pathname, credential: consumeAuthCallbackCredential("samlCompletion"), organization: "" };
  }
  if (pathname === "/auth/saml") {
    const organization = new URL(window.location.href).searchParams.get("organization")?.trim() ?? "";
    return { pathname, credential: "", organization };
  }
  // The server's printed setup link carries its one-time code after "#code=".
  // It leaves the address at once but stays with this tab until the setup is
  // done, so a reload on the way asks for nothing again.
  if (pathname === "/setup") {
    const fragment = new URLSearchParams(window.location.hash.slice(1));
    const linked = fragment.get("code")?.trim() ?? "";
    if (linked) {
      // What else came after "#" (another server's page handing its list
      // over, switcherLists.ts) stays for what reads it.
      fragment.delete("code");
      const rest = fragment.toString();
      window.history.replaceState(window.history.state, "", rest ? `/setup#${rest}` : "/setup");
      keepSetupLinkCode(linked);
    }
    return { pathname, credential: linked || keptSetupLinkCode(), organization: "" };
  }
  // A signed-in device's QR to join this one; the code leaves the address at once.
  // It goes to the server as typed, which reads it (a code typed with a Korean
  // keyboard on comes as Hangul, account_device_codes.go).
  const device = /^\/device\/([^/]{8,160})\/?$/u.exec(pathname);
  if (device) {
    // A sign-in carried from another address of this server lands on the
    // page it was on (ProperAddressOffer.tsx); only a path here. What came
    // after "#" — the device values it brought (browserStorage.ts) — stays
    // for what reads it.
    const query = new URLSearchParams(window.location.search);
    const next = query.get("next") ?? "";
    const carried = /^\/(?![/\\])/u.test(next);
    window.history.replaceState(window.history.state, "", `${withAppComputerMark(carried ? next : "/", query)}${window.location.hash}`);
    return { pathname: "/device", credential: typedPathCode(device[1] ?? ""), organization: "", carried };
  }
  return { pathname, credential: "", organization: "" };
}

/**
 * The page a device code goes on at, with the desktop app's mark for this
 * computer the code's address brought (lib/appComputerMark.ts), which the
 * start takes in after this: the app opens its pages in the browser by such
 * codes, and the mark had gone with the code's address.
 */
function withAppComputerMark(path: string, query: URLSearchParams): string {
  const mark = query.get(APP_COMPUTER_MARK_PARAM);
  if (mark === null) return path;
  const cut = path.indexOf("#");
  const [before, after] = cut < 0 ? [path, ""] : [path.slice(0, cut), path.slice(cut)];
  return `${before}${before.includes("?") ? "&" : "?"}${APP_COMPUTER_MARK_PARAM}=${encodeURIComponent(mark)}${after}`;
}

const initialAuthEntry = consumeInitialAuthEntry();
/**
 * The path the page was opened at, as the server was asked for it: a device
 * code's link has had the page it goes on at put in the address by now, which
 * may be a service's that a sign-in here comes first of (ownDeviceLink.ts).
 */
export const openedAtPath = initialAuthEntry.pathname;
// The address's link (a sign-in's return, an email link, a join code) is
// spent once it has had its go — signed in, refused, or left by a signed-in
// browser: signed out later in the same load, the sign-in screen opens plain
// rather than trying it again.
let initialAuthEntryTaken = false;
const NO_AUTH_ENTRY: InitialAuthEntry = { pathname: "", credential: "", organization: "" };

/** The address's link, or none once it was used. */
export function unusedAuthEntry(): InitialAuthEntry {
  return initialAuthEntryTaken ? NO_AUTH_ENTRY : initialAuthEntry;
}

/**
 * The address's link had its one go — signed in with, refused, or said to be
 * left: signed out later in the same load, it isn't tried again, and nothing
 * of it goes on with the tab to a later load. One read as left by a stored
 * sign-in the server no longer took is the sign-in screen's to use (App.tsx),
 * and used there it isn't said after the next reload (2026-11-25: a tab that
 * signed in through a device link said "기기 등록 링크입니다 … 이미 로그인돼 있어"
 * on the next page it reloaded).
 */
export function spendAuthEntry() {
  spendEntry();
  releaseSignInAddress();
}

function spendEntry() {
  initialAuthEntryTaken = true;
  unsaidLink = null;
  leftAtSignIn = null;
}

/** The address's credential, as a reset's step sends it with the new password. */
export function authEntryCredential(): string {
  return initialAuthEntry.credential;
}

// An auth link an app or browser opens while signed in: a device code or
// setup link goes home; a reset, an email check or a provider's return does its one thing on
// this screen's own step, with the way back to the workspace (App.tsx).
const SIGNED_IN_GATE_LINKS = new Set(["/reset-password", "/verify-email", "/auth/callback", "/auth/saml/callback", "/auth/saml"]);

/** Whether the address's auth link, not yet used, waits for this screen in a signed-in app. */
export function authLinkWaitsWhileSignedIn(): boolean {
  return !initialAuthEntryTaken && SIGNED_IN_GATE_LINKS.has(initialAuthEntry.pathname);
}

/**
 * Whether a signed-in app on this auth address has nothing left to read
 * there: the page's own link had its go in this load, and the address
 * carries no other. Read again, the spent link showed "완료했습니다" over "이 계정
 * 작업 링크에 토큰이 없습니다." after an email check had signed in.
 */
export function authAddressSpent(pathname: string): boolean {
  if (!initialAuthEntryTaken || initialAuthEntry.pathname !== pathname) return false;
  return !/[?#&](?:token|code|samlCompletion|organization)=/u.test(`${window.location.search}${window.location.hash}`);
}

/**
 * What a signed-in app does on an auth address it reaches: a setup's or a
 * device code's goes home, and the sign-in's or sign-up's own address goes on
 * to the place it names (commonSignIn.ts), else home.
 */
export function signedInAuthAddress(pathname: string): "home" | "gate" | null {
  if (pathname === "/setup" || pathname === "/setup/" || /^\/device(?:\/|$)/u.test(pathname) || isSignupAddress(pathname) || isSignInAddress(pathname)) return "home";
  return SIGNED_IN_GATE_LINKS.has(pathname) ? "gate" : null;
}

/** Whether an address is one of the sign-in's written under the pages' own (/pages/login), where someone signed out signs in all the same: signed in, they go on to the pages. */
export const signInAddressUnderPages = (pathname: string) =>
  pathname.startsWith(`${PAGES_PATH}/`) && signedInAuthAddress(pathname.slice(PAGES_PATH.length)) === "home";

/**
 * Whether the page was opened to sign in at the server that is here: at an address of the sign-in side — to sign in or
 * up, set the server up, join by a code or an invitation, or finish a step a mail or provider sent back — or as the
 * app's window on the app's own server, whose shell handed it the code that sets the server up, as its person chose to
 * start new on this computer, or the capability that signs its owner in (appServerEntry.ts).
 */
export function opensSignInSide(): boolean {
  const { setupCode, capability } = appServerEntry();
  return signedInAuthAddress(initialAuthEntry.pathname) !== null || isJoinPath(initialAuthEntry.pathname) || initialInvitation !== ""
    || Boolean(setupCode || capability);
}

// The links read here as the page loads — an invitation, a workspace's
// /join, a setup code, a reset token — come after "#", and a link that
// differs from the tab's address only there (pasted into the address bar,
// say) changes the hash without loading the page: the page loads again for
// it, as a view link's does (2026-10-29: an invitation pasted into a server's
// sign-in tab did nothing until a reload).
if (typeof window !== "undefined") {
  window.addEventListener("hashchange", () => {
    const { pathname, hash } = window.location;
    if (isJoinPath(pathname) ? hash.length > 1 : /(?:^#|&)(?:invitation|code|token)=/u.test(hash)) window.location.reload();
  });
}

// An invitation's link (an email's, or one by name — not a workspace's
// /join, which a signed-in person answers) as the page loads.
const initialInvitation = typeof window === "undefined" || isJoinPath(window.location.pathname) ? "" : readSignupInvitation();

// An invitation at the sign-in's own address, as a service's link opens
// (commonSignIn.ts): signed in, that address goes on to the place it names
// (signedInAuthAddress), which waits until the invitation is taken or said.
let signInInvitationWaits = initialInvitation !== "" && (isSignInAddress(window.location.pathname) || isSignupAddress(window.location.pathname));

/** Whether the sign-in's address waits on the invitation it carries before it goes on. */
export function signInAddressHeldForInvitation(): boolean {
  return signInInvitationWaits;
}

/** The sign-in screen has the invitation the address carried, or it isn't this account's to use: the address waits on it no more. */
export function releaseSignInAddress() {
  signInInvitationWaits = false;
}

export type LinkLeftWhileSignedIn = { kind: "invitation"; token: string } | { kind: "device"; code: string; carried: boolean };

// A link left while signed in, read but not yet said, goes with this tab
// through a reload that comes first — the one that brings the account's
// language (lib/accountLanguageSettled.ts), or the person's own — for the
// next load to say, as the address may no longer carry it: a device's code
// left it as the page loaded, and the start page puts its own address in
// place of "/" (2026-11-23: the first link opened after the account's
// language changed elsewhere lost its card).
const LEFT_LINK_KEY = "leafen:v2:link-left-while-signed-in";
let unsaidLink: LinkLeftWhileSignedIn | null = null;

function takeKeptLeftLink(): LinkLeftWhileSignedIn | null {
  try {
    const kept = JSON.parse(window.sessionStorage.getItem(LEFT_LINK_KEY) ?? "null") as Partial<{ kind: string; token: string; code: string; carried: boolean }> | null;
    window.sessionStorage.removeItem(LEFT_LINK_KEY);
    if (kept?.kind === "invitation" && typeof kept.token === "string" && kept.token) return { kind: "invitation", token: kept.token };
    if (kept?.kind === "device" && typeof kept.code === "string" && kept.code) return { kind: "device", code: kept.code, carried: kept.carried === true };
  } catch {
    // Nothing kept where nothing can be.
  }
  return null;
}

const keptLeftLink = typeof window === "undefined" ? null : takeKeptLeftLink();
if (typeof window !== "undefined") {
  window.addEventListener("pagehide", (event) => {
    // A page the browser keeps whole comes back with its link.
    if (!unsaidLink || event.persisted) return;
    try {
      window.sessionStorage.setItem(LEFT_LINK_KEY, JSON.stringify(unsaidLink));
    } catch {
      // Without storage the next load has only its address.
    }
  });
}

/**
 * An invitation's or a device's link opened in a browser already signed in:
 * it would make or sign in another account, which this browser, holding one
 * account a server, doesn't do there. The app says so rather than drop it
 * (2026-10-26: both went without a word) — but for a sign-in of the
 * signed-in person's own carried here from another address, which has no one
 * to sign in and ends with nothing said (ownDeviceLink.ts). A device's link
 * kept through a reload comes before the invitation the address still
 * carries: that is the one its page brought beside it, said after it
 * (invitationBesideDeviceLink), not in its place.
 */
export function linkLeftWhileSignedIn(): LinkLeftWhileSignedIn | null {
  if (initialAuthEntryTaken) return null;
  if (initialAuthEntry.pathname === "/device" && initialAuthEntry.credential) {
    unsaidLink = { kind: "device", code: initialAuthEntry.credential, carried: initialAuthEntry.carried === true };
  }
  else if (keptLeftLink?.kind === "device") unsaidLink = keptLeftLink;
  else unsaidLink = initialInvitation ? { kind: "invitation", token: initialInvitation } : keptLeftLink;
  return unsaidLink;
}

/**
 * An invitation the address carried beside a device code's link — in the
 * page the code went on at — said once the device link has had its go: after
 * someone else's device link is said, or, for one of the person's own carried
 * here from another address, which ends with nothing said, in its place. Its
 * own account's invitation is taken then instead (SignedInLinkNotice.tsx).
 */
export function invitationBesideDeviceLink(link: LinkLeftWhileSignedIn): LinkLeftWhileSignedIn | null {
  return link.kind === "device" && initialInvitation ? { kind: "invitation", token: initialInvitation } : null;
}

/**
 * The link still to be said after the one shown now (App.tsx says them one
 * after another): it goes with the tab through a reload the way an unsaid
 * link does, as the address no longer carries it once the first was said.
 */
export function keepLinkStillToSay(link: LinkLeftWhileSignedIn | null) {
  unsaidLink = link;
}

// A link the sign-in screen signed in through but couldn't use — an
// invitation the address carried, beside a device code's link too, that
// isn't the account's to take (takeSignupInvitation.ts) — for the signed-in
// app to say in place, as it says one opened while signed in, rather than on
// the next load. Unsaid, it goes with the tab through a reload the same way.
let leftAtSignIn: LinkLeftWhileSignedIn | null = null;

/** Leaves the link the sign-in screen couldn't use for the signed-in app to say. */
export function leaveLinkAtSignIn(link: LinkLeftWhileSignedIn) {
  leftAtSignIn = link;
  unsaidLink = link;
}

/** The link the sign-in screen left for the signed-in app to say, until it is said (settleLinkLeftWhileSignedIn). */
export function linkLeftAtSignIn(): LinkLeftWhileSignedIn | null {
  return leftAtSignIn;
}

/**
 * A link said to be left counts as used: signed out later in the same load,
 * the sign-in screen opens plain rather than trying it, and signing in again
 * doesn't say so again (2026-10-27: a device link left on a signed-in tab
 * came back as a wrong code after a password reset signed it out).
 */
export function settleLinkLeftWhileSignedIn() {
  spendEntry();
  dropSignupInvitationFromAddress();
}
