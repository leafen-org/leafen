// What the Open a file window lists: the kind's files and the folders to go
// through, by the tab, the folder, the words searched for and the filters —
// the drive's own lists (Drive API files.list, drives.list).
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Drive, DriveList } from "./drivesWire.generated";
import type { DriveUser, FileList, FileResource } from "./filesWire.generated";
import type { Page } from "./listPages";
import { refusalOf } from "./refusals";
import { officeJson } from "./shownNames";

export const folderType = "application/vnd.google-apps.folder";

export type Tab = "recent" | "myDrive" | "sharedDrives" | "sharedWithMe" | "starred" | "upload";

/** A file, with the fields the window asks for of it: of its owners their names and addresses alone. */
export type PickFile = Pick<FileResource, "id" | "name" | "mimeType"> &
  Partial<Pick<FileResource, "size" | "shared" | "thumbnailLink" | "ownedByMe" | "viewedByMeTime" | "modifiedTime">> & {
    owners?: Partial<Pick<DriveUser, "displayName" | "emailAddress">>[];
  };
/** A shared drive, with the fields the window asks for of it. */
export type SharedDrive = Pick<Drive, "id" | "name" | "colorRgb">;

/** Filters of the search: when the file changed last, and whose it is. */
export type Filters = { days?: number; owner?: "me" | "notMe" };

const quoted = (text: string) => `'${text.replace(/\\/g, "\\\\").replace(/'/g, "\\'")}'`;

async function read<T>(path: string, signal: AbortSignal): Promise<T> {
  const response = await fetchSignedIn(path, { signal });
  if (!response.ok) throw await refusalOf(response);
  return officeJson<T>(response);
}

/**
 * A page of the files a place holds — the first, or the one `token` names —
 * and the token of the next (listPages.tsx reads on as the list is looked at):
 * a folder's where one is gone into (the top of My Drive for its tab), the
 * tab's otherwise, or, with words, what a search of the whole drive finds.
 */
export async function pickPage({ tab, folder, words, filters, types }: {
  tab: Tab; folder: string | null; words: string; filters: Filters; types: string[];
}, token?: string): Promise<Page<PickFile>> {
  const ofKind = types.map((type) => `mimeType = ${quoted(type)}`);
  const searching = words.trim() !== "" || filters.days !== undefined || filters.owner !== undefined;
  const inside = searching ? null : folder ?? (tab === "myDrive" ? "root" : null);
  const terms = ["trashed = false", `(${(inside ? [...ofKind, `mimeType = ${quoted(folderType)}`] : ofKind).join(" or ")})`];
  let order = "folder,name_natural";
  if (searching) {
    if (words.trim()) terms.push(`fullText contains ${quoted(words.trim())}`);
    if (filters.days !== undefined) terms.push(`modifiedTime > ${quoted(new Date(Date.now() - filters.days * 86_400_000).toISOString())}`);
    if (filters.owner) terms.push(filters.owner === "me" ? "'me' in owners" : "not 'me' in owners");
    order = "modifiedTime desc";
  } else if (inside) {
    terms.push(`${quoted(inside)} in parents`);
  } else if (tab === "recent") {
    // What the person took out of their views is found by its name, not among the recent.
    terms.push("removedByMe = false");
    order = "viewedByMeTime desc,modifiedTime desc";
  } else if (tab === "sharedWithMe") {
    // What was shared itself: its folders are gone into, as the drive's own list does.
    terms[1] = `(${[...ofKind, `mimeType = ${quoted(folderType)}`].join(" or ")})`;
    terms.push("sharedWithMe = true");
    order = "sharedWithMeTime desc";
  } else if (tab === "starred") {
    terms[1] = `(${[...ofKind, `mimeType = ${quoted(folderType)}`].join(" or ")})`;
    terms.push("starred = true");
  }
  const query = new URLSearchParams({
    q: terms.join(" and "), orderBy: order, pageSize: "100", includeItemsFromAllDrives: "true", supportsAllDrives: "true",
    fields: "nextPageToken,files(id,name,mimeType,size,shared,thumbnailLink,ownedByMe,owners(displayName,emailAddress),viewedByMeTime,modifiedTime)",
    ...(token ? { pageToken: token } : {}),
  });
  const page = await read<Partial<Omit<FileList, "files">> & { files: PickFile[] }>(`/drive/v3/files?${query}`, new AbortController().signal);
  return { items: page.files, next: page.nextPageToken || undefined };
}

/** A page of the shared drives the person is in, and the token of the next. */
export async function drivesPage(token?: string): Promise<Page<SharedDrive>> {
  const query = new URLSearchParams({ pageSize: "100", fields: "nextPageToken,drives(id,name,colorRgb)", ...(token ? { pageToken: token } : {}) });
  const page = await read<Partial<Omit<DriveList, "drives">> & { drives: SharedDrive[] }>(`/drive/v3/drives?${query}`, new AbortController().signal);
  return { items: page.drives, next: page.nextPageToken || undefined };
}

/** The file an address names, as the drive has it. */
export async function fileAt(id: string): Promise<PickFile> {
  return read(`/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true&fields=id,name,mimeType`, new AbortController().signal);
}

/** The file an address of this server's names, pasted in the search: its editor's, its preview's or an old one's. */
export function addressed(text: string): string | null {
  let url: URL;
  try {
    url = new URL(text.trim());
  } catch {
    return null;
  }
  if (url.origin !== window.location.origin) return null;
  return /^\/(?:office\/[a-z]+|drive\/file)\/d\/([^/]+)/u.exec(url.pathname)?.[1] ?? null;
}
