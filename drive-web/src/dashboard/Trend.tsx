// The activity dashboard's charts, as the original's: a week's numbers as
// bars over a scale of whole numbers with a line at each mark, the days under
// them; and over the viewers' bars a thin line of the same week whose two
// handles narrow the days the bars show, a day at a time.
import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from "react";
import { language, t, type MessageKey } from "../i18n";

export type Day = { date: Date; values: number[] };

/** The most steps the scale takes, so its numbers, 11 high, stand apart on the chart's 180. */
const STEPS = 8;

/**
 * The scale: a mark at each whole number up to the largest day, three at least, as the original's — and past
 * eight, a mark at each 2, 5, 10, 20, 50… so that no more than eight steps reach over it, however many there were.
 */
export function scaleOf(days: Day[]): { top: number; step: number } {
  const most = Math.max(3, ...days.map(({ values }) => values.reduce((sum, value) => sum + value, 0)));
  let [at, step] = [0, 1];
  while (Math.ceil(most / step) > STEPS) step = [1, 2, 5][++at % 3] * 10 ** Math.floor(at / 3);
  return { top: Math.ceil(most / step) * step, step };
}

/** The scale's top, which the bars and the thin line reach. */
export const topOf = (days: Day[]) => scaleOf(days).top;

const short = (date: Date) => date.toLocaleDateString(language(), { month: "short", day: "numeric" });

/** Numbers by the day, a bar each over lines at whole numbers, the scale at the start. */
export function Bars({ title, days, parts, children }: { title: string; days: Day[]; parts: MessageKey[]; children?: ReactNode }) {
  const { top, step } = scaleOf(days);
  const marks = Array.from({ length: top / step + 1 }, (_, at) => top - at * step);
  // The numbers' column as wide as the longest of them needs, 21 for a short one.
  const said = (mark: number) => mark.toLocaleString(language());
  const scaleWide = Math.max(21, 7 + said(top).length * 6);
  return (
    <>
      <p className="dashboard-chart-title">{title}</p>
      {parts.length > 1 && <p className="dashboard-legend">{parts.map((name, at) => <span key={name} className={`dashboard-part-${at}`}>{t(name)}</span>)}</p>}
      <div className="dashboard-chart" role="img" aria-label={`${title}: ${days.map(({ date, values }) => `${short(date)} ${values.join("+")}`).join(", ")}`}>
        <span className="dashboard-scale" style={{ inlineSize: scaleWide }} aria-hidden>
          {marks.map((mark) => <span key={mark} style={{ insetBlockStart: `${((top - mark) / top) * 100}%` }}>{said(mark)}</span>)}
        </span>
        <span className="dashboard-plot">
          {marks.map((mark) => <span key={mark} className="dashboard-rule" style={{ insetBlockStart: `${((top - mark) / top) * 100}%` }} />)}
          {days.map(({ date, values }) => (
            <span key={date.getTime()} className="dashboard-day" title={`${short(date)} — ${parts.map((name, at) => `${t(name)} ${values[at]}`).join(", ")}`}>
              {values.map((value, at) => <span key={at} className={`dashboard-bar dashboard-part-${at}`} style={{ height: `max(1px, ${(value / top) * 100}%)` }} />)}
            </span>
          ))}
        </span>
      </div>
      <p className="dashboard-days" style={{ marginInlineStart: scaleWide }} aria-hidden>{days.map(({ date }) => <span key={date.getTime()}>{short(date)}</span>)}</p>
      {children}
    </>
  );
}

/** How high the thin line draws, and where its day of nothing lies in it, as the original's: 32 high, a unit of a scale of three 6 down. */
const HIGH = 32;
const FLOOR = 22;

/**
 * The thin line of a week: each day a point, the line through them, a handle at each end of the days picked
 * — dragged or moved by the arrow keys a day at a time — and what lies outside them greyed.
 */
export function RangeLine({ days, top, from, to, onRange }: { days: Day[]; top: number; from: number; to: number; onRange: (from: number, to: number) => void }) {
  const box = useRef<HTMLDivElement>(null);
  const [wide, setWide] = useState(0);
  useEffect(() => {
    const place = box.current;
    if (!place) return;
    const watch = new ResizeObserver(() => setWide(place.clientWidth));
    watch.observe(place);
    setWide(place.clientWidth);
    return () => watch.disconnect();
  }, []);
  const last = days.length - 1;
  const xOf = (at: number) => (last > 0 ? (at / last) * wide : 0);
  const yOf = (value: number) => FLOOR - (value * (FLOOR - 4)) / top;
  const line = days.map(({ values }, at) => `${at ? "L" : "M"}${xOf(at).toFixed(1)} ${yOf(values[0] ?? 0).toFixed(1)}`).join(" ");
  const dayAt = (clientX: number) => {
    const left = box.current?.getBoundingClientRect().left ?? 0;
    return Math.max(0, Math.min(last, Math.round(((clientX - left) / Math.max(wide, 1)) * last)));
  };
  const move = (end: "from" | "to", day: number) => (end === "from" ? onRange(Math.min(day, to), to) : onRange(from, Math.max(day, from)));
  const drag = (end: "from" | "to") => (event: PointerEvent<SVGGElement>) => {
    event.preventDefault();
    const handle = event.currentTarget;
    handle.setPointerCapture(event.pointerId);
    const follow = (moved: globalThis.PointerEvent) => move(end, dayAt(moved.clientX));
    const stop = () => (handle.removeEventListener("pointermove", follow), handle.removeEventListener("pointerup", stop));
    handle.addEventListener("pointermove", follow);
    handle.addEventListener("pointerup", stop);
  };
  const keys = (end: "from" | "to") => (event: KeyboardEvent) => {
    const step = event.key === "ArrowLeft" || event.key === "ArrowDown" ? -1 : event.key === "ArrowRight" || event.key === "ArrowUp" ? 1 : 0;
    if (!step) return;
    event.preventDefault();
    move(end, Math.max(0, Math.min(last, (end === "from" ? from : to) + step)));
  };
  const handle = (end: "from" | "to", at: number) => (
    <g className="dashboard-handle" role="slider" tabIndex={0} aria-label={t(end === "from" ? "dashboard.rangeFrom" : "dashboard.rangeTo")}
      aria-valuemin={0} aria-valuemax={last} aria-valuenow={at} aria-valuetext={short(days[at].date)} onPointerDown={drag(end)} onKeyDown={keys(end)}>
      <line x1={xOf(at)} x2={xOf(at)} y1={0} y2={HIGH} />
      <rect className="dashboard-grip" x={xOf(at) - 6} y={0} width={12} height={HIGH} />
      <circle cx={xOf(at)} cy={yOf(days[at].values[0] ?? 0)} r={3} />
    </g>
  );
  return (
    <div className="dashboard-range" ref={box}>
      {wide > 0 && (
        <svg width={wide} height={HIGH} aria-hidden={false}>
          <rect className="dashboard-range-frame" x={0.5} y={0.5} width={wide - 1} height={HIGH - 1} />
          <path className="dashboard-range-line" d={line} />
          <rect className="dashboard-range-out" x={0} y={0} width={xOf(from)} height={HIGH} />
          <rect className="dashboard-range-out" x={xOf(to)} y={0} width={wide - xOf(to)} height={HIGH} />
          {handle("from", from)}
          {handle("to", to)}
        </svg>
      )}
    </div>
  );
}
