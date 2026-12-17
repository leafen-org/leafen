import i18next from "i18next";
import { api } from "@/api";
import { LeafenApiError } from "@/apiTransport";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../shared-web/src/signedInRequests";
import { loadSession } from "./authSessionStore";
import { onDesktopWindowEvent } from "./desktopMenuCommands";
import { servicesInAppWindow } from "./packagedOrigins";
import { appToastStack } from "./productToast";
import { activeProfileId } from "./profileRegistry";
import { replaceRoute } from "./router";
import { fetchRuntimeConfig } from "./runtimeConfigService";
import { serverIdentity, serverOrigin } from "./serverOrigin";

// The Mac and Windows app's window showing the server's services in itself
// (desktop/service_window.go): its title bar, which names the service shown
// and holds the way back to the start screen and the place shown opened on
// the web. The app draws it; this page says what it shows and does what its
// buttons ask (components/serviceChooser/ServiceWindow.tsx), and says where
// it is, for the app to open the window there again as it next starts
// (desktop/window_place.go). A service
// beside the pages — the messenger, the drive, an installed app — is the
// server's own page, at its own address: the window goes there, signed in by
// a device code this page makes, and the app draws the bar while it is there
// (desktop/service_visit.go).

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

/**
 * Where the app's window is, which the app keeps for it to open there as the
 * app next starts (desktop/window_place.go): a place's path on a server — that
 * server's name here (serverIdentity), its profile and the account there.
 */
export type KeptWindowPlace = { profile: string; server: string; user: string; path: string };

/**
 * Has the app keep where the window is: a place of the pages, on the active
 * server as this account; none (null) for its start screen and the screens it
 * doesn't open at again. Told in turn with the title bar, so a visit to a
 * service, which the app keeps itself, comes after it.
 */
export function keepWindowPlace(place: string | null, userId: string): void {
  if (!servicesInAppWindow()) return;
  const kept: KeptWindowPlace = place ? { profile: activeProfileId(), server: serverIdentity(), user: userId, path: place }
    : { profile: "", server: "", user: "", path: "" };
  telling = telling.then(() => call("KeepPlace", kept)).catch(() => undefined);
}

/** The place the window opened at as the app started — where it was as the app last ended —, given once in the app's run; null for its start screen. */
export async function takeWindowStartPlace(): Promise<KeptWindowPlace | null> {
  if (!servicesInAppWindow()) return null;
  try {
    const { Call } = await import("@wailsio/runtime");
    const place = await Call.ByName("main.ServiceBar.TakeStartPlace") as Record<string, unknown> | null;
    if (!place || ![place.profile, place.server, place.user, place.path].every((value) => typeof value === "string")) return null;
    return place as KeptWindowPlace;
  } catch {
    return null;
  }
}

/** Calls `toServices` and `onWeb` as the title bar's buttons are pressed; returns the way to stop. */
export function onServiceBar(toServices: () => void, onWeb: () => void): () => void {
  const stops = [onDesktopWindowEvent("leafen:to-services", toServices), onDesktopWindowEvent("leafen:open-on-web", onWeb)];
  return () => stops.forEach((stop) => stop());
}

/** The title bar's words on a service's page, with the name of each service by the path it answers under. */
type VisitWords = {
  start: string;
  services: string;
  onWeb: string;
  sending: string;
  leaving: string;
  stop: string;
  names: Record<string, string>;
};

// The paths of the services the title bar names, by the word in this page's
// catalog: the office's editors each by the kind of file they open, the
// longest path a place is under naming it (desktop/service_visit.go nameAt).
const SERVICE_NAMES: Record<string, string> = {
  "/messenger/": "messenger", "/chat/": "messenger", "/drive/": "drive", "/office/": "officeDocument",
  "/office/document": "officeDocument", "/office/spreadsheets": "officeSpreadsheets", "/office/presentation": "officePresentation",
  "/office/hwp": "officeHwp", "/a/_platform/": "serverTitle",
};

/** The installed apps' names by their paths, for the window to name one it goes on to; none where the server didn't say. */
async function installedAppNames(session: Session): Promise<Record<string, string>> {
  try {
    const { config } = await fetchRuntimeConfig();
    if (!config.services?.includes("platform")) return {};
    const response = await fetchSignedIn("/a/_platform/api/cards", {}, session);
    if (!response.ok) return {};
    const { cards = [] } = (await response.json()) as { cards?: { name?: unknown; path?: unknown }[] };
    return Object.fromEntries(cards.filter((card) => typeof card.name === "string" && typeof card.path === "string" && card.path.startsWith("/a/"))
      .map((card) => [card.path as string, card.name as string]));
  } catch {
    return {};
  }
}

async function visitWords(session: Session): Promise<VisitWords> {
  const t = i18next.getFixedT(null, "desktopLanding");
  const names: Record<string, string> = Object.fromEntries(Object.entries(SERVICE_NAMES).map(([path, key]) => [path, t(key)]));
  const installed = await installedAppNames(session);
  return {
    start: t("startScreen"), services: t("switchService"), onWeb: t("openOnWeb"),
    sending: t("sendingFirst"), leaving: t("sendingLeave"), stop: t("sendingStop"),
    names: { ...names, ...installed },
  };
}

// The services the window was sent to and couldn't reach, each told once.
const waitingToOpen = new Set<() => void>();
let hearingNotOpened = false;

/**
 * Sends the app's window to a service's place on its server
 * (desktop/service_visit.go): signed in there as this window is, by a
 * one-time device code — or at the server's own sign-in where its rules make
 * none. Says false where the app doesn't take it there, and fails where the
 * server didn't answer; true once the
 * window is on its way — whose page then leaves, or hears it couldn't
 * (`failed`).
 */
async function visitService(session: Session, place: string, failed: () => void): Promise<boolean> {
  if (!servicesInAppWindow()) return false;
  // The code and the title bar's words are asked for at once.
  const [made, words] = await Promise.all([
    api.createDeviceCode(session).catch((caught: unknown) => {
      if (caught instanceof LeafenApiError && caught.status === 403) return null;
      throw caught;
    }),
    visitWords(session),
  ]);
  const asked = { origin: serverOrigin(), profile: activeProfileId(), server: serverIdentity(), user: session.user.id, code: made?.code ?? "", place, words };
  if (!hearingNotOpened) {
    hearingNotOpened = true;
    onDesktopWindowEvent("leafen:service-not-opened", () => {
      const told = [...waitingToOpen];
      waitingToOpen.clear();
      told.forEach((tell) => tell());
    });
  }
  waitingToOpen.add(failed);
  const sent = telling.then(() => call("OpenService", asked)).then(() => true, () => false);
  telling = sent.then(() => undefined);
  if (await sent) return true;
  waitingToOpen.delete(failed);
  if (made) void api.cancelDeviceCode(session, made.id).catch(() => undefined);
  return false;
}

/** Where a service's place opened from the app's window went: into the window, to the browser, or nowhere. */
export type ServiceOpened = "window" | "browser" | "failed";

/**
 * Opens a service's place beside the pages — the messenger's, the drive's,
 * an installed app's — from the app's window: in the window itself
 * (visitService), else in this computer's browser, signed in as this window
 * is. Every way there from the window's page comes here (commonSignIn.ts
 * openServicePlace, ServiceWindow.tsx, the start screen's cards).
 * `replace`: the address itself was the service's, or a sign-in's on its way
 * there, and the window's own page goes back to its start screen first,
 * where the window comes back to. Where it didn't open, `failed` hears so —
 * then or once the window couldn't reach the server — or a line says it.
 */
export async function openServiceInWindow(place: string, replace: boolean, failed?: () => void): Promise<ServiceOpened> {
  if (replace) replaceRoute("/");
  const session = loadSession();
  // Into the window it didn't open, or in the browser.
  const notOpened = (inWindow: boolean) => failed ? failed()
    : appToastStack()?.notify(i18next.t(inWindow ? "desktopLanding:openAppFailed" : "desktopLanding:openFailed"), "error");
  const inWindow = servicesInAppWindow();
  try {
    if (session && await visitService(session, place, () => notOpened(true))) return "window";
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
