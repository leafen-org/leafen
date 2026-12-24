// The drive's API as the office's screens call it: the files of a kind, a
// new file from the editors' blank one, renaming and moving to the trash.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { shownFileName } from "@leafen/shared-web/fileNames";
import { makeNew } from "@leafen/shared-web/offlineMade";
import { madeWith } from "@leafen/shared-web/workbookLocale";
import { driveSettings, settingsChanged, STARTING } from "./driveSettings";
import { t } from "./i18n";
import type { About } from "./aboutWire.generated";
import type { CreateAccessProposalRequest } from "./accessProposalsWire.generated";
import type { FileCapabilities, FileChange, FileList, FileResource } from "./filesWire.generated";
import type { PermissionChange, Permission as PermissionRecord, PermissionList } from "./permissionsWire.generated";
import type { OrganizationLets, Settings, SettingsChange } from "./settingsWire.generated";
import type { Page } from "./listPages";
import { answerOf, Unreached } from "./wopi";

/**
 * A file, with the fields a screen asks for of it: the drive's contract's
 * (contracts/drive-files-wire.json). A home asks for its owners, its shared
 * drive — whose files only its managers remove — its small picture, its
 * times and what the person may do with it.
 */
export type OfficeFile = Pick<FileResource, "id" | "name" | "mimeType"> & Partial<FileResource>;

export type Owner = "any" | "me" | "notMe";
export type Order = "viewedByMeTime desc" | "modifiedByMeTime desc" | "modifiedTime desc" | "name_natural";

/** What a request answered, or why it was refused, the one way the office judges it (wopi.ts fromDrive). */
export const answer = <T>(response: Response): Promise<T> => answerOf<T>(response);

/** What the drive's API answers a read of the person's, or why not. */
export const driveGet = async <T>(path: string): Promise<T> => answer<T>(await fetchSignedIn(path));

const quoted = (text: string) => `'${text.replace(/\\/g, "\\\\").replace(/'/g, "\\'")}'`;

/**
 * A page of the files of the given types the person can see, by owner and
 * order, matching words when given: the first, or the one `token` names, and
 * the token of the next (listPages.tsx reads on as the list is looked at).
 */
export async function kindPage(mimeTypes: string[], owner: Owner, order: Order, words: string, token?: string): Promise<Page<OfficeFile>> {
  const terms = [`(${mimeTypes.map((type) => `mimeType = ${quoted(type)}`).join(" or ")})`, "trashed = false", "removedByMe = false"];
  if (owner === "me") terms.push("'me' in owners");
  if (owner === "notMe") terms.push("not 'me' in owners");
  if (words.trim()) terms.push(`fullText contains ${quoted(words.trim())}`);
  const query = new URLSearchParams({
    q: terms.join(" and "),
    // Files with no time of the order's (never opened, say) follow, newest changed first.
    orderBy: order === "name_natural" || order === "modifiedTime desc" ? order : `${order},modifiedTime desc`,
    pageSize: "100",
    includeItemsFromAllDrives: "true",
    supportsAllDrives: "true",
    fields: "nextPageToken,files(id,name,mimeType,ownedByMe,shared,driveId,thumbnailLink,owners(displayName,emailAddress,me),viewedByMeTime,modifiedByMeTime,modifiedTime," +
      "capabilities(canRename,canTrash,canDownload))",
    ...(token ? { pageToken: token } : {}),
  });
  const page = await answer<Partial<Omit<FileList, "files">> & { files: OfficeFile[] }>(await fetchSignedIn(`/drive/v3/files?${query}`));
  return { items: page.files, next: page.nextPageToken || undefined };
}

export async function rename(id: string, name: string): Promise<void> {
  await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name } satisfies FileChange),
  }));
}

export async function trash(id: string, trashed: boolean): Promise<void> {
  await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ trashed } satisfies FileChange),
  }));
}

/** Whether editors and owners see when the person opened their files, and whether the organization keeps such a record at all. */
export async function viewHistory(): Promise<{ shown: boolean; kept: boolean }> {
  const settings = await answer<Partial<Pick<Settings, "viewHistory">> & { organization?: Pick<OrganizationLets, "viewHistory"> }>(
    await fetchSignedIn("/drive/v3/settings?fields=viewHistory,organization(viewHistory)"),
  );
  return { shown: settings.viewHistory !== false, kept: settings.organization?.viewHistory !== false };
}
export async function showViewHistory(shown: boolean): Promise<void> {
  settingsChanged();
  await answer(await fetchSignedIn("/drive/v3/settings", { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ viewHistory: shown } satisfies SettingsChange) }));
}

/** Takes a file others shared out of what the person sees, or puts it back: it stays shared, and comes back when opened. */
export async function removeFromView(id: string, removed: boolean): Promise<void> {
  await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}?supportsAllDrives=true`, {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ removedByMe: removed } satisfies FileChange),
  }));
}

/** The person's root folder, where a new file goes from a kind's home. */
async function rootFolder(): Promise<string> {
  const about = await answer<Partial<Pick<About, "rootFolderId">>>(await fetchSignedIn("/drive/v3/about?fields=*"));
  return about.rootFolderId ?? "root";
}

/** The folder a file is in where the person may add to it, else their My Drive, named as the drive names it. */
export async function folderOf(parent: string | undefined): Promise<{ id: string; name: string }> {
  const root = await rootFolder();
  if (parent && parent !== root) {
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(parent)}?supportsAllDrives=true&fields=id,name,capabilities(canAddChildren)`);
    const folder = response.ok ? ((await response.json()) as Pick<FileResource, "id" | "name"> & { capabilities?: Pick<FileCapabilities, "canAddChildren"> }) : null;
    if (folder?.capabilities?.canAddChildren) return { id: folder.id, name: shownFileName(folder.name) };
  }
  return { id: root, name: t("home.myDrive") };
}

/** What a person may be given on a file, least first. */
export type Role = "reader" | "commenter" | "writer";

/** Asks the file's owner for more access than the person has; the drive tells them. */
export async function requestAccess(fileId: string, role: Role, message: string): Promise<void> {
  await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/accessproposals`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ role, message } satisfies CreateAccessProposalRequest),
  }));
}

/** Who has a file and how, with the fields asked for of it. */
type Permission = Pick<PermissionRecord, "id" | "type" | "role"> & Partial<PermissionRecord>;
/** Who has a file, with the fields asked for of each. */
type Permissions = Partial<Omit<PermissionList, "permissions">> & { permissions: Permission[] };

/**
 * Copies a file, or one of its versions, into a folder under a name: on the
 * server, of the bytes it holds. `same` shares the copy with the people the file is
 * shared with, as they have it, telling no one by mail.
 */
export async function copyVersion(fileId: string, version: string | null, name: string, folder: string, same: boolean, comments = false): Promise<OfficeFile> {
  const file = `/drive/v3/files/${encodeURIComponent(fileId)}`;
  const query = new URLSearchParams({ ...(version ? { revisionId: version } : {}), ...(comments ? { copyComments: "true" } : {}), supportsAllDrives: "true", fields: "id,name,mimeType" });
  const made = await answer<OfficeFile>(await fetchSignedIn(`${file}/copy?${query}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name, parents: [folder] } satisfies FileChange),
  }));
  if (same) await shareLikeFile(fileId, made.id);
  return made;
}

/** Everyone a file is shared with, with the fields asked for of each: page after page to the list's end, as the drive gives it a page at a time. */
async function everyPermission(fileId: string, fields: string): Promise<Permission[]> {
  const all: Permission[] = [];
  for (let token = ""; ;) {
    const query = new URLSearchParams({ supportsAllDrives: "true", pageSize: "100", fields: `nextPageToken,permissions(${fields})`, ...(token ? { pageToken: token } : {}) });
    const page = await answer<Permissions>(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(fileId)}/permissions?${query}`));
    all.push(...page.permissions);
    if (!page.nextPageToken || page.nextPageToken === token) return all;
    token = page.nextPageToken;
  }
}

/** Shares a file made of another with the people that one is shared with, as they have it, telling no one by mail. */
export async function shareLikeFile(fileId: string, madeId: string): Promise<void> {
  const permissions = await everyPermission(fileId, "id,type,role,emailAddress,domain,allowFileDiscovery");
  const there = await everyPermission(madeId, "id,role");
  const has = new Map(there.map(({ id, role }) => [id, role]));
  for (const { id, type, role, emailAddress, domain, allowFileDiscovery } of permissions) {
    // The file's owner edits the copy, whose owner is the person; whoever has it already through its folder isn't asked again.
    const as = role === "owner" ? "writer" : role;
    if (has.get(id) === as || has.get(id) === "owner") continue;
    await answer(await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(madeId)}/permissions?supportsAllDrives=true&sendNotificationEmail=false`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ type, role: as, emailAddress, domain, allowFileDiscovery } satisfies PermissionChange),
    }));
  }
}

/** A new file of these bytes, named and of this type, in a folder. */
export async function createFile(bytes: Uint8Array, name: string, mimeType: string, folder: string): Promise<OfficeFile> {
  const body = new FormData();
  body.append("metadata", new Blob([JSON.stringify({ name, mimeType, parents: [folder] } satisfies FileChange)], { type: "application/json" }));
  body.append("file", new Blob([bytes as BlobPart], { type: mimeType }));
  return answer<OfficeFile>(await fetchSignedIn("/drive/upload/v3/files?uploadType=multipart&supportsAllDrives=true&fields=id,name,mimeType", { method: "POST", body }));
}

/** The editors' blank file of an ending, where a new file starts from no template. */
export const blankFile = (ext: string) => `/office/engine/template/blank.${ext}`;

/**
 * Where a new file goes: the folder of the drive the home was opened from —
 * its New menu's Template names it in the address — or My Drive.
 */
export async function folderForNew(): Promise<string> {
  return new URLSearchParams(window.location.search).get("folder") ?? rootFolder();
}

/**
 * Makes a new file of what is at `address` — the editors' blank one, or a template —, named name, in the folder new files
 * go to; on this device where the drive can't be reached and offline is on (shared-web offlineMade.ts).
 */
export async function newFrom(address: string, ext: string, mimeType: string, name: string): Promise<OfficeFile> {
  const person = loadSession()?.user.id ?? "";
  const blank = address === blankFile(ext);
  // The blank one is asked of the server each time: a new version of the editors brings another at the same address. A template never changes at its own.
  const made = await fetchSignedIn(address, blank ? { cache: "no-cache" } : {});
  if (!made.ok) throw new Error(`the blank file couldn't be read (${made.status})`);
  const parent = await folderForNew();
  const file = new File([await made.arrayBuffer()], `${name}.${ext}`, { type: mimeType });
  return makeNew<OfficeFile>({ person, file, parent, blank, away: made.headers.has("X-Leafen-Kept") }, async (id) => {
    const body = new FormData();
    body.append("metadata", new Blob([JSON.stringify({ id, name: file.name, mimeType, parents: [parent], appProperties: madeWith(mimeType) } satisfies FileChange)], { type: "application/json" }));
    body.append("file", file);
    return answer<OfficeFile>(await fetchSignedIn("/drive/upload/v3/files?uploadType=multipart&supportsAllDrives=true&fields=id,name,mimeType,version", { method: "POST", body }));
  });
}

/**
 * Whether the person's menus offer Hangul files: on once their screens are
 * in Korean, and kept so; otherwise as they set it in the drive's settings.
 * Opening a Hangul file there is is everyone's, whatever this says.
 */
export async function hangulOffered(language: string): Promise<boolean> {
  // Asked as a home starts, it takes the settings the page read a moment before (driveSettings.ts).
  const settings = await driveSettings(STARTING);
  if ((settings.hangulFiles ?? null) === null && language.toLowerCase().startsWith("ko")) {
    settingsChanged();
    await fetchSignedIn("/drive/v3/settings", { method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ hangulFiles: true } satisfies SettingsChange) });
    return true;
  }
  return Boolean(settings.hangulFiles);
}

/** Sets whether the person's menus offer Hangul files. */
export async function offerHangul(offered: boolean): Promise<void> {
  settingsChanged();
  await answer(await fetchSignedIn("/drive/v3/settings", {
    method: "PATCH", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ hangulFiles: offered } satisfies SettingsChange),
  }));
}

/**
 * Uploads a file into a folder (My Drive when none) by the Drive API's resumable upload, in pieces
 * of 8 MiB, as the drive's screens upload: one request holds no more than the server takes in one.
 * A copy of another file is given what the drive keeps beside that one (keptBeside.ts), and one made on this
 * device the ID it is to have (shared-web offlineMade.ts).
 */
export async function uploadFile(file: File, parent?: string, appProperties: Record<string, string> = {}, id?: string): Promise<OfficeFile> {
  const folder = parent ?? (await rootFolder());
  const beside = { ...(id ? { id } : {}), ...(Object.keys(appProperties).length ? { appProperties } : {}) };
  const start = await fetchSignedIn("/drive/upload/v3/files?uploadType=resumable", {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Upload-Content-Type": file.type || "application/octet-stream", "X-Upload-Content-Length": String(file.size) },
    body: JSON.stringify({ name: file.name, parents: [folder], ...beside } satisfies FileChange),
  });
  if (!start.ok) await answer(start);
  const given = start.headers.get("Location");
  if (!given) throw new Error("No upload address");
  const parsed = new URL(given, window.location.origin);
  const location = `${parsed.pathname}${parsed.search}&fields=id,name,mimeType`;
  const piece = 8 << 20;
  for (let at = 0; ; ) {
    const end = Math.min(file.size, at + piece);
    const headers: Record<string, string> = {};
    if (file.size > 0) headers["Content-Range"] = `bytes ${at}-${end - 1}/${file.size}`;
    const response = await fetchSignedIn(location, { method: "PUT", headers, body: file.slice(at, end) });
    if (response.status !== 308) {
      const made = await answer<OfficeFile>(response);
      // What waits on the device is let go by the file it became: without one, nothing took it.
      if (!made.id) throw new Unreached();
      return made;
    }
    at = end;
  }
}
