// The red corner on the cells of a document's typed column that don't hold
// what its type asks for, and, with the caret in one, what it means beside
// it. They are drawn over the engine's canvas and never in the file: where each
// cell is on its page is asked of the engine as the document settles
// (typedColumns.ts), where the pages are on the screen as they move under a
// wheel, a drag or a key.
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { t, type MessageKey } from "../i18n";
import { columnKindAt, readMarks, typedIn, type Mark } from "./typedColumns";
import { tellColumn } from "./smartChips";
import type { Control } from "./context/place";
import type { Here } from "./types";
import "./column-marks.css";

type Box = [left: number, top: number, width: number, height: number];
/** What the engine's window shows of the document: its pages by their number, in the canvas's own points, and how far they are shown. */
type Seen = { window: [number, number]; canvasRect: Box | null; pages: Box[]; pageIndexes?: number[]; dialogs?: unknown[]; ui?: { backstage?: unknown } };
/** The pages' places over the stage, in its pixels. */
type Shown = { view: Box; pages: Map<number, Box> };

/** How long after the last key or press the cells are looked at again. */
const settles = 250;
/** How long the pages are followed after what may move them, a wheel's run-out with it. */
const follows = 700;
/** How often the pages are looked at otherwise: the engine may move them by itself. */
const looks = 500;
/** The width of the engine's rulers, over which nothing of the page shows. */
const ruler = 18;

function shownOf(seen: Seen | null, stage: HTMLElement, rulers: boolean): Shown | null {
  const canvas = stage.querySelector("canvas:not([hidden])");
  if (!seen?.canvasRect || !seen.pageIndexes || seen.dialogs?.length || seen.ui?.backstage || !canvas?.classList.contains("crop")) return null;
  const [on, over] = [canvas.getBoundingClientRect(), stage.getBoundingClientRect()];
  const scale = on.width / seen.window[0];
  const [x, y] = [on.left - over.left, on.top - over.top];
  const box = ([left, top, width, height]: Box): Box => [x + left * scale, y + top * scale, width * scale, height * scale];
  const [left, top, width, height] = box(seen.canvasRect);
  const edge = rulers ? ruler * scale : 0;
  return { view: [left + edge, top + edge, width - edge, height - edge], pages: new Map(seen.pageIndexes.map((page, n) => [page, box(seen.pages[n])])) };
}
const same = (one: Shown | null, other: Shown | null) => JSON.stringify(one && [one.view, [...one.pages]]) === JSON.stringify(other && [other.view, [...other.pages]]);

/** A cell of a page as it is on the screen, from the view's corner. */
function cellBox({ place: { pageWidth, cell, page } }: Mark, { view, pages }: Shown): Box | null {
  const on = pages.get(page);
  if (!on) return null;
  const points = on[2] / pageWidth;
  return [on[0] + cell.x * points - view[0], on[1] + cell.y * points - view[1], cell.w * points, cell.h * points];
}

export function ColumnMarks({ control, here, bytes }: { control: Control; here: Here; bytes: () => Uint8Array | null }) {
  // Whether the file had a typed column as its editor opened it, looked for once.
  const opened = useMemo(() => typedIn(bytes()).catch(() => true), [control, bytes]); // eslint-disable-line react-hooks/exhaustive-deps
  const [marks, setMarks] = useState<Mark[]>([]);
  const [caret, setCaret] = useState<number[]>([]);
  const [shown, setShown] = useState<Shown | null>(null);
  const stage = document.querySelector<HTMLElement>(".office-stage");
  const rulers = here.view.ruler !== false;
  const any = marks.length > 0;

  // What the cells hold: as the file opens, and again once what was typed or pressed has settled.
  const asked = useRef(0);
  useEffect(() => {
    const mine = (asked.current += 1);
    const timer = window.setTimeout(() => void opened.then((typed) => readMarks(control, typed)).then((found) => {
      if (mine !== asked.current) return;
      setMarks((was) => (JSON.stringify(was) === JSON.stringify(found.marks) ? was : found.marks));
      const kind = columnKindAt(found.caret);
      if (kind !== "none") tellColumn(kind);
    }, () => undefined), settles);
    return () => window.clearTimeout(timer);
  }, [control, here, opened]);

  // Which cell the caret is in, at once: what its mark means is told beside it.
  useEffect(() => {
    if (!any) return;
    let gone = false;
    void (control.execute("document.selection") as Promise<{ focus?: { path: number[] } } | null>).then((at) => !gone && setCaret(at?.focus?.path ?? []), () => undefined);
    return () => {
      gone = true;
    };
  }, [any, marks, control, here]);

  // Where the pages are: read once the marks are, and frame by frame while something may be moving them.
  useEffect(() => {
    if (!any || !stage) return setShown(null);
    let live = true, until = 0, following = false;
    const look = async () => {
      const seen = (await control.uiInspect().catch(() => null)) as Seen | null;
      if (!live) return;
      const now = shownOf(seen, stage, rulers);
      setShown((was) => (same(was, now) ? was : now));
    };
    const follow = async () => {
      if (following) return;
      following = true;
      while (live && performance.now() < until) {
        await look();
        await new Promise(requestAnimationFrame);
      }
      following = false;
    };
    const every = window.setInterval(() => !following && !document.hidden && void look(), looks);
    const moved = () => ((until = performance.now() + follows), void follow());
    const dragged = (event: PointerEvent) => event.buttons && moved();
    moved();
    const resized = new ResizeObserver(moved);
    resized.observe(stage);
    // The canvas is cut away or shown whole, and given room, by its class and its style.
    const canvas = stage.querySelector("canvas");
    const cut = new MutationObserver(moved);
    if (canvas) cut.observe(canvas, { attributeFilter: ["class", "style"] });
    const events = ["wheel", "keydown", "keyup", "pointerdown", "pointerup"] as const;
    for (const name of events) window.addEventListener(name, moved, { capture: true, passive: true });
    window.addEventListener("pointermove", dragged, true);
    return () => {
      live = false;
      window.clearInterval(every);
      resized.disconnect();
      cut.disconnect();
      for (const name of events) window.removeEventListener(name, moved, true);
      window.removeEventListener("pointermove", dragged, true);
    };
  }, [any, marks, control, stage, rulers, here.view.zoom]);

  if (!stage || !shown || !any) return null;
  const [left, top, width, height] = shown.view;
  const boxes = marks.map((mark) => ({ mark, box: cellBox(mark, shown) })).filter(({ box }) => box && box[1] < height && box[1] + box[3] > 0);
  const inCell = boxes.find(({ mark }) => mark.path.every((step, n) => caret[n] === step || n === 3));
  const [before, after] = inCell ? t("column.mismatch", { type: "\n" }).split("\n") : [];
  // The engine lays its pages out from the left, whichever way the screen reads.
  return createPortal(
    <div className="column-marks" dir="ltr" style={{ transform: `translate(${left}px, ${top}px)`, inlineSize: width, blockSize: height }}>
      {boxes.map(({ mark, box }) => <i key={mark.path.join()} style={{ transform: `translate(${box![0] + box![2]}px, ${box![1]}px)` }} />)}
      {inCell?.box && (
        <p role="status" dir="auto" style={{ transform: `translate(${Math.min(inCell.box[0] + inCell.box[2], width - 320)}px, ${inCell.box[1]}px)` }}>
          {before}<b>{t(`column.mismatch.${inCell.mark.kind}` as MessageKey)}</b>{after}
        </p>
      )}
    </div>, stage);
}
