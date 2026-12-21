// A small window placed at what opened it.
import { useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";

/** What lies under an open menu over the whole screen: a press on it, and Esc
 * (useShortcuts.ts), closes the menu. Every menu has one right before it. A
 * field's list (keepFocus) leaves the field typed in where it was. */
export function Catch({ onClose, keepFocus }: { onClose: () => void; keepFocus?: boolean }) {
  return <div className="m-menu-catch" role="presentation" onMouseDown={keepFocus ? (event) => event.preventDefault() : undefined}
    onClick={(event) => (event.stopPropagation(), onClose())} />;
}

/** A small window at what it belongs to — under it, over it where there is no
 * room, and as low as the screen takes it whole where neither has — closed by a press outside it or Esc. It stands over everything,
 * so no edge of a table or a window cuts it. */
export function Under({ label, onClose, children, plain, className }: { label: string; onClose: () => void; children: ReactNode; plain?: boolean; className?: string }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useLayoutEffect(() => {
    const box = own.current;
    const from = box?.parentElement;
    if (!box || !from) return;
    const set = () => {
      const at = from.getBoundingClientRect();
      const lowest = window.innerHeight - box.offsetHeight - 8;
      const up = at.bottom + 2 > lowest && at.top > box.offsetHeight + 8;
      setPlace({
        left: Math.max(8, Math.min(at.left, window.innerWidth - box.offsetWidth - 8)),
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
      <div ref={own} className={[plain ? "m-under" : "m-menu m-under", className].filter(Boolean).join(" ")} style={place} role="dialog" aria-label={label} onClick={(event) => event.stopPropagation()}>{children}</div>
    </>
  );
}

/** Where a menu a message's ⋮ opened stands, as Slack's: at the button's
 * left side, its top 16 above the button's, moved up as far as the window
 * needs to show it whole (10 from its edges) — scrolling only where the
 * window is lower than it. Measured once drawn, never guessed. */
export function besideButton(at: DOMRect, width: number, height: number): CSSProperties {
  const edge = 10;
  const top = Math.max(edge, Math.min(at.top - 16, window.innerHeight - height - edge));
  const right = Math.max(edge, Math.min(window.innerWidth - at.left - 8, window.innerWidth - width - edge));
  const tall = height > window.innerHeight - 2 * edge ? { maxHeight: window.innerHeight - 2 * edge, overflowY: "auto" as const } : {};
  return { position: "fixed", top, right, bottom: "auto", left: "auto", ...tall };
}

/** A menu at the right of what opened it, kept whole on the screen: under it
 * where its right has no room. */
export function Beside({ label, onClose, children }: { label: string; onClose: () => void; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ opacity: 0 });
  useLayoutEffect(() => {
    const box = own.current;
    const at = box?.parentElement?.getBoundingClientRect();
    if (!box || !at) return;
    const room = at.right + 8 + box.offsetWidth <= window.innerWidth;
    const lowest = window.innerHeight - box.offsetHeight - 8;
    setPlace({ left: room ? at.right + 8 : Math.max(8, window.innerWidth - box.offsetWidth - 8), top: Math.max(8, Math.min(room ? at.top : at.bottom + 4, lowest)) });
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className="m-menu m-under" style={place} role="menu" aria-label={label} onKeyDown={(event) => event.key === "Escape" && onClose()}>{children}</div>
    </>
  );
}

/** A menu at the pointer that asked for it (a right-click), as Slack's:
 * above it where there is no room below, and where there is none above
 * either, as low as the window takes it whole, 10px inside it. */
export function AtPointer({ at, label, className, onClose, children }: { at: { x: number; y: number }; label: string; className?: string; onClose: () => void; children: ReactNode }) {
  const own = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<CSSProperties>({ position: "fixed", left: at.x, top: at.y, right: "auto", visibility: "hidden" });
  useLayoutEffect(() => {
    const box = own.current?.getBoundingClientRect();
    if (!box) return;
    const edge = 10;
    const bottom = window.innerHeight - edge;
    const top = at.y + box.height <= bottom ? at.y : at.y - box.height >= edge ? at.y - box.height : Math.max(edge, bottom - box.height);
    setPlace({ position: "fixed", left: Math.max(edge, Math.min(at.x, window.innerWidth - edge - box.width)), top, right: "auto" });
  }, []);
  return (
    <>
      <Catch onClose={onClose} />
      <div ref={own} className={`m-menu m-conversation-menu${className ? ` ${className}` : ""}`} role="menu" aria-label={label} style={place}>{children}</div>
    </>
  );
}
