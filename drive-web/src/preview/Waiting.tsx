// What a preview shows while it reads what it draws.
import { useEffect } from "react";
import { takeLine, useFileComing } from "@leafen/shared-web/filesComing";
import { formatSize } from "../format";
import { t } from "../i18n";

/** A blue spinner, in the middle of the window whatever the kind, after a moment; its words are for a screen reader. */
export function Waiting() {
  return (
    <div className="pv-wait" role="status" aria-label={t("app.loading")}>
      <span className="dialog-wait" />
    </div>
  );
}

/** The same while a file read whole comes: under it, where that takes a while, how much has, and once nothing more does, a way to have it anew. */
export function WaitingForFile({ id, onAgain }: { id: string; onAgain: () => void }) {
  const file = useFileComing(id);
  useEffect(takeLine, []);
  const percent = file?.there ? Math.min(99, Math.floor((file.come / file.there) * 100)) : undefined;
  const said = file && (file.stalled ? t("preview.stalled")
    : file.there ? t("preview.come", { come: formatSize(file.come), there: formatSize(file.there), percent: percent ?? 0 }) : formatSize(file.come));
  return (
    <>
      <Waiting />
      {file && (
        <div className="pv-come">
          <span role="progressbar" aria-label={t("app.loading")} aria-valuenow={percent} aria-valuetext={said ?? undefined}>{said}</span>
          {file.stalled && <button className="pill-button" onClick={onAgain}>{t("app.again")}</button>}
        </div>
      )}
    </>
  );
}
