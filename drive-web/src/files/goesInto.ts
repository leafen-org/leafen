// Where items may be moved, as the server decides it (its move.go): what is in
// a shared drive leaves it with the drive's managers alone, a folder comes into
// one with them alone, and nothing goes where the person adds nothing. The move
// window, a drag and a paste ask it here, so each says why before anything is
// asked of the server.
import { FOLDER, type DriveFile } from "../api";
import { t } from "../i18n";
import type { NotHere } from "../dialogs/FolderPicker";

/** Why items can't go into a folder, by the reason refusals.ts has words for; null where they can, or where what the person may do there isn't known. */
export function keptOutOf(files: DriveFile[], to: DriveFile): "outOfDrive" | "folderIntoDrive" | "addsNothing" | null {
  const across = files.filter((file) => file.driveId !== to.driveId);
  if (across.some((file) => file.driveId && file.capabilities?.canMoveItemOutOfDrive === false)) return "outOfDrive";
  if (to.capabilities?.canAddChildren === false) return "addsNothing";
  if (to.driveId && to.capabilities?.canAddFolderFromAnotherDrive === false && across.some((file) => file.mimeType === FOLDER)) return "folderIntoDrive";
  return null;
}

const words = { outOfDrive: "refused.outOfDrive", folderIntoDrive: "refused.folderIntoDrive", addsNothing: "refused.addsNothing" } as const;

/** What the picker says of a folder that takes nothing of these: a shared drive, or all outside one, is shut; a folder shared to look at is still walked into, as another in it may take them. */
export function notHere(files: DriveFile[], to: DriveFile): NotHere | null {
  const why = keptOutOf(files, to);
  return why && { why: t(words[why]), shut: why !== "addsNothing" || Boolean(to.driveId) };
}
