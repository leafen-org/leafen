// The drive's API as the screens call it: Google Drive API v3's shape under
// /drive/v3/, signed in through the shared web layer.
import { loadSession } from "@leafen/shared-web/authSessionStore";
import { randomUUID } from "@leafen/shared-web/browserCrypto";
import { fileComing } from "@leafen/shared-web/filesComing";
import { readShownText } from "@leafen/shared-web/readText";
import { serverPath, serverUrl } from "@leafen/shared-web/serverOrigin";
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import {
  DRIVE_FIELDS, FILE_FIELDS, FOLDER, SHORTCUT, type About, type Approval, type ApprovalList, type ApprovalStart, type DriveFile,
  type Inbox, type Permission, type PersonList, type Revision, type Settings, type SettingsChange,
  type SharedDrive, type Workspace, type WorkspaceChange, type WorkspaceList,
} from "./driveTypes";
import type { CreateAccessProposalRequest, ListAccessProposalsResponse, ResolveAccessProposalRequest } from "./accessProposalsWire.generated";
import type { DriveChange } from "./drivesWire.generated";
import type { PermissionChange, PermissionLeft } from "./permissionsWire.generated";
import type { QueryDriveActivityRequest, QueryDriveActivityResponse } from "./activityWire.generated";
import type { Caption, CaptionChange, CaptionList } from "./captionsWire.generated";
import { personNow, signInOf } from "./asPerson";
import { onceConsoleOpen, withHeaders, type Again } from "./admin/consoleOpen";
import type { Archive, ArchiveRequest, ContentLink } from "./downloadsWire.generated";
import type { DriveList } from "./drivesWire.generated";
import type { FileChange, FileList } from "./filesWire.generated";
import type { PermissionList } from "./permissionsWire.generated";
import type { RevisionChange, RevisionList } from "./revisionsWire.generated";
import type { Search, SearchList } from "./searchesWire.generated";
import type { VersionChangeList, VersionCounts, VersionReach, VersionRestore, VersionRestored } from "./versionsWire.generated";
import { answer, ApiError } from "./refusals";
import { together } from "./together";
import { resumable } from "./upload";

export * from "./driveTypes";
export { answer, ApiError };
export { putPiece, upload } from "./upload";

/** Told when the server no longer takes the sign-in a request was made with. */
let signedOut: (token: string) => void = () => undefined;
export function onSignedOut(listener: (token: string) => void): () => void {
  signedOut = listener;
  return () => void (signedOut = () => undefined);
}

/**
 * A request of these screens', which know an installed app's file for what it is (files/appPlaces.ts): one they ask of
 * by its ID, or of a folder or a place of an app's, is there for the person as the app gave it. No list of theirs holds
 * one all the same, but one of such a place. Whoever isn't signed in sees no app's file, and is answered only what they
 * are known to ask by a link (internal/drive/v3/anonymous_read.go): nothing the screens say with every request goes with theirs.
 */
export const asScreen = (path: string): string =>
  !loadSession() || !path.startsWith("/drive/v3/") || path.includes("leafenAppFiles=") ? path : `${path}${path.includes("?") ? "&" : "?"}leafenAppFiles=true`;

/** Told of each answer of the drive (offline/offline.ts). */
let answered: (response: Response) => void = () => undefined;
export const onAnswer = (listener: (response: Response) => void): void => void (answered = listener);

/** Calls the drive, signed in — or as `person`, for a part of what they began (asPerson.ts) — and gives its answer. */
export async function call<T>(path: string, init: RequestInit = {}, person?: string): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  const token = loadSession()?.token;
  const ask: Again = (more) => fetchSignedIn(asScreen(path), withHeaders({ ...init, headers }, more ?? {}), person === undefined ? loadSession() : signInOf(person));
  return ask().then((response) => (response.status === 403 ? onceConsoleOpen(response, ask) : response)).then((response) => {
    if (response.status === 401 && token && loadSession()?.token === token) signedOut(token);
    answered(response);
    return answer<T>(response);
  });
}

/** A film's caption track (api.captions). */
/** A film's caption track, as one signed in reads it: every field (contracts/drive-captions-wire.json). */
export type CaptionTrack = Required<Caption>;
/** A track as it is given: its language, its title, whether viewers see it, and its file — one in the drive, or its text with its name. */
export type CaptionInput = CaptionChange;

/** As whom a shared drive is asked of: as its member, or as the administrator, who manages every one. */
export type Asking = { useDomainAdminAccess?: boolean };

export function query(values: Record<string, string | number | boolean | undefined>): string {
  const params = new URLSearchParams();
  for (const [name, value] of Object.entries(values)) if (value !== undefined && value !== "") params.set(name, String(value));
  const text = params.toString();
  return text ? `?${text}` : "";
}

/** Quotes a value for a q term. */
export function quoted(value: string): string {
  return `'${value.replace(/\\/g, "\\\\").replace(/'/g, "\\'")}'`;
}

/** A link to a page of the drive, as others open it: at the server's public address when it has one. */
export function linkTo(path: string): string {
  return serverUrl(path);
}

/**
 * Hands the browser an address of the drive's own to save, as a download
 * and never as the page going there: a page leaving asks first while it
 * holds something (holding.ts), and the person would be asked whether to
 * leave for a file they asked for. With no name, the server's is the file's.
 */
export function saveFrom(address: string, name = ""): void {
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
}

/** Downloads from a content address (api.contentLink): the browser saves it straight to the person's disk. */
export function downloadFrom(address: string, name: string): void {
  saveFrom(`${address}${address.includes("?") ? "&" : "?"}download=1`, name);
}

/**
 * Reads a list to its end, page after page as the drive gives them — the one
 * way the screens read a list, never stopping at a count of their own: `page`
 * reads the page after a token; `shown` has all read so far after each page,
 * while `live` says it's still wanted.
 */
export async function readAll<T>(
  page: (token?: string) => Promise<{ items: T[]; next?: string }>,
  shown: (all: T[]) => void = () => undefined,
  live: () => boolean = () => true,
): Promise<T[]> {
  const all: T[] = [];
  let token: string | undefined;
  do {
    const answer = await page(token);
    if (!live()) break;
    all.push(...answer.items);
    shown([...all]);
    token = answer.next;
  } while (token);
  return all;
}

/** A page of files, with the fields asked for of each. */
type Listed = Partial<Omit<FileList, "files">> & { files: DriveFile[] };
/** Who has an item, with the fields asked for of each. */
type Permissions = Partial<Omit<PermissionList, "permissions">> & { permissions: Permission[] };
/** A page of shared drives, with the fields asked for of each. */
type Drives = Partial<Omit<DriveList, "drives">> & { drives: SharedDrive[] };

/** Where an item's facts are read. */
const factsAt = (id: string) => `/drive/v3/files/${encodeURIComponent(id)}${query({ fields: FILE_FIELDS, includeLabels: "*" })}`;

export const api = {
  about: () => call<About>(`/drive/v3/about${query({ fields: "user,rootFolderId,storageQuota,folderColorPalette,leafenOrganization,canCreateDrives,leafenCanRequestSignatures,leafenCanTakeOut" })}`),

  list: (q: string, orderBy: string, pageToken?: string, driveId?: string) =>
    call<Listed>(
      `/drive/v3/files${query({
        q,
        orderBy,
        pageToken,
        corpora: driveId ? "drive" : undefined,
        driveId,
        pageSize: 200,
        supportsAllDrives: true,
        includeItemsFromAllDrives: true,
        includeLabels: "*",
        fields: `nextPageToken,incompleteSearch,files(${FILE_FIELDS})`,
      })}`,
    ),

  /** What the person finds by name among the files of every app that gave them any. */
  inApps: (q: string, orderBy: string, pageToken?: string) =>
    call<Listed>(`/drive/v3/files${query({ q, orderBy, pageToken, corpora: "leafenApps", pageSize: 200, fields: `nextPageToken,incompleteSearch,files(${FILE_FIELDS})` })}`),

  /** What the person last changed, the newest first: only what says where it is. */
  changedByMe: (pageToken?: string) =>
    call<Listed>(
      `/drive/v3/files${query({
        q: "trashed = false", orderBy: "modifiedByMeTime desc", pageToken, pageSize: 200, supportsAllDrives: true, includeItemsFromAllDrives: true,
        fields: "nextPageToken,files(id,mimeType,parents,createdTime,modifiedByMeTime)",
      })}`,
    ),

  /** All a folder holds, at any depth, by the IDs alone: for counting them. */
  inside: (id: string, pageToken?: string) =>
    call<Pick<Listed, "nextPageToken"> & { files: { id: string }[] }>(
      `/drive/v3/files${query({
        q: `${quoted(id)} in ancestors and trashed = false`, pageToken, pageSize: 1000, supportsAllDrives: true, includeItemsFromAllDrives: true, fields: "nextPageToken,files(id)",
      })}`,
    ),

  get: (id: string) => call<DriveFile>(factsAt(id)),
  /** An item among many asked for at once. */
  oneOf: (id: string) => together<DriveFile>(factsAt(id)),

  createFolder: (name: string, parent: string, person?: string) =>
    call<DriveFile>(`/drive/v3/files${query({ fields: FILE_FIELDS })}`, {
      method: "POST",
      body: JSON.stringify({ name, mimeType: FOLDER, parents: [parent] } satisfies FileChange),
    }, person),

  createShortcut: (target: DriveFile, parent: string) =>
    call<DriveFile>(`/drive/v3/files${query({ fields: FILE_FIELDS })}`, {
      method: "POST",
      body: JSON.stringify({ name: target.name, mimeType: SHORTCUT, parents: [parent], shortcutDetails: { targetId: target.id } } satisfies FileChange),
    }),

  update: (id: string, patch: FileChange, params: { addParents?: string; removeParents?: string } = {}) =>
    call<DriveFile>(`/drive/v3/files/${encodeURIComponent(id)}${query({ ...params, fields: FILE_FIELDS, includeLabels: "*" })}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),

  /** A few files for the search box: those the person used last first, or, `best`, those that hold the words best. */
  suggest: (q: string, pageSize: number, best = false) =>
    call<Pick<Listed, "files">>(
      `/drive/v3/files${query({ q, orderBy: best ? undefined : "usedByMeTime desc,modifiedTime desc", pageSize, supportsAllDrives: true, includeItemsFromAllDrives: true, fields: `files(${FILE_FIELDS})` })}`,
    ),
  /** What the person searched for lately. */
  searches: () => call<SearchList>("/drive/v3/searches"),
  keepSearch: (text: string) => call<void>("/drive/v3/searches", { method: "POST", body: JSON.stringify({ text } satisfies Search) }),
  /** Forgets one search, or all. */
  forgetSearch: (text?: string) => call<void>(`/drive/v3/searches${query({ text })}`, { method: "DELETE" }),

  /** The changes a person may take back between two times, and how many each span between times had. */
  changes: (from: string, until: string, pageToken?: string) =>
    call<VersionChangeList>(`/drive/v3/versions${query({ from, until, pageToken })}`),
  changeCounts: (times: string[]) => call<VersionCounts>(`/drive/v3/versions/days${query({ times: times.join(",") })}`),
  /** How many files going back to a time would take back. */
  restoreReach: (time: string) => call<VersionReach>(`/drive/v3/versions/reach${query({ time })}`),
  /** Takes every file with such a change since a time back to the version it had then. */
  restoreTo: (time: string) => call<VersionRestored>("/drive/v3/versions/restore", { method: "POST", body: JSON.stringify({ time } satisfies VersionRestore) }),

  /** Gives a file the small picture lists show of it, a JPEG in base64. */
  givePicture: (id: string, image: string, person?: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}${query({ fields: "id" })}`, {
      method: "PATCH",
      body: JSON.stringify({ contentHints: { thumbnail: { image: image.replace(/\+/g, "-").replace(/\//g, "_"), mimeType: "image/jpeg" } } } satisfies FileChange),
    }, person),

  /** A copy of a file beside it, or in the folder named. */
  /** Makes an earlier version the file's content again, as a new version. */
  restoreRevision: (id: string, revision: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/revisions/${encodeURIComponent(revision)}/restore`, { method: "POST" }),
  copy: (id: string, name: string, parent?: string) =>
    call<DriveFile>(`/drive/v3/files/${encodeURIComponent(id)}/copy${query({ fields: FILE_FIELDS, supportsAllDrives: true })}`, {
      method: "POST",
      body: JSON.stringify((parent ? { name, parents: [parent] } : { name }) satisfies FileChange),
    }),

  /** The whole of a file, how much of it has come told of as it does (filesComing.ts); refused as not reached where the line breaks. */
  content: async (id: string, signal: AbortSignal): Promise<Uint8Array> => {
    try {
      const response = await fetchSignedIn(asScreen(`/drive/v3/files/${encodeURIComponent(id)}?alt=media`), { signal });
      if (!response.ok) await answer(response);
      return await fileComing(id, response);
    } catch (error) {
      throw error instanceof TypeError ? new ApiError(0, "network", "The file's content stopped coming.") : error;
    }
  },
  /** A film's caption tracks, as its player shows them and its editors attach them, with its chapters. */
  captions: (fileId: string) => call<Omit<CaptionList, "captions"> & { captions: CaptionTrack[] }>(`/drive/v3/files/${encodeURIComponent(fileId)}/captions`),
  addCaption: (fileId: string, track: CaptionInput) =>
    call<CaptionTrack>(`/drive/v3/files/${encodeURIComponent(fileId)}/captions`, { method: "POST", body: JSON.stringify(track) }),
  changeCaption: (fileId: string, id: string, track: Partial<CaptionInput>) =>
    call<CaptionTrack>(`/drive/v3/files/${encodeURIComponent(fileId)}/captions/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(track) }),
  removeCaption: (fileId: string, id: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(fileId)}/captions/${encodeURIComponent(id)}`, { method: "DELETE" }),
  /** A track's file: as it was given, or as WebVTT for a player. */
  captionFile: async (fileId: string, id: string, vtt: boolean): Promise<Blob> => {
    const response = await fetchSignedIn(asScreen(`/drive/v3/files/${encodeURIComponent(fileId)}/captions/${encodeURIComponent(id)}?alt=media${vtt ? "&tfmt=vtt" : ""}`));
    if (!response.ok) await answer(response);
    return response.blob();
  },
  /** A zip of these items, each folder with what is in it, to download from for ten minutes, and how many files it leaves out. */
  archive: (fileIds: string[], signal?: AbortSignal) =>
    call<Archive>(`/drive/v3/files/archive`, { method: "POST", body: JSON.stringify({ fileIds } satisfies ArchiveRequest), signal })
      .then((made) => ({ url: serverPath(made.downloadUrl), files: made.files, leftOut: made.leftOut })),
  /**
   * The file's content at an address of its own for an hour — of a version
   * when one is named — which the browser opens itself: shown as it arrives
   * (a film sought in by ranges), or downloaded with ?download=1, with no
   * copy of the whole file kept in the page.
   */
  contentLink: (id: string, revisionId?: string) =>
    call<ContentLink>(`/drive/v3/files/${encodeURIComponent(id)}/contentLink${query({ revisionId })}`, { method: "POST" })
      .then((link) => serverPath(link.url)),
  /** A file's text from its start, at most `most` bytes of it, and whether more follows. */
  contentText: async (id: string, most: number): Promise<{ text: string; cut: boolean }> => {
    const response = await fetchSignedIn(asScreen(`/drive/v3/files/${encodeURIComponent(id)}?alt=media`), { headers: { Range: `bytes=0-${most - 1}` } });
    if (!response.ok) await answer(response);
    const total = Number(/\/(\d+)$/u.exec(response.headers.get("Content-Range") ?? "")?.[1] ?? 0);
    const start = new Uint8Array(await response.arrayBuffer()).subarray(0, most);
    const cut = response.status === 206 && total > most;
    return { text: readShownText(start, cut).text, cut };
  },

  permissions: (id: string, as: Asking = {}, read: <T>(path: string) => Promise<T> = call) =>
    read<Permissions>(
      `/drive/v3/files/${encodeURIComponent(id)}/permissions${query({
        ...as,
        fields: "permissions(id,type,role,emailAddress,displayName,domain,allowFileDiscovery,deleted,memberCount,expirationTime,pendingInvite,leafenOwnsFolder,permissionDetails)",
      })}`,
    ),
  share: (
    id: string,
    permission: PermissionChange,
    params: { transferOwnership?: boolean; sendNotificationEmail?: boolean; emailMessage?: string; leafenWarnOutside?: boolean } & Asking = {},
  ) =>
    call<Permission>(`/drive/v3/files/${encodeURIComponent(id)}/permissions${query({ ...params, fields: "id,type,role" })}`, {
      method: "POST",
      body: JSON.stringify(permission),
    }),
  changePermission: (
    id: string,
    permissionId: string,
    patch: Pick<PermissionChange, "role" | "expirationTime">,
    params: { transferOwnership?: boolean; leafenLeaveShortcut?: boolean; removeExpiration?: boolean } & Asking = {},
  ) =>
    call<Permission>(`/drive/v3/files/${encodeURIComponent(id)}/permissions/${encodeURIComponent(permissionId)}${query(params)}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),
  unshare: (id: string, permissionId: string, as: Asking = {}) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/permissions/${encodeURIComponent(permissionId)}${query(as)}`, { method: "DELETE" }),
  /** Takes a member out of a shared drive, and says what is left to them of it: nothing where nothing is. */
  takeOut: (driveId: string, permissionId: string, as: Asking = {}) =>
    call<PermissionLeft | undefined>(
      `/drive/v3/files/${encodeURIComponent(driveId)}/permissions/${encodeURIComponent(permissionId)}${query({ ...as, leafenStillHas: true })}`, { method: "DELETE" }),
  proposals: (id: string) => call<ListAccessProposalsResponse>(`/drive/v3/files/${encodeURIComponent(id)}/accessproposals`),
  resolveProposal: (
    id: string, proposalId: string,
    { action, role, notify, message, warnOutside }: { action: "ACCEPT" | "DENY"; role: string; notify: boolean; message: string; warnOutside?: boolean },
  ) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/accessproposals/${encodeURIComponent(proposalId)}:resolve`, {
      method: "POST",
      body: JSON.stringify({ action, role: [role], sendNotification: notify, leafenMessage: message, leafenWarnOutside: warnOutside } satisfies ResolveAccessProposalRequest),
    }),
  requestAccess: (id: string, role: string, message: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/accessproposals`, { method: "POST", body: JSON.stringify({ role, message } satisfies CreateAccessProposalRequest) }),
  people: (text: string) => call<PersonList>(`/drive/v3/people${query({ query: text })}`),
  /** Those of the accounts and groups named by ID that the person finds. */
  peopleNamed: (ids: string[], groups: string[]) =>
    call<PersonList>(`/drive/v3/people?${new URLSearchParams([...ids.map((id) => ["id", id]), ...groups.map((id) => ["groupId", id])])}`),

  drives: (q = "", pageToken?: string) =>
    call<Drives>(
      `/drive/v3/drives${query({ q, pageSize: 100, pageToken, fields: `nextPageToken,drives(${DRIVE_FIELDS})` })}`,
    ),
  /** A page of the shared drives, each as its top folder, to walk into or put things in. */
  /** The shared drives as folders to pick, each with what the person may put in it. */
  driveTops: (pageToken?: string) =>
    call<Drives>(`/drive/v3/drives${query({ pageSize: 100, pageToken, fields: "nextPageToken,drives(id,name,capabilities(canAddChildren,canManageMembers))" })}`).then(
      (answer) => ({
        items: answer.drives.map(({ id, name, capabilities: may }) =>
          ({ id, name, mimeType: FOLDER, driveId: id, capabilities: { canAddChildren: may.canAddChildren, canAddFolderFromAnotherDrive: may.canManageMembers } }) as DriveFile),
        next: answer.nextPageToken,
      })),
  drive: (id: string, as: Asking = {}) => call<SharedDrive>(`/drive/v3/drives/${encodeURIComponent(id)}${query({ ...as, fields: DRIVE_FIELDS })}`),
  /** A shared drive with what its details tell: who made it, what it takes, and what limits the person there. */
  driveDetails: (id: string) =>
    call<SharedDrive>(`/drive/v3/drives/${encodeURIComponent(id)}${query({ fields: `${DRIVE_FIELDS},leafenStorageUsed,leafenItemCount,leafenCreator,leafenLimits` })}`),
  createDrive: (name: string) =>
    call<SharedDrive>(`/drive/v3/drives${query({ requestId: randomUUID(), fields: DRIVE_FIELDS })}`, {
      method: "POST",
      body: JSON.stringify({ name } satisfies DriveChange),
    }),
  updateDrive: (id: string, patch: Pick<DriveChange, "name" | "themeId" | "backgroundImageFile" | "restrictions">, as: Asking = {}) =>
    call<SharedDrive>(`/drive/v3/drives/${encodeURIComponent(id)}${query({ ...as, fields: DRIVE_FIELDS })}`, {
      method: "PATCH",
      body: JSON.stringify(patch),
    }),
  hideDrive: (id: string, hidden: boolean) =>
    call<SharedDrive>(`/drive/v3/drives/${encodeURIComponent(id)}/${hidden ? "hide" : "unhide"}`, { method: "POST" }),
  deleteDrive: (id: string) => call<void>(`/drive/v3/drives/${encodeURIComponent(id)}`, { method: "DELETE" }),

  trash: (id: string, trashed: boolean) => call<DriveFile>(`/drive/v3/files/${encodeURIComponent(id)}${query({ fields: FILE_FIELDS, includeLabels: "*" })}`, {
    method: "PATCH",
    body: JSON.stringify({ trashed }),
  }),
  deleteForever: (id: string) => call<void>(`/drive/v3/files/${encodeURIComponent(id)}`, { method: "DELETE" }),
  /** Takes back a file just made: gone for good while it is as it was made; one changed or written on since goes to the trash instead. Answers whether it did. */
  unmake: (made: DriveFile) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(made.id)}`, { method: "DELETE", headers: { "If-Match": `"${made.version}"` } }).then(() => false, (error: unknown) => {
      if (!(error instanceof ApiError && error.reason === "conditionNotMet")) throw error;
      return api.trash(made.id, true).then(() => true);
    }),
  emptyTrash: (driveId?: string) => call<void>(`/drive/v3/files/trash${query({ driveId })}`, { method: "DELETE" }),
  lock: (id: string, readOnly: boolean) =>
    call<DriveFile>(`/drive/v3/files/${encodeURIComponent(id)}${query({ fields: FILE_FIELDS, includeLabels: "*" })}`, {
      method: "PATCH",
      body: JSON.stringify({ contentRestrictions: [{ readOnly }] }),
    }),

  revisions: (id: string, pageToken?: string) =>
    call<Pick<RevisionList, "nextPageToken"> & { revisions: Revision[] }>(
      `/drive/v3/files/${encodeURIComponent(id)}/revisions${query({
        pageToken,
        fields: "nextPageToken,revisions(id,name,mimeType,modifiedTime,keepForever,size,originalFilename,lastModifyingUser(displayName,me))",
      })}`,
    ),
  keepRevision: (id: string, revision: string, keepForever: boolean) =>
    call<Revision>(`/drive/v3/files/${encodeURIComponent(id)}/revisions/${encodeURIComponent(revision)}`, {
      method: "PATCH",
      body: JSON.stringify({ keepForever } satisfies RevisionChange),
    }),
  deleteRevision: (id: string, revision: string) =>
    call<void>(`/drive/v3/files/${encodeURIComponent(id)}/revisions/${encodeURIComponent(revision)}`, { method: "DELETE" }),
  revisionContent: async (id: string, revision: string): Promise<Blob> => {
    const response = await fetchSignedIn(`/drive/v3/files/${encodeURIComponent(id)}/revisions/${encodeURIComponent(revision)}?alt=media`);
    if (!response.ok) await answer(response);
    return response.blob();
  },
  // A new version goes in by the resumable upload too, so a large one
  // arrives in pieces no larger than the server takes in one request. The
  // file keeps its name, and the version is listed under its own.
  uploadVersion: (id: string, content: File, onProgress: (sent: number) => void = () => undefined, signal = new AbortController().signal, person = personNow()) =>
    resumable(person, content, `/drive/upload/v3/files/${encodeURIComponent(id)}`, "PATCH", { originalFilename: content.name }, onProgress, signal),

  activity: (id: string, folder: boolean, pageToken?: string, only?: "permissionChange") =>
    call<QueryDriveActivityResponse>(`/drive/activity/v2/activity:query`, {
      method: "POST",
      body: JSON.stringify({
        ...(folder ? { ancestorName: `items/${id}` } : { itemName: `items/${id}` }), pageSize: 50, pageToken, filter: only && "detail.action_detail_case:PERMISSION_CHANGE",
      } satisfies QueryDriveActivityRequest),
    }),

  approvals: (id: string, pageToken?: string) =>
    call<ApprovalList>(`/drive/v3/files/${encodeURIComponent(id)}/approvals${query({ pageToken })}`),
  startApproval: (id: string, request: ApprovalStart) =>
    call<Approval>(`/drive/v3/files/${encodeURIComponent(id)}/approvals:start`, { method: "POST", body: JSON.stringify(request) }),
  approvalAction: (id: string, approval: string, method: "approve" | "decline" | "cancel" | "comment" | "reassign" | "due", message = "", more: object = {}) =>
    call<Approval>(`/drive/v3/files/${encodeURIComponent(id)}/approvals/${encodeURIComponent(approval)}:${method}`, {
      method: "POST",
      body: JSON.stringify({ message, ...more }),
    }),

  inbox: (pageToken = "") =>
    call<Inbox>(`/drive/v3/inbox${pageToken ? `?pageToken=${encodeURIComponent(pageToken)}` : ""}`),

  settings: () => call<Settings>(`/drive/v3/settings`),
  saveSettings: (patch: SettingsChange) => call<Settings>(`/drive/v3/settings`, { method: "PATCH", body: JSON.stringify(patch) }),

  workspaces: (includeHidden = false) =>
    call<WorkspaceList>(`/drive/v3/workspaces${query({ includeHidden: includeHidden || undefined })}`),
  createWorkspace: (name: string) => call<Workspace>(`/drive/v3/workspaces`, { method: "POST", body: JSON.stringify({ name }) }),
  updateWorkspace: (id: string, patch: Pick<WorkspaceChange, "name" | "hidden">) =>
    call<Workspace>(`/drive/v3/workspaces/${id}`, { method: "PATCH", body: JSON.stringify(patch) }),
  deleteWorkspace: (id: string) => call<void>(`/drive/v3/workspaces/${id}`, { method: "DELETE" }),
  workspaceFiles: (id: string) =>
    call<Pick<Listed, "files">>(`/drive/v3/workspaces/${id}/files${query({ fields: `files(${FILE_FIELDS})` })}`),
  addToWorkspace: (id: string, fileId: string) =>
    call<Workspace>(`/drive/v3/workspaces/${id}/files`, { method: "POST", body: JSON.stringify({ fileId }) }),
  removeFromWorkspace: (id: string, fileId: string) =>
    call<void>(`/drive/v3/workspaces/${id}/files/${encodeURIComponent(fileId)}`, { method: "DELETE" }),
};
