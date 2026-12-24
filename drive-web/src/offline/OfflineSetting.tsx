// Offline in the drive's settings: one switch for this device, with what is
// here and how much of the disk it takes.
import { useState } from "react";
import { formatSize } from "../format";
import type { Making } from "@leafen/shared-web/offlineKept";
import { t } from "../i18n";
import { listed } from "../i18n/joined";
import { ConfirmDialog } from "../dialogs/ConfirmDialog";
import { useDrive } from "../state";
import { turnOff, turnOn, unsentHere, useOffline } from "./offline";
import "./offline.css";
import { guideUrl } from "../shell/guide";

const made = { docx: "new.word", xlsx: "new.excel", pptx: "new.powerpoint", hwp: "new.hangul" } as const;

/** What can be made here without the server, once it can, and what still comes for the rest, or why it doesn't. */
function Makes({ making }: { making: Making | undefined }) {
  const kinds = making?.kinds ?? [];
  const rest = making && !making.left.length ? null : t(making?.held === "saving" ? "offline.makesSaving" : making?.held === "room" ? "offline.makesNoRoom" : "offline.makesComing");
  return (
    <p className="muted settings-note" role="status">
      {kinds.length > 0 && <>{t("offline.makes", { kinds: listed(kinds.map((kind) => t(made[kind]))) })}{rest && <br />}</>}
      {rest}
    </p>
  );
}

export function OfflineSetting() {
  const { settings, openDialog, fail } = useDrive();
  const { possible, on, list, progress, full } = useOffline();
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
  const reads = list?.files.filter((file) => file.reads).length ?? 0;
  const why = !allowed ? "offline.notAllowed" : !possible ? "offline.notPossible" : null;
  return (
    <>
      <label className="choice">
        <input type="checkbox" checked={on} disabled={busy || why !== null} onChange={(event) => void change(event.target.checked)} />
        {t("offline.setting")}
      </label>
      <p className="muted settings-note">
        {t(why ?? "offline.sharedComputer")}
        {/* The way to more on it, after the warning. */}
        {!why && <> <a href={guideUrl("settings")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a></>}
      </p>
      {on && (
        <p className="muted settings-note" role="status">
          {progress ? t("offline.keeping", { done: progress.done, of: progress.of }) : t("offline.here", { count: list?.files.length ?? 0, size: formatSize(String(size)) })}
          {!progress && reads > 0 && <><br />{t("offline.reads", { count: reads })}</>}
        </p>
      )}
      {on && (full && !progress ? <p className="muted settings-note" role="status">{t("offline.noRoom")}</p> : <Makes making={list?.making} />)}
    </>
  );
}
