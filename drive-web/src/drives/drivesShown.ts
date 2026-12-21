// The shared drives as the screens show them — their page, the left side's
// tree, the head of their folders — and what is done to one, shown in all of
// them at once (shownThings.ts). A drive the screens know of heads its page
// before the server is asked of it.
import { api, FOLDER, type SharedDrive } from "../api";
import { knownDrives } from "../files/listShown";
import { changed, fileEdits, knownFolders } from "../files/shown";
import { editedThing, shownThings } from "../shownThings";

export const shownDrives = shownThings<SharedDrive>();

/** A shared drive's top folder as an item, for the dialogs that take one. */
export function driveFolder(drive: SharedDrive) {
  return { id: drive.id, name: drive.name, mimeType: FOLDER, driveId: drive.id };
}

/** Keeps the drives read, each with its top folder: its page heads with them as it opens. */
export function knowDrives(drives: SharedDrive[]): void {
  for (const drive of drives) {
    knownDrives.set(drive.id, drive);
    knownFolders.set(drive.id, { ...knownFolders.get(drive.id), ...driveFolder(drive) });
  }
}

shownDrives.edits.listen((edit) => {
  for (const drive of [...knownDrives.values()]) {
    const now = editedThing(drive, edit);
    if (now) knownDrives.set(drive.id, now);
    else (knownDrives.delete(drive.id), knownFolders.delete(drive.id));
  }
});

/** Changes a shared drive's name or theme: shown at once, taken back where the server refuses it. */
export async function changeDrive(drive: SharedDrive, patch: { name?: string; themeId?: string }): Promise<void> {
  // A path under it begins with its name, which is its top folder's.
  const named = (name: string) => changed([{ id: drive.id, name }]);
  const release = patch.name === undefined ? undefined : fileEdits.hold(named(patch.name));
  try {
    // A theme of the gallery takes the place of a picture.
    await shownDrives.change(drive, patch.themeId === undefined ? patch : { ...patch, backgroundImageLink: undefined }, () => api.updateDrive(drive.id, patch));
  } catch (error) {
    if (release) fileEdits.show(named(drive.name));
    throw error;
  } finally {
    release?.();
  }
}

/** Puts a shared drive among the person's hidden ones, or back. */
export const hideDrive = (drive: SharedDrive, hidden: boolean): Promise<void> => shownDrives.change(drive, { hidden }, async () => void (await api.hideDrive(drive.id, hidden)));
