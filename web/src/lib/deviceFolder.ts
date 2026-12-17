import { isPackagedClient } from "./packagedClient";
import { isPhoneApp } from "./packagedOrigins";
import { activeProfileId, LOCAL_PROFILE_ID } from "./profileRegistry";

// A folder picked with the system's dialog, for the app's own server: in the
// desktop app on its local profile that server runs on this computer, so a
// folder picked here is one it can write. The phone apps run no server of
// their own. Another server's folders are typed as that server names them.

/** Whether this window can ask for a folder its server can write: the desktop app's own server's. */
export function canChooseServerFolder(): boolean {
  return serverOnThisComputer();
}

/** Whether the server is the desktop app's own, on this computer. */
export function serverOnThisComputer(): boolean {
  return isPackagedClient() && !isPhoneApp() && activeProfileId() === LOCAL_PROFILE_ID;
}

/** The folder the person picked, or null when they cancelled. */
export async function chooseServerFolder(title: string): Promise<string | null> {
  const { Call } = await import("@wailsio/runtime");
  const folder: unknown = await Call.ByName("main.FolderChooser.Choose", title);
  return typeof folder === "string" && folder !== "" ? folder : null;
}

/** A cloud drive's folder the app found on this computer. */
export type SyncFolder = {
  service: "google-drive" | "icloud-drive" | "dropbox" | "onedrive";
  account: string;
  path: string;
};

const SYNC_SERVICES = new Set<string>(["google-drive", "icloud-drive", "dropbox", "onedrive"]);

/** The cloud services' own names, which stay in every language. */
export const SYNC_SERVICE_NAMES: Record<SyncFolder["service"], string> = {
  "google-drive": "Google Drive", "icloud-drive": "iCloud Drive", dropbox: "Dropbox", onedrive: "OneDrive",
};

/**
 * Where a cloud folder keeps the backups, named as its drive shows it —
 * "My Drive › Leafen backups", "OneDrive › Leafen backups" — never as its
 * path on this computer, whose user folder puts the computer account's name
 * on every shared screen (C:\Users\<name>\OneDrive, /Users/<name>/Library/…).
 * The path stays the row's tip. A Google Drive's own folder is named as that
 * drive names it in its language; the others' folder is the drive itself.
 */
export function syncFolderPlace(folder: SyncFolder): string {
  return `${syncFolderDrive(folder)} › Leafen backups`;
}

const pathParts = (path: string) => path.split(/[\\/]+/u).filter(Boolean);

/** A cloud folder's drive as the drive names itself: a Google Drive's own folder in its language, the others the service. */
function syncFolderDrive(folder: SyncFolder): string {
  const parts = pathParts(folder.path);
  return folder.service === "google-drive" && parts.length ? parts[parts.length - 1] : SYNC_SERVICE_NAMES[folder.service];
}

/**
 * A folder in one of the cloud drives found on this computer, named from its
 * drive ("OneDrive", "My Drive › Work") as syncFolderPlace names the drive's
 * backups, or null for any other folder. Folders compare as the computer's
 * own do, without regard to case.
 */
export function syncFolderName(path: string, folders: readonly SyncFolder[]): string | null {
  const own = pathParts(path);
  for (const folder of folders) {
    const root = pathParts(folder.path);
    if (root.length && root.length <= own.length && root.every((part, index) => part.toLowerCase() === own[index]!.toLowerCase())) {
      return [syncFolderDrive(folder), ...own.slice(root.length)].join(" › ");
    }
  }
  return null;
}

/**
 * The cloud drives' folders on this computer, which the backup settings
 * offer first; none in a browser or for another server.
 */
export async function listSyncFolders(): Promise<SyncFolder[]> {
  if (!serverOnThisComputer()) return [];
  const { Call } = await import("@wailsio/runtime");
  const folders: unknown = await Call.ByName("main.FolderChooser.SyncFolders").catch(() => []);
  if (!Array.isArray(folders)) return [];
  return folders.filter((folder): folder is SyncFolder =>
    typeof folder === "object" && folder !== null && SYNC_SERVICES.has(String(folder.service)) &&
    typeof folder.account === "string" && typeof folder.path === "string" && folder.path !== "");
}
