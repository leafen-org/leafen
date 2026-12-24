// A small menu at a point, or under the button that opened it (`under`) with their middles
// in line: above it where there is no room below. Closed by a press outside it or Escape.
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { CheckIcon } from "@leafen/shared-web/icons";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";

/**
 * `why` says, under a line that is off, what turned it off; a `toggle` line is turned on and off by a switch at its end,
 * `checked` saying which, and tells it when its pointer rests on it.
 */
export type MenuItem = { label: string; onSelect: () => void; icon?: ReactNode; checked?: boolean; toggle?: boolean; disabled?: boolean; why?: string } | "separator";

/** `look` names the menu's own: a file's ("files") is 242 wide with its marks 24. */
export function Menu({ items, x = 0, y = 0, under, look, onClose }: { items: MenuItem[]; x?: number; y?: number; under?: DOMRect; look?: "files"; onClose: () => void }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const away = (event: PointerEvent) => {
      if (!box.current?.contains(event.target as Node)) onClose();
    };
    const key = (event: KeyboardEvent) => event.key === "Escape" && onClose();
    window.addEventListener("pointerdown", away, true);
    window.addEventListener("keydown", key);
    box.current?.querySelector<HTMLButtonElement>("button:not(:disabled)")?.focus();
    return () => {
      window.removeEventListener("pointerdown", away, true);
      window.removeEventListener("keydown", key);
    };
  }, [onClose]);
  // Kept in the window, a little in from its edges.
  const [place, setPlace] = useState({ insetInlineStart: under ? sidesOf(under).start : fromStart(x), top: under ? under.bottom + 4 : y });
  useLayoutEffect(() => {
    const { offsetWidth: width = 0, offsetHeight: height = 0 } = box.current ?? {};
    const below = under ? under.bottom + 4 : y;
    const top = under && below + height > window.innerHeight - 8 && under.top - 4 - height >= 8 ? under.top - 4 - height : below;
    const start = under ? (sidesOf(under).start + sidesOf(under).end - width) / 2 : fromStart(x);
    setPlace({ insetInlineStart: Math.max(8, Math.min(start, window.innerWidth - width - 8)), top: Math.max(8, Math.min(top, window.innerHeight - height - 8)) });
  }, [x, y, under, items.length]);
  // A menu of plain lines leaves no room for ticks and pictures.
  const marked = items.some((item) => item !== "separator" && ((item.checked !== undefined && !item.toggle) || item.icon));
  return (
    <div className={`menu${items.some((item) => item !== "separator" && item.icon) ? " pictured" : ""}${look ? ` ${look}` : ""}`} role="menu" ref={box} style={place}>
      {items.map((item, at) =>
        item === "separator" ? (
          <div key={at} className="menu-line" />
        ) : (
          <button
            key={at}
            role={item.checked === undefined ? "menuitem" : item.toggle ? "menuitemcheckbox" : "menuitemradio"}
            aria-checked={item.checked}
            disabled={item.disabled}
            title={item.toggle && item.disabled ? item.why : undefined}
            onClick={() => {
              onClose();
              item.onSelect();
            }}
          >
            {marked && <span className="menu-check">{item.checked && !item.toggle ? <CheckIcon size={18} /> : item.icon}</span>}
            {item.disabled && item.why && !item.toggle ? <span className="menu-said">{item.label}<small>{item.why}</small></span> : item.label}
            {item.toggle && <span className="menu-switch" aria-hidden />}
          </button>
        ),
      )}
    </div>
  );
}
