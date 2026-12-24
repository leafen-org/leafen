// A menu that opens at a point: its items, separators between groups, and
// submenus that open beside it. Escape or a click elsewhere closes it. The
// keyboard goes into it as it opens and back where it was as it closes: the
// arrows go through the items and in and out of submenus, a letter to the
// next item that starts with it, Enter or Space picks.
import { useEffect, useLayoutEffect, useRef, useState, type ComponentProps, type KeyboardEvent, type ReactElement } from "react";
import { createPortal } from "react-dom";
import { aheadKey, backKey, fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "./i18n";
import { Icon, type IconName } from "./icons";
import { useKeyboardBack } from "./shell/keyboardPlace";

export type MenuItem =
  | "separator"
  // Colours to pick one of, in rows of eight, each with its name.
  | { label: string; swatches: { color: string; name: string }[]; picked?: string; onPick: (color: string) => void }
  | {
      label: string;
      /** An icon's name, or a drawing of its own: a word that names no icon fails the type check rather than the screen. */
      icon?: IconName | ReactElement;
      shortcut?: string;
      /** A count of what waits under it, in a round mark at its end, and the line said with it. */
      badge?: { text: string; said: string };
      disabled?: boolean;
      /** Greyed as what may not be picked, yet pressed it does something: says why it isn't done here. */
      dimmed?: boolean;
      checked?: boolean;
      /** Its check a mark to see alone: a plain item to a screen reader, as a switch in a menu is there. */
      markOnly?: boolean;
      /** The one picked in a list of choices, marked as a list box's is: by its row, its own icon kept. */
      selected?: boolean;
      heading?: boolean;
      hint?: string;
      /** Why it may not be picked, shown on pointing at it: a greyed item says its reason. */
      tip?: string;
      /** Something against someone, such as blocking them: in red. */
      danger?: boolean;
      onSelect?: () => void;
      items?: MenuItem[];
    };

export function Menu({ items, x, end, y, onClose, label, keep, className, onEnd, first }: {
  items: MenuItem[];
  /** Where on the window it starts, going on from there as the screen reads (startOf, a pointer); left out for one that ends at `end`. */
  x?: number;
  /** The edge the button it opened from ends at (endOf): it ends there, by the width it is drawn, where it has no start or no room from it. */
  end?: number;
  y: number; onClose: () => void;
  /** Its name to a screen reader, where the button it opened from doesn't say it. */
  label?: string;
  /** A part of the page a press on which leaves the menu to it: the bar it opened from. */
  keep?: string;
  /** A class of its own, for a menu of other measures. */
  className?: string;
  /**
   * A menu of a list read a page at a time: it reaches down to the window's bottom at most and scrolls there, and its
   * end coming into sight asks for the next page.
   */
  onEnd?: () => void;
  /** Its first line takes the keyboard as it opens, marked so: a list of places to go to, however it was opened. */
  first?: boolean;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState({ start: fromStart(x ?? end ?? 0), top: y });
  const latest = useRef(onClose);
  latest.current = onClose;
  useLayoutEffect(() => {
    const menu = box.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    // With no room on from it it ends at the point, with none below it ends at it, else it keeps in the window.
    const room = { end: window.innerWidth - 8, bottom: window.innerHeight - 8 };
    // Asked for before the window's start, as a row's menu on a phone, it starts at the window's edge.
    const start = x === undefined ? null : Math.max(8, fromStart(x));
    const ending = end === undefined ? start ?? 0 : fromStart(end);
    setPlace({
      start: start !== null && start + rect.width <= room.end ? start : ending - rect.width >= 8 ? ending - rect.width : Math.max(8, Math.min(start ?? 8, room.end - rect.width)),
      top: y + rect.height <= room.bottom ? y : y - rect.height >= 8 ? y - rect.height : Math.max(8, room.bottom - rect.height),
    });
  }, [x, end, y]);
  const [name] = useState(() => nameOf(className));
  // Back where the keyboard was as it closes, unless what was picked took it elsewhere.
  useKeyboardBack();
  useEffect(() => {
    const line = first ? box.current?.querySelector<HTMLElement>(".menu-item") : null;
    if (line) line.focus({ preventScroll: true, focusVisible: true } as FocusOptions);
    else box.current?.focus({ preventScroll: true });
    // Only as it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  useEffect(() => {
    const away = (event: MouseEvent) => {
      if (!(event.target instanceof Element)) return latest.current();
      if (!event.target.closest(".menu-layer") && !(keep && event.target.closest(keep))) latest.current();
    };
    const key = (event: globalThis.KeyboardEvent) => event.key === "Escape" && latest.current();
    window.addEventListener("mousedown", away, true);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("mousedown", away, true);
      window.removeEventListener("keydown", key);
    };
  }, [keep]);
  return (
    <div className="menu-layer">
      <MenuBox items={items} start={place.start} top={place.top} boxRef={box} onClose={onClose} label={label ?? name} className={className} onEnd={onEnd} />
    </div>
  );
}

/** The name of a menu given none: that of the button it opens from, or, of what an item of a list can have done, "More actions". */
function nameOf(className = ""): string {
  const from = className.includes("item-menu") ? null : document.activeElement?.closest("button");
  return from?.getAttribute("aria-label") || from?.textContent?.trim() || t("row.more");
}

/** A menu opened from a part that stays put while the list scrolls under it: over the whole page, where that part's own layer would put its neighbours over the menu. */
export const PageMenu = (props: ComponentProps<typeof Menu>) => createPortal(<Menu {...props} />, document.body);

/** Where a submenu of a width stands: after its row or before it, its top at the row's and its first line 8 below; in a window with room for neither, over
   the menu from under the row. */
function besideRow(row: DOMRect, width: number): { start: number; top: number } {
  const { start, end } = sidesOf(row);
  if (end + width <= window.innerWidth) return { start: end, top: row.top };
  if (start >= width) return { start: start - width, top: row.top };
  return { start: Math.max(8, window.innerWidth - 8 - width), top: row.bottom };
}

function MenuBox({ items, start, top, boxRef, onClose, onBack, label, className, onEnd }: {
  items: MenuItem[]; start: number; top: number; boxRef?: React.RefObject<HTMLDivElement | null>;
  onClose: () => void; onBack?: () => void; label?: string; className?: string; onEnd?: () => void;
}) {
  /** How wide a submenu is at least, for the side it opens to. */
  const beside = className?.includes("item-menu") ? 320 : 230;
  const own = useRef<HTMLDivElement>(null);
  const box = boxRef ?? own;
  const rows = useRef<(HTMLDivElement | null)[]>([]);
  const [open, setOpen] = useState<number | null>(null);
  // The keyboard opened this submenu, so its first item takes it.
  const [byKey, setByKey] = useState(false);
  // A submenu is as large as what it holds: it moves up, and back from the window's far edge, as far as it must to show all of it.
  const [up, setUp] = useState(0);
  const [back, setBack] = useState(0);
  useLayoutEffect(() => {
    const height = own.current?.offsetHeight;
    const width = own.current?.offsetWidth;
    const over = start + (width ?? 0) - window.innerWidth;
    if (!boxRef) setBack(over > 0 ? Math.max(0, Math.min(start, over + 8)) : 0);
    if (!boxRef && height) setUp(Math.max(0, Math.min(top - 8, top + height + 8 - window.innerHeight)));
  }, [boxRef, start, top]);
  /** What the keyboard goes through: the menu's own items and colours, not a submenu's. */
  const stops = () => [...(box.current?.querySelectorAll<HTMLElement>(":scope > .menu-item, :scope > [role=group] .swatch") ?? [])];
  useEffect(() => {
    if (onBack) stops().find((stop) => stop.getAttribute("aria-disabled") !== "true")?.focus({ preventScroll: true });
    // Only as it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const pick = (index: number, keyed: boolean) => {
    const item = items[index];
    if (!item || item === "separator" || "swatches" in item || item.heading || item.disabled) return;
    if (item.items) {
      setByKey(keyed);
      return setOpen(index);
    }
    item.onSelect?.();
    onClose();
  };
  const onKeyDown = (event: KeyboardEvent) => {
    // A submenu's keys are its own.
    if (!box.current || (event.target instanceof Element && event.target.closest(".menu") !== box.current)) return;
    const all = stops();
    const at = all.indexOf(document.activeElement as HTMLElement);
    const row = rows.current.findIndex((element) => element !== null && element === document.activeElement);
    const colour = all[at]?.classList.contains("swatch") ?? false;
    const go = (to: number) => {
      setOpen(null);
      all[(to + all.length) % all.length]?.focus();
    };
    // From a colour, up and down go by the rows of eight, and out of them at an end.
    const past = (by: 1 | -1) => {
      let to = at + by;
      if (colour && all[at + by * 8]?.classList.contains("swatch")) return go(at + by * 8);
      while (colour && all[to]?.classList.contains("swatch")) to += by;
      go(to);
    };
    switch (event.key) {
      case "ArrowDown":
        past(1);
        break;
      case "ArrowUp":
        if (at < 0) go(-1);
        else past(-1);
        break;
      case "Home":
        go(0);
        break;
      case "End":
        go(-1);
        break;
      case "Enter":
      case " ":
        if (colour) all[at].click();
        else if (row >= 0) pick(row, true);
        break;
      case aheadKey(): {
        if (colour) {
          go(at + 1);
          break;
        }
        const item = items[row];
        if (!item || item === "separator" || "swatches" in item || !item.items) return;
        pick(row, true);
        break;
      }
      case backKey():
        if (colour && all[at - 1]?.classList.contains("swatch")) go(at - 1);
        else if (onBack) onBack();
        else return;
        break;
      case "Escape":
        (onBack ?? onClose)();
        break;
      case "Tab":
        onClose();
        break;
      default: {
        if (event.key.length !== 1 || event.metaKey || event.ctrlKey || event.altKey) return;
        const letter = event.key.toLocaleLowerCase();
        const next = [...all.keys()].map((step) => (Math.max(at, -1) + 1 + step) % all.length).find((index) => all[index].getAttribute("aria-label")?.toLocaleLowerCase().startsWith(letter));
        if (next !== undefined) go(next);
      }
    }
    event.preventDefault();
    event.stopPropagation();
  };
  // Its end in sight — scrolled to, or not filling it yet — the next page is asked for; one asked twice is the caller's to let be.
  const nearEnd = () => {
    const menu = box.current;
    if (onEnd && menu && menu.scrollTop + menu.clientHeight >= menu.scrollHeight - 64) onEnd();
  };
  useEffect(nearEnd, [items.length, onEnd]);
  const paged = onEnd ? { maxHeight: Math.max(120, window.innerHeight - top - 8), overflowY: "auto" as const } : {};
  return (
    <div className={`menu${className ? ` ${className}` : ""}`} role="menu" aria-label={label} ref={box} tabIndex={-1} style={{ insetInlineStart: start - back, top: top - up, ...paged }}
      onKeyDown={onKeyDown} onScroll={onEnd && nearEnd}>
      {items.map((item, index) => {
        if (item === "separator") return <div key={index} className="menu-separator" role="separator" />;
        if ("swatches" in item) {
          return (
            <div key={index} role="group" aria-label={item.label}>
              <div className="menu-heading">{item.label}</div>
              <div className="menu-swatches">
                {item.swatches.map(({ color, name }) => (
                  <button
                    key={color}
                    role="menuitemradio"
                    aria-checked={item.picked === color}
                    aria-label={name}
                    title={name}
                    className="swatch"
                    style={{ background: color }}
                    onClick={() => (item.onPick(color), onClose())}
                  >
                    {item.picked === color && <Icon name="check" size={16} />}
                  </button>
                ))}
              </div>
            </div>
          );
        }
        if (item.heading) return <div key={index} className="menu-heading" role="presentation">{item.label}</div>;
        // A dimmed line opens nothing, and shows no arrow.
        const within = item.disabled ? undefined : item.items;
        const icon = typeof item.icon === "string" ? <Icon name={item.icon as IconName} size={20} /> : item.icon;
        const rect = open === index ? rows.current[index]?.getBoundingClientRect() : undefined;
        return (
          <div
            key={index}
            ref={(element) => {
              rows.current[index] = element;
            }}
            role={(item.checked ?? item.selected) !== undefined && !item.markOnly ? "menuitemradio" : "menuitem"}
            tabIndex={-1}
            aria-checked={item.markOnly ? undefined : (item.checked ?? item.selected)}
            aria-disabled={item.disabled || item.dimmed || undefined}
            aria-haspopup={within ? "menu" : undefined}
            aria-expanded={within ? open === index : undefined}
            // Its keys are part of its name: a screen reader says them as the eye sees them at its end.
            aria-label={[item.badge?.said ?? item.label, item.hint, item.shortcut].filter(Boolean).join(", ")}
            data-tip={item.tip}
            className={`menu-item${item.selected ? " selected" : ""}${item.danger ? " danger" : ""}${item.disabled ? " disabled" : ""}${item.dimmed ? " dimmed" : ""}${open === index ? " open" : ""}`}
            onMouseEnter={() => (setByKey(false), setOpen(within ? index : null))}
            onClick={(event) => (event.stopPropagation(), pick(index, false))}
          >
            <span className="menu-icon" aria-hidden>{item.checked ? <Icon name="check" size={20} /> : icon}</span>
            <span className="menu-label">
              {item.label}
              {item.hint && <span className="menu-hint">{item.hint}</span>}
            </span>
            {item.badge && <span className="menu-badge" aria-hidden>{item.badge.text}</span>}
            {item.shortcut && <span className="menu-shortcut" aria-hidden>{item.shortcut}</span>}
            {within && <Icon name="submenu" size={20} />}
            {within && open === index && rect && (
              <MenuBox
                items={within}
                {...besideRow(rect, beside)}
                onClose={onClose}
                onBack={byKey ? () => (setOpen(null), rows.current[index]?.focus({ preventScroll: true })) : undefined}
                label={item.label}
                className={className}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}
