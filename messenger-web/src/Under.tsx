// A small window placed at what opened it.
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";

/** What lies under an open menu over the whole screen: a press on it, and Esc
 * (useShortcuts.ts), closes the menu. Every menu has one right before it. A
 * field's list (keepFocus) leaves the field typed in where it was. */
export function Catch({ onClose, keepFocus }: { onClose: () => void; keepFocus?: boolean }) {
  return <div className="m-menu-catch" role="presentation" onMouseDown={keepFocus ? (event) => event.preventDefault() : undefined}
    onClick={(event) => (event.stopPropagation(), onClose())} />;
}

/** A small window at what it belongs to — under it, over it where there is no
 * room, and as low as the screen takes it whole where neither has — closed by a press outside it or Esc. It stands over everything,
 * so no edge of a table or a window cuts it. One in a message or the box (over) goes over it, off what is written under it,
 * and under it only where there is no room above. */
export function Under({ label, onClose, children, plain, className, role, over, toEnd }: {
  label: string; onClose: () => void; children: ReactNode; plain?: boolean; className?: string; role?: "dialog" | "menu"; over?: boolean;
  // Its end at the end of what it belongs to, rather than its start at the start.
  toEnd?: boolean;
}) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useLayoutEffect(() => {
    const box = own.current;
    const from = box?.parentElement;
    if (!box || !from) return;
    // Items alone make it a menu, the arrows going among them (menuKeys.ts).
    if (!role && box.querySelector('[role^="menuitem"]') && !box.querySelector('input, textarea, select, [contenteditable="true"], [role="menu"], [role="listbox"]')) box.setAttribute("role", "menu");
    const set = () => {
      const at = from.getBoundingClientRect();
      const lowest = window.innerHeight - box.offsetHeight - 8;
      const up = (over || at.bottom + 2 > lowest) && at.top > box.offsetHeight + 8;
      setPlace({
        insetInlineStart: Math.max(8, Math.min(toEnd ? sidesOf(at).end - box.offsetWidth : sidesOf(at).start, window.innerWidth - box.offsetWidth - 8)),
        ...(up ? { bottom: window.innerHeight - at.top + 2 } : { top: Math.max(8, Math.min(at.bottom + 2, lowest)) }),
      });
    };
    set();
    const sized = new ResizeObserver(set);
    sized.observe(box);
    return () => sized.disconnect();
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className={[plain ? "m-under" : "m-menu m-under", className].filter(Boolean).join(" ")} style={place} role={role ?? "dialog"} aria-label={label} onClick={(event) => event.stopPropagation()}>{children}</div>
    </>
  );
}

/** Where a menu a message's ⋮ opened stands: before the button as the screen reads, its top 16 above the
 * button's, moved up as far as the window needs to show it whole (10 from its edges) — scrolling
 * only where the window is lower than it. Measured once drawn, never guessed. */
export function besideButton(at: DOMRect, width: number, height: number): CSSProperties {
  const edge = 10;
  const top = Math.max(edge, Math.min(at.top - 16, window.innerHeight - height - edge));
  const end = Math.max(edge, Math.min(window.innerWidth - sidesOf(at).start - 8, window.innerWidth - width - edge));
  const tall = height > window.innerHeight - 2 * edge ? { maxHeight: window.innerHeight - 2 * edge, overflowY: "auto" as const } : {};
  return { position: "fixed", top, insetInlineEnd: end, bottom: "auto", insetInlineStart: "auto", ...tall };
}

/** A menu after what opened it as the screen reads, kept whole on the screen: under it
 * where there is no room there. */
export function Beside({ label, onClose, children }: { label: string; onClose: () => void; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useLayoutEffect(() => {
    const box = own.current;
    const at = box?.parentElement?.getBoundingClientRect();
    if (!box || !at) return;
    const { end } = sidesOf(at);
    const room = end + 8 + box.offsetWidth <= window.innerWidth;
    const lowest = window.innerHeight - box.offsetHeight - 8;
    setPlace({ insetInlineStart: room ? end + 8 : Math.max(8, window.innerWidth - box.offsetWidth - 8), top: Math.max(8, Math.min(room ? at.top : at.bottom + 4, lowest)) });
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className="m-menu m-under" style={place} role="menu" aria-label={label} onKeyDown={(event) => event.key === "Escape" && onClose()}>{children}</div>
    </>
  );
}

/** A menu under the button that opened it (at: the button's foot and its start), measured once drawn: as low as the window
 * takes it whole, 8px inside it, and scrolling only where the window is lower than it. */
export function Below({ at, label, className, onClose, children }: { at: { top: number; start: number }; label: string; className?: string; onClose: () => void; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ position: "fixed", insetInlineStart: at.start, top: at.top, visibility: "hidden" });
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    if (!box) return;
    const tall = box.height > window.innerHeight - 16 ? { maxHeight: window.innerHeight - 16, overflowY: "auto" as const } : {};
    setPlace({
      position: "fixed", top: Math.max(8, Math.min(at.top, window.innerHeight - box.height - 8)),
      insetInlineStart: Math.max(8, Math.min(at.start, window.innerWidth - box.width - 8)), ...tall,
    });
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className={`m-menu${className ? ` ${className}` : ""}`} role="menu" aria-label={label} style={place}>{children}</div>
    </>
  );
}

/** Where a menu asked for at the pointer stands, opening on from it as the screen reads: above it where there is no room below,
 * and where there is none above either, as low as the window takes it whole, 10px inside it. */
export function pointPlace(at: { x: number; y: number }, width: number, height: number): CSSProperties {
  const edge = 10;
  const bottom = window.innerHeight - edge;
  const top = at.y + height <= bottom ? at.y : at.y - height >= edge ? at.y - height : Math.max(edge, bottom - height);
  return { position: "fixed", insetInlineStart: Math.max(edge, Math.min(fromStart(at.x), window.innerWidth - edge - width)), top, bottom: "auto", insetInlineEnd: "auto" };
}

/** A menu at the pointer that asked for it (a right-click). */
export function AtPointer({ at, label, className, onClose, children }: { at: { x: number; y: number }; label: string; className?: string; onClose: () => void; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ position: "fixed", insetInlineStart: fromStart(at.x), top: at.y, insetInlineEnd: "auto", visibility: "hidden" });
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    if (box) setPlace(pointPlace(at, box.width, box.height));
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className={`m-menu m-conversation-menu${className ? ` ${className}` : ""}`} role="menu" aria-label={label} style={place}>{children}</div>
    </>
  );
}
