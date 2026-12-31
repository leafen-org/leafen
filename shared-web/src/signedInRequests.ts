// Requests to the server as the person signed in on this page, sent the one
// way every app on the server sends them: with the sign-in's token and the
// ask that the server hand a renewed one back, which the sign-in store keeps
// (authSessionStore.ts renewSessionToken). A page left open keeps its
// sign-in as long as the person goes on using it, whichever app it is.
import { authErrorCodes, type Session } from "./authWire.generated";
import { heldSignIn, loadSession, renewSessionToken, signInsUnread } from "./authSessionStore";
import { randomUUID } from "./browserCrypto";
import { leaveForSignIn } from "./commonSignIn";
import { hearSignInEnded, holdOpenOnServer } from "./openOnServer";
import { goOnWithout } from "./passedOver";
import { openAnewOnceServerBack } from "./openAnewOnceBack";
import { anotherServerHere, followServerHere } from "./serverHere";
import { followsServer } from "./serverMoved";
import { refusalWait, waitUnlessAborted } from "./serverBusy";
import { serverPath } from "./serverOrigin";
import { lookAtServerStandingNow } from "./serverStanding";

/** Where Leafen's own Web API answers. */
export const API_ROOT = "/api/leafen/v1";

/**
 * Gives a write's headers a name for this one sending of it: Chrome and
 * Firefox send a request again by themselves, a POST too, when the
 * connection they kept open ends with no answer, and the server answers the
 * same sending as it did the first rather than doing it twice
 * (internal/app/sends_answered_once.go). A name once given stays, so what
 * goes again after a refusal that did nothing is the same sending; the person
 * pressing again is another. Every write of an app's screens goes so — here,
 * in the pages' own transport and in the few that send for themselves,
 * which scripts/check-named-sendings.mjs keeps count of.
 */
export function nameSending(headers: Headers, method: string | undefined): void {
  if (!/^(?:|get|head)$/iu.test(method ?? "") && !headers.has(SEND_ID)) headers.set(SEND_ID, randomUUID());
}
const SEND_ID = "x-leafen-send-id";

/** A request's own fields with its sending named (nameSending), for one that goes with a sign-in other than the page's. */
export function namedSending(init: RequestInit): RequestInit {
  const headers = new Headers(init.headers);
  nameSending(headers, init.method);
  return { ...init, headers };
}

/** Puts a sign-in on a request's headers, and with the method given its sending's name (nameSending); a request without a sign-in goes as it is. */
export function signRequest(headers: Headers, session: Session | null | undefined, method?: string): void {
  nameSending(headers, method);
  const token = session?.token;
  if (!token) return;
  headers.set("authorization", `Bearer ${token}`);
  // The app keeps a renewed sign-in's token, so its requests may renew it.
  headers.set("x-leafen-session-renew", "1");
}

/**
 * Keeps the renewed token an answer hands back, for the sign-in its request
 * went with: it answers that keeping as it goes, or null when the answer
 * hands none back.
 */
export function keepRenewedSignIn(response: Response, session: Session | null | undefined): Promise<void> | null {
  const renewed = response.headers.get("x-leafen-session-token");
  return renewed && session ? renewSessionToken(session, renewed) : null;
}

/**
 * The sign-in to ask again with, where the server refused (401) the token a
 * request went with and the same sign-in is held with a newer one by now: a
 * page drawn before the disk was read (signInsOnDisk.ts) may start with a
 * token from before its renewal, which the server takes no more. The disk is
 * heard out first. A request refused so did nothing, so it goes again as it
 * went. Null where nothing newer is held.
 */
export async function renewedSince(status: number, session: Session | null | undefined, token: string | undefined): Promise<Session | null> {
  if (status !== 401 || !session || !token) return null;
  await signInsUnread();
  const held = heldSignIn(session);
  return held && held.token !== token ? held : null;
}

// What an app's page does once the server no longer takes the sign-in its
// requests go with, and whether the server took it on this page before.
let onceEnded: "leave" | "leave-unless-used" | null = null;
let openToAnyone: (() => Promise<boolean>) | null = null;
let stays: (() => void) | null = null;
// The one asking of it for an ended sign-in, however many of its requests are refused at once.
let asked: { token: string; open: Promise<boolean> } | null = null;
let taken = false;

/** Whether the server took the sign-in held here on this page before: it was opened, and used, as that person. */
export const signInTaken = (): boolean => taken;

/**
 * Has this page go to the sign-in screen (leaveForSignIn) once the server
 * answers a request of its own as made with a sign-in that ended — it ran
 * out, or was ended from another device — so the person signs in anew and
 * comes back to the place, rather than meeting failures with no way on. The
 * page's open socket says so at once where it asks nothing. So it
 * does where the server holds the sign-in to its first steps, a password to
 * choose or 2-step verification its organization asks for: that side shows
 * them and comes back (web/src/components/auth/signInGoesOn.ts). Every
 * service answers so before its own handler (internal/app/service_routes.go):
 * a refusal of the service's own, whatever its status, goes nowhere. With
 * `onlyOpening`, a page whose sign-in ended while it was in use stays — an
 * editor holding what isn't saved —, and only one opened with it goes; `stays`
 * is told so, for the page to say it. With `openToAnyone`, which answers whether the page shows what anyone may open
 * and wasn't yet shown as the person's, a page opened so goes on as
 * someone's with no sign-in: a link open to anyone asks nobody to sign in
 * for having been signed in once, and the way to is on the page.
 * A page that asks so is a signed-in screen of the server of its own (not
 * one framed in another's), and counts its person as having the server open
 * while it is in view (openOnServer.ts).
 */
export function signInAnewOnceEnded({ onlyOpening = false, openToAnyone: open, stays: told }: { onlyOpening?: boolean; openToAnyone?: () => Promise<boolean>; stays?: () => void } = {}): void {
  if (!onceEnded) {
    hearSignInEnded(() => void askWhetherEnded());
    followServerHere(() => void passOverAnothers());
    openAnewOnceServerBack();
  }
  onceEnded = onlyOpening ? "leave-unless-used" : "leave";
  openToAnyone = open ?? null;
  stays = told ?? null;
  void passOverAnothers();
  holdOpenOnServer();
}

/** Asks the server whether the sign-in held here is over, once the page's socket closed as one ended, and leaves for the sign-in screen where it is. */
async function askWhetherEnded(): Promise<void> {
  const token = loadSession()?.token;
  if (token && (await fetchSignedIn(`${API_ROOT}/account/state`, { cache: "no-store" }).catch(() => null))?.status === 401) await leaveOnceEnded(token);
}

// What anyone may open at the server that is here opens as anyone's, whoever another server signed in here before it (serverHere.ts).
async function passOverAnothers(): Promise<void> {
  await signInsUnread();
  const token = loadSession()?.token;
  if (token && openToAnyone && !taken && anotherServerHere() && await openToAnyone().catch(() => false) && loadSession()?.token === token) goOnWithout(token);
}

/** Goes to the sign-in screen, but where the page signed in anew or was renewed meanwhile, here, in another tab or on the disk, and goes on with that, or where it is open to anyone, and goes on with none. */
async function leaveOnceEnded(token: string, over = true): Promise<void> {
  await signInsUnread();
  // One held to its first steps isn't over: whose it is goes through them.
  if (over && openToAnyone && loadSession()?.token === token) {
    if (asked?.token !== token) asked = { token, open: openToAnyone().catch(() => false) };
    if (await asked.open) return goOnWithout(token);
  }
  if (loadSession()?.token !== token) return;
  if (taken && onceEnded === "leave-unless-used") stays?.();
  else leaveForSignIn();
}

// The server's answers to a sign-in it lets no further, by their status: one
// that ended, and one it holds to its first steps.
const LET_NO_FURTHER: Record<number, string> = { 401: authErrorCodes.sessionInvalid, 403: authErrorCodes.accountFirstStepsRequired };

/** Reads whether an answer says the sign-in its request went with (`token`) is let no further, and goes to the sign-in screen where the page asks to. */
async function noteAnswer(response: Response, token: string): Promise<void> {
  const code = LET_NO_FURTHER[response.status];
  const refusal = code && onceEnded
    ? await response.clone().json().catch(() => null) as { error?: { code?: unknown } | null } | null : null;
  if (!code || refusal?.error?.code !== code) {
    taken ||= response.status !== 401 && response.status < 500;
    return;
  }
  await leaveOnceEnded(token, response.status === 401);
}

/**
 * Names a body of text as JSON where its caller named no type: every app's
 * requests — the services' here (fetchSignedIn) and the pages' own
 * (web/src/apiTransport.ts) — send text only as JSON, and the server reads a body as JSON only
 * when the request says so (one sent without it, a language chosen in the
 * messenger, was refused as no language setting). A form, a file, bytes or a
 * search's fields go as their caller, or else the browser, names them.
 */
export function nameJSONBody(headers: Headers, body: BodyInit | null | undefined): void {
  if (typeof body === "string" && !headers.has("content-type")) headers.set("content-type", "application/json");
}

/**
 * Sends a request to the server as the person signed in here now (or as
 * `session`), at the address the page reaches its server by (serverPath),
 * its body of text named JSON (nameJSONBody), and keeps the renewed sign-in
 * its answer hands back. It answers the response as it came, refusals too:
 * each app reads its own API's answers — but one that did nothing of the
 * request, as the server was too busy for it, is asked again first, for so
 * long and as the same sending (serverBusy.ts), which a body given as a stream
 * can't be.
 * With no one signed in it goes without a sign-in, which a signed-in route
 * refuses (401). One whose sign-in ended takes a page that asks for it to
 * the sign-in screen (signInAnewOnceEnded). One the server's earlier address
 * sent on goes again at the new one (serverMoved.ts). A refusal as the server takes no
 * changes here (503: its data moved, it is a standby, or it waits for its
 * backup place) has the screens following where its data is look again at
 * once (serverStanding.ts).
 */
export async function fetchSignedIn(
  path: string,
  init: RequestInit = {},
  session: Session | null = loadSession(),
): Promise<Response> {
  const headers = new Headers(init.headers);
  nameJSONBody(headers, init.body);
  signRequest(headers, session, init.method);
  const token = session?.token;
  // A body given as a stream went with the first asking.
  const once = init.body instanceof ReadableStream, started = Date.now();
  let asked = serverPath(path);
  let response = await fetch(asked, { ...init, headers });
  for (let attempt = 0, wait: number | null = null; !once && (wait = await refusalWait(response, attempt, started)) !== null; attempt += 1) {
    await waitUnlessAborted(wait, init.signal);
    response = await fetch(asked, { ...init, headers });
  }
  if (!once && followsServer(asked, response)) {
    asked = serverPath(path);
    response = await fetch(asked, { ...init, headers });
  }
  const renewed = once ? null : await renewedSince(response.status, session, token);
  if (renewed) {
    signRequest(headers, renewed);
    response = await fetch(asked, { ...init, headers });
  }
  if (token) void noteAnswer(response, renewed?.token ?? token);
  await keepRenewedSignIn(response, renewed ?? session);
  if (response.status === 503) lookAtServerStandingNow();
  return response;
}
