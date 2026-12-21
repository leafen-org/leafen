// Report abuse on a published file's page (PublishedPage.tsx), as the drive's link page reports a file
// (drive-web link/LinkReport.tsx): what it is reported for and, if one likes, why in one's words. It goes to
// the server's administrators, its one reviewer, where the original's goes to Google
// (internal/drive/v3/publish.go reportPublished).
import { useState } from "react";
import { t, type MessageKey } from "./i18n";
import type { AbuseReportSent } from "./reportsWire.generated";
import { refusalOf, saidOf } from "./refusals";

const reasons = ["spam", "intimate", "offensive", "harmful", "illegal"] as const;

/** The most a report's words may be, as the server keeps them (report_admins.go reportWordsMost). */
const WORDS_MOST = 1000;

export function PublishedReport({ send, onClose }: { send: (path: string, init: RequestInit) => Promise<Response>; onClose: () => void }) {
  const [reason, setReason] = useState<(typeof reasons)[number] | null>(null);
  const [words, setWords] = useState("");
  const [busy, setBusy] = useState(false);
  const [said, setSaid] = useState("");
  const [sent, setSent] = useState(false);
  const report = () => {
    if (!reason) return;
    setBusy(true);
    setSaid("");
    void send("report", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ reason, words: words.trim() } satisfies AbuseReportSent) })
      .then(async (answer) => {
        if (!answer.ok) throw await refusalOf(answer, "published report");
        setSent(true);
      })
      .catch((error: unknown) => (setSaid(saidOf(error)), setBusy(false)));
  };
  return (
    <div className="scrim">
      <div className="dialog published-report" role="dialog" aria-modal="true" aria-labelledby="published-report-title"
        onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
        <h2 id="published-report-title">{t(sent ? "published.report" : "published.reportTitle")}</h2>
        {sent ? (
          <p role="status">{t("published.reported")}</p>
        ) : (
          <>
            <p className="muted">{t("published.reportLead")}</p>
            <div role="radiogroup" aria-label={t("published.reportTitle")}>
              {reasons.map((each) => (
                <label key={each} className="check-line">
                  <input type="radio" name="reason" checked={reason === each} onChange={() => setReason(each)} />
                  {t(`published.reason.${each}` as MessageKey)}
                </label>
              ))}
            </div>
            <textarea rows={4} maxLength={WORDS_MOST} value={words} aria-label={t("published.reportWords")} placeholder={t("published.reportWords")}
              onChange={(event) => setWords(event.target.value)} />
            {said && <p className="field-note" role="alert">{said}</p>}
          </>
        )}
        <div className="dialog-buttons">
          {sent ? (
            <button type="button" className="pill primary" onClick={onClose}>{t("comments.close")}</button>
          ) : (
            <>
              <button type="button" className="pill" onClick={onClose}>{t("home.cancel")}</button>
              <button type="button" className="pill primary" disabled={!reason || busy} onClick={report}>{t("published.reportButton")}</button>
            </>
          )}
        </div>
      </div>
    </div>
  );
}
