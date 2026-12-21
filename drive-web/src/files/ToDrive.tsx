// Moving items from one's own drive into a shared drive, asked as the
// original asks once the move window has closed: the drive by its name, how
// many items, and what the move changes — the owner keeps access, the drive
// owns them, and everyone who sees the drive reaches them.
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";

export function ToDrive({ drive, count, onMove }: { drive: string; count: number; onMove: () => void }) {
  const { closeDialog } = useDrive();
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
          <p className="to-drive-count">{count === 1 ? t("dialog.toDriveAskOne") : t("dialog.toDriveAskCount", { count })}</p>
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
