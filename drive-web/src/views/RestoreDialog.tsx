// Asking before files go back to a time: first how many would, which is found
// among all that changed since, then the question with that number — and,
// checked before Restore answers, that others' files are among what may
// change.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useState } from "react";
import { api, type VersionReach } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { formatDate, formatSeconds } from "../format";
import { sentences, t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";

export function RestoreDialog({ time, onRestore }: { time: string; onRestore: () => void }) {
  const { closeDialog, fail } = useDrive();
  const [reach, setReach] = useState<VersionReach | null>(null);
  const [understood, setUnderstood] = useState(false);
  useEffect(() => {
    let live = true;
    api.restoreReach(time).then(
      (answer) => {
        if (live) setReach(answer);
      },
      (error: unknown) => {
        if (!live) return;
        closeDialog();
        fail(error);
      },
    );
    return () => {
      live = false;
    };
  }, [time]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!reach) {
    return (
      <Dialog key="finding" title={t("rewind.preparing")} wide="finding">
        <span className="rewind-ring" />
        <p className="dialog-text" role="status">{t("rewind.preparingNote")}</p>
      </Dialog>
    );
  }
  const stay = reach.locked > 0 && t("rewind.lockedStay", { count: reach.locked });
  if (!reach.files) {
    return (
      <Dialog key="none" title={t("rewind.none")} wide="rewind" actions={<button autoFocus className="text-button rewind-go" onClick={closeDialog}>{t("dialog.ok")}</button>}>
        {stay && <p className="dialog-text">{stay}</p>}
      </Dialog>
    );
  }
  return (
    <Dialog
      key="asking"
      title={t("rewind.confirmTitle")}
      wide="rewind"
      actions={
        <>
          <button className="text-button" onClick={closeDialog}>
            {t("dialog.cancel")}
          </button>
          <button className="text-button rewind-go" disabled={!understood} onClick={() => (closeDialog(), onRestore())}>
            {t("rewind.go")}
          </button>
        </>
      }
    >
      <p className="dialog-text">
        {sentences([
          t("rewind.goBack", { count: reach.files, time: `${formatDate(time)} ${formatSeconds(time)}` }),
          stay,
        ])}
      </p>
      <div className="rewind-others">
        <Icon name="info" size={24} />
        <p>{sentencePlaces({ role: <strong>{t("share.role.writer")}</strong> }, (at) => t("rewind.others", at))}</p>
      </div>
      <label className="rewind-understood">
        <span><input autoFocus type="checkbox" checked={understood} onChange={(event) => setUnderstood(event.target.checked)} /></span>
        {t("rewind.understand")}
      </label>
    </Dialog>
  );
}
