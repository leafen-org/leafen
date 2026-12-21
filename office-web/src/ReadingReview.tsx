// Tools › Review suggested edits of a document only read, as the original's
// box for a viewer: its suggested changes gone through one after another,
// each brought into view and marked, and how the document shows them — with
// the suggestions marked, or as if all were accepted, or all rejected. Only
// an editor accepts or rejects one: Accept all and Reject all stand greyed.
// What is read is the light view's drawing of the file's tracked changes (an
// <ins> for what was put in, a <del> for what was taken out — read.ts), one
// gone to chosen with its card beside the page (ReadingMargin.tsx); the
// file is not changed, and the document shows its suggestions again as the
// box closes.
import { useEffect, useMemo, useState } from "react";
import { CaretDownIcon, CaretUpIcon, CloseIcon } from "@leafen/shared-web/icons";
import { changeGroups } from "./docxMarks";
import { t, type MessageKey } from "./i18n";
import { chooseChange } from "./ReadingMargin";
import "./reading-review.css";

type Shown = "shown" | "accepted" | "rejected";
const ways: [Shown, MessageKey][] = [["shown", "review.shown"], ["accepted", "review.previewAccepted"], ["rejected", "review.previewRejected"]];

/** The document read, as the light view draws it. */
const place = () => document.querySelector<HTMLElement>(".office-stage > main.light.docx");

export function ReadingReview({ onClose }: { onClose: () => void }) {
  const [shown, setShown] = useState<Shown>("shown");
  const [at, setAt] = useState(-1);
  const all = useMemo(() => {
    const root = place();
    return root ? changeGroups(root) : [];
  }, []);
  // How the document shows its suggestions, while the box is open.
  useEffect(() => {
    const root = place();
    root?.classList.toggle("changes-accepted", shown === "accepted");
    root?.classList.toggle("changes-rejected", shown === "rejected");
    return () => root?.classList.remove("changes-accepted", "changes-rejected");
  }, [shown]);
  // The suggestion gone to, marked and in view.
  useEffect(() => {
    const now = all[at];
    if (!now) return;
    // Its card beside the page chosen with it, as the original's (ReadingMargin.tsx).
    chooseChange(now[0]);
    now[0].scrollIntoView({ block: "center" });
  }, [all, at]);
  const go = (by: 1 | -1) => all.length && setAt((now) => (now < 0 ? (by > 0 ? 0 : all.length - 1) : (now + by + all.length) % all.length));
  return (
    <div className="reading-review" role="dialog" aria-labelledby="reading-review-title"
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), onClose())}>
      <div className="reading-review-head">
        <h2 id="reading-review-title">{t("review.title")}</h2>
        <button type="button" className="round" title={t("review.previous")} aria-label={t("review.previous")} disabled={!all.length} onClick={() => go(-1)}>
          <CaretUpIcon size={20} />
        </button>
        <button type="button" className="round" title={t("review.next")} aria-label={t("review.next")} disabled={!all.length} onClick={() => go(1)}>
          <CaretDownIcon size={20} />
        </button>
        <button type="button" className="round" title={t("comments.close")} aria-label={t("comments.close")} onClick={onClose}><CloseIcon size={20} /></button>
      </div>
      <select aria-label={t("review.title")} value={shown} onChange={(event) => setShown(event.target.value as Shown)}>
        {ways.map(([way, label]) => <option key={way} value={way}>{t(label)}</option>)}
      </select>
      <div className="reading-review-foot">
        <button type="button" className="pill" disabled>{t("tools.rejectAll")}</button>
        <button type="button" className="pill primary" disabled>{t("tools.acceptAll")}</button>
      </div>
    </div>
  );
}
