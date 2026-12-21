import { useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject } from "react";
import { dropAt, moveTab, type WindowTabs } from "@/lib/windowTabs/tabs";

/** The tab being dragged: where it would land among the others, and where its picture is drawn. */
export type TabDrag = { id: string; at: number; pinned: boolean; width: number; x: number; y: number; away: boolean };

// A press moved this far is a drag; under it, still a press.
const DRAG_FROM = 4;
// How far under or over the row a tab may be let go and still land in it.
const ROW_SLACK = 28;
// How near the row's start pins a tab where none is pinned yet.
const EDGE = 14;

type Held = { id: string; startX: number; startY: number; grabX: number; width: number; pointer: number; element: HTMLElement };

/**
 * Dragging a tab along the row: the others make room where it would land, and
 * it lands there as it is let go — among the pinned ones or at the row's
 * start, pinned. Escape, or letting it go away from the row, leaves the tabs
 * as they were. The place is read from where the others stood as the drag
 * began, so the room they make never moves it.
 */
export function useTabDrag(row: RefObject<HTMLElement | null>, tabs: WindowTabs, change: (next: WindowTabs) => void, show: (id: string) => void) {
  const [drag, setDrag] = useState<TabDrag | null>(null);
  const held = useRef<Held | null>(null);
  const middles = useRef<number[]>([]);
  const now = useRef({ tabs, change, drag });
  now.current = { tabs, change, drag };

  const placed = useCallback((held: Held, event: PointerEvent): TabDrag | null => {
    const outer = row.current?.getBoundingClientRect();
    if (!outer) return null;
    const look = getComputedStyle(row.current!);
    const rtl = look.direction === "rtl";
    // Where the tabs stand: inside the room the row keeps at its ends for the shown tab's feet.
    const [start, end] = [parseFloat(look.paddingInlineStart) || 0, parseFloat(look.paddingInlineEnd) || 0];
    const box = { left: outer.left + (rtl ? end : start), right: outer.right - (rtl ? start : end), top: outer.top, bottom: outer.bottom, height: outer.height };
    const scrolled = row.current!.scrollLeft;
    const left = event.clientX - held.grabX;
    const middle = left + held.width / 2 + scrolled;
    const at = middles.current.filter((one) => (rtl ? one > middle : one < middle)).length;
    const edge = rtl ? box.right - (left + held.width) : left - box.left;
    const away = event.clientY < box.top - ROW_SLACK || event.clientY > box.bottom + ROW_SLACK;
    const to = dropAt(now.current.tabs, held.id, at, edge < EDGE - held.width * 0.1 && scrolled === 0);
    return { id: held.id, ...to, width: held.width, x: Math.max(box.left, Math.min(left, box.right - held.width)),
      // Its picture stays in the row, which is all the room the row's web view has in the app's window.
      y: box.top + box.height / 2, away };
  }, [row]);

  useEffect(() => {
    const end = () => {
      held.current = null;
      setDrag(null);
    };
    const move = (event: PointerEvent) => {
      const one = held.current;
      if (!one || event.pointerId !== one.pointer) return;
      // The button was let go where the row didn't hear it: the press is over.
      if (!(event.buttons & 1)) return end();
      if (!now.current.drag) {
        if (Math.hypot(event.clientX - one.startX, event.clientY - one.startY) < DRAG_FROM) return;
        const scrolled = row.current?.scrollLeft ?? 0;
        middles.current = [...(row.current?.querySelectorAll<HTMLElement>("[data-tab]") ?? [])].filter((element) => element.dataset.tab !== one.id)
          .map((element) => element.getBoundingClientRect()).map((box) => box.left + box.width / 2 + scrolled);
        one.element.setPointerCapture?.(one.pointer);
      }
      setDrag(placed(one, event));
    };
    const up = (event: PointerEvent) => {
      const one = held.current;
      if (!one || event.pointerId !== one.pointer) return;
      const last = now.current.drag ? placed(one, event) : null;
      if (last && !last.away) now.current.change(moveTab(now.current.tabs, one.id, last));
      end();
    };
    const key = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || !held.current) return;
      event.preventDefault();
      event.stopPropagation();
      end();
    };
    // The row losing the keys ends nothing: the press itself shows its tab, whose page takes them as the drag begins,
    // and a window coming forward under the press moves them about too. The drag lasts as long as the button is held.
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
    window.addEventListener("pointercancel", end);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      window.removeEventListener("pointercancel", end);
      window.removeEventListener("keydown", key, true);
    };
  }, [placed, row]);

  const hold = useCallback((id: string, event: ReactPointerEvent<HTMLElement>) => {
    if (event.button !== 0) return;
    const element = event.currentTarget, box = element.getBoundingClientRect();
    held.current = { id, startX: event.clientX, startY: event.clientY, grabX: event.clientX - box.left, width: box.width, pointer: event.pointerId, element };
    // A tab shows as it is pressed, as a browser's does.
    show(id);
  }, [show]);

  return { drag, hold };
}
