// Tools › Review suggested edits of a document edited, as the original's box for a Word file: Reject all and Accept all at
// first, and once a suggestion is gone to by the word processor's own commands, Reject and Accept it, each with a list beside
// it to reject or accept all, as many as the file has (counted in it as last saved, docxMarks.ts); and how the document shows
// them: with the suggestions marked, or as if all were accepted, or all rejected, the file drawn to read over the editor
// (changesPreview.ts) — a preview has the box's first Reject all and Accept all, as the original's, and the toolbar its short
// one, which the box tells its caller of (onAsIf). Its look is the reading box's (reading-review.css, ReadingReview.tsx).
import { useEffect, useState } from "react";
import { CaretDownIcon, CaretUpIcon, CloseIcon } from "@leafen/shared-web/icons";
import { readMarks } from "./docxMarks";
import { t, type MessageKey } from "./i18n";
import { useChangesPreview, type AsIf } from "./changesPreview";
import "./reading-review.css";

type Shown = "shown" | AsIf;
type Run = (command: string, params?: object) => Promise<unknown>;

/** How often the box looks whether the file was saved since it counted its suggestions. */
const countEvery = 1_000;

export function EditorReview({ run, bytes, onAsIf, onClose }: {
  run: Run; bytes: () => Uint8Array | null; /** The way the document is previewed, or null as it is shown marked. */ onAsIf: (way: AsIf | null) => void; onClose: () => void;
}) {
  const [shown, setShown] = useState<Shown>("shown");
  const [list, setList] = useState<"accept" | "reject" | null>(null);
  // Gone to a suggestion: each one's Reject and Accept, as the original's box once a suggestion is chosen.
  const [goneTo, setGoneTo] = useState(false);
  const [count, setCount] = useState<number | null>(null);
  useEffect(() => {
    let counted: Uint8Array | null = null;
    const look = () => {
      const now = bytes();
      if (!now || now === counted) return;
      counted = now;
      void readMarks(now).then((marks) => setCount(marks.suggestions), () => undefined);
    };
    look();
    const timer = window.setInterval(look, countEvery);
    return () => window.clearInterval(timer);
  }, [bytes]);
  const counted = (label: MessageKey) => (count === null ? t(label) : `${t(label)}(${count})`);
  const asIf = shown === "shown" ? null : shown;
  useChangesPreview(asIf, bytes, run);
  useEffect(() => onAsIf(asIf), [asIf, onAsIf]);
  useEffect(() => () => onAsIf(null), [onAsIf]);
  const show = (way: Shown) => setShown(way);
  // Done to the document, which the preview then shows as it is.
  const all = (command: "review.acceptAll" | "review.rejectAll") => (setList(null), show("shown"), void run(command));
  const split = goneTo && shown === "shown";
  const splitOf = (which: "accept" | "reject", label: MessageKey, primary: boolean) => (
    <span className="review-split">
      <button type="button" className={`pill${primary ? " primary" : ""}`} onClick={() => void run(`review.${which}`, { next: true })}>{t(which === "accept" ? "tools.accept" : "tools.reject")}</button>
      <button type="button" className={`pill more${primary ? " primary" : ""}`} aria-haspopup="menu" aria-expanded={list === which} aria-label={t(label)} title={t(label)}
        onClick={() => setList(list === which ? null : which)}>
        <CaretDownIcon size={18} />
      </button>
      {list === which && (
        <div className="review-list" role="menu">
          <button type="button" role="menuitem" onClick={() => all(which === "accept" ? "review.acceptAll" : "review.rejectAll")}>{counted(label)}</button>
        </div>
      )}
    </span>
  );
  return (
    <div className="reading-review editor-review" role="dialog" aria-labelledby="editor-review-title"
      onKeyDown={(event) => event.key === "Escape" && (event.stopPropagation(), list ? setList(null) : onClose())}>
      <div className="reading-review-head">
        <h2 id="editor-review-title">{t("review.title")}</h2>
        <button type="button" className="round" title={t("review.previous")} aria-label={t("review.previous")} onClick={() => (setGoneTo(true), void run("review.previousChange"))}>
          <CaretUpIcon size={20} />
        </button>
        <button type="button" className="round" title={t("review.next")} aria-label={t("review.next")} onClick={() => (setGoneTo(true), void run("review.nextChange"))}>
          <CaretDownIcon size={20} />
        </button>
        <button type="button" className="round" title={t("comments.close")} aria-label={t("comments.close")} onClick={onClose}><CloseIcon size={20} /></button>
      </div>
      <select aria-label={t("review.title")} value={shown} onChange={(event) => show(event.target.value as Shown)}>
        <option value="shown">{t("review.shown")}</option>
        <option value="accepted">{t("review.previewAccepted")}</option>
        <option value="rejected">{t("review.previewRejected")}</option>
      </select>
      <div className="reading-review-foot">
        {split ? splitOf("reject", "tools.rejectAll", false) : <button type="button" className="pill quiet" onClick={() => all("review.rejectAll")}>{t("tools.rejectAll")}</button>}
        {split ? splitOf("accept", "tools.acceptAll", true) : <button type="button" className="pill primary" onClick={() => all("review.acceptAll")}>{t("tools.acceptAll")}</button>}
      </div>
    </div>
  );
}
