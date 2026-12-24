// The server this client works with. A client a server serves works with
// that server; a packaged client, whose page comes from the app itself,
// works with its active profile's server and sets it here.

let chosen: string | null = null;
// What keeps the chosen server's stored data apart: its origin, or the
// packaged client's own name for a profile whose address may change (the
// local server's port).
let chosenIdentity: string | null = null;
// Where the server serving this page now answers, once its address changed
// under the open page. What the page stores stays under the address it opened
// at until it opens at the new one (reloadAtRest).
let movedTo: string | null = null;

function pageOrigin(): string {
  return typeof window === "undefined" ? "http://localhost" : window.location.origin;
}

/** The active server's origin. */
export function serverOrigin(): string {
  return chosen ?? movedTo ?? pageOrigin();
}

const movedListeners = new Set<() => void>();

/** Sends this page's own requests to where its server now answers. */
export function noteServerMovedTo(origin: string): void {
  if (movedTo === origin) return;
  movedTo = origin;
  for (const listener of [...movedListeners]) listener();
}

/** Hears this page's server answer at another address (noteServerMovedTo): its live connections open there. */
export function onServerMovedTo(listener: () => void): () => void {
  movedListeners.add(listener);
  return () => { movedListeners.delete(listener); };
}

/** Whether the app window was pointed at its server, rather than being served by it. */
export function serverChosenForPage(): boolean {
  return chosen !== null;
}

/** The active server's identity for what the client stores of it. */
export function serverIdentity(): string {
  return chosen ? chosenIdentity ?? chosen : pageOrigin();
}

/**
 * Points the client at another server, or back at the one serving the page;
 * a packaged client may name the profile its stored data keeps under.
 */
export function setServerOrigin(origin: string | null, identity?: string): void {
  chosen = origin ? new URL(origin).origin : null;
  if (chosen === pageOrigin()) chosen = null;
  chosenIdentity = chosen && identity ? identity : null;
}

/**
 * An address on the active server, for the client's own requests: relative
 * while that server serves the page, absolute on another server.
 */
export function serverPath(path: string): string {
  const other = chosen ?? movedTo;
  return other ? new URL(path, other).toString() : path;
}

// The address the active server is reached at from anywhere — the one its
// administrator wrote, or its tunnel's — when its settings say one.
let published: { server: string; address: string; fault: PublishedAddressFault } | null = null;

/** What the server's public settings (runtime-config) say of its public address. */
type PublishedAddressSaid = { publicAddress?: unknown; publicAddressUnreached?: unknown; publicAddressCheck?: unknown };

/**
 * Why links made at the server's public address lead nowhere: "start", its
 * start settings' address no longer reaches it (after a hosting platform
 * renamed it: server_address_reaches_here.go); "chosen", the server's own
 * check of the address chosen in its settings found it doesn't open there
 * (server_public_address_check.go); "" where nothing says so — a check still
 * out, or an issuer that only the server's computer doesn't trust, as a
 * company's own, which its people's devices may.
 */
export type PublishedAddressFault = "start" | "chosen" | "";

export function publishedAddressFault(said: PublishedAddressSaid): PublishedAddressFault {
  if (said.publicAddressUnreached === true) return "start";
  const check = said.publicAddressCheck;
  return typeof check === "string" && !["", "checking", "untrusted"].includes(check) ? "chosen" : "";
}

/** The public address where it leads to the server, "" where there is none or it doesn't: what agents are given, and what says the server opens from outside. */
export function publishedAddressReached(said: PublishedAddressSaid): string {
  return typeof said.publicAddress === "string" && !publishedAddressFault(said) ? said.publicAddress : "";
}

/** The public address once the server knows it opens on any device, "" until then: what a phone is offered. */
export function publishedAddressOpen(said: PublishedAddressSaid): string {
  return said.publicAddressCheck ? "" : publishedAddressReached(said);
}

/**
 * Records the active server's public address, from its runtime settings,
 * and what keeps the links made at it from the server.
 */
export function setPublishedAddress(address: string, fault: PublishedAddressFault = ""): void {
  let origin = "";
  try {
    origin = address ? new URL(address).origin : "";
  } catch {
    origin = "";
  }
  published = origin ? { server: serverOrigin(), address: origin, fault } : null;
}

/**
 * Reads the active server's public address from its public settings and
 * records it (setPublishedAddress), for a screen whose links others open: a
 * service's screens call it as they start, as the documents read it with the
 * rest of those settings. Unanswered, links stay at the address the page
 * reaches the server by.
 */
export async function loadPublishedAddress(): Promise<void> {
  const config = await readRuntimeConfig();
  if (!config) return;
  setPublishedAddress(typeof config.publicAddress === "string" ? config.publicAddress : "", publishedAddressFault(config));
}

// The last reading of the server's public settings, from when it was asked
// for: a service's screens read them as they start, for the public address
// (above) and the server's standing (serverStanding.ts), which takes that
// reading for its first look — where a browser has only six requests out at
// once to a server over HTTP/1.1 — and reads anew after.
let configRead: { at: number; settled: boolean; config: Promise<Record<string, unknown> | null> } | null = null;

/**
 * The server's public settings (runtime-config), null where they didn't come:
 * the reading on its way, or one asked for at most `within` ms ago, else read now.
 */
export function readRuntimeConfig(within = 0): Promise<Record<string, unknown> | null> {
  if (configRead && (!configRead.settled || performance.now() - configRead.at <= within)) return configRead.config;
  const read = {
    at: performance.now(),
    settled: false,
    config: fetch(serverPath("/api/leafen/v1/runtime-config"), { cache: "no-store" })
      .then(async (response) => (response.ok ? ((await response.json()) as Record<string, unknown>) : null))
      .then((config) => {
        if (config?.triesApps === true) void import("./triesMark").then(({ markTries }) => markTries(config)).catch(() => undefined);
        return config;
      })
      .catch(() => null)
      .finally(() => {
        read.settled = true;
      }),
  };
  configRead = read;
  return read.config;
}

/** The public address links are made with when it leads nowhere (publishedAddressFault), else "": the page itself opened there, it does. */
export function unreachedPublishedAddress(): string {
  return published && published.server === serverOrigin() && published.fault && published.address !== serverOrigin() ? published.address : "";
}

/** Whether that address is the start settings', which only where the server is started changes. */
export function unreachedIsStartAddress(): boolean {
  return published?.fault === "start";
}

function publishedOrigin(): string {
  return published && published.server === serverOrigin() ? published.address : "";
}

// The active server's earlier addresses that forward to it now (2026-10-20).
let earlier: { server: string; addresses: string[] } | null = null;

/** Records the active server's earlier addresses, from its runtime settings. */
export function setEarlierAddresses(addresses: readonly string[]): void {
  const origins = addresses.flatMap((address) => {
    try {
      return [new URL(address).origin];
    } catch {
      return [];
    }
  });
  earlier = origins.length ? { server: serverOrigin(), addresses: origins } : null;
}

// Other addresses a link may name the active server by (server_own_origins.go):
// the quick tunnels' it had before, which nothing answers at any more, and
// its computer's own names (127.0.0.1) at its port. A link written at one
// names one of its pages all the same.
let linked: { server: string; addresses: string[] } | null = null;

/** Records the addresses a link may name the active server by, from its runtime settings. */
export function setLinkedAddresses(addresses: readonly string[]): void {
  const origins = addresses.flatMap((address) => {
    try {
      return [new URL(address).origin];
    } catch {
      return [];
    }
  });
  linked = origins.length ? { server: serverOrigin(), addresses: origins } : null;
}

/** Whether a link at an origin may name the active server's page: one of its addresses besides its own (setLinkedAddresses). */
export function isLinkedServerOrigin(origin: string): boolean {
  return origin !== "" && linked?.server === serverOrigin() && linked.addresses.includes(origin);
}

/**
 * Whether an origin is the active server's: its own, its public address, or
 * an earlier one that forwards to it — a link written at the old address
 * opens here.
 */
export function isActiveServerOrigin(origin: string): boolean {
  return origin === serverOrigin() || (origin !== "" && origin === publishedOrigin())
    || (origin !== "" && earlier?.server === serverOrigin() && earlier.addresses.includes(origin));
}

/**
 * An absolute address on the active server, as a link others open needs:
 * at its public address when it has one.
 */
export function serverUrl(path: string): string {
  return new URL(path, linkOrigin()).toString();
}

/** The origin links others open are made at (serverUrl). */
/** Whether the server has a public address of its own: mail it sends can carry links only then. */
export function hasPublishedAddress(): boolean {
  return publishedOrigin() !== "";
}

export function linkOrigin(): string {
  return publishedOrigin() || serverOrigin();
}

/**
 * A storage name for the active server's data: as it is while the serving
 * server is active, the page's own origin keeping servers apart, and marked
 * with the server for a packaged client, whose one origin holds every
 * profile's data.
 */
export function serverScopedName(name: string): string {
  return chosen ? serverScopedNameFor(name, serverIdentity()) : name;
}

/** The storage name another server profile keeps the same data under. */
export function serverScopedNameFor(name: string, identity: string): string {
  return `${name}@${encodeURIComponent(identity)}`;
}

/** The active server's WebSocket address for a path. */
export function serverWebSocketUrl(path: string): string {
  return serverOrigin().replace(/^http/u, "ws") + path;
}
