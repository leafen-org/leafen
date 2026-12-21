// A shared drive's new name, asked as the original asks it: its older
// window, a × in the corner, the name in a field, and Cancel and Rename.
// The new name shows as the window closes, before the server has it, and the
// original's notice says what it became.
import { useEffect, useRef, useState } from "react";
import type { SharedDrive } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { changeDrive } from "./drivesShown";

export function DriveRename({ drive }: { drive: SharedDrive }) {
  const { closeDialog, notify, fail, refreshAside } = useDrive();
  const [name, setName] = useState(drive.name);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => field.current?.select(), []);
  const save = () => {
    const wanted = name.trim();
    if (!wanted) return;
    closeDialog();
    if (wanted !== drive.name) void changeDrive(drive, { name: wanted }).then(() => notify(t("drives.renamedTo", { name: wanted })), fail).finally(refreshAside);
  };
  return (
    <Dialog
      wide="driveName"
      title={t("drives.renameTitle")}
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button primary" disabled={!name.trim()} onClick={save}>
            {t("drives.renameGo")}
          </button>
        </>
      }
    >
      <input
        ref={field}
        className="text-field drive-name-field"
        aria-label={t("drives.renameTitle")}
        value={name}
        onChange={(event) => setName(event.target.value)}
        onKeyDown={(event) => event.key === "Enter" && save()}
      />
      <button className="icon-button drive-name-close" aria-label={t("dialog.close")} onClick={closeDialog}>
        <Icon name="close" size={18} />
      </button>
    </Dialog>
  );
}
