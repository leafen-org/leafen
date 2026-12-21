import { findOpen, openPlace, START_PLACE, type OpenAt, type WindowTabs } from "./tabs";

// The one way anything opens in the app's window: the start screen's icons,
// a notice pressed, the command search's pick, a leafen: link, a link from
// one app to another. Whoever asks says where the tab goes; where the
// address itself goes — a tab of the window's, or this computer's browser —
// is decided here alone, so no caller keeps a rule of its own.

/** Who asks, which says where a place not open yet comes: last, or right beside the tab the press was in. */
export type OpenFrom =
  /** The app itself: a notice, the command search, a leafen: link. The start screen's icons too, whose own tab becomes the place. */
  | "app"
  /** A link pressed in a tab's page. */
  | "tab"
  /** A tab's own "open on the web", which is the browser whatever the place. */
  | "web";

/** Where an address goes: a tab, the browser, or nowhere — an address the window has no business with. */
export type AddressGoes = "tab" | "browser" | "nowhere";

// What a server keeps under its own address that a person does in the
// browser on purpose: signing in to another service and agreeing to one, and
// a sign-in by a provider. The browser has their sign-ins there, and the page
// that started it waits for its way back.
const IN_BROWSER = [/^\/auth\//u, /^\/oauth\//u, /^\/api\//u, /^\/messenger\/(?:oauth|openid)\//u];

/**
 * Where an address goes. `servers` are the origins of the servers the window
 * is signed in to, its own pages' origin among them: everything there is a
 * tab's — the pages, every service, every app installed, without one being
 * named — but the places above. Anything else on the web, and what another
 * program opens (a mail address, a phone number), is the browser's.
 */
export function whereAddressGoes(address: string, servers: readonly string[], here: string): AddressGoes {
  let parsed: URL;
  try {
    parsed = new URL(address, here);
  } catch {
    return "nowhere";
  }
  if (parsed.protocol === "mailto:" || parsed.protocol === "tel:") return "browser";
  if (parsed.username || parsed.password) return "nowhere";
  const origin = parsed.origin === "null" ? `${parsed.protocol}//${parsed.host}` : parsed.origin;
  if (servers.includes(origin)) return IN_BROWSER.some((place) => place.test(parsed.pathname)) ? "browser" : "tab";
  return parsed.protocol === "http:" || parsed.protocol === "https:" ? "browser" : "nowhere";
}

export type Opening = { goes: AddressGoes; address: string; tabs: WindowTabs };

/**
 * Opens an address: the tabs as they come to be, or the browser's to open
 * with the tabs as they were. A place open already is gone to, unless
 * `again` asks for it once more; `again` is the person's own doing (a press
 * for a new tab), never a default.
 */
export function openAddress(tabs: WindowTabs, address: string, { from, servers, here, again = false, ...known }: {
  from: OpenFrom;
  servers: readonly string[];
  /** The address of the page that asked, which a link written without its server is read against. */
  here: string;
  again?: boolean;
  name?: string;
  icon?: string;
  profile?: string;
  user?: string;
}): Opening {
  const goes = address === START_PLACE ? "tab" : from === "web" ? "browser" : whereAddressGoes(address, servers, here);
  const whole = address === START_PLACE || goes === "nowhere" ? address : new URL(address, here).href;
  if (goes !== "tab") return { goes, address: whole, tabs };
  const at: OpenAt = from === "tab" ? "beside" : "last";
  return { goes, address: whole, tabs: openPlace(tabs, whole, { at, again, ...known }) };
}

/** Whether a place is open in a tab: the window comes forward to it rather than anything new opening. */
export const isOpen = (tabs: WindowTabs, address: string): boolean => Boolean(findOpen(tabs, address));
