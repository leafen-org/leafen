// "색상 선택", as Slack's custom theme opens it from a color's pencil: a
// square of the hue's colors, lighter to the left and paler to the top, a
// bar of hues under it and the color's #RRGGBB. Dragged or pressed, the
// color changes as the pointer goes; the arrows move the square's ring.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";

import { hexOf } from "./ownColors";
import type { Words } from "./words";

type Hsv = [number, number, number];

function hsvOf(hex: string): Hsv {
  const [r, g, b] = [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16) / 255) as [number, number, number];
  const most = Math.max(r, g, b);
  const span = most - Math.min(r, g, b);
  const hue = span === 0 ? 0 : most === r ? ((g - b) / span + 6) % 6 : most === g ? (b - r) / span + 2 : (r - g) / span + 4;
  return [hue * 60, most === 0 ? 0 : span / most, most];
}

function hexOfHsv([hue, saturation, value]: Hsv): string {
  const part = (n: number) => {
    const k = (n + hue / 60) % 6;
    return Math.round((value - value * saturation * Math.max(0, Math.min(k, 4 - k, 1))) * 255);
  };
  return `#${[part(5), part(3), part(1)].map((v) => v.toString(16).padStart(2, "0")).join("")}`.toUpperCase();
}

const within = (v: number) => Math.min(1, Math.max(0, v));

export function ColorPick({ t, hex, onColor }: { t: Words; hex: string; onColor: (hex: string) => void }) {
  const [hsv, setHsv] = useState<Hsv>(() => hsvOf(hex));
  const [words, setWords] = useState(hex.slice(1));
  useEffect(() => setWords(hexOfHsv(hsv).slice(1)), [hsv]);
  const square = useRef<HTMLDivElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  // The color is told as the pointer lets go, or as a key or the words set it: not at every move.
  const told = useRef(hex);
  const tell = (next: Hsv) => {
    const made = hexOfHsv(next);
    if (made !== told.current) (told.current = made), onColor(made);
  };
  const drag = (own: { current: HTMLDivElement | null }, at: (x: number, y: number) => Hsv) => (event: PointerEvent<HTMLDivElement>) => {
    const box = own.current;
    if (!box) return;
    box.setPointerCapture(event.pointerId);
    let last = hsv;
    const move = (x: number, y: number) => {
      const place = box.getBoundingClientRect();
      last = at(within((x - place.left) / place.width), within((y - place.top) / place.height));
      setHsv(last);
    };
    move(event.clientX, event.clientY);
    const moved = (seen: globalThis.PointerEvent) => move(seen.clientX, seen.clientY);
    const up = () => (box.removeEventListener("pointermove", moved), box.removeEventListener("pointerup", up), tell(last));
    box.addEventListener("pointermove", moved);
    box.addEventListener("pointerup", up);
  };
  const keys = (event: KeyboardEvent<HTMLDivElement>) => {
    const step = event.shiftKey ? 0.1 : 0.01;
    const [h, s, v] = hsv;
    const next: Hsv | null = event.key === "ArrowLeft" ? [h, within(s - step), v] : event.key === "ArrowRight" ? [h, within(s + step), v]
      : event.key === "ArrowUp" ? [h, s, within(v + step)] : event.key === "ArrowDown" ? [h, s, within(v - step)] : null;
    if (!next) return;
    event.preventDefault();
    setHsv(next);
    tell(next);
  };
  const pure = hexOfHsv([hsv[0], 1, 1]);
  return (
    <div className="m-color-pick">
      <strong>{t("themePick")}</strong>
      <div ref={square} className="m-color-square" style={{ backgroundColor: pure }} role="slider" tabIndex={0} aria-label={t("themePick")}
        aria-valuetext={hexOfHsv(hsv)} onPointerDown={drag(square, (x, y) => [hsv[0], x, 1 - y])} onKeyDown={keys}>
        <span style={{ left: `${hsv[1] * 100}%`, top: `${(1 - hsv[2]) * 100}%` }} />
      </div>
      <div ref={bar} className="m-color-hues" role="slider" tabIndex={0} aria-label={t("themeHue")} aria-valuemin={0} aria-valuemax={360} aria-valuenow={Math.round(hsv[0])}
        onPointerDown={drag(bar, (x) => [x * 359.9, hsv[1], hsv[2]])}
        onKeyDown={(event) => {
          if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
          event.preventDefault();
          const next: Hsv = [(hsv[0] + (event.key === "ArrowRight" ? 5 : 355)) % 360, hsv[1], hsv[2]];
          setHsv(next);
          tell(next);
        }}>
        <span style={{ left: `${(hsv[0] / 360) * 100}%` }} />
      </div>
      <label className="m-color-hex">
        <span>#</span>
        <input value={words} maxLength={6} spellCheck={false} aria-label={t("themeHex")} onChange={(event) => {
          setWords(event.target.value);
          const made = hexOf(event.target.value);
          if (made) (setHsv(hsvOf(made)), tell(hsvOf(made)));
        }} />
      </label>
    </div>
  );
}
