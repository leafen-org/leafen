// A signed-in screen of the server counts its person as having the server
// open while it is in view, whichever app it is: it holds one socket the
// server counts them by (internal/app/person_open_socket.go), as the pages'
// own sockets are counted. So the server's first-setup link and status name
// the address an administrator logs in at, rather than print a one-time
// code, while they have only the account page, a service or an app open.
// A hidden page holds none — the person isn't looking at it —, and one that
// comes back into view opens it again; a dropped one opens again after a
// pause twice as long each time, up to half a minute — and as the network is
// back, at once and anew: what it was open over may be gone without a word.
// A server of an earlier release, which the app's window may be signed in to,
// has no such socket: it is asked of one that never opened, and then left
// alone until the page is shown anew.
// A service's screen hears by it that something of the person's there changed
// (hearServer): the socket says which services the page hears of as it opens,
// and the server says only that, never what — the screen reads what by the
// service's own API. One opened again, or the page shown again, is told so too,
// for what changed while it wasn't open. The page's first opens a moment
// after its screens read what they show, or before they hear of anything: it
// offers to be told what they missed meanwhile, and a server that agrees says,
// as they first say what they hear of, how long ago the first of them came, the
// services that changed for them since — or that it can't tell, and they read
// all again — rather than have them read again what they read a moment before
// (2026-12-22: the start screen read its places twice as it came). Its address,
// what it says and what it is told, and the services a page may hear of, are
// its contract's (contracts/open-screen-wire.json).
import { loadSession } from "./authSessionStore";
import { LiveSocket } from "./liveSocket";
import type { openScreenSocket, OpenScreenChanged, OpenScreenHearing, OpenScreenHears, OpenScreenMissed } from "./openScreenWire.generated";
import { PACKAGED_ORIGINS } from "./packagedOrigins";
import { serverPath, serverWebSocketUrl } from "./serverOrigin";
import { SOCKET_LOGGED_OUT, socketProtocols } from "./socketSignIn";

const SOCKET_PATH = "/api/leafen/v1/account/open-socket" satisfies `/api/leafen/v1${typeof openScreenSocket.path}`;
const MISSED_PROTOCOL = "leafen.missed";
const RETRY_FIRST_MS = 1_000;
const RETRY_MOST_MS = 30_000;
// Those whose network is back together don't all come in one moment.
const SPREAD_MS = 1_000;

/**
 * Why a screen is told: the server said something of the person's changed
 * ("changed"); the socket opened again, or the server couldn't say what
 * changed before, and something may have ("opened"); or the page's first
 * socket opened, by a server that doesn't say what changed before it, as the
 * screen had just read what it shows ("came").
 */
export type ServerHeard = "changed" | "opened" | "came";

let holding: (() => void) | null = null;
let live: WebSocket | null = null;
// Whether a socket of this page opened before, and one open now still owes the
// server how long ago its screens came, as they first say what they hear of.
let openedBefore = false;
let owesUnheard = false;
const hearing = new Map<OpenScreenHears, Set<(why: ServerHeard) => void>>();
// When the page's screens began to hear, the first of those hearing now.
let hearingSince = 0;

/** Says to an open socket which services' changes the page hears of. */
function sayHearing(): void {
  if (live?.readyState !== WebSocket.OPEN) return;
  const saying: OpenScreenHearing = { hears: [...hearing.keys()] };
  if (owesUnheard && hearing.size) (saying.unheard = Math.max(0, Math.round(performance.now() - hearingSince)), owesUnheard = false);
  live.send(JSON.stringify(saying));
}

function told(why: ServerHeard, service?: OpenScreenHears): void {
  for (const [name, listeners] of hearing) if (!service || name === service) for (const listener of listeners) listener(why);
}

/**
 * Has `listener` told whenever something of the person's in a service may have
 * changed elsewhere — and as the socket opens again, for what may have
 * changed while it wasn't open — while the page holds the server open
 * (holdOpenOnServer), and why (ServerHeard). Answers how to stop.
 */
export function hearServer(service: OpenScreenHears, listener: (why: ServerHeard) => void): () => void {
  const listeners = hearing.get(service) ?? new Set();
  const first = !hearing.has(service);
  if (hearing.size === 0) hearingSince = performance.now();
  hearing.set(service, listeners.add(listener));
  if (first) sayHearing();
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0 && hearing.get(service) === listeners) (hearing.delete(service), sayHearing());
  };
}

const endedListeners = new Set<() => void>();

/**
 * Has `listener` told once the server closed the page's socket as the sign-in
 * it opened with ended — logged out from another device, its password
 * changed, its account closed —, or opened it to say so of one that ended
 * while the page was hidden. A screen that asks the server nothing while it
 * stays open hears of it here alone (2026-12-22: the start screen said it was
 * connected until something on it was pressed), and asks then whether its own
 * sign-in is over, as a newer one may be held by now. Answers how to stop.
 */
export function hearSignInEnded(listener: () => void): () => void {
  endedListeners.add(listener);
  return () => void endedListeners.delete(listener);
}

// A socket that never opened doesn't say why; a plain request of its address does.
async function serverLacksSocket(): Promise<boolean> {
  try {
    return (await fetch(serverPath(SOCKET_PATH), { cache: "no-store" })).status === 404;
  } catch {
    return false;
  }
}

/** Holds the page's count while it is in view; once a page, however often it is asked. Answers how to let it go. */
export function holdOpenOnServer(): () => void {
  if (holding) return holding;
  if (typeof document === "undefined" || typeof WebSocket === "undefined") return () => undefined;
  let socket: WebSocket | null = null;
  let stopped = false;
  let wait = RETRY_FIRST_MS;
  let timer = 0;
  // Left alone until the page is shown anew: its sign-in ended, or the server has no such socket.
  let left = false;
  const open = () => {
    window.clearTimeout(timer);
    const token = loadSession()?.token;
    if (stopped || socket || !token || document.visibilityState !== "visible") return;
    const protocols = socketProtocols(() => loadSession()?.token ?? token);
    // The page's first offers to hear what its screens missed (above); one opened again doesn't.
    const opened = new LiveSocket(serverWebSocketUrl(SOCKET_PATH), openedBefore ? protocols : [MISSED_PROTOCOL, ...protocols]);
    socket = opened;
    let openedAt = 0;
    opened.onopen = () => {
      openedAt = Date.now();
      live = opened;
      const first = !openedBefore;
      openedBefore = true;
      owesUnheard = opened.protocol === MISSED_PROTOCOL;
      if (owesUnheard) sayHearing();
      else if (hearing.size) (sayHearing(), told(first ? "came" : "opened"));
    };
    opened.onmessage = (message) => {
      try {
        const said = JSON.parse(String(message.data)) as Partial<OpenScreenChanged> | Partial<OpenScreenMissed>;
        if (said.type === "changed" && "service" in said && said.service) told("changed", said.service);
        // The server can't tell what changed before its screens heard: they read all again.
        else if (said.type === "missed") told("opened");
      } catch {
        // Not a message of the server's; nothing to do.
      }
    };
    opened.onclose = (event) => {
      if (live === opened) live = null;
      if (socket !== opened) return;
      socket = null;
      if (stopped) return;
      // Its sign-in ended: not opened again until the page is shown anew.
      if (event.code === SOCKET_LOGGED_OUT) {
        left = true;
        for (const listener of [...endedListeners]) listener();
        return;
      }
      // One that stayed open a while starts again from a second.
      const pause = openedAt && Date.now() - openedAt > RETRY_MOST_MS ? RETRY_FIRST_MS : wait;
      wait = Math.min(pause * 2, RETRY_MOST_MS);
      const next = window.setTimeout(open, pause);
      timer = next;
      if (!openedAt && PACKAGED_ORIGINS.includes(window.location.origin)) void serverLacksSocket().then((lacks) => { if (lacks) (left = true, window.clearTimeout(next)); });
    };
  };
  const shown = () => {
    if (document.visibilityState === "visible") {
      wait = RETRY_FIRST_MS;
      left = false;
      open();
      return;
    }
    letGo();
  };
  const letGo = () => {
    window.clearTimeout(timer);
    const closing = socket;
    socket = null;
    if (live === closing) live = null;
    closing?.close();
  };
  const online = () => {
    if (left || document.visibilityState !== "visible") return;
    letGo();
    wait = RETRY_FIRST_MS;
    timer = window.setTimeout(open, Math.random() * SPREAD_MS);
  };
  document.addEventListener("visibilitychange", shown);
  window.addEventListener("online", online);
  open();
  holding = () => {
    stopped = true;
    holding = null;
    document.removeEventListener("visibilitychange", shown);
    window.removeEventListener("online", online);
    letGo();
  };
  return holding;
}
