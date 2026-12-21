// Reporting a file read by its link, as the original's window asks it: what
// it is reported for and, if they like, why in their words. The report goes
// to the server's administrators, Leafen's one reviewer of what a server
// holds, where the original's goes to Google (internal/drive/v3/report_admins.go).
import { useState } from "react";
import { call, type DriveFile } from "../api";
import { Dialog } from "../dialogs/Dialog";
import { t, type MessageKey } from "../i18n";
import { saidOf } from "../refusals";
import type { ReportReason } from "../share/sharingApi";
import type { AbuseReportSent } from "../reportsWire.generated";
import "../share/share.css";

const reasons: ReportReason[] = ["spam", "intimate", "offensive", "harmful", "illegal"];

/** The most a report's words may be, as the server keeps them (report_admins.go reportWordsMost). */
const WORDS_MOST = 1000;

export function LinkReport({ file, onClose }: { file: DriveFile; onClose: () => void }) {
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [words, setWords] = useState("");
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState("");
  const [sent, setSent] = useState(false);
  const send = () => {
    if (!reason) return;
    setBusy(true);
    setSaid("");
    call<void>(`/drive/v3/files/${encodeURIComponent(file.id)}/leafenReport`, { method: "POST", body: JSON.stringify({ reason, words: words.trim() } satisfies AbuseReportSent) })
      .then(() => setSent(true), (error: unknown) => (setSaid(saidOf(error)), setBusy(false)));
  };
  if (sent) {
    return (
      <Dialog title={t("link.report")} onClose={onClose} actions={<button className="share-pill filled" onClick={onClose}>{t("dialog.close")}</button>}>
        <p className="dialog-text" role="status">{t("link.reported")}</p>
      </Dialog>
    );
  }
  return (
    <Dialog
      title={t("block.reportTitle")}
      onClose={onClose}
      actions={
        <>
          <button className="text-button" onClick={onClose}>{t("share.cancel")}</button>
          <button className="share-pill filled" disabled={!reason || busy} onClick={send}>{t("block.reportButton")}</button>
        </>
      }
    >
      <p className="dialog-text">{t("link.reportLead")}</p>
      <div className="report-reasons" role="radiogroup" aria-label={t("block.reportTitle")}>
        {reasons.map((each) => (
          <label key={each} className="share-check">
            <input type="radio" name="reason" checked={reason === each} onChange={() => setReason(each)} />
            <span>{t(`block.reason.${each}` as MessageKey)}</span>
          </label>
        ))}
      </div>
      <textarea
        className="text-field link-report-words" rows={4} maxLength={WORDS_MOST} value={words} aria-label={t("link.reportWords")}
        placeholder={t("link.reportWords")} onChange={(event) => setWords(event.target.value)}
      />
      {said && <p className="error-text" role="alert">{said}</p>}
    </Dialog>
  );
}
