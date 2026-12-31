// Which server answers at an address. Another one may come to answer there
// for a while — a new install started at the port, an empty volume mounted
// by mistake — and it takes no sign-in of the server before it. Its "Login
// required" read as that server ending the sign-in: every window open in the
// browser forgot it within seconds, and stayed signed out once the server was
// back. So every answer names its server (its mark, internal/app/server_mark.go),
// a sign-in's token names the one that gave it, and every request of a page
// passes here, as the page's own fetch, before it goes and as it is answered:
//
// - what comes back from another server than the sign-in's is no answer to
//   it. The request fails as one the server never answered, so what waits for
//   the server goes on waiting, and nothing reads it as signed out, restored,
//   gone or refused;
// - while another server is known to be here, nothing goes to it with the
//   sign-in: the address is asked without one first (its health), until the
//   sign-in's own server answers there again;
// - a sign-in that ended at its own server ends as ever, at that answer.
//
// A token from before marks names no server, and goes as it did; its next
// renewal names one (auth_session_renewal.go). What a request can't tell by
// itself — a live connection's close (liveSocket.ts), an upload that tells its
// progress — asks here (reachesItsServer, signInsServerHere). A Leafen that
// names no server at all, one from before marks, may be the sign-in's own put
// back to an earlier version: it is taken as that one, as it always was.
import { liveServer } from "./liveServer";
import { serverOrigin } from "./serverOrigin";
import { tokenServer } from "./signInTokens";
import { SOCKET_LOGGED_OUT, socketToken } from "./socketSignIn";

const MARK = "x-leafen-server";
const HEALTH = "/api/leafen/v1/health";
// What the page reads with no sign-in and takes as its own server's: whether it answers, its data's history, its name and settings.
const OF_THE_PAGES_SERVER = new Set([HEALTH, "/api/leafen/v1/runtime-config"]);
const SIGNED_OUT = new Set(["LEAFEN_UNAUTHORIZED", "LEAFEN_AUTH_SESSION_INVALID"]);
const KEPT = "leafen:v2:server-here:";
const ANSWER_MS = 10_000;
// Requests that wait to go ask once between them.
const ASKED_WITHIN_MS = 1_000;
const LOOK_FIRST_MS = 1_000;
const LOOK_MOST_MS = 15_000;

type Fetch = typeof globalThis.fetch;

/** A request that met another server than its sign-in's, or wasn't sent to it: it fails as one the server never answered, and in a browser's words for that, by which the screens know it. */
export class AnotherServerError extends TypeError {
  override readonly name = "AnotherServerError";
  constructor() {
    super("Failed to fetch: another server answers at this address.");
  }
}

// The server that answers at each address, kept for every tab and the next page once one there wasn't the sign-in's:
// none is kept for an address that only ever had its own.
const met = new Map<string, string>();
function serverAt(origin: string): string | null {
  try {
    const kept = window.localStorage.getItem(KEPT + origin);
    if (kept !== null) return kept;
  } catch {
    // Without storage this page alone knows.
  }
  return met.get(origin) ?? null;
}

const followers = new Set<() => void>();
function told(): void {
  for (const follower of [...followers]) follower();
}

function noteServerAt(origin: string, mark: string): void {
  const heard = silent && origin === serverOrigin();
  if (heard) silent = false;
  if (serverAt(origin) === mark && !heard) return;
  met.set(origin, mark);
  try {
    window.localStorage.setItem(KEPT + origin, mark);
  } catch {
    // Known to this page alone.
  }
  told();
  lookWhileAnother();
}

let signInHere: () => string = () => "";
/** Has the page's own sign-in read by `token` ("" for none): the sign-in store says it (authSessionStore.ts). */
export function pageSignsInWith(token: () => string): void {
  signInHere = token;
}

// Whether nothing answered there when it was last asked: the other server is gone too, and its place is as any server's that is away.
let silent = false;

/** Whether another server than the one that gave this token was last found at an address, whatever answers there now: nothing goes there with it before its own does (reachesItsServer). */
export function anothersPlace(token: string, origin = serverOrigin()): boolean {
  const own = tokenServer(token), here = own ? serverAt(origin) : null;
  return here !== null && here !== own;
}

/** Whether another server than the one that gave this token (the page's own sign-in, by default) answers at the page's server's address. */
export function anotherServerHere(token = signInHere()): boolean {
  return !silent && anothersPlace(token);
}

/** Hears the server found at an address change, in this tab or another; answers how to stop. */
export function followServerHere(change: () => void): () => void {
  followers.add(change);
  return () => { followers.delete(change); };
}

// The browser's own fetch, whatever the page puts before it later.
let browserFetch: Fetch = globalThis.fetch?.bind(globalThis);

// Which server answers there now, asked with no sign-in: its mark, "" for a Leafen that names none, null where nothing that is Leafen answers.
const asking = new Map<string, { at: number; server: Promise<string | null> }>();
function askServerAt(origin: string, anew = false): Promise<string | null> {
  const last = asking.get(origin);
  if (last && !anew && performance.now() - last.at < ASKED_WITHIN_MS) return last.server;
  const server = browserFetch(origin + HEALTH, { cache: "no-store", credentials: "omit", signal: AbortSignal.timeout(ANSWER_MS) }).then(async (answer) => {
    const said = answer.ok ? await answer.json() as { server?: unknown; dataEpoch?: unknown } | null : null;
    if (typeof said?.dataEpoch !== "string") return null;
    return answer.headers.get(MARK) ?? (typeof said.server === "string" ? said.server : "");
  }).catch(() => null);
  const asked = { at: performance.now(), server };
  asking.set(origin, asked);
  void server.then((here) => {
    // From its answer on, for a server that is slow to give one.
    asked.at = performance.now();
    if (origin !== serverOrigin() || silent === (here === null)) return;
    silent = here === null;
    if (serverAt(origin) !== null) told();
  });
  return server;
}

/** Whether the server that gave this token answers at the address now, as it says itself; one that names no server is taken at its word (true). */
export async function signInsServerHere(token: string, origin = serverOrigin()): Promise<boolean> {
  const own = tokenServer(token);
  if (!own) return true;
  const said = await askServerAt(origin, true), here = said === "" ? own : said;
  if (here !== null && (here !== own || serverAt(origin) !== null)) noteServerAt(origin, here);
  return here === null || here === own;
}

/** Whether a request with this token may go to the address: at once, but while another server is known to be there, once its own answers again. */
export async function reachesItsServer(token: string, origin = serverOrigin()): Promise<boolean> {
  if (!anothersPlace(token, origin)) return true;
  const own = tokenServer(token), said = await askServerAt(origin), here = said === "" ? own : said;
  if (here !== null) noteServerAt(origin, here);
  return here === own;
}

/** Whether an answer to a request with this token is its own server's: another's is noted, and is no answer to it. */
export async function answeredByItsServer(token: string, answer: Response, origin = serverOrigin()): Promise<boolean> {
  const own = tokenServer(token);
  if (!own) return true;
  const mark = answer.headers.get(MARK);
  if (mark === own) return true;
  if (mark === null) {
    // Its name left out on the way, or a Leafen from before marks: asked where another was here, or the answer would end the sign-in.
    if (anothersPlace(token, origin)) return signInsServerHere(token, origin);
    if (answer.status !== 401) return true;
    const said = await answer.clone().json().catch(() => null) as { error?: { code?: unknown } } | null;
    return typeof said?.error?.code !== "string" || !SIGNED_OUT.has(said.error.code) || await signInsServerHere(token, origin);
  }
  noteServerAt(origin, mark);
  return false;
}

let answered = false;
/** Whether the sign-in's own server answered a request of this page made with it. */
export const signInAnswered = (): boolean => answered;

const BEARER = /^Bearer\s+(\S+)$/iu;
function tokenOf(input: RequestInfo | URL, init: RequestInit | undefined): string {
  const headers = init?.headers ?? (typeof Request !== "undefined" && input instanceof Request ? input.headers : undefined);
  if (!headers) return "";
  return BEARER.exec(new Headers(headers).get("authorization") ?? "")?.[1] ?? "";
}

// Whether an answer is one the browser kept from when another server was at the address, the sign-in's own being there now:
// a listed app's screenshot has one address on every server, and is kept for a week. Only what was given is kept, and
// another server gives a sign-in it doesn't know nothing, so nothing else is asked about.
async function keptOfAnothers(token: string, input: RequestInfo | URL, init: RequestInit | undefined, answer: Response, origin: string): Promise<boolean> {
  const own = tokenServer(token), mark = answer.headers.get(MARK);
  if (!answer.ok || mark === null || mark === own) return false;
  const method = init?.method ?? (typeof Request !== "undefined" && input instanceof Request ? input.method : "GET");
  return method.toUpperCase() === "GET" && await askServerAt(origin) === own;
}

/** Sends a request by `send`, to its sign-in's own server alone, and gives that server's answer alone (above). */
export async function sentToItsServer(send: Fetch, input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  let token = tokenOf(input, init);
  const address = new URL(typeof input === "string" || input instanceof URL ? input : input.url, window.location.href);
  const asked = !token && address.origin === serverOrigin() && OF_THE_PAGES_SERVER.has(address.pathname);
  if (asked) token = signInHere();
  if (!tokenServer(token)) return send(input, init);
  if (!asked && !await reachesItsServer(token, address.origin)) throw new AnotherServerError();
  let answer = await send(input, init);
  if (!asked && await keptOfAnothers(token, input, init, answer, address.origin)) {
    void answer.body?.cancel().catch(() => undefined);
    answer = await send(input, { ...init, cache: "reload" });
  }
  if (!await answeredByItsServer(token, answer, address.origin)) {
    void answer.body?.cancel().catch(() => undefined);
    throw new AnotherServerError();
  }
  answered ||= !asked;
  // The page's server answers again where another did.
  const mark = answer.headers.get(MARK);
  if (asked && mark && serverAt(address.origin) !== null) noteServerAt(address.origin, mark);
  return answer;
}

// While another server is here for the page's own sign-in, the address is looked at again by itself, a page in view alone:
// the others hear of it from that one, and look as they are shown.
let pause = LOOK_FIRST_MS;
let timer: ReturnType<typeof setTimeout> | undefined;
function lookWhileAnother(): void {
  clearTimeout(timer);
  if (!anothersPlace(signInHere())) {
    pause = LOOK_FIRST_MS;
    return;
  }
  if (document.visibilityState === "hidden") return;
  timer = setTimeout(() => {
    pause = Math.min(LOOK_MOST_MS, pause * 2);
    void reachesItsServer(signInHere()).then(lookWhileAnother);
  }, pause);
}
function lookNow(): void {
  if (!anothersPlace(signInHere()) || document.visibilityState === "hidden") return;
  pause = LOOK_FIRST_MS;
  void reachesItsServer(signInHere()).then(lookWhileAnother);
}

/** Puts it all under the page's fetch and its live connections, as this file first comes: with the sign-in store, so before anything of a page has a sign-in to send. */
function watchServerHere(): void {
  if (typeof window === "undefined" || typeof document === "undefined" || typeof browserFetch !== "function") return;
  browserFetch = globalThis.fetch.bind(globalThis);
  globalThis.fetch = (input, init) => sentToItsServer(browserFetch, input, init);
  liveServer.opens = (offers, origin) => (anothersPlace(socketToken(offers), origin) ? reachesItsServer(socketToken(offers), origin) : null);
  liveServer.closed = (code, offers, origin) => (code === SOCKET_LOGGED_OUT && socketToken(offers) ? signInsServerHere(socketToken(offers), origin) : null);
  window.addEventListener("storage", (event) => {
    if (event.key?.startsWith(KEPT)) (told(), lookWhileAnother());
  });
  window.addEventListener("online", lookNow);
  document.addEventListener("visibilitychange", lookNow);
  // Known from another tab, or from before this page: looked at once its sign-in is read.
  setTimeout(lookNow, 0);
}

watchServerHere();
