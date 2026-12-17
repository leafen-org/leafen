// Offline in the drive's settings: one switch for this device, as the
// original's, with what is here and how much of the disk it takes.
import { useState } from "react";
import { formatSize } from "../format";
import { t } from "../i18n";
import { ConfirmDialog } from "../dialogs/ConfirmDialog";
import { useDrive } from "../state";
import { turnOff, turnOn, unsentHere, useOffline } from "./offline";
import "./offline.css";
import { guideUrl } from "../shell/guide";

export function OfflineSetting() {
  const { settings, openDialog, fail } = useDrive();
  const { possible, on, list, progress } = useOffline();
  const [busy, setBusy] = useState(false);
  const allowed = settings.organization.offline;
  const change = async (next: boolean) => {
    setBusy(true);
    try {
      if (next) await turnOn();
      else {
        const unsent = await unsentHere();
        if (unsent) {
          openDialog(
            <ConfirmDialog danger title={t("offline.offTitle")} action={t("offline.offAnyway")} onConfirm={() => turnOff({ changes: true })}>
              {t("offline.offUnsent", { count: unsent })}
            </ConfirmDialog>,
          );
        } else await turnOff();
      }
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  const size = list?.files.reduce((sum, file) => sum + file.size, 0) ?? 0;
  const why = !allowed ? "offline.notAllowed" : !possible ? "offline.notPossible" : null;
  return (
    <>
      <label className="choice">
        <input type="checkbox" checked={on} disabled={busy || why !== null} onChange={(event) => void change(event.target.checked)} />
        {t("offline.setting")}
      </label>
      <p className="muted settings-note">
        {t(why ?? "offline.sharedComputer")}
        {/* The original's way to more on it, after the warning. */}
        {!why && <> <a href={guideUrl("settings")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a></>}
      </p>
      {on && (
        <p className="muted settings-note" role="status">
          {progress ? t("offline.keeping", { done: progress.done, of: progress.of }) : t("offline.here", { count: list?.files.length ?? 0, size: formatSize(String(size)) })}
        </p>
      )}
    </>
  );
}
