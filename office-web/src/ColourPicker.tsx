// The custom colour picker, over the colour's hex and red, green and blue
// boxes: the colour in a round mark with an A on it, a dropper that picks a
// colour from anywhere on the screen, a square of the hue's saturation and
// brightness to point in, and a strip of hues under them.
import { useRef, type CSSProperties, type PointerEvent as Pressed } from "react";
import { t } from "./i18n";
import "./colour-picker.css";

type Hsv = { h: number; s: number; v: number };
const hexOf = (rgb: number[]) => rgb.map((part) => Math.round(part).toString(16).padStart(2, "0")).join("").toUpperCase();
export function hsvOf(hex: string): Hsv {
  const [r, g, b] = [0, 2, 4].map((at) => parseInt(hex.slice(at, at + 2), 16) / 255);
  const high = Math.max(r, g, b), low = Math.min(r, g, b), span = high - low;
  const h = span === 0 ? 0 : high === r ? ((g - b) / span) % 6 : high === g ? (b - r) / span + 2 : (r - g) / span + 4;
  return { h: (h * 60 + 360) % 360, s: high === 0 ? 0 : span / high, v: high };
}
export function hexOfHsv({ h, s, v }: Hsv): string {
  const at = (n: number) => {
    const k = (n + h / 60) % 6;
    return 255 * (v - v * s * Math.max(0, Math.min(k, 4 - k, 1)));
  };
  return hexOf([at(5), at(3), at(1)]);
}
/** Dark letters on a light colour, light ones on a dark one. */
const lightOn = (hex: string) => {
  const [r, g, b] = [0, 2, 4].map((at) => parseInt(hex.slice(at, at + 2), 16));
  return r * 0.299 + g * 0.587 + b * 0.114 < 150;
};
type Dropper = { open: () => Promise<{ sRGBHex: string }> };
const dropper = (): Dropper | null => {
  const Made = (window as unknown as { EyeDropper?: new () => Dropper }).EyeDropper;
  return Made ? new Made() : null;
};

export function ColourPicker({ hex, onPick }: { hex: string; onPick: (hex: string) => void }) {
  const square = useRef<HTMLDivElement>(null);
  const shown = /^[0-9A-F]{6}$/u.test(hex) ? hex : "000000";
  const hsv = hsvOf(shown);
  // The hue is kept while the square is pointed at, where grey or black would lose it.
  const hue = useRef(hsv.h);
  if (hsv.s > 0 && hsv.v > 0) hue.current = hsv.h;
  const pointAt = (event: Pressed<HTMLDivElement>) => {
    const box = square.current?.getBoundingClientRect();
    if (!box || (event.type === "pointermove" && event.buttons !== 1)) return;
    const s = Math.max(0, Math.min(1, (event.clientX - box.left) / box.width));
    const v = 1 - Math.max(0, Math.min(1, (event.clientY - box.top) / box.height));
    onPick(hexOfHsv({ h: hue.current, s, v }));
  };
  const pick = dropper();
  return (
    <div className="colour-picker">
      <div className="colour-picker-marks">
        <span className={`colour-picker-mark${lightOn(shown) ? " on-dark" : ""}`} style={{ background: `#${shown}` }} aria-hidden>A</span>
        {pick && (
          <button type="button" className="round" aria-label={t("picker.dropper")} title={t("picker.dropper")}
            onClick={() => void dropper()?.open().then(({ sRGBHex }) => onPick(sRGBHex.replace("#", "").toUpperCase()), () => undefined)}>
            <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden>
              <path d="m14.5 6.5 3 3M4 20l1.5-1.5M5.5 18.5 14 10M18.5 3.5a2.1 2.1 0 0 1 3 3L19 9l-4-4zM16 7l-9.5 9.5-1 3 3-1L18 9" />
            </svg>
          </button>
        )}
      </div>
      {/* Laid from the left in every language, as its colours run (colour-picker.css). */}
      <div dir="ltr" className="colour-picker-square" ref={square} role="slider" aria-label={t("picker.square")} aria-valuetext={`${Math.round(hsv.s * 100)}%, ${Math.round(hsv.v * 100)}%`}
        tabIndex={0} style={{ backgroundColor: `#${hexOfHsv({ h: hue.current, s: 1, v: 1 })}` }}
        onPointerDown={(event) => (event.currentTarget.setPointerCapture(event.pointerId), pointAt(event))} onPointerMove={pointAt}
        onKeyDown={(event) => {
          const step = { ArrowLeft: [-0.02, 0], ArrowRight: [0.02, 0], ArrowUp: [0, 0.02], ArrowDown: [0, -0.02] }[event.key];
          if (!step) return;
          event.preventDefault();
          onPick(hexOfHsv({ h: hue.current, s: Math.max(0, Math.min(1, hsv.s + step[0])), v: Math.max(0, Math.min(1, hsv.v + step[1])) }));
        }}>
        <span className="colour-picker-handle" style={{ insetInlineStart: `${hsv.s * 100}%`, insetBlockStart: `${(1 - hsv.v) * 100}%`, background: `#${shown}` }} />
      </div>
      <input dir="ltr" className="colour-picker-hue" type="range" min={0} max={360} step={1} aria-label={t("picker.hue")} value={Math.round(hue.current)}
        style={{ "--thumb": `#${hexOfHsv({ h: hue.current, s: 1, v: 1 })}` } as CSSProperties}
        onChange={(event) => {
          hue.current = Number(event.target.value);
          onPick(hexOfHsv({ h: hue.current, s: hsv.s || 1, v: hsv.v || 1 }));
        }} />
    </div>
  );
}
