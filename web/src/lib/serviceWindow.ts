import i18next from "i18next";
import { loadSession } from "./authSessionStore";
import { onDesktopWindowEvent } from "./desktopMenuCommands";
import { isPhoneApp, servicesInAppWindow } from "./packagedOrigins";
import { appToastStack } from "./productToast";
import { replaceRoute } from "./router";
import { inTab, openInTab, underTabs } from "./windowTab";

// The Mac and Windows app's window showing the server's services in itself
// (desktop/service_window.go): its title bar, which names the service shown
// and holds the way back to the start screen and the place shown opened on
// the web. The app draws it; this page says what it shows and does what its
// buttons ask (components/serviceChooser/ServiceWindow.tsx). A service beside
// the pages — the messenger, the drive, an installed app — is the server's own
// page, at its own address, in a tab of the window (windowTab.ts).

/** What the title bar says: the service shown and its buttons' names, in this page's language. */
export type ServiceBarWords = {
  name: string;
  start: string;
  services: string;
  onWeb: string;
};

async function call(method: string, ...args: unknown[]): Promise<void> {
  const { Call } = await import("@wailsio/runtime");
  await Call.ByName(`main.ServiceBar.${method}`, ...args);
}

// What the page last said, told in turn: the app hears them as they came.
let telling: Promise<void> = Promise.resolve();

/** Has the window's title bar name the service shown, or be the plain one for none. */
export function tellServiceBar(words: ServiceBarWords | null): void {
  if (!servicesInAppWindow()) return;
  telling = telling.then(() => (words ? call("Show", words) : call("Hide"))).catch(() => undefined);
}

/** Calls `toServices` and `onWeb` as the title bar's buttons are pressed; returns the way to stop. */
export function onServiceBar(toServices: () => void, onWeb: () => void): () => void {
  const stops = [onDesktopWindowEvent("leafen:to-services", toServices), onDesktopWindowEvent("leafen:open-on-web", onWeb)];
  return () => stops.forEach((stop) => stop());
}

/** Where a service's place opened from the app's window went: into a tab of it, to the browser, or nowhere. */
export type ServiceOpened = "window" | "browser" | "failed";

/**
 * Opens a service's place beside the pages — the messenger's, the drive's,
 * an installed app's — from the app's window in a tab of it (windowTab.ts);
 * elsewhere in this computer's browser, signed in as this window is; from the
 * phone's app in the phone's browser, signed in the same way (serviceOnPhone.ts). Every way
 * there from the window's page comes here (commonSignIn.ts openServicePlace,
 * ServiceWindow.tsx, the start screen's cards).
 * `replace`: the address itself was the service's, or a sign-in's on its way
 * there, and the window's own page goes back to its start screen first,
 * where the window comes back to. Where it didn't open, `failed` hears so, or
 * a line says it.
 */
export async function openServiceInWindow(place: string, replace: boolean, failed?: () => void): Promise<ServiceOpened> {
  if (replace) replaceRoute("/");
  const session = loadSession();
  // Into the window it didn't open, or in the browser.
  const notOpened = (inWindow: boolean) => failed ? failed()
    : appToastStack()?.notify(i18next.t(inWindow ? "desktopLanding:openAppFailed" : "desktopLanding:openFailed"), "error");
  const inWindow = servicesInAppWindow();
  try {
    if (underTabs() || inTab()) {
      await openInTab(place);
      return "window";
    }
    if (isPhoneApp()) {
      const { activeServer, openOnPhone } = await import("./serviceOnPhone");
      await openOnPhone(activeServer(), place);
      return "browser";
    }
    const { openInBrowserAt, openInBrowserSignedIn } = await import("./desktopBrowserOpen");
    await (session ? openInBrowserSignedIn(session, place) : openInBrowserAt(place));
    return "browser";
  } catch {
    notOpened(inWindow);
    return "failed";
  }
}

/** openServiceInWindow, for who doesn't wait on it. */
export function openServiceFromWindow(place: string, replace: boolean): void {
  void openServiceInWindow(place, replace);
}

// The app's preferences asked for on a screen they don't open over (the
// server management page's, the account's): the start screen opens them.
let preferencesAsked = false;

/** Has the start screen open the app's preferences as it comes. */
export function askPreferencesOnStart(): void {
  preferencesAsked = true;
}

/** Whether the start screen coming up opens the app's preferences, once. */
export function takePreferencesAsked(): boolean {
  const asked = preferencesAsked;
  preferencesAsked = false;
  return asked;
}
