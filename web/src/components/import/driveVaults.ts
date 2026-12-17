import type { Session } from "../../types";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";

// The Obsidian vaults in the person's drive, for the card that moves them
// (vaultCards.ts): a vault is a folder holding Obsidian's ".obsidian"
// settings folder, found by the drive's own search in every drive the person
// has — their My Drive and the shared drives, where the WebDAV drive app's
// "My files" and "Shared files" went. A vault picked comes as one ZIP of its
// folder, which the drive makes as the person downloads it, and the card's
// screen reads it as a ZIP the person chose.

/** A vault's folder in the drive: its ID and its name there. */
export type DriveVault = { id: string; name: string };

/**
 * The vaults the person may open in their drive, by name, and how many more
 * the drive holds whose folder couldn't be read this time.
 */
export type DriveVaults = { vaults: DriveVault[]; unread: number };

const FOLDER = "application/vnd.google-apps.folder";
const EVERY_DRIVE = { corpora: "allDrives", includeItemsFromAllDrives: "true", supportsAllDrives: "true" };
// The search goes page by page to its end, each page as large as the drive gives one.
const PAGE_SIZE = "1000";
// The vaults' folders are read this many at a time, so a drive holding many
// isn't asked for all of them at once.
const NAMES_AT_ONCE = 6;

/** The drive's refusal or failure, with its status and Google's reason. */
class DriveAnswerError extends Error {
  constructor(message: string, readonly status: number, readonly reason: string) { super(message); }
}

async function driveAnswer<T>(session: Session, path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetchSignedIn(path, init, session);
  const body = await response.json().catch(() => null) as (T & { error?: { message?: string; errors?: { reason?: string }[] } }) | null;
  if (!response.ok || !body) {
    throw new DriveAnswerError(body?.error?.message || `The drive answered ${response.status}.`, response.status, body?.error?.errors?.[0]?.reason ?? "");
  }
  return body;
}

// A folder gone since the search, or one the person may not open, is no vault
// of theirs; any other failure leaves a vault unread, which the list says.
function notTheirs(error: unknown): boolean {
  return error instanceof DriveAnswerError
    && (error.status === 404 || error.status === 403 && /^insufficient(File)?Permissions$/u.test(error.reason));
}

/** Runs work on each item, at most `most` at once, its answers in the items' order. */
async function eachFew<T, R>(items: readonly T[], most: number, work: (item: T) => Promise<R>): Promise<R[]> {
  const out = new Array<R>(items.length);
  let next = 0;
  const lane = async () => {
    while (next < items.length) {
      const at = next;
      next += 1;
      out[at] = await work(items[at]);
    }
  };
  await Promise.all(Array.from({ length: Math.min(most, items.length) }, lane));
  return out;
}

/**
 * Every vault the person may open in their drive, by name: the search for
 * Obsidian's settings folders follows the drive's pages to the end, and each
 * vault's folder is read for its name; a folder that couldn't be read is
 * counted, not dropped unsaid.
 */
export async function listDriveVaults(session: Session, signal?: AbortSignal): Promise<DriveVaults> {
  const folders = new Set<string>();
  let page = "";
  do {
    const query = new URLSearchParams({
      q: `name = '.obsidian' and mimeType = '${FOLDER}' and trashed = false`, fields: "nextPageToken,files(parents)", pageSize: PAGE_SIZE, ...EVERY_DRIVE,
    });
    if (page) query.set("pageToken", page);
    const list = await driveAnswer<{ files?: { parents?: string[] }[]; nextPageToken?: string }>(session, `/drive/v3/files?${query}`, { signal });
    for (const parent of (list.files ?? []).flatMap((file) => file.parents ?? [])) folders.add(parent);
    page = list.nextPageToken ?? "";
  } while (page);
  let unread = 0;
  const found = await eachFew([...folders], NAMES_AT_ONCE, (id) => driveAnswer<{ id?: string; name?: string; trashed?: boolean }>(session,
    `/drive/v3/files/${encodeURIComponent(id)}?${new URLSearchParams({ fields: "id,name,trashed", supportsAllDrives: "true" })}`, { signal })
    .catch((error: unknown) => {
      if (signal?.aborted) throw error;
      if (!notTheirs(error)) unread += 1;
      return null;
    }));
  // A folder in the trash isn't offered.
  const vaults = found.flatMap((folder) => folder?.id && folder.name && !folder.trashed ? [{ id: folder.id, name: folder.name }] : [])
    .sort((a, b) => a.name.localeCompare(b.name));
  return { vaults, unread };
}

/** A vault's folder as one ZIP, named for the vault. */
export async function driveVaultFile(session: Session, vault: DriveVault, signal?: AbortSignal): Promise<File> {
  const asked = await driveAnswer<{ downloadUrl?: string }>(session, "/drive/v3/files/archive", {
    method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ fileIds: [vault.id] }), signal,
  });
  if (!asked.downloadUrl) throw new Error("The drive gave no address to download the vault from.");
  // The address is the drive's on this server, which the page reaches its own way.
  const address = new URL(asked.downloadUrl, window.location.origin);
  const response = await fetchSignedIn(`${address.pathname}${address.search}`, { signal }, session);
  if (!response.ok) throw new Error(`The drive answered ${response.status}.`);
  return new File([await response.blob()], `${vault.name}.zip`, { type: "application/zip" });
}
