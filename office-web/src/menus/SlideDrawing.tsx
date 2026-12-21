// Insert › Line › Curve, Polyline and Scribble of a presentation, as the
// original's: a line drawn on the slide with the pointer. Curve and Polyline
// put a point at each press, the line to the next following the pointer, and
// end with a double press or Enter, or with a press on the first point, which
// closes the shape and fills it; Scribble draws as the pointer is dragged and
// ends as it is let go. Esc lets it be. The new shape is chosen, and the next
// press is the pointer's again; where the engine won't take it, the person is
// told why, as by any line of the menus. The presentations' engine makes such
// a shape of its points (shape.freeform) and draws none with the pointer
// itself, so the page lays a sheet over the slide while the line is drawn, the
// slide's place and scale on the screen the engine's own (slideRect,
// canvasScale).
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { Control } from "./context/place";
import "./slide-drawing.css";

export type Drawn = "curve" | "polyline" | "scribble";
type Point = [number, number];
/** Where the slide is on the screen and how many pixels a point is; the sheet over the stage. */
type Place = { left: number; top: number; scale: number; sheet: { left: number; top: number; width: number; height: number } };

/** How near the first point a press closes the line, in pixels. */
const CLOSES = 6;
/** How far the pointer goes before a scribble takes another point, in pixels. */
const STEP = 3;

const near = ([x, y]: Point, [u, v]: Point, by: number) => Math.hypot(x - u, y - v) <= by;

/** A path through the points: straight between them, or a curve through each (Catmull-Rom, as Bézier curves). */
function pathOf(points: Point[], smooth: boolean, closed = false): string {
  if (!points.length) return "";
  const [first, ...rest] = points;
  if (!smooth || points.length < 3) return `M${first.join(" ")}${rest.map((p) => `L${p.join(" ")}`).join("")}${closed ? "Z" : ""}`;
  const at = (n: number) => points[closed ? (n + points.length) % points.length : Math.max(0, Math.min(points.length - 1, n))];
  let d = `M${first.join(" ")}`;
  for (let n = 0; n < points.length - (closed ? 0 : 1); n += 1) {
    const [p0, p1, p2, p3] = [at(n - 1), at(n), at(n + 1), at(n + 2)];
    const c1 = [p1[0] + (p2[0] - p0[0]) / 6, p1[1] + (p2[1] - p0[1]) / 6];
    const c2 = [p2[0] - (p3[0] - p1[0]) / 6, p2[1] - (p3[1] - p1[1]) / 6];
    d += `C${c1.join(" ")} ${c2.join(" ")} ${p2.join(" ")}`;
  }
  return d;
}

function Sheet({ kind, place, onDone }: { kind: Drawn; place: Place; onDone: (points: Point[] | null, closed: boolean) => void }) {
  const [points, setPoints] = useState<Point[]>([]);
  const [pointer, setPointer] = useState<Point | null>(null);
  const drawn = useRef<Point[]>([]);
  const down = useRef(false);
  const { sheet } = place;
  const here = (event: { clientX: number; clientY: number }): Point => [event.clientX - sheet.left, event.clientY - sheet.top];
  const put = (all: Point[]) => setPoints((drawn.current = all));
  // Two presses at the end of a curve or a polyline put the last point twice.
  const ended = (all: Point[]) => all.filter((point, n) => n === 0 || !near(point, all[n - 1], 2));
  const finish = useRef((all: Point[], closed = false) => onDone(all.length >= 2 ? all : null, closed));
  finish.current = (all: Point[], closed = false) => onDone(all.length >= 2 ? all : null, closed);
  useEffect(() => {
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" && event.key !== "Enter") return;
      event.preventDefault();
      event.stopImmediatePropagation();
      if (event.key === "Escape") finish.current([]);
      else finish.current(ended(drawn.current));
    };
    // A press anywhere else — the menus, the slides' list — lets the line be, as a new window size does.
    const away = (event: PointerEvent) => !(event.target instanceof Element && event.target.closest(".slide-drawing")) && finish.current([]);
    const resized = () => finish.current([]);
    window.addEventListener("keydown", key, true);
    window.addEventListener("pointerdown", away, true);
    window.addEventListener("resize", resized);
    return () => {
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("resize", resized);
    };
  }, []);
  const smooth = kind !== "polyline";
  const shown = kind === "scribble" || !pointer ? points : [...points, pointer];
  return (
    <div className="slide-drawing" style={{ left: sheet.left, top: sheet.top, width: sheet.width, height: sheet.height }}
      onPointerDown={(event) => {
        if (event.button !== 0) return;
        event.preventDefault();
        const point = here(event);
        if (kind === "scribble") {
          down.current = true;
          event.currentTarget.setPointerCapture(event.pointerId);
          return put([point]);
        }
        if (points.length >= 2 && near(point, points[0], CLOSES)) return finish.current(ended(points), true);
        put([...points, point]);
      }}
      onPointerMove={(event) => {
        const point = here(event);
        if (kind !== "scribble") return setPointer(point);
        if (down.current && !near(point, points[points.length - 1] ?? [-99, -99], STEP)) put([...points, point]);
      }}
      onPointerUp={() => {
        if (kind !== "scribble" || !down.current) return;
        down.current = false;
        finish.current(drawn.current);
      }}
      onDoubleClick={() => kind !== "scribble" && finish.current(ended(drawn.current))}>
      <svg width={sheet.width} height={sheet.height} aria-hidden="true">
        <path d={pathOf(shown, smooth)} />
      </svg>
    </div>
  );
}

/** How the line drawn is put in the file: the menus' own way (Doing's run), which says why where the engine won't. */
type Put = (command: string, params: object) => Promise<unknown>;

/** The drawing of a line on a presentation's slide, and the sheet it is drawn on while it is. */
export function useSlideDrawing(control: Control | null): { draw: (kind: Drawn, put: Put) => void; sheet: ReactNode } {
  const [drawing, setDrawing] = useState<{ kind: Drawn; place: Place; put: Put } | null>(null);
  const draw = useCallback((kind: Drawn, put: Put) => {
    if (!control) return;
    void (control.uiInspect() as Promise<{ slideRect?: number[]; canvasScale?: number } | null>).then((seen) => {
      const canvas = document.querySelector<HTMLCanvasElement>(".office-stage canvas:not([hidden])");
      const stage = document.querySelector<HTMLElement>(".office-stage");
      if (!seen?.slideRect || !seen.canvasScale || !canvas || !stage) return;
      const at = canvas.getBoundingClientRect();
      const { left, top, width, height } = stage.getBoundingClientRect();
      setDrawing({ kind, put, place: { left: at.left + seen.slideRect[0], top: at.top + seen.slideRect[1], scale: seen.canvasScale, sheet: { left, top, width, height } } });
    }, () => undefined);
  }, [control]);
  const done = useCallback((points: Point[] | null, closed: boolean) => {
    const was = drawing;
    setDrawing(null);
    if (!was || !points || !control) return;
    const { place } = was;
    // The sheet's pixels as the slide's points.
    const onSlide = points.map(([x, y]) => [x + place.sheet.left - place.left, y + place.sheet.top - place.top].map((at) => Math.round((at / place.scale) * 10) / 10));
    void was.put("shape.freeform", { points: onSlide, closed, smooth: was.kind !== "polyline" });
  }, [control, drawing]);
  return { draw, sheet: drawing && <Sheet key={drawing.kind} kind={drawing.kind} place={drawing.place} onDone={done} /> };
}
