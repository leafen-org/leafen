// The apps installed on the server that open and make files in the drive, as
// Google's Drive UI integration offers them: under Open with, under New ›
// More, and in Settings › Manage apps. The drive's apps resource lists them
// for the person (installed_apps.go) — those they let use the drive
// (authorized) and those they haven't yet, which Connect more apps offers;
// an app their unit keeps from the drive isn't listed at all. An app opens at
// its address with Google's state, and works on the files as the person.
import { openPlace } from "../shell/openPlace";
import { useEffect, useState } from "react";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { DriveFile } from "../api";
import { refusalOf } from "../refusals";

export type AppMake = { key: string; name: string; mimeType: string; fileExtension: string };

export type InstalledApp = {
  id: string;
  name: string;
  shortDescription?: string;
  authorized: boolean;
  useByDefault: boolean;
  productUrl: string;
  openUrlTemplate?: string;
  createInFolderTemplate?: string;
  primaryMimeTypes: string[];
  secondaryMimeTypes: string[];
  primaryFileExtensions: string[];
  secondaryFileExtensions: string[];
  icons: { category: string; iconUrl: string; size: number }[];
  leafenMakes?: AppMake[];
  leafenSharedDrives?: boolean;
};

let asked: Promise<void> | null = null;
let known: InstalledApp[] = [];
const listeners = new Set<() => void>();

/** Forgets them, as someone else signs in or the person connects or disconnects one. */
export function forgetInstalledApps(): void {
  asked = null;
  known = [];
  for (const listener of listeners) listener();
}

/** Asks once a page which there are; again after forgetInstalledApps. */
export function knowInstalledApps(): Promise<void> {
  asked ??= fetchSignedIn("/drive/v3/apps?fields=items")
    .then(async (response) => {
      if (!response.ok) return;
      const { items } = (await response.json()) as { items: InstalledApp[] };
      known = items.filter((app) => app.id.startsWith("app:"));
      for (const listener of listeners) listener();
    })
    .catch(() => undefined);
  return asked;
}

// Coming back to the page asks again: the person may have connected an app,
// or let it go, in its own tab.
if (typeof window !== "undefined") {
  window.addEventListener("focus", () => {
    if (!asked) return;
    asked = null;
    void knowInstalledApps();
  });
}

/** Calls back as the list comes; answers how to stop. */
export function onInstalledApps(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

/** All of them, as last known. */
export function installedApps(): InstalledApp[] {
  return known;
}

const ending = (file: Pick<DriveFile, "name">) => /\.([a-z0-9]+)$/iu.exec(file.name)?.[1]?.toLowerCase() ?? "";

/** Whether an app opens a file: by its type or its ending, first or second; in a shared drive only if it says it does. */
export function opensFile(app: InstalledApp, file: Pick<DriveFile, "name" | "mimeType" | "driveId">, primaryOnly = false): boolean {
  if (!app.openUrlTemplate || (file.driveId && !app.leafenSharedDrives)) return false;
  const types = primaryOnly ? app.primaryMimeTypes : [...app.primaryMimeTypes, ...app.secondaryMimeTypes];
  const endings = primaryOnly ? app.primaryFileExtensions : [...app.primaryFileExtensions, ...app.secondaryFileExtensions];
  return types.includes(file.mimeType) || endings.includes(ending(file));
}

/** The apps the person connected that open a file. */
export function appsFor(file: Pick<DriveFile, "name" | "mimeType" | "driveId">): InstalledApp[] {
  return known.filter((app) => app.authorized && opensFile(app, file));
}

/** The apps installed that open a file which the person hasn't connected: Open with suggests them. */
export function suggestedFor(file: Pick<DriveFile, "name" | "mimeType" | "driveId">): InstalledApp[] {
  return known.filter((app) => !app.authorized && opensFile(app, file));
}

/** The app a file opens in by the person's choice (Use by default), if any. */
export function defaultAppFor(file: Pick<DriveFile, "name" | "mimeType" | "driveId">, defaults: string[]): InstalledApp | undefined {
  return known.find((app) => app.authorized && defaults.includes(app.id) && opensFile(app, file, true));
}

/** Opens a file in an app, in a tab of its own as the original does. */
export function openInApp(app: InstalledApp, file: Pick<DriveFile, "id">): void {
  if (!app.openUrlTemplate) return;
  const at = new URL(app.openUrlTemplate.replace("{ids}", encodeURIComponent(file.id)), window.location.href);
  openPlace(at.pathname + at.search);
}

/** Has an app make a file of a kind in a folder. */
export function makeInApp(app: InstalledApp, make: AppMake, folder: string): void {
  if (!app.createInFolderTemplate) return;
  const address = new URL(app.createInFolderTemplate.replace("{folderId}", encodeURIComponent(folder)), window.location.href);
  const state = JSON.parse(address.searchParams.get("state") ?? "{}") as Record<string, unknown>;
  address.searchParams.set("state", JSON.stringify({ ...state, mimeType: make.mimeType }));
  openPlace(address.pathname + address.search);
}

/** Opens an app for the person to connect: its own page, where the server asks them to let it use the drive. */
export function connectApp(app: InstalledApp): void {
  const product = new URL(app.productUrl, window.location.href);
  openPlace(product.pathname + product.search);
}

/** The app's picture, or none. */
export function appIcon(app: InstalledApp): string | undefined {
  return app.icons[0]?.iconUrl;
}

/** Takes back the person's leave for an app to use the drive (Disconnect from Drive). */
export async function disconnectApp(app: InstalledApp): Promise<void> {
  const slug = new URL(app.productUrl, window.location.href).pathname.split("/")[2] ?? "";
  const response = await fetchSignedIn(`/a/${encodeURIComponent(slug)}/_/allow?service=drive`, { method: "DELETE" });
  if (!response.ok) throw await refusalOf(response);
  forgetInstalledApps();
  await knowInstalledApps();
}

/** The apps as they're known, kept up as the list comes or changes. */
export function useInstalledApps(): InstalledApp[] {
  const [apps, setApps] = useState(known);
  useEffect(() => {
    const stop = onInstalledApps(() => setApps(known));
    void knowInstalledApps().then(() => setApps(known));
    return stop;
  }, []);
  return apps;
}
