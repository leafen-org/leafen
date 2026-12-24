// A file's versions as the editor's history reads them: their list, the
// words they are shown under, and their bytes. A large file's versions hold
// nearly the same bytes — a document of pictures differs by its text — so a
// version asked for after another comes as its difference from that one
// (differences.ts), which the drive knows without reading either.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Approval, ApprovalList } from "./approvalsWire.generated";
import { differenceType, joined } from "./differences";
import { t } from "./i18n";
import { refusalOf } from "./refusals";
import type { Revision, RevisionChange, RevisionList } from "./revisionsWire.generated";
import { answerOf, type Content } from "./wopi";

/** The most letters a version's name takes, in its name box and in the Name current version window. */
export const versionNameLongest = 80;

/** A version, with the fields the history asks for of it: its name, and how an editor made it. */
export type Version = Pick<Revision, "id" | "modifiedTime"> & Partial<Pick<Revision, "keepForever" | "name" | "saveKind" | "lastModifyingUser">>;

const at = (fileId: string) => `/drive/v3/files/${encodeURIComponent(fileId)}/revisions`;

/** Every version of the file, oldest first. */
export async function allVersions(fileId: string): Promise<Version[]> {
  const all: Version[] = [];
  const query = new URLSearchParams({ pageSize: "200", fields: "nextPageToken,revisions(id,name,modifiedTime,keepForever,saveKind,lastModifyingUser)" });
  for (;;) {
    const response = await fetchSignedIn(`${at(fileId)}?${query}`);
    if (!response.ok) throw await refusalOf(response);
    const page = (await response.json()) as Pick<RevisionList, "nextPageToken"> & { revisions: Version[] };
    all.push(...page.revisions);
    if (!page.nextPageToken) return all;
    query.set("pageToken", page.nextPageToken);
  }
}

/** Gives a version a name, or with "" takes it away. */
export async function nameVersion(fileId: string, id: string, name: string): Promise<void> {
  await answerOf(await fetchSignedIn(`${at(fileId)}/${encodeURIComponent(id)}`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name } satisfies RevisionChange),
  }));
}

/**
 * Those of the versions approvals are of, oldest first: the one that was the
 * file's when an approval was asked for, and the one it ended with approved.
 */
export async function approvedVersions(fileId: string, oldestFirst: Version[]): Promise<Set<string>> {
  // All of them, page after page: a file's approvals are few, and one left out would leave its versions out.
  const items: Pick<Approval, "createTime" | "approvedRevisionId">[] = [];
  for (let token = ""; ;) {
    const asked = new URLSearchParams({ pageSize: "100", fields: "nextPageToken,items(createTime,approvedRevisionId)", ...(token ? { pageToken: token } : {}) });
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/approvals?${asked}`);
    if (!response.ok) throw await refusalOf(response);
    const page = (await response.json()) as Partial<Omit<ApprovalList, "items">> & { items?: typeof items };
    items.push(...(page.items ?? []));
    if (!page.nextPageToken || page.nextPageToken === token) break;
    token = page.nextPageToken;
  }
  const of = new Set<string>();
  for (const { createTime, approvedRevisionId } of items) {
    const asked = new Date(createTime).getTime();
    const then = oldestFirst.filter((version) => new Date(version.modifiedTime).getTime() <= asked).at(-1);
    if (then) of.add(then.id);
    if (approvedRevisionId) of.add(approvedRevisionId);
  }
  return of;
}

/**
 * Reads the file's versions one after another, each as its difference from
 * the one read last — the first from the one the editor holds (`held`).
 */
export function versionReader(fileId: string, held: () => Content | null): (id: string, signal: AbortSignal) => Promise<Uint8Array> {
  let last: Content | null = null;
  return async (id, signal) => {
    last ??= held();
    if (last?.version === id) return last.bytes;
    const from = last;
    const query = new URLSearchParams({ alt: "media", ...(from?.version ? { differenceFrom: from.version } : {}) });
    const response = await fetchSignedIn(`${at(fileId)}/${encodeURIComponent(id)}?${query}`, { signal });
    if (!response.ok) throw await refusalOf(response);
    const given = new Uint8Array(await response.arrayBuffer());
    const bytes = from && response.headers.get("Content-Type") === differenceType ? joined(from.bytes, given) : given;
    last = { version: id, bytes };
    return bytes;
  };
}

/**
 * How far apart two versions of one stretch of work end at most: an editor
 * saving by itself starts another after half an hour, and the person pauses.
 */
const stretch = 40 * 60_000;

/**
 * Versions, newest first: each stretch of one person's work in the editor by its newest, the ones
 * before it in it to unfold under it. One uploaded, restored, named or kept forever is never under
 * another.
 */
export function stretches(newestFirst: Version[]): { version: Version; within: Version[] }[] {
  const out: { version: Version; within: Version[] }[] = [];
  const edited = (version: Version) => version.saveKind === "saved" || version.saveKind === "autosaved";
  const by = (version: Version) => version.lastModifyingUser?.emailAddress ?? version.lastModifyingUser?.displayName;
  for (const version of newestFirst) {
    const last = out.at(-1);
    const after = last && (last.within.at(-1) ?? last.version);
    const goesOn = after && edited(after) && edited(version) && !version.keepForever && !version.name && by(after) === by(version) &&
      new Date(after.modifiedTime).getTime() - new Date(version.modifiedTime).getTime() <= stretch;
    if (goesOn) last.within.push(version);
    else out.push({ version, within: [] });
  }
  return out;
}

/**
 * The version another is shown against: the one before it, or before the
 * whole stretch of work it stands for in the list. None for the first.
 */
export function versionBefore(versions: Version[], id: string): Version | undefined {
  const stands = stretches([...versions].reverse()).find(({ version }) => version.id === id);
  const first = stands?.within.at(-1)?.id ?? id;
  return versions[versions.findIndex((version) => version.id === first) - 1];
}

/** The day a version was saved, as its group is called: today, yesterday, or the date. */
export function dayOf(iso: string, language: string): string {
  const day = new Date(iso);
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (day.toDateString() === today.toDateString()) return t("versions.today");
  if (day.toDateString() === yesterday.toDateString()) return t("versions.yesterday");
  return day.toLocaleDateString(language, { year: "numeric", month: "long", day: "numeric" });
}

/** When a version was saved; `near` says today's and yesterday's by that word, as the head over the version does. */
export function whenOf(iso: string, language: string, near = false): string {
  const when = new Date(iso);
  const today = new Date().toDateString() === when.toDateString();
  if (near && today) return t("versions.todayAt", { time: when.toLocaleTimeString(language, { hour: "numeric", minute: "2-digit" }) });
  return when.toLocaleString(language, { month: "long", day: "numeric", hour: "numeric", minute: "2-digit" });
}
