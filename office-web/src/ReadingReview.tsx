// Tools › Review suggested edits of a document only read, a box for a viewer:
// its suggested changes gone through one after another, each brought into view
// and marked, and how the document shows them — with the suggestions marked, or
// as if all were accepted, or all rejected. Only an editor accepts or rejects
// one: Accept all and Reject all stand greyed. What is read is the light view's
// drawing of the file's tracked changes (an <ins> for what was put in, a <del>
// for what was taken out — read.ts), one gone to chosen with its card beside
// the page (ReadingMargin.tsx); the file is not changed, and the document shows
// its suggestions again as the box closes.
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { CaretDownIcon, CaretUpIcon, CloseIcon } from "@leafen/shared-web/icons";
import { changeGroups } from "./docxMarks";
import { t, type MessageKey } from "./i18n";
import { chooseChange } from "./ReadingMargin";
import type { Settled } from "./read";
import "./reading-review.css";

type Shown = "shown" | "accepted" | "rejected";
const waysShown: [Shown, MessageKey][] = [["shown", "review.shown"], ["accepted", "review.previewAccepted"], ["rejected", "review.previewRejected"]];

/** What the light view gives with a document it drew (light.js): how to draw it again with its suggestions settled, where that takes it. */
type Drawn = HTMLElement & { wordRead?: { settle?: (way: Settled | true) => Promise<void> } };

/** The document read, as the light view draws it. */
const place = () => document.querySelector<Drawn>(".office-stage > main.light.docx");

export function ReadingReview({ onClose }: { onClose: () => void }) {
  const [shown, setShown] = useState<Shown>("shown");
  const [at, setAt] = useState(-1);
  const [drawn, setDrawn] = useState(0);
  const all = useMemo(() => {
    const root = place();
    return root ? changeGroups(root) : [];
    // Found anew once the document is drawn again.
  }, [drawn]);
  // Drawn again one way after another, where the light view has to (Drawn): never two at once.
  const ways = useRef<{ now: Settled | true; drawing: Promise<void> }>({ now: true, drawing: Promise.resolve() });
  const drawAs = useCallback((root: Drawn, way: Settled | true) => {
    if (ways.current.now === way || !root.wordRead?.settle) return;
    ways.current.now = way;
    ways.current.drawing = ways.current.drawing.then(async () => {
      if (ways.current.now !== way) return;
      await root.wordRead?.settle?.(way);
      setDrawn((now) => now + 1);
    }).catch(() => undefined);
  }, []);
  // How the document shows its suggestions, while the box is open: by its style where they are words alone, else drawn again.
  useEffect(() => {
    const root = place();
    root?.classList.toggle("changes-accepted", shown === "accepted");
    root?.classList.toggle("changes-rejected", shown === "rejected");
    if (root) drawAs(root, shown === "shown" ? true : shown);
    return () => root?.classList.remove("changes-accepted", "changes-rejected");
  }, [shown, drawAs]);
  useEffect(() => () => {
    const root = place();
    if (root) drawAs(root, true);
  }, [drawAs]);
  // The suggestion gone to, marked and in view.
  useEffect(() => {
    const now = all[at];
    if (!now) return;
    // Its card beside the page chosen with it (ReadingMargin.tsx).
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
        {waysShown.map(([way, label]) => <option key={way} value={way}>{t(label)}</option>)}
      </select>
      <div className="reading-review-foot">
        <button type="button" className="pill" disabled>{t("tools.rejectAll")}</button>
        <button type="button" className="pill primary" disabled>{t("tools.acceptAll")}</button>
      </div>
    </div>
  );
}
