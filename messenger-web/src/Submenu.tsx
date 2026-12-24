// A menu's submenu, opened beside the item it hangs from: on the side its
// class asks, or the other one when the window hasn't the room. It is kept
// whole in the window, 10px from its edges: moved up or down by as much as it
// would pass them, and one taller than the window held to its height, scrolled.
// On a phone it is drawn inside its menu, which then scrolls within the window,
// the submenu shown.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from "react";
import { aheadKey, backKey, sidesOf } from "@leafen/shared-web/readingSides";

import { focusFirstItem } from "./menuKeys";

// How far from the window's edges a submenu stays (10px).
const EDGE = 10;

/** Keeps a menu opened beside another inside the window, measured as it opens. */
export function useInWindow<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [turned, setTurned] = useState("");
  const [place, setPlace] = useState<CSSProperties>();
  useLayoutEffect(() => {
    const own = ref.current;
    if (!own) return;
    const box = own.getBoundingClientRect();
    const { start, end } = sidesOf(box);
    if (end > window.innerWidth - 4) setTurned("m-submenu-before");
    else if (start < 4) setTurned("m-submenu-after");
    const height = window.innerHeight;
    if (getComputedStyle(own).position === "static") {
      // Drawn inside its menu: that menu scrolls within the window, as long as the submenu is open.
      const menu = own.parentElement?.closest<HTMLElement>(".m-menu");
      const at = menu?.getBoundingClientRect();
      // One standing on its foot would grow upwards, its rows from under the pointer: it keeps its height.
      const stands = Boolean(menu?.style.bottom);
      if (!menu || !at || (!stands && at.bottom <= height - EDGE)) return;
      const before = [menu.style.maxHeight, menu.style.overflowY];
      menu.style.maxHeight = `${stands ? Math.min(at.height, menu.scrollHeight - own.offsetHeight) : Math.max(120, height - EDGE - at.top)}px`;
      menu.style.overflowY = "auto";
      if (!stands) own.scrollIntoView({ block: "nearest" });
      return () => {
        [menu.style.maxHeight, menu.style.overflowY] = before;
      };
    }
    const top = parseFloat(getComputedStyle(own).top) || 0;
    const room = height - 2 * EDGE;
    if (box.height > room) setPlace({ top: top + EDGE - box.top, maxHeight: room, boxSizing: "border-box", overflowY: "auto" });
    else if (box.bottom > height - EDGE) setPlace({ top: top + height - EDGE - box.bottom });
    else if (box.top < EDGE) setPlace({ top: top + EDGE - box.top });
  }, []);
  return { ref, turned, place };
}

export function Submenu(props: { className?: string; children: ReactNode }) {
  const { ref, turned, place } = useInWindow<HTMLDivElement>();
  return (
    <div ref={ref} className={["m-menu m-submenu", props.className, turned].filter(Boolean).join(" ")} style={place} role="menu">
      {props.children}
    </div>
  );
}

// How long another item of the menu is passed over on the way to the submenu
// before it closes (150 ms).
const PASSING = 150;
const ITEM = 'button, a, label, [role^="menuitem"]';

/**
 * Closes an open submenu as the pointer leaves it and its row: out of the menu, or straight onto
 * another of its items, at once. On what is no item — a line between them — it stays, and an item
 * reached over that is given a moment: the pointer goes to the submenu aslant, over the items below
 * its row, and it must still be there. It answers what the row's holder hears the pointer by.
 */
function useLeaving(open: boolean, close: () => void, stays?: (holder: HTMLElement) => boolean) {
  const closing = useRef(close);
  closing.current = () => void (holder.current && stays?.(holder.current) ? undefined : close());
  const holder = useRef<HTMLDivElement | null>(null);
  const stop = useRef<() => void>(() => undefined);
  useEffect(() => {
    if (!open) stop.current();
    return () => stop.current();
  }, [open]);
  const onMouseLeave = (event: MouseEvent<HTMLDivElement>) => {
    const row = (holder.current = event.currentTarget);
    const menu = row.parentElement?.closest(".m-menu");
    const between = (on: EventTarget | null) => on instanceof Element && Boolean(menu?.contains(on)) && !on.closest(ITEM);
    stop.current();
    if (!between(event.relatedTarget)) return closing.current();
    let timer = 0;
    const moved = ({ relatedTarget: target }: globalThis.MouseEvent) => {
      if (between(target) || (target instanceof Node && row.contains(target))) return;
      const item = target instanceof Element && menu?.contains(target);
      // Another row's submenu opens there: never two at once.
      if (item && !target.closest(".m-submenu-holder")) timer ||= window.setTimeout(() => (stop.current(), closing.current()), PASSING);
      else (stop.current(), closing.current());
    };
    // Heard as the pointer goes out of what it was on, before the rows hear it
    // come (React tells that by the same event): one closes, the next opens.
    document.addEventListener("mouseout", moved, true);
    stop.current = () => {
      window.clearTimeout(timer);
      document.removeEventListener("mouseout", moved, true);
    };
  };
  return { onMouseLeave, back: () => stop.current() };
}

/**
 * A menu's row opening a submenu beside it: the pointer on it opens it, and gone from the row and
 * the submenu closes it (useLeaving); a press opens it and never closes it — a finger's tap comes
 * as the pointer arriving, then the press, and a press after the pointer opened it would have shut
 * it —; →, Enter and Space open it with its first item focused, and ← or Esc in it close it alone (the
 * arrows the other way in a screen read from the right), the row focused again. `stays` says whether it stays open as the pointer leaves, where it does
 * (one being written in).
 */
export function SubmenuRow(props: {
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  stays?: (holder: HTMLElement) => boolean;
  row: ReactNode;
  rowClass?: string;
  children: ReactNode;
}) {
  const holder = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const leaving = useLeaving(props.open, props.onClose, props.stays);
  // Opened by a key, the submenu's first item takes the focus as it shows.
  const byKey = useRef(false);
  const submenu = () => holder.current?.querySelector('[role="menu"]');
  useEffect(() => {
    if (!props.open || !byKey.current) return;
    byKey.current = false;
    focusFirstItem(submenu());
  }, [props.open]);
  const openByKey = () => {
    if (props.open) return focusFirstItem(submenu());
    byKey.current = true;
    props.onOpen();
  };
  return (
    <div
      ref={holder}
      className="m-submenu-holder"
      onMouseEnter={() => (leaving.back(), props.onOpen())}
      onMouseLeave={leaving.onMouseLeave}
      onKeyDown={(event) => {
        const target = event.target as HTMLElement;
        if (target === button.current) {
          if (event.key !== aheadKey()) return;
          event.preventDefault();
          openByKey();
          return;
        }
        const writing = target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName);
        if (!(event.key === "Escape" || (event.key === backKey() && !writing))) return;
        event.preventDefault();
        event.stopPropagation();
        props.onClose();
        button.current?.focus();
      }}
    >
      <button
        ref={button}
        type="button"
        role="menuitem"
        className={props.rowClass}
        aria-haspopup="menu"
        aria-expanded={props.open}
        onClick={(event) => (event.detail === 0 ? openByKey() : props.onOpen())}
      >
        {props.row}
      </button>
      {props.open && props.children}
    </div>
  );
}

/** Moves a popover that opened past the window's edge back inside it, by as
 * much as it passed, measured as it opens. One laid in what holds it (Under)
 * is that one's to place. */
export function useShiftedIn<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [shift, setShift] = useState<{ x: number; y: number }>({ x: 0, y: 0 });
  useLayoutEffect(() => {
    const box = ref.current && getComputedStyle(ref.current).position !== "static" ? ref.current.getBoundingClientRect() : null;
    if (!box) return;
    const x = box.right > window.innerWidth - 4 ? window.innerWidth - 4 - box.right : box.left < 4 ? 4 - box.left : 0;
    const y = box.bottom > window.innerHeight - 4 ? window.innerHeight - 4 - box.bottom : box.top < 4 ? 4 - box.top : 0;
    if (x || y) setShift({ x, y });
  }, []);
  return { ref, style: shift.x || shift.y ? { transform: `translate(${shift.x}px, ${shift.y}px)` } : undefined };
}
