import { type ReactNode, type RefObject, useLayoutEffect, useRef, useState } from "react";
import { PopoverLayer } from "@/lib/popoverLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import styles from "./editorStyles.generated.module.css";

/**
 * The least room a page button's settings open in, under the button in the
 * page; where its block is narrower — a narrow column — they open over the
 * page instead (PageButtonSetupFloating), as Notion's: in place at 301.4 and
 * wider, over the page at 298 and narrower (measured 2026-12-05 in Chrome 1440,
 * dpr 1, a column's room set by its width ratio), whatever the number of
 * columns — a wide one of three keeps them in place.
 */
const ROOM_IN_PLACE = 300;

/**
 * Whether the open settings of the button in `room` float over the page: null
 * until its room is read, in the pass the settings open in (before they are
 * drawn), and read again as that room changes while they are open.
 */
export function useSetupFloats(room: RefObject<HTMLElement | null>, open: boolean): boolean | null {
  const [floats, setFloats] = useState<boolean | null>(null);
  useLayoutEffect(() => {
    const element = room.current;
    if (!open || !element) return undefined;
    const read = () => setFloats(element.clientWidth < ROOM_IN_PLACE);
    read();
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(read);
    observer?.observe(element);
    return () => { observer?.disconnect(); setFloats(null); };
  }, [open, room]);
  return open ? floats : null;
}

/**
 * A page button's settings over the page, for a block too narrow for them in
 * place, as Notion's (measured 2026-12-05 in Chrome 1440 dark, dpr 1, columns
 * of two to five, the first, a middle and the last, and a full-width page): 400
 * wide from the button's start, 4 under it, or 4 over it where only that side
 * of it has room in the window, and with room on neither, under it slid up into
 * the window, whole, over the button; slid back from the window's end to stay
 * 12 inside it rather than moving the page; drawn as a menu, 10 round, the
 * page's own colour inside. The page under it takes no pointer — no block's handles, no
 * wheel — and a press beside it closes it alone: another button pressed there
 * does not open its settings. Escape leaves it open, as in place.
 */
export function PageButtonSetupFloating({ anchor, onClose, children }: {
  anchor: RefObject<HTMLElement | null>; onClose(): void; children: ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const place = usePopoverPlacement(ref, (size, viewport) => placeAround(
    popoverRectOf(anchor.current) ?? { top: 0, bottom: 0, left: 0, right: 0 }, size, viewport, { gap: 4, whole: true },
  ), [], undefined, { kind: "picker", onOutsidePress: onClose });
  return <PopoverLayer>
    <div ref={ref} className={styles.buttonConfigFloating} data-page-button-setup-floating style={popoverPlacementStyle(place)}>
      {children}
    </div>
  </PopoverLayer>;
}
