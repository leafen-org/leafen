import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import { activeProfileId } from "./profileRegistry";
import { pagesAddress } from "./pagesAddressSpace.mjs";
import { fetchRuntimeConfig } from "./runtimeConfigService";
import { hasPublishedAddress, linkOrigin, serverOrigin, unreachedPublishedAddress } from "./serverOrigin";
import type { Session } from "@/types";

async function call(method: string, ...args: unknown[]): Promise<void> {
  const { Call } = await import("@wailsio/runtime");
  await Call.ByName(`main.LocalBrowser.${method}`, ...args);
}

/**
 * Where this computer's browser opens the window's server — this
 * computer's own or another one the app is signed in to: its outside
 * address, the one other devices open it at, whenever it has one that still
 * reaches it; else the address the window reaches it at.
 */
export async function browserOrigin(): Promise<string> {
  await fetchRuntimeConfig();
  return hasPublishedAddress() && !unreachedPublishedAddress() ? linkOrigin() : serverOrigin();
}

/**
 * The place a path of the window's opens at on its server, once the server
 * has answered (browserOrigin): in the form that server reads the pages'
 * addresses in (pagesAddressSpace.mjs), the window's own address made
 * before it first answered included.
 */
const serverPlace = (path: string) => pagesAddress(path);

/**
 * Opens a page of the window's server in this computer's browser, signed
 * in: at browserOrigin, on the page of a one-time device code the window
 * makes there, which signs that browser in as a device of the window's
 * account (desktop/local_browser.go) and goes on at `path`; a browser
 * already signed in to this account goes straight there, and the code ends
 * unused (components/auth/ownDeviceLink.ts). A code the browser wasn't
 * opened for is ended at once. Where the server's rules make no device code
 * for the account, the page opens at its own sign-in. The app marks the
 * address with its mark for this computer on that server (the window's
 * profile), so that browser leaves the menu bar's notices to the app.
 */
export async function openInBrowserSignedIn(session: Session, path: string): Promise<void> {
  const origin = await browserOrigin();
  let made: { id: string; code: string } | null = null;
  try {
    made = await api.createDeviceCode(session);
  } catch (caught) {
    if (!(caught instanceof LeafenApiError) || caught.status !== 403) throw caught;
    await call("OpenPageAt", activeProfileId(), origin, serverPlace(path));
    return;
  }
  try {
    await call("OpenDevicePageAt", activeProfileId(), origin, made.code, serverPlace(path));
  } catch (caught) {
    void api.cancelDeviceCode(session, made.id).catch(() => undefined);
    throw caught;
  }
}

/**
 * Where the window's server's pages start in the browser: the entrance it
 * names (lib/pagesEntrance.ts), past its service chooser at the root; a
 * server of a version before the chooser names none and starts its pages at
 * its root, which a company's server the app is signed in to may still be.
 */
export async function serverPagesPath(): Promise<string> {
  const { config } = await fetchRuntimeConfig();
  return config.pagesEntrance || "/";
}

/** Opens a page of the window's server in this computer's browser at browserOrigin, as signed in there already. */
export async function openInBrowserAt(path: string): Promise<void> {
  await call("OpenPageAt", activeProfileId(), await browserOrigin(), serverPlace(path));
}

/**
 * Whether the pages open on the web as the app starts, in place of its
 * window's start screen (desktop/pages_at_launch.go).
 */
export async function pagesAtLaunch(): Promise<boolean> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName("main.LocalBrowser.PagesAtLaunch") === true;
}

/** Whether this start of the app asks its start screen to open the pages on the web, once (desktop/pages_at_launch.go). */
export async function takePagesAtLaunch(): Promise<boolean> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName("main.LocalBrowser.TakePagesAtLaunch") === true;
}

/** Keeps the person's choice of the pages as the app starts, and says it as kept. */
export async function setPagesAtLaunch(atLaunch: boolean): Promise<boolean> {
  const { Call } = await import("@wailsio/runtime");
  return await Call.ByName("main.LocalBrowser.SetPagesAtLaunch", atLaunch) === true;
}
