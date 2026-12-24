// Moving folders from one's own drive into a shared drive, asked once the move
// window has closed: the drive by its name, how many items go, with all the
// folders hold, and what the move changes — the owner keeps access, the drive
// owns them, and everyone who sees the drive reaches them. The items are
// counted while the window is up, and moving waits for no count.
import { useEffect, useState } from "react";
import { api, FOLDER, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";

export function ToDrive({ drive, files, onMove }: { drive: string; files: DriveFile[]; onMove: () => void }) {
  const { closeDialog } = useDrive();
  const [count, setCount] = useState<number | null>(null);
  useEffect(() => {
    let live = true;
    void (async () => {
      let found = files.length;
      for (const { id } of files.filter((file) => file.mimeType === FOLDER)) {
        for (let next: string | undefined = ""; live && next !== undefined; ) {
          const page = await api.inside(id, next || undefined);
          found += page.files.length;
          next = page.nextPageToken || undefined;
        }
      }
      if (live) setCount(found);
      // Where they can't be counted, those picked are what is said.
    })().catch(() => live && setCount(files.length));
    return () => {
      live = false;
    };
  }, [files]);
  return (
    <Dialog
      wide="toDrive"
      title={t("dialog.toDriveAskTitle", { drive })}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" autoFocus onClick={() => (closeDialog(), onMove())}>
            {t("dialog.moveHere")}
          </button>
        </>
      }
    >
      <div className="to-drive">
        <Icon name="move" size={44} />
        <div>
          <p className="to-drive-count">{count === null ? t("dialog.toDriveAskCounting") : t("dialog.toDriveAskCount", { count })}</p>
          <ul className="to-drive-list">
            <li><Icon name="check" size={24} /><span>{t("dialog.toDriveAskOwner")}</span></li>
            <li><Icon name="sharedDrive" size={24} /><span>{t("dialog.toDriveAskOwns", { drive })}</span></li>
            <li><Icon name="share" size={24} /><span>{t("dialog.toDriveAskSees", { drive })}</span></li>
          </ul>
        </div>
      </div>
    </Dialog>
  );
}
