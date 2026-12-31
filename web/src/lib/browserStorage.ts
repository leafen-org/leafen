import { loadSession } from "./authSessionStore";
import { serverScopedName } from "./serverOrigin";

// The product's browser storage, and whose each value is.
//
// A device value is how this browser shows the app to whoever uses it: the
// sidebar's width and folded parts, a peek's width, the theme. A person value
// is what one person chose or did on one server: their recent icons, the
// color they last used, the filters they hid, their language and
// display settings. Every account signed in on the same browser keeps its
// own person values, and with no one signed in there are none to read.
//
// A browser that refuses storage — a private window, blocked site data —
// reads nothing and keeps nothing here, and the app works on without it.
//
// What keeps its own storage, as each owns what it keeps and how: the
// server's sign-in (authSessionStore), the server profiles (profileRegistry),
// the local lock (localLockGate), the durable stores and their cross-tab
// notices (localDurableStoreBox, durableJobMemory, outboxCrossTabInvalidation),
// page analytics' anonymous
// visitor (pageAnalyticsBrowserRuntime), the language read before the app
// starts (i18n, kept per person), and the diagnostic switches (the service
// worker's off switch, the presence debug log).

function local(): Storage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

function read(key: string): string | null {
  try {
    return local()?.getItem(key) ?? null;
  } catch {
    return null;
  }
}

function write(key: string, value: string | null) {
  try {
    const storage = local();
    if (!storage) return;
    if (value === null) storage.removeItem(key);
    else storage.setItem(key, value);
  } catch {
    // Full or refused: the value stays for this visit only.
  }
}

/** What a stored text holds as JSON, or null for nothing or what isn't JSON. */
export function parseStored(value: string | null): unknown {
  if (value === null) return null;
  try {
    return JSON.parse(value);
  } catch {
    return null;
  }
}

/** A value this browser keeps for whoever uses it. */
export function deviceValue(name: string): string | null {
  return read(name);
}

/** Keeps a value for whoever uses this browser; null takes it out. */
export function storeDeviceValue(name: string, value: string | null): void {
  write(name, value);
}

export type PersonValueOptions = {
  /** Whose value: the person signed in to the active server when left out. */
  userId?: string | null;
  /** What it is within the person's values: a workspace, a view, a block. */
  part?: string;
};

function personKey(name: string, options: PersonValueOptions): string | null {
  const userId = (options.userId === undefined ? loadSession()?.user.id : options.userId)?.trim();
  if (!userId) return null;
  return serverScopedName(`${name}:${encodeURIComponent(userId)}${options.part === undefined ? "" : `:${options.part}`}`);
}

/**
 * A value a person keeps on this browser. Where the value was kept before
 * it was the person's (`previous`), the first person to read it takes it,
 * and no one else sees it after.
 */
export function personValue(
  name: string,
  options: PersonValueOptions & { previous?: readonly string[] } = {},
): string | null {
  const key = personKey(name, options);
  if (!key) return null;
  const value = read(key);
  if (value !== null) return value;
  for (const previous of options.previous ?? []) {
    if (previous === key) continue;
    const kept = read(previous);
    if (kept === null) continue;
    write(key, kept);
    write(previous, null);
    return kept;
  }
  return null;
}

/** Whether what another tab of this browser changed (a `storage` event's key) is that value of a person. */
export const isPersonValue = (key: string | null, name: string, options: PersonValueOptions) => key !== null && key === personKey(name, options);

/** Keeps a value for a person on this browser; null takes it out. */
export function storePersonValue(name: string, value: string | null, options: PersonValueOptions = {}): void {
  const key = personKey(name, options);
  if (key) write(key, value);
}

/** One name's values of a person by their parts, in no order: every view they picked, by the database's block. */
export function personValues(name: string, userId: string): Record<string, string> {
  const storage = local(), whole = personKey(name, { userId }), values: Record<string, string> = {};
  if (!storage || !whole) return values;
  try {
    for (const key of Object.keys(storage)) {
      if (key.startsWith(`${whole}:`)) values[key.slice(whole.length + 1)] = storage.getItem(key) ?? "";
    }
  } catch {
    // Without storage nothing was kept.
  }
  return values;
}

/** Takes out one name's values of a person, each part's: what this browser keeps of what they read, not of how they like it. */
export function forgetPersonValues(name: string, userId: string): void {
  const storage = local(), whole = personKey(name, { userId });
  if (!storage || !whole) return;
  try {
    for (const key of Object.keys(storage)) if (key === whole || key.startsWith(`${whole}:`)) storage.removeItem(key);
  } catch {
    // Without storage nothing was kept.
  }
}

/**
 * Takes out every value a person kept on this browser, as their account is
 * deleted. Signing out keeps them: they are the person's alone, and come
 * back when they sign in again.
 */
export function removePersonValues(userId: string): void {
  const storage = local();
  const marker = `:${encodeURIComponent(userId.trim())}`;
  if (!storage || marker === ":") return;
  try {
    const keys: string[] = [];
    for (let index = 0; index < storage.length; index += 1) {
      const key = storage.key(index);
      if (key?.includes(marker)) keys.push(key);
    }
    for (const key of keys) storage.removeItem(key);
  } catch {
    // What the browser keeps of the person goes with its site data.
  }
}

/**
 * Lets go of what the retired generation before Leafen kept in this browser
 * ("hanji.*" names, as the workspace and person it last showed), which
 * nothing reads.
 */
export function forgetRetiredGenerationValues(): void {
  const storage = local();
  if (!storage) return;
  try {
    const keys: string[] = [];
    for (let index = 0; index < storage.length; index += 1) {
      const key = storage.key(index);
      if (key?.startsWith("hanji.")) keys.push(key);
    }
    for (const key of keys) storage.removeItem(key);
  } catch {
    // Refused storage keeps them, unread.
  }
}

// The device values that go with a tab to the server's new address, which is
// another origin whose storage can't read this one's (2026-12-02: after the
// address changed, the theme and the sidebar came back as on a new browser):
// how this browser shows the app. They go in the new address's fragment, which
// no server or log sees, as `leafen-device=` — from the band that carries a tab
// on (addressCarry.ts) and the proper address's band (ProperAddressOffer.tsx) —
// or are left under BROUGHT_KEY by the page that takes in what the earlier
// address sends, whatever place it goes on to
// (internal/app/address_handoff_pages.go, whose page at the earlier address
// reads the names here from CARRIED_NAMES_KEY) — and the new address keeps
// them before it draws anything (takeCarriedDeviceValues). What a person keeps here (their
// kept search filters and the like) stays: their words have no place in an address.
const CARRIED_DEVICE_VALUES = [
  "leafen:theme", "leafen:contrast", "leafen:sidebar-width", "leafen:sidebar-collapsed",
  "leafen:row-peek-side-width:v2", "leafen:developer-bar-hidden", "leafen:formula-debug-mode", "leafen:property-access-preview",
];
const CARRY_FRAGMENT = "leafen-device";
const CARRIED_NAMES_KEY = "leafen:device-carried";
const BROUGHT_KEY = "leafen:device-brought";

/** The fragment part that carries this browser's device values to another address, "" when it keeps none. */
export function deviceValuesFragment(): string {
  const values: Record<string, string> = {};
  for (const name of CARRIED_DEVICE_VALUES) {
    const value = read(name);
    if (value !== null) values[name] = value;
  }
  return Object.keys(values).length ? `${CARRY_FRAGMENT}=${encodeURIComponent(JSON.stringify(values))}` : "";
}

/** Keeps the device values this browser brought from another address, and takes them out of the address bar. */
export function takeCarriedDeviceValues(): void {
  write(CARRIED_NAMES_KEY, JSON.stringify(CARRIED_DEVICE_VALUES));
  const brought = read(BROUGHT_KEY);
  if (brought !== null) {
    write(BROUGHT_KEY, null);
    keepDeviceValues(brought);
  }
  // The fragment's other parts stay as they were written: a page's own.
  const parts = window.location.hash.slice(1).split("&");
  const carried = parts.find((part) => part.startsWith(`${CARRY_FRAGMENT}=`));
  if (carried === undefined) return;
  const rest = parts.filter((part) => part !== carried).join("&");
  window.history.replaceState(window.history.state, "", `${window.location.pathname}${window.location.search}${rest ? `#${rest}` : ""}`);
  try {
    keepDeviceValues(decodeURIComponent(carried.slice(CARRY_FRAGMENT.length + 1)));
  } catch {
    // Written by no address of Leafen's.
  }
}

function keepDeviceValues(text: string): void {
  const values = parseStored(text);
  if (!values || typeof values !== "object") return;
  for (const name of CARRIED_DEVICE_VALUES) {
    const value = (values as Record<string, unknown>)[name];
    if (typeof value === "string") write(name, value);
  }
}
