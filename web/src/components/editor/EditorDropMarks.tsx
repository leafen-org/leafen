import { useEffect, useLayoutEffect, useRef } from "react";
import { holdPageFloat, pageBox } from "@/lib/pageFloats";
import { holderStyle, indicatorStyle, type DropTarget } from "./editorDropTarget";
import { FixedMark } from "./FixedMark";
import styles from "./editorStyles.generated.module.css";

type Point = { x: number; y: number };
type Placed = { left: number; top: number; width: number; height: number };

const boxOf = ({ left, top, width, height }: Placed) => ({ left, top, right: left + width, bottom: top + height });

/**
 * What a drag over the page's blocks draws, fixed to the window: the faint
 * wash of the block the blocks land inside, the line where they land, and
 * the box a drag over the blocks chooses them with. Once one reaches past the
 * page area — the box carried over the sidebar, a line on a block scrolled up
 * under the band above the page — the page area keeps to the window's own
 * stacking till the drag ends (pageFloats.ts), so it lies over those as it
 * did; inside it, the page stays one piece to paint.
 */
export function EditorDropMarks({ dropTarget, marquee }: { dropTarget: DropTarget | null; marquee: { start: Point; end: Point } | null }) {
  const drawn = useRef<HTMLDivElement | null>(null), page = useRef<DOMRect | null>(null), held = useRef<(() => void) | null>(null);
  const keep = (mark: HTMLDivElement) => { drawn.current = mark; };
  const holder = dropTarget?.parent ? holderStyle(dropTarget.parent) : null;
  const line = dropTarget ? indicatorStyle(dropTarget) : null;
  const chooser = marquee ? {
    position: "fixed" as const,
    left: Math.min(marquee.start.x, marquee.end.x),
    top: Math.min(marquee.start.y, marquee.end.y),
    width: Math.abs(marquee.end.x - marquee.start.x),
    height: Math.abs(marquee.end.y - marquee.start.y),
  } : null;
  useLayoutEffect(() => {
    const boxes = [holder, line, chooser].flatMap((style) => style ? [boxOf(style)] : []);
    if (!boxes.length) { page.current = null; held.current?.(); held.current = null; return; }
    page.current ??= pageBox(drawn.current);
    const area = page.current;
    if (!held.current && area && boxes.some((box) => box.left < area.left || box.top < area.top || box.right > area.right || box.bottom > area.bottom)) {
      held.current = holdPageFloat();
    }
  });
  useEffect(() => () => { held.current?.(); held.current = null; }, []);
  return <>
    {holder ? <FixedMark onDrawn={keep} data-drop-holder style={holder} /> : null}
    {dropTarget && line ? <FixedMark onDrawn={keep} className={styles.editorFileDropIndicator} data-drop-target={dropTarget.id}
      data-drop-mode={dropTarget.mode} style={line} /> : null}
    {chooser ? <FixedMark onDrawn={keep} className={styles.selectionMarquee} style={chooser} /> : null}
  </>;
}
