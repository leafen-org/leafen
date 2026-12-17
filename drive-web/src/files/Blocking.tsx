// Blocking someone outside the organization and reporting what they share, as
// the original's windows ask them: a reported item goes in the person's spam.
import { useState } from "react";
import type { DriveFile } from "../api";
import { t, type MessageKey } from "../i18n";
import { Check, Face, ShareWindow } from "../share/parts";
import { sharingApi, type ReportReason } from "../share/sharingApi";
import { useDrive } from "../state";
import "../share/share.css";

const reasons: ReportReason[] = ["spam", "intimate", "offensive", "harmful", "illegal"];

/** Whose an item is, as its owner is named here. */
export const ownerOf = (file: DriveFile) => file.owners?.[0]?.emailAddress || file.owners?.[0]?.displayName || "";

function useDeed() {
  const { closeDialog, refresh, notify, fail } = useDrive();
  const [busy, setBusy] = useState(false);
  const run = (work: Promise<unknown>, said: string) => {
    setBusy(true);
    work.then(() => (closeDialog(), refresh(), notify(said)), (error: unknown) => (fail(error), setBusy(false)));
  };
  return { busy, run, closeDialog };
}

export function ReportDialog({ file }: { file: DriveFile }) {
  const { busy, run, closeDialog } = useDeed();
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [block, setBlock] = useState(true);
  return (
    <ShareWindow
      title={t("block.reportTitle")}
      foot={
        <>
          <span className="grow" />
          <button className="text-button" onClick={closeDialog}>
            {t("share.cancel")}
          </button>
          <button className="share-pill filled" disabled={!reason || busy} onClick={() => reason && run(sharingApi.report(file.id, reason, block), t(block ? "block.reportedBlocked" : "block.reported", { who: ownerOf(file) }))}>
            {t("block.reportButton")}
          </button>
        </>
      }
    >
      <div className="report-reasons" role="radiogroup" aria-label={t("block.reportTitle")}>
        {reasons.map((each) => (
          <label key={each} className="share-check">
            <input type="radio" name="reason" checked={reason === each} onChange={() => setReason(each)} />
            <span>{t(`block.reason.${each}` as MessageKey)}</span>
          </label>
        ))}
      </div>
      <div className="report-block">
        <Check checked={block} label={t("block.alsoBlock", { who: ownerOf(file) })} hint={t("block.body")} onChange={setBlock} />
      </div>
    </ShareWindow>
  );
}

export function BlockDialog({ file }: { file: DriveFile }) {
  const { busy, run, closeDialog } = useDeed();
  const owner = file.owners?.[0];
  return (
    <ShareWindow
      narrow title={t("block.title")}
      foot={
        <>
          <span className="grow" />
          <button className="text-button" onClick={closeDialog}>
            {t("share.cancel")}
          </button>
          <button className="share-pill filled" disabled={busy} onClick={() => run(sharingApi.block(file.id), t("block.blocked", { who: ownerOf(file) }))}>
            {t("block.button")}
          </button>
        </>
      }
    >
      <div className="share-request">
        <Face name={owner?.displayName || ownerOf(file)} />
        <span className="share-names">
          <span className="share-name">{owner?.displayName || ownerOf(file)}</span>
          <span className="share-under">{owner?.emailAddress}</span>
        </span>
      </div>
      <p className="share-lead">{t("block.body")}</p>
    </ShareWindow>
  );
}
