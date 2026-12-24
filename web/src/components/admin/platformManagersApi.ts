import type { Session } from "@/types";
import { fetchFromPlatform } from "@/lib/appPlatform";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";
import { platformAnswered } from "./platformAnswered";
import type { PlatformPerson } from "./platformAskedApi";

// Who manages an app on the app platform (internal/platform/managers.go): the
// server's administrators, or the people one was passed on to.

/** Who manages an app: without `handed` the server's administrators do. */
export type PlatformManagers = {
  handed: boolean;
  /** Those it was passed on to; one whose account can't log in now is `off`. */
  people?: (PlatformPerson & { off?: boolean })[];
  /** None of them can log in: no one manages it, and no one sees its files. */
  nobody?: boolean;
  /** Who last changed that, and when. */
  by?: string;
  at?: string;
};

/** A line of what was done of an app's management, as both sides read it (managers_log.go). */
export type PlatformManagedLine = {
  id: number; at: string; did: string; by?: string; people?: string[]; version?: string; app?: string; backup?: string; dropped?: boolean; managers?: "stayed" | "backup" | "unknown";
};

/** An app passed on that isn't here while some of its files are: its data was deleted, or with `restored` the backup restored hasn't it. */
export type PlatformLeftManaged = { id: string; name: string; managers: PlatformManagers; restored?: boolean };

/** An app someone manages; `alone`, no one else can now. */
export type PlatformManaged = { id: string; slug: string; name: string; alone?: boolean; removed?: boolean };

const sent = (body: object): RequestInit => ({ method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

/** Passes an app on to people, all who manage it from then on. */
export async function setPlatformManagers(session: Session, appId: string, people: readonly string[]) {
  return platformAnswered<{ managers: PlatformManagers }>(await fetchSignedIn("/a/_platform/api/admin/managers", sent({ app: appId, people }), session));
}

/** Makes an app the server's administrators' again. */
export async function takePlatformManagers(session: Session, appId: string) {
  return platformAnswered<{ managers: PlatformManagers }>(await fetchSignedIn("/a/_platform/api/admin/managers", sent({ app: appId, takeBack: true }), session));
}

/** What was done of an app's management, the latest first, a window at a time. */
export async function readPlatformManaged(session: Session, appId: string, before?: number, signal?: AbortSignal) {
  const query = new URLSearchParams({ app: appId, ...(before ? { before: String(before) } : {}) });
  return platformAnswered<{ lines: PlatformManagedLine[]; next?: number }>(await fetchFromPlatform(`/a/_platform/api/managed/log?${query}`, { signal }, session));
}

/**
 * The apps no one but this person can manage now, before their account goes:
 * the reader's own without `person`. None where the server has no apps, or is
 * from before they were passed on.
 */
export async function soleManaged(session: Session, person?: string): Promise<PlatformManaged[]> {
  try {
    const path = person === undefined ? "/a/_platform/api/managed" : `/a/_platform/api/admin/managed?${new URLSearchParams({ person })}`;
    const { apps } = await platformAnswered<{ apps: PlatformManaged[] }>(await fetchFromPlatform(path, {}, session));
    return apps.filter((app) => app.alone);
  } catch {
    // An account goes whether or not this could be read: the administrators are told of an app left with no one.
    return [];
  }
}

/** The people the reader finds here, for an app of theirs. */
export async function findManagedChoices(session: Session, appId: string, find: string) {
  return platformAnswered<{ people: PlatformPerson[]; more: boolean }>(await fetchFromPlatform(`/a/_platform/api/managed/choices?${new URLSearchParams({ app: appId, find })}`, {}, session));
}

/** Passes the reader's own part in managing an app to someone, or with no one gives it back to the server's administrators. */
export async function passPlatformManaged(session: Session, appId: string, to: string) {
  return platformAnswered<object>(await fetchSignedIn("/a/_platform/api/managed/pass", sent(to ? { app: appId, to } : { app: appId, giveBack: true }), session));
}
