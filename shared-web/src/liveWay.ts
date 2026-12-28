// Which way a page's live connections go: by WebSockets, or by plain requests
// (liveLine.ts) where a proxy before the server stops them. Many a reverse
// proxy passes a WebSocket on only once it is told to, and a page can't ask
// why one didn't open: so it is found out, and only where it can't be
// anything else — the server answered a plain request, then didn't open a
// WebSocket that says nothing and is refused to no one, then answered
// another. A server that is away, or one that refused only that page's
// connection, isn't taken for it.
//
// Where they open, nothing here is asked: every connection is a WebSocket
// from the start, as before. Where they are found stopped, the browser
// remembers it for the server and its next pages begin by plain requests;
// each still tries a WebSocket now and then, and once one opens they go by
// WebSockets again.
import { closeQuietLines, doorAnswers, liveDoor } from "./liveLine";

/** The browser's own, whatever stands in for it later in an app's page (internal/appframe). */
export const BrowserSocket = globalThis.WebSocket;

const STOPPED_KEY = "leafen.live-line.stopped";
const DOOR_WAIT_MS = 5_000;
// A WebSocket not opened within this, or this many of the server's answers,
// doesn't open: some proxies leave one waiting for good.
const OPEN_WAIT_MS = 8_000;
const OPEN_ANSWERS = 6;
// Found not stopped, it isn't asked again for a while: another connection
// that didn't open is then what it was, one the server refused or lost.
const OPENS_MS = 30_000;
const AWAY_MS = 10_000;
const NO_DOOR_MS = 10 * 60_000;
// While they go by plain requests a WebSocket is tried this long after the
// page's first, and this often after, or as the page shows again.
const FIRST_TRY_MS = 2_000;
const TRY_MS = 5 * 60_000;
const SHOWN_TRY_MS = 30_000;
// Back on WebSockets, a line closes to open as one once it was quiet for this
// long; a call's never are, and ends as it began.
const QUIET_MS = 1_500;

// A page that may keep nothing knows it for itself.
const stoppedHere = new Map<string, number>();
const notUntil = new Map<string, number>();
const asking = new Map<string, Promise<boolean>>();
const trying = new Set<string>();

function remembered(): Record<string, number> {
  try {
    const kept: unknown = JSON.parse(localStorage.getItem(STOPPED_KEY) ?? "{}");
    return typeof kept === "object" && kept !== null ? kept as Record<string, number> : {};
  } catch {
    return {};
  }
}

function remember(server: string, stopped: boolean): void {
  if (stopped) stoppedHere.set(server, Date.now());
  else stoppedHere.delete(server);
  try {
    const kept = remembered();
    if (stopped) kept[server] = Date.now();
    else delete kept[server];
    if (Object.keys(kept).length) localStorage.setItem(STOPPED_KEY, JSON.stringify(kept));
    else localStorage.removeItem(STOPPED_KEY);
  } catch {
    // Known while the page is open.
  }
}

/** Whether a server's WebSockets are known to be stopped on the way: its connections begin by plain requests. */
export function goesByRequests(server: string): boolean {
  if (!stoppedHere.has(server) && !(server in remembered())) return false;
  comeBack(server);
  return true;
}

/**
 * Tries whether a WebSocket opens to a server at all; `answerMs` is how long its answers take. The server hears which
 * address of its it was tried at, and `none`, that its door didn't answer there.
 */
function opens(server: string, answerMs: number, none = false): Promise<boolean> {
  return new Promise((done) => {
    let socket: WebSocket;
    try {
      socket = new BrowserSocket(server.replace(/^http/u, "ws") + `${liveDoor.tried}?at=${encodeURIComponent(server)}${none ? "&door=none" : ""}`);
    } catch {
      // Kept from trying by the page's own policy: nothing says a proxy stops them.
      return done(true);
    }
    const end = (opened: boolean) => {
      window.clearTimeout(late);
      socket.onopen = socket.onclose = null;
      socket.close();
      done(opened);
    };
    const late = window.setTimeout(() => end(false), Math.max(OPEN_WAIT_MS, answerMs * OPEN_ANSWERS));
    socket.onopen = () => end(true);
    socket.onclose = () => end(false);
  });
}

async function find(server: string): Promise<boolean> {
  const not = (forMs: number) => {
    notUntil.set(server, Date.now() + forMs);
    return false;
  };
  if (navigator.onLine === false) return not(0);
  const began = performance.now(), answered = await doorAnswers(server, DOOR_WAIT_MS);
  if (answered !== "yes") return not(answered === "none" ? NO_DOOR_MS : AWAY_MS);
  if (await opens(server, performance.now() - began)) return not(OPENS_MS);
  if (await doorAnswers(server, DOOR_WAIT_MS) !== "yes") return not(AWAY_MS);
  remember(server, true);
  return true;
}

/** Finds whether a server's WebSockets are stopped on the way, asked after one didn't open. */
export function findStopped(server: string): Promise<boolean> {
  if (goesByRequests(server)) return Promise.resolve(true);
  if (Date.now() < (notUntil.get(server) ?? 0)) return Promise.resolve(false);
  let found = asking.get(server);
  if (!found) {
    found = find(server).finally(() => asking.delete(server));
    asking.set(server, found);
  }
  return found;
}

/**
 * How live connections go at an address of a server's, looked at from this browser: by "websockets", by plain
 * "requests" as WebSockets are stopped, by "none" of them though the server answers there, or "unknown". What the
 * settings say of the address (web/src/lib/addressLive.ts); no page's own connections go by it.
 */
export async function liveWayAt(server: string, answers: () => Promise<boolean>): Promise<"websockets" | "requests" | "none" | "unknown"> {
  if (window.location.protocol === "https:" && server.startsWith("http:")) return "unknown";
  if (!await answers()) return "unknown";
  const began = performance.now(), door = await doorAnswers(server, DOOR_WAIT_MS);
  if (await opens(server, performance.now() - began, door !== "yes")) return "websockets";
  return !await answers() ? "unknown" : door === "yes" ? "requests" : "none";
}

/** Tries a WebSocket now and then while a server's go by plain requests, and has them go by WebSockets again once one opens. */
function comeBack(server: string): void {
  if (trying.has(server) || typeof document === "undefined") return;
  trying.add(server);
  let timer = window.setTimeout(attempt, FIRST_TRY_MS), triedAt = performance.now(), busy = false;
  const shown = () => { if (document.visibilityState === "visible" && performance.now() - triedAt > SHOWN_TRY_MS) void attempt(); };
  document.addEventListener("visibilitychange", shown);
  async function attempt() {
    if (busy) return;
    busy = true;
    window.clearTimeout(timer);
    triedAt = performance.now();
    if (document.visibilityState === "visible" && await opens(server, 0)) {
      document.removeEventListener("visibilitychange", shown);
      trying.delete(server);
      remember(server, false);
      closeAsQuiet(server);
      return;
    }
    busy = false;
    timer = window.setTimeout(attempt, TRY_MS);
  }
}

function closeAsQuiet(server: string): void {
  if (!closeQuietLines(server, QUIET_MS)) window.setTimeout(() => closeAsQuiet(server), QUIET_MS);
}
