// Keeping items: the trash (in, out, for good, emptied), locks, and a file's
// versions — each asked first, told after with undo where there is one.
import { isFileLocked } from "@leafen/shared-web/approvalStanding";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import type { ListEdit } from "@leafen/shared-web/listPages";
import { useMemo } from "react";
import { api, FOLDER, SHORTCUT, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { sentences, t } from "../i18n";
import { Icon } from "../icons";
import { saidOf } from "../refusals";
import { folderPath, go } from "../router";
import { useDrive } from "../state";
import { eachItem, kindWord, notDone, onlyTakenOut, told } from "./each";
import { announce } from "../shell/announcing";
import { eachShown, type Becomes } from "./doing";
import { backAsTheyAre, fileEdits, gone } from "./shown";
import { FileChip } from "../share/GeneralAccess";
import "../share/share.css";
import { Versions } from "./Versions";

/** Saves bytes as a file on the person's computer. */
export function saveBlob(blob: Blob, name: string): void {
  const address = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = address;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(address), 60_000);
}

export function useKeeping() {
  const { about, notify, fail, openDialog, closeDialog, refresh, refreshAside } = useDrive();
  return useMemo(() => {
    // An undo shows as an action does; what it couldn't do is told: how many, and why the first couldn't.
    const undoing = (items: DriveFile[], becomes: (file: DriveFile) => Becomes, act: (file: DriveFile) => Promise<unknown>, back?: ListEdit<DriveFile>) =>
      void eachShown(items, becomes, act, { refused: refresh, back }).then(({ done, failed }) => {
        refreshAside();
        if (failed.length) (done.length ? notify(notDone(failed)) : fail(failed[0].error));
      });
    // Locking asks in a window of its own: wide, its lock before the title, the item under the words. What deletes for good asks in
    // one as wide as its words up to 560, its button red. What only changes items closes at once, shown before the server has it;
    // what deletes for good waits for the server to say so.
    const confirm = (title: string, body: string, yes: string, run: () => Promise<void>, about?: DriveFile, destroys = false) =>
      openDialog(
        <Dialog
          wide={about ? "lock" : destroys ? "fit" : undefined}
          title={about ? <><Icon name="lock" size={20} />{title}</> : title}
          actions={
            <>
              <button className="text-button" onClick={closeDialog}>
                {t("dialog.cancel")}
              </button>
              <button className={`text-button primary${destroys ? " destroy" : ""}`} onClick={(event) => {
                if (!destroys) return void (closeDialog(), run().catch(fail));
                event.currentTarget.disabled = true;
                void run().then(closeDialog, (error: unknown) => (closeDialog(), fail(error)));
              }}>
                {yes}
              </button>
            </>
          }
        >
          <p className="dialog-text">{body}</p>
          {about && <div><FileChip file={about} asked /></div>}
        </Dialog>,
      );
    const keeping = {
      /**
       * Puts items in the trash once asked, and what others put in a folder the person edits out of it, to its
       * owner's My Drive; `then` follows once something went (the folder one was in, left for its parent).
       */
      trash(files: DriveFile[], then?: () => void) {
        if (!files.length) return;
        if (files.some(onlyTakenOut)) return keeping.takeOut(files, then);
        const one = files.length === 1;
        const away = async () => {
          announce(t("announce.deleting", { what: kindWord(files), count: files.length }), true);
          const back = backAsTheyAre(files);
          const { done, failed } = await eachShown(files, () => null, (file) => api.trash(file.id, true), { refused: refresh });
          refreshAside();
          const went = done.map(({ item }) => item);
          if (!went.length) return fail(failed[0].error);
          then?.();
          notify(told(went.length === 1 && one ? t(went[0].mimeType === FOLDER ? "keep.trashedFolder" : went[0].mimeType === SHORTCUT ? "keep.trashedShortcut" : "keep.trashed") : t("keep.trashedCount", { count: went.length }), failed), [
            { label: t("toast.undo"), run: () => undoing(went, (file) => file, (file) => api.trash(file.id, false), back), redo: () => void away() },
          ]);
        };
        // A shortcut is told as one; what others share is told they keep it until it is deleted forever.
        const said = one ? (files[0].mimeType === SHORTCUT ? t("keep.trashShortcutBody") : t("keep.trashBody", { name: fileNameInLine(files[0].name) })) : t("keep.trashCount", { count: files.length });
        const kept = files.some((file) => file.shared && !file.driveId && file.mimeType !== SHORTCUT);
        confirm(t("keep.trashTitle"), kept ? `${said} ${t("keep.trashSharedBody")}` : said, t("keep.trashButton"), away);
      },
      /**
       * Takes items out of their folder once asked, those of the person's own among them going in the trash, each kind told
       * as what it is. No undo: what was taken out is out of the person's reach unless shared with them on its own.
       */
      takeOut(files: DriveFile[], then?: () => void) {
        const one = files.length === 1;
        const folder = files[0].mimeType === FOLDER;
        const others = files.filter(onlyTakenOut).length;
        confirm(
          one ? t(folder ? "keep.takeOutFolder" : "keep.takeOutFile") : t("keep.takeOutSome", { count: files.length }),
          one ? t("keep.takeOutBody", { name: fileNameInLine(files[0].name) })
            : sentences([t("keep.takeOutCount", { count: others }), others < files.length && t("keep.trashCount", { count: files.length - others })]),
          t("keep.takeOutButton"),
          async () => {
            const { done, failed } = await eachShown(files, () => null, (file) =>
              onlyTakenOut(file) ? api.update(file.id, {}, { removeParents: file.parents?.[0] ?? "" }) : api.trash(file.id, true), { refused: refresh });
            refreshAside();
            if (!done.length) return fail(failed[0].error);
            then?.();
            const out = done.filter(({ item }) => onlyTakenOut(item)).length;
            const said = one ? t(folder ? "keep.takenOutFolder" : "toast.removed")
              : sentences([out > 0 && t("keep.takenOutCount", { count: out }), out < done.length && t("keep.trashedCount", { count: done.length - out })]);
            notify(told(said, failed));
          },
        );
      },
      async restore(files: DriveFile[]) {
        const { done, failed } = await eachShown(files, (file) => ({ id: file.id, trashed: false }), (file) => api.trash(file.id, false),
          // Back in a place the person doesn't see, it answers with its name alone.
          { answered: (back) => ({ ...back, trashed: false }), refused: refresh });
        refreshAside();
        // Refused, it says who can.
        if (!done.length) return notify(saidOf(failed[0].error, { insufficientFilePermissions: "keep.restoreWho" }));
        const first = done[0].result;
        // A folder comes back with no way to its place in the notice.
        const place = first?.mimeType === FOLDER ? undefined : first?.parents?.[0];
        const undone = done.map(({ result }) => result);
        notify(told(done.length === 1 && files.length === 1 ? t("keep.restored", { name: fileNameInLine(first.name) }) : t("keep.restoredCount", { count: done.length }), failed), [
          ...(place ? [{ label: t("keep.showLocation"), run: () => go(folderPath(place, about.rootFolderId)) }] : []),
          // Who restores but may not trash, a shared drive's contributor, is offered no undo.
          ...(undone.every((file) => file.capabilities?.canTrash) ? [{ label: t("toast.undo"), run: () => undoing(undone, () => null, (item) => api.trash(item.id, true)), redo: () => void keeping.restore(files) }] : []),
        ]);
      },
      deleteForever(files: DriveFile[]) {
        if (!files.length) return;
        confirm(
          t("keep.deleteTitle"),
          files.length === 1 ? t("keep.deleteBody", { name: fileNameInLine(files[0].name) }) : t("keep.deleteCount", { count: files.length }),
          t("keep.deleteButton"),
          async () => {
            const { done, failed } = await eachItem(files, (file) => api.deleteForever(file.id));
            const went = done.map(({ item }) => item);
            // Gone for good once the server says so, from the lists without reading them again.
            fileEdits.show(gone(went.map((item) => item.id)));
            refreshAside();
            if (!done.length) return fail(failed[0].error);
            notify(told(went.length === 1 && files.length === 1 ? t(went[0].mimeType === FOLDER ? "keep.deletedFolder" : "keep.deletedFile") : t("keep.deletedCount", { count: went.length }), failed));
          },
          undefined,
          true,
        );
      },
      /** Emptied with no notice after; a shared drive's trash is named by its drive. */
      emptyTrash(driveId?: string, driveName?: string) {
        const body = driveName ? t("keep.emptyDriveBody", { name: driveName }) : t("keep.emptyBody");
        confirm(t("keep.deleteTitle"), body, t("keep.deleteButton"), async () => {
          await api.emptyTrash(driveId);
          refresh();
        }, undefined, true);
      },
      lock(file: DriveFile) {
        confirm(t("keep.lockTitle"), t("keep.lockBody"), t("keep.lockButton"), () => keeping.setLock(file, true), file);
      },
      unlock(file: DriveFile) {
        confirm(t("keep.unlockTitle"), t("keep.unlockBody"), t("keep.unlock"), () => keeping.setLock(file, false), file);
      },
      /** Its lock shows on it, or goes, before the server has it. */
      async setLock(file: DriveFile, readOnly: boolean) {
        const contentRestrictions = readOnly ? [{ type: "globalContentRestriction", readOnly, ownerRestricted: false, systemRestricted: false }] : [];
        const { failed } = await eachShown([file], ({ id }) => ({ id, contentRestrictions }), ({ id }) => api.lock(id, readOnly), { answered: (now) => now, refused: refresh });
        if (failed.length) return fail(failed[0].error);
        notify(t(readOnly ? "keep.locked" : "keep.unlocked"));
      },
      versions(file: DriveFile) {
        openDialog(<Versions file={file} />);
      },
    };
    return keeping;
  }, [about.rootFolderId, notify, fail, openDialog, closeDialog, refresh, refreshAside]);
}

/** Whether an item is locked. */
export function isLocked(file: DriveFile): boolean {
  return isFileLocked(file);
}
