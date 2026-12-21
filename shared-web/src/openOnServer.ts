// A signed-in screen of the server counts its person as having the server
// open while it is in view, whichever app it is: it holds one socket the
// server counts them by (internal/app/person_open_socket.go), as the pages'
// own sockets are counted. So the server's first-setup link and status name
// the address an administrator logs in at, rather than print a one-time
// code, while they have only the account page, a service or an app open.
// A hidden page holds none — the person isn't looking at it —, and one that
// comes back into view opens it again; a dropped one opens again after a
// pause twice as long each time, up to half a minute.
// A server of an earlier release, which the app's window may be signed in to,
// has no such socket: it is asked of one that never opened, and then left
// alone until the page is shown anew.
// A service's screen hears by it that something of the person's there changed
// (hearServer): the socket says which services the page hears of as it opens,
// and the server says only that, never what — the screen reads what by the
// service's own API. One opened again, or the page shown again, is told so too,
// for what changed while it wasn't open. Its address, what it says and what
// it is told, and the services a page may hear of, are its contract's
// (contracts/open-screen-wire.json).
import { loadSession } from "./authSessionStore";
import type { openScreenSocket, OpenScreenChanged, OpenScreenHearing, OpenScreenHears } from "./openScreenWire.generated";
import { PACKAGED_ORIGINS } from "./packagedOrigins";
import { serverPath, serverWebSocketUrl } from "./serverOrigin";
import { SOCKET_LOGGED_OUT, socketProtocols } from "./socketSignIn";

const SOCKET_PATH = "/api/leafen/v1/account/open-socket" satisfies `/api/leafen/v1${typeof openScreenSocket.path}`;
const RETRY_FIRST_MS = 1_000;
const RETRY_MOST_MS = 30_000;

let holding: (() => void) | null = null;
let live: WebSocket | null = null;
const hearing = new Map<OpenScreenHears, Set<() => void>>();

/** Says to an open socket which services' changes the page hears of. */
function sayHearing(): void {
  if (live?.readyState === WebSocket.OPEN) live.send(JSON.stringify({ hears: [...hearing.keys()] } satisfies OpenScreenHearing));
}

function told(service?: OpenScreenHears): void {
  for (const [name, listeners] of hearing) if (!service || name === service) for (const listener of listeners) listener();
}

/**
 * Has `listener` told whenever something of the person's in a service may have
 * changed elsewhere — and as the socket opens again — while the page holds the
 * server open (holdOpenOnServer). Answers how to stop.
 */
export function hearServer(service: OpenScreenHears, listener: () => void): () => void {
  const listeners = hearing.get(service) ?? new Set();
  const first = !hearing.has(service);
  hearing.set(service, listeners.add(listener));
  if (first) sayHearing();
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0 && hearing.get(service) === listeners) (hearing.delete(service), sayHearing());
  };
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
  const open = () => {
    window.clearTimeout(timer);
    const token = loadSession()?.token;
    if (stopped || socket || !token || document.visibilityState !== "visible") return;
    const opened = new WebSocket(serverWebSocketUrl(SOCKET_PATH), socketProtocols(() => loadSession()?.token ?? token));
    socket = opened;
    let openedAt = 0;
    opened.onopen = () => {
      openedAt = Date.now();
      live = opened;
      if (hearing.size) (sayHearing(), told());
    };
    opened.onmessage = (message) => {
      try {
        const said = JSON.parse(String(message.data)) as Partial<OpenScreenChanged>;
        if (said.type === "changed" && said.service) told(said.service);
      } catch {
        // Not a message of the server's; nothing to do.
      }
    };
    opened.onclose = (event) => {
      if (live === opened) live = null;
      if (socket !== opened) return;
      socket = null;
      // Its sign-in ended: not opened again until the page is shown anew.
      if (stopped || event.code === SOCKET_LOGGED_OUT) return;
      // One that stayed open a while starts again from a second.
      const pause = openedAt && Date.now() - openedAt > RETRY_MOST_MS ? RETRY_FIRST_MS : wait;
      wait = Math.min(pause * 2, RETRY_MOST_MS);
      const next = window.setTimeout(open, pause);
      timer = next;
      if (!openedAt && PACKAGED_ORIGINS.includes(window.location.origin)) void serverLacksSocket().then((lacks) => { if (lacks) window.clearTimeout(next); });
    };
  };
  const shown = () => {
    if (document.visibilityState === "visible") {
      wait = RETRY_FIRST_MS;
      open();
      return;
    }
    window.clearTimeout(timer);
    const closing = socket;
    socket = null;
    closing?.close();
  };
  document.addEventListener("visibilitychange", shown);
  open();
  holding = () => {
    stopped = true;
    holding = null;
    window.clearTimeout(timer);
    document.removeEventListener("visibilitychange", shown);
    const closing = socket;
    socket = null;
    closing?.close();
  };
  return holding;
}
