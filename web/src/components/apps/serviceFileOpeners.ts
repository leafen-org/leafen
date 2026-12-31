import { useEffect, useState } from "react";
import { request } from "@/apiTransport";
import type { UsableApp } from "@/appPlatformWire.generated";
import { workspaceMembershipOperations, type ServiceFileOpener, type ServiceFileOpeners } from "@/workspaceMembershipWire.generated";
import { answeredUnlessAway } from "@/lib/serverReach";
import type { Session } from "@/types";
import { latestReads, useUsableAppList } from "./useUsableApps";

// The services beside the pages that open the pages' files of their kinds —
// the office's Word, Excel, PowerPoint and Hangul editors — read from the
// server (GET /file-openers, internal/app service_file_openers.go) in every
// build, the one without the app platform too. A file's apps are the apps
// installed for it and then these, so an app an administrator or a person
// chose opens a file first and a service's stays under "이 앱으로 열기"; a
// service is no app, and lists nothing among the person's apps.

/** A service's opener, shaped as an app's so a file's places list it beside the apps: it names no install. */
export type FileOpenerApp = UsableApp & {
  /** The service that opens the file and where its screen is for the person; none for an installed app. */
  service?: { name: string; screen: string; alpha?: boolean };
};

// One reading for every place that asks within a few seconds, as the apps' list is read.
const FRESH_MS = 10_000;
let cached: { token: string; at: number; reading: Promise<FileOpenerApp[]> } | null = null;

function asApps(openers: readonly ServiceFileOpener[]): FileOpenerApp[] {
  return openers.map((opener) => ({
    installId: "", appId: "", slug: opener.slug, name: opener.name, description: {}, tenancyKey: "", tenancyName: "",
    fileOpeners: [{ key: opener.key, name: opener.name, types: opener.types, edit: opener.edit, newFiles: opener.newFiles }],
    service: { name: opener.service, screen: opener.screen, ...(opener.alpha ? { alpha: true } : {}) },
  }));
}

/** The services' openers for the person; with `anew`, as the server says them now. */
export function readServiceFileOpeners(session: Session, anew = false): Promise<FileOpenerApp[]> {
  const now = Date.now();
  if (!anew && cached && cached.token === session.token && now - cached.at < FRESH_MS) return cached.reading;
  const { method, path } = workspaceMembershipOperations.listServiceFileOpeners;
  const reading = answeredUnlessAway(request<ServiceFileOpeners>(path, { method }, session)).then((listed) => asApps(listed.openers ?? []));
  cached = { token: session.token, at: now, reading };
  reading.catch(() => { if (cached?.reading === reading) cached = null; });
  return reading;
}

/** Whether an app of a file's list is a service's opener rather than an installed app. */
export function isServiceOpener(app: UsableApp): app is FileOpenerApp & { service: NonNullable<FileOpenerApp["service"]> } {
  return Boolean((app as FileOpenerApp).service);
}

/**
 * What opens a file for the person: the installed apps that open files, then
 * the services' openers, and whether both lists have been read.
 */
export function useFileOpenerApps(session: Session | null | undefined, enabled = true): { apps: FileOpenerApp[]; loaded: boolean } {
  const usable = useUsableAppList(session, enabled);
  const [services, setServices] = useState<{ token: string; apps: FileOpenerApp[] } | null>(null);
  useEffect(() => {
    if (!session || !enabled) return;
    let live = true;
    const latest = latestReads()();
    readServiceFileOpeners(session).then((apps) => { if (live && latest()) setServices({ token: session.token, apps }); },
      // A server that doesn't answer leaves the services' openers out; the apps' list says what it can.
      () => { if (live) setServices({ token: session.token, apps: [] }); });
    return () => { live = false; };
  }, [enabled, session]);
  const theirs = services && session && services.token === session.token ? services.apps : [];
  return { apps: [...usable.apps, ...theirs], loaded: usable.loaded && services !== null };
}
