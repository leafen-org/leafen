import { fetchFromPlatform } from "@/lib/appPlatform";
import type { Session } from "@/types";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import { platformAnswered as answered } from "./platformAnswered";
import type { PlatformStorage } from "./platformAppsApi";
import type { PlatformManagers } from "./platformManagersApi";

/** What an app's bundle has in it, made or as the log says it (internal/platform/takeout.go). */
export type PlatformExportHolds = {
  tables: number; rows: number; people: number; files: number;
  /** Documents of the rooms it keeps. */
  rooms?: number;
  /** Files a data protection rule keeps from the reader, what couldn't be read, and that the drive was off, so its files aren't there. */
  kept?: number; missed?: number; filesOff?: boolean;
};
/** One zip of a bundle; taken once it was downloaded whole. */
export type PlatformExportPart = { bytes: number; taken?: boolean };
export type PlatformExportBundle = PlatformExportHolds & {
  state: "making" | "ready" | "failed";
  /** Why one failed: disk_low, or failed. */
  why?: string;
  /** Another is being made first; how far this one is. */
  waits?: boolean; percent: number;
  /** The moment its data is of, and when it goes. */
  moment?: string; ends?: string;
  parts: PlatformExportPart[];
};
/** One time an app's data was exported (taken_out), or a part of it downloaded (fetched). */
export type PlatformExportLine = PlatformExportHolds & { at: string; did: "taken_out" | "fetched"; by?: string; bytes?: number; part?: number };
/** A bundle of an app's data that wasn't downloaded yet: whether it is the reader's own, and until when it is there, though the data is deleted. */
export type PlatformUntaken = { yours: boolean; ends: string };
/** An app removed whose data the platform keeps until it is deleted. */
export type PlatformRemoved = { id: string; name: string; removedAt: string; storageBytes: number; storage?: PlatformStorage; managers?: PlatformManagers;
  takesOut?: boolean; untaken?: PlatformUntaken };
/** An app whose data was deleted, and that the reader exported before: the bundle is there until it ends. */
export type PlatformTaken = { id: string; name: string; ends: string };
/**
 * How the reader's bundle of an app stands, null for none, and the last times
 * its data was exported; and of making one, but while one is being made, what
 * it takes of the server's disk at most and what there is, and whether the app
 * keeps rooms, and files in the drive, which is off. gone: the app's data was
 * deleted since, and the bundle is all there is.
 */
export type PlatformExport = { takeout: PlatformExportBundle | null; before: PlatformExportLine[];
  needs?: number; room?: number; rooms?: boolean; files?: boolean; filesOff?: boolean; gone?: boolean };

const PATH = "/a/_platform/api/admin/takeout";

/**
 * The app whose export window the address asks for (`?export=app:<slug>`, as
 * the notice that its bundle is made does), "" for none; asked once, so the
 * address no longer says it when the page is loaded again.
 */
export function takeAskedExport(): string {
  const address = new URL(window.location.href), asked = address.searchParams.get("export") ?? "";
  if (!asked) return "";
  address.searchParams.delete("export");
  window.history.replaceState(window.history.state, "", `${address.pathname}${address.search}${address.hash}`);
  return asked;
}

const post = (body: Record<string, unknown>): RequestInit => ({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

export async function readPlatformExport(session: Session, appId: string, signal?: AbortSignal) {
  return answered<PlatformExport>(await fetchFromPlatform(`${PATH}?${new URLSearchParams({ app: appId })}`, { signal }, session));
}

export async function beginPlatformExport(session: Session, appId: string) {
  return answered<PlatformExport>(await fetchSignedIn(PATH, post({ app: appId }), session));
}

/** Stops the making of a bundle, or deletes one made. */
export async function dropPlatformExport(session: Session, appId: string) {
  return answered<PlatformExport>(await fetchSignedIn(`${PATH}/drop`, post({ app: appId }), session));
}

/** An address one part of the bundle downloads from, for ten minutes. */
export async function addressPlatformExport(session: Session, appId: string, part: number) {
  return answered<{ url: string; expires: string }>(await fetchSignedIn(`${PATH}/part`, post({ app: appId, part }), session));
}
