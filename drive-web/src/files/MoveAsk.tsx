// What a move asks first, wherever it changes who reaches the items — from the
// move window, a drag or a paste alike: into a shared folder, everyone who sees
// it will see them; out of one, those who saw them through it no longer can;
// both are said when both are so. Into another shared drive, that the drive
// comes to own them, with both of these. A folder taken there from the move
// window is asked about once the window has closed, with how much goes along
// (ToDrive), and not here. What may not go there is refused before anything is
// asked (goesInto.ts).
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { api, ApiError, FOLDER, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import type { PickAsk } from "../dialogs/FolderPicker";
import { sentences, t } from "../i18n";
import { useDrive } from "../state";
import { keptOutOf } from "./goesInto";
import { knownFolders } from "./shown";

/** A folder with whether it is shared, its drive and what the person may do there, as the screens know it, else as the server says. */
async function sharedFolder(folder: DriveFile): Promise<DriveFile> {
  const whole = (one?: DriveFile) => one?.shared !== undefined && one.capabilities !== undefined;
  if (whole(folder)) return folder;
  const known = knownFolders.get(folder.id);
  return known && whole(known) ? known : api.get(folder.id);
}

/** `over`: asked over the move window, where the items stay picked and the folder in sight. */
export async function movingAsk(files: DriveFile[], fromName: () => Promise<string>, to: DriveFile, root: string, over = false): Promise<PickAsk | null> {
  const [{ driveId: inDrive, parents }] = files, from = parents?.[0];
  if (to.id === from) return null;
  // My Drive's top is no one's but its person's.
  const target = to.id === root ? to : await sharedFolder(to);
  const kept = keptOutOf(files, target);
  if (kept) throw new ApiError(403, kept, "These items can't go into this folder.");
  const leaving = async () => Boolean(from && from !== root && (await sharedFolder({ id: from } as DriveFile)).shared);
  const leaves = (name: string) => t("dialog.accessLeaving", { folder: fileNameInLine(name) });
  if (target.driveId && target.driveId !== inDrive) {
    if (over && files.some((file) => file.mimeType === FOLDER)) return null;
    const lost = (await leaving()) && leaves(await fromName()), folder = fileNameInLine(to.name);
    const body = over ? [t("dialog.toDriveInto", { folder }), lost] : [lost, t("dialog.toDriveBody", { folder })];
    return { title: t("dialog.toDriveTitle"), body: sentences(body), yes: t("dialog.moveHere") };
  }
  // Within a shared drive, what its folders give on top of it is not asked about when items come in.
  const enters = to.id !== root && !target.driveId && Boolean(target.shared);
  const out = await leaving();
  if (!enters && !out) return null;
  const into = fileNameInLine(to.name);
  const body = enters && out ? sentences([t("dialog.accessIntoShared", { folder: into }), leaves(await fromName())])
    : enters ? t("dialog.accessInto", { folder: into })
    : t("dialog.accessChangesBody", { folder: fileNameInLine(await fromName()) });
  return { title: t("dialog.accessChangesTitle"), body, yes: t("dialog.moveHere") };
}

/** The question over the list, after a drag or a paste: turned down, the person is told the move was cancelled. */
export function MoveAsk({ question, onMove }: { question: PickAsk; onMove: () => void }) {
  const { closeDialog, notify } = useDrive();
  const cancel = () => (closeDialog(), notify(t("toast.moveCancelled")));
  return (
    <Dialog
      title={question.title}
      onClose={cancel}
      actions={
        <>
          <button className="text-button" onClick={cancel}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" onClick={() => (closeDialog(), onMove())}>
            {question.yes}
          </button>
        </>
      }
    >
      <p className="dialog-text">{question.body}</p>
    </Dialog>
  );
}
