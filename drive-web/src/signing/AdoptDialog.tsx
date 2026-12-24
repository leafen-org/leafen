// The signature a signer takes as theirs: their name, written for them or
// drawn by hand, for every field of its kind on the PDF.
import { useRef, useState, type PointerEvent as Press } from "react";
import { Dialog } from "../dialogs/Dialog";
import { t } from "../i18n";
import { Icon } from "../icons";
import { MarkShown, pathOf } from "./MarkShown";
import type { Mark } from "./signatures";

const WIDE = 520;
const TALL = 152;

export function AdoptDialog({ name: first, initials = false, onAdopt, onClose }: {
  name: string; /** For initials: their first letters in place of the whole name. */ initials?: boolean; onAdopt: (name: string, mark: Mark) => void; onClose: () => void;
}) {
  const [name, setName] = useState(first);
  const [way, setWay] = useState<"typed" | "drawn">("typed");
  const [strokes, setStrokes] = useState<[number, number][][]>([]);
  const pad = useRef<SVGSVGElement>(null);
  const whole = name.trim().replace(/\s+/gu, " ");
  const text = initials ? initialsOf(whole) : whole;
  const ready = whole && (way === "typed" ? text : strokes.length > 0);
  const draw = (event: Press) => {
    const box = pad.current?.getBoundingClientRect();
    if (event.button !== 0 || !box) return;
    event.preventDefault();
    const part = (value: number) => Math.min(1, Math.max(0, value));
    const spot = (at: { clientX: number; clientY: number }): [number, number] => [part((at.clientX - box.left) / box.width), part((at.clientY - box.top) / box.height)];
    let line = [spot(event)];
    setStrokes((all) => [...all, line]);
    const move = (now: globalThis.PointerEvent) => {
      for (const each of now.getCoalescedEvents?.() ?? [now]) line = [...line, spot(each)];
      setStrokes((all) => [...all.slice(0, -1), line]);
    };
    const stop = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", stop);
      window.removeEventListener("pointercancel", stop);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
  };
  return (
    <Dialog
      wide="adopt"
      title={
        <>
          <span data-dialog-name>{t(initials ? "sign.adoptInitials" : "sign.adopt")}</span>
          <button className="icon-button" autoFocus aria-label={t("dialog.close")} onClick={onClose}><Icon name="close" size={24} /></button>
        </>
      }
      onClose={onClose}
      actions={
        <>
          <button className="text-button" onClick={onClose}>{t("dialog.cancel")}</button>
          <button className="pill-button primary" disabled={!ready} onClick={() => onAdopt(whole, way === "typed" ? { text } : trimmed(strokes))}>{t("sign.adoptYes")}</button>
        </>
      }
    >
      <p className="adopt-lead">{t("sign.adoptLead")}</p>
      <label className="adopt-name">
        <span>{t("sign.fullName")}<span aria-hidden>*</span></span>
        <input className="text-field" required maxLength={200} autoComplete="name" value={name} onChange={(event) => setName(event.target.value)} />
      </label>
      <div className="tabs sign-ways" role="tablist">
        <button role="tab" aria-selected={way === "typed"} className={`tab${way === "typed" ? " selected" : ""}`} onClick={() => setWay("typed")}>{t("sign.typed")}</button>
        <button role="tab" aria-selected={way === "drawn"} className={`tab${way === "drawn" ? " selected" : ""}`} onClick={() => setWay("drawn")}>{t("sign.drawn")}</button>
      </div>
      <p className="sign-pad-title">{t(way === "typed" ? "sign.preview" : "sign.drawHere")}</p>
      {way === "typed" ? (
        <div className="sign-pad" aria-hidden>{text && <MarkShown mark={{ text }} />}</div>
      ) : (
        <svg ref={pad} className="sign-pad drawing" viewBox={`0 0 ${WIDE} ${TALL}`} preserveAspectRatio="none" role="img" aria-label={t("sign.drawHere")} onPointerDown={draw}>
          {strokes.map((stroke, index) => <path key={index} d={pathOf(stroke, WIDE, TALL)} />)}
        </svg>
      )}
      {way === "drawn" && <button className="text-button sign-clear" disabled={!strokes.length} onClick={() => setStrokes([])}>{t("sign.clear")}</button>}
      <p className="sign-consent">{t("sign.adoptConsent")}</p>
    </Dialog>
  );
}

/** Someone's initials: the first letter of each part of their name, or of a Korean name, all of a short one. */
export function initialsOf(name: string): string {
  if (/^[가-힣]{2,4}$/u.test(name)) return name;
  return name.split(" ").map((part) => [...part][0] ?? "").join("").toUpperCase().slice(0, 4);
}

/** A drawing cut to what was drawn, so it fills its field. */
function trimmed(strokes: [number, number][][]): Mark {
  const spots = strokes.flat();
  const [left, right] = [Math.min(...spots.map(([x]) => x)), Math.max(...spots.map(([x]) => x))];
  const [top, bottom] = [Math.min(...spots.map(([, y]) => y)), Math.max(...spots.map(([, y]) => y))];
  const edge = 0.02;
  const wide = Math.max(right - left, 0.05) + 2 * edge;
  const tall = Math.max(bottom - top, 0.1) + 2 * edge;
  return { strokes: strokes.map(thinned).map((stroke) => stroke.map(([x, y]) => [(x - left + edge) / wide, (y - top + edge) / tall])), aspect: (wide * WIDE) / (tall * TALL) };
}

/** A line with no more spots than it takes to draw it. */
function thinned(stroke: [number, number][]): [number, number][] {
  const step = Math.max(1, Math.ceil(stroke.length / 300));
  return stroke.filter((_, at) => at % step === 0 || at === stroke.length - 1);
}
