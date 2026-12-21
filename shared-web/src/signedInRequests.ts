// Requests to the server as the person signed in on this page, sent the one
// way every app on the server sends them: with the sign-in's token and the
// ask that the server hand a renewed one back, which the sign-in store keeps
// (authSessionStore.ts renewSessionToken). A page left open keeps its
// sign-in as long as the person goes on using it, whichever app it is.
import { authErrorCodes, type Session } from "./authWire.generated";
import { heldSignIn, loadSession, renewSessionToken, signInsUnread } from "./authSessionStore";
import { leaveForSignIn } from "./commonSignIn";
import { holdOpenOnServer } from "./openOnServer";
import { serverPath } from "./serverOrigin";
import { lookAtServerStandingNow } from "./serverStanding";

/** Where Leafen's own Web API answers. */
export const API_ROOT = "/api/leafen/v1";

/** Puts a sign-in on a request's headers; a request without one goes as it is. */
export function signRequest(headers: Headers, session: Session | null | undefined): void {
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
let taken = false;

/**
 * Has this page go to the sign-in screen (leaveForSignIn) once the server
 * answers a request of its own as made with a sign-in that ended — it ran
 * out, or was ended from another device — so the person signs in anew and
 * comes back to the place, rather than meeting failures with no way on. So it
 * does where the server holds the sign-in to its first steps, a password to
 * choose or 2-step verification its organization asks for: that side shows
 * them and comes back (web/src/components/auth/signInGoesOn.ts). Every
 * service answers so before its own handler (internal/app/service_routes.go):
 * a refusal of the service's own, whatever its status, goes nowhere. With
 * `onlyOpening`, a page whose sign-in ended while it was in use stays — an
 * editor holding what isn't saved —, and only one opened with it goes.
 * A page that asks so is a signed-in screen of the server of its own (not
 * one framed in another's), and counts its person as having the server open
 * while it is in view (openOnServer.ts).
 */
export function signInAnewOnceEnded({ onlyOpening = false }: { onlyOpening?: boolean } = {}): void {
  onceEnded = onlyOpening ? "leave-unless-used" : "leave";
  holdOpenOnServer();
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
  // Signed in anew or renewed meanwhile, here or in another tab, or renewed on the disk: the page goes on with that.
  await signInsUnread();
  if (!(taken && onceEnded === "leave-unless-used") && loadSession()?.token === token) leaveForSignIn();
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
 * each app reads its own API's answers.
 * With no one signed in it goes without a sign-in, which a signed-in route
 * refuses (401). One whose sign-in ended takes a page that asks for it to
 * the sign-in screen (signInAnewOnceEnded). A refusal as the server takes no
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
  signRequest(headers, session);
  const token = session?.token;
  let response = await fetch(serverPath(path), { ...init, headers });
  // A body given as a stream went with the first asking.
  const renewed = init.body instanceof ReadableStream ? null : await renewedSince(response.status, session, token);
  if (renewed) {
    signRequest(headers, renewed);
    response = await fetch(serverPath(path), { ...init, headers });
  }
  if (token) void noteAnswer(response, renewed?.token ?? token);
  await keepRenewedSignIn(response, renewed ?? session);
  if (response.status === 503) lookAtServerStandingNow();
  return response;
}
