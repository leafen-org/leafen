// A menu's submenu, opened beside the item it hangs from: on the side its
// class asks, or the other one when the window hasn't the room. It is kept
// whole in the window as Slack's is, 10px from its edges: moved up or down
// by as much as it would pass them, and one taller than the window held to
// its height, scrolled. On a phone it is drawn inside its menu, which then
// scrolls within the window, the submenu shown.
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type MouseEvent, type ReactNode } from "react";

import { focusFirstItem } from "./menuKeys";

// How far from the window's edges a submenu stays (Slack's: 10px).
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
    if (box.right > window.innerWidth - 4) setTurned("m-submenu-to-left");
    else if (box.left < 4) setTurned("m-submenu-to-right");
    const height = window.innerHeight;
    if (getComputedStyle(own).position === "static") {
      // Drawn inside its menu: that menu scrolls within the window, as long as the submenu is open.
      const menu = own.parentElement?.closest<HTMLElement>(".m-menu");
      const at = menu?.getBoundingClientRect();
      if (!menu || !at || at.bottom <= height - EDGE) return;
      const before = [menu.style.maxHeight, menu.style.overflowY];
      menu.style.maxHeight = `${Math.max(120, height - EDGE - at.top)}px`;
      menu.style.overflowY = "auto";
      own.scrollIntoView({ block: "nearest" });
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

/**
 * A menu's row opening a submenu beside it, as Slack's: the pointer on it
 * opens it, and off the row and the submenu closes it; a press opens it and
 * never closes it — a finger's tap comes as the pointer arriving, then the
 * press, and a press after the pointer opened it would have shut it —;
 * →, Enter and Space open it with its first item focused, and ← or Esc in it
 * close it alone, the row focused again. `onLeave` is what the pointer
 * leaving does, where that isn't closing it.
 */
export function SubmenuRow(props: {
  open: boolean;
  onOpen: () => void;
  onClose: () => void;
  onLeave?: (event: MouseEvent<HTMLDivElement>) => void;
  row: ReactNode;
  rowClass?: string;
  children: ReactNode;
}) {
  const holder = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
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
      onMouseEnter={props.onOpen}
      onMouseLeave={props.onLeave ?? props.onClose}
      onKeyDown={(event) => {
        const target = event.target as HTMLElement;
        if (target === button.current) {
          if (event.key !== "ArrowRight") return;
          event.preventDefault();
          openByKey();
          return;
        }
        const writing = target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName);
        if (!(event.key === "Escape" || (event.key === "ArrowLeft" && !writing))) return;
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
