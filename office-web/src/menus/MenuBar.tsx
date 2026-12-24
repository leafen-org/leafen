// The menu bar under the file's name: one menu open at a time, the pointer
// moving it along the bar once one is, arrow keys between them. The menus a
// narrow window has no room for are listed by a button after the last that
// fits, and open under it.
import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { aheadKey, backKey, sidesOf } from "@leafen/shared-web/readingSides";
import { t } from "../i18n";
import { barPictures } from "./barPictures";
import { ToolMark } from "./icons";
import { Lines } from "./Lines";
import { menuOff, type Do, type Here, type Line, type Menu, type Page } from "./types";

/** A menu's lines but those left out where the page has nothing for them, and no rule left beside another or at an end. */
const shownLines = (lines: Line[], page: Page): Line[] =>
  lines.filter((line) => line === "line" || !line.hidden?.(page))
    .filter((line, n, all) => line !== "line" || (n > 0 && n < all.length - 1 && all[n - 1] !== "line"));

export function MenuBar({ menus, here, page, onDo }: { menus: Menu[]; here: Here; page: Page; onDo: (act: Do) => void }) {
  const bar = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<number | "more" | null>(null);
  // How many menus fit. The others stay in the bar unseen after the button that lists them, which keeps the bar as wide as
  // the window lets it be: it is measured by that width as the window changes.
  const [fit, setFit] = useState(menus.length);
  const names = menus.map((menu) => t(menu.label)).join("\n");
  useLayoutEffect(() => {
    const element = bar.current;
    if (!element) return;
    const measure = () => {
      const room = element.clientWidth + 1, wide = all(element, "[data-menu]").map((button) => button.offsetWidth);
      const until = (end: number) => { let n = 0; for (let at = 0; n < wide.length && at + wide[n] <= end; n++) at += wide[n]; return n; };
      setFit(until(room) === wide.length ? wide.length : until(room - moreWide));
    };
    measure();
    const seen = new ResizeObserver(measure);
    seen.observe(element);
    return () => seen.disconnect();
  }, [names]);
  // An open menu whose name went under the button, or came out of it, closes.
  useEffect(() => setOpen(null), [fit]);
  const pressed = useRef<{ x: number; y: number } | undefined>(undefined);
  // What had the keys before the bar took them: the engine's page, which they go back to.
  const before = useRef<HTMLElement | null>(null);
  const close = () => {
    setOpen(null);
    before.current?.focus({ preventScroll: true });
    before.current = null;
  };
  const show = (n: number | "more") => {
    if (open === null) before.current = document.activeElement as HTMLElement | null;
    setOpen(n);
  };
  useEffect(() => {
    if (open === null) return;
    const away = (event: PointerEvent) => !bar.current?.contains(event.target as Node) && setOpen(null);
    window.addEventListener("pointerdown", away, true);
    return () => window.removeEventListener("pointerdown", away, true);
  }, [open]);
  const along = (event: KeyboardEvent) => {
    const shown = tabs(bar.current);
    const on = shown.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === "ArrowDown" && open === null && on >= 0) {
      event.preventDefault();
      return show(on < fit ? on : "more");
    }
    if (event.key !== aheadKey() && event.key !== backKey()) return;
    const ahead = event.key === aheadKey(), step = ahead ? 1 : -1;
    if (open === null) shown[(on + step + shown.length) % shown.length]?.focus();
    // Along all of them, those under the button too, which the list of them stands before.
    else setOpen(open === "more" ? (ahead ? fit : (fit - 1 + menus.length) % menus.length) : (open + step + menus.length) % menus.length);
    event.preventDefault();
  };
  const rest = menus.slice(fit);
  // Those under the button: a line of theirs opens its menu in the list's place.
  const listed = rest.map((menu): Line => ({ label: menu.label, do: () => menu, off: () => menuOff(menu, here) }));
  const chosen = (act: Do) => {
    const n = listed.findIndex((line) => line !== "line" && line.do === act);
    if (n >= 0) return setOpen(fit + n);
    close();
    onDo(act);
  };
  const under = open === "more" || (open !== null && open >= fit);
  const at = open === null ? null : tabs(bar.current)[under ? fit : (open as number)]?.getBoundingClientRect();
  const button = (menu: Menu, n: number) => {
    const off = menuOff(menu, here);
    return (
      <button key={menu.label} type="button" role="menuitem" aria-haspopup="menu" aria-expanded={open === n} data-menu={n < fit ? "" : "past"} disabled={off}
        onPointerDown={(event) => event.preventDefault()} onClick={() => (open === n ? close() : show(n))} onPointerEnter={() => !off && open !== null && open !== n && setOpen(n)}>
        {t(menu.label)}
      </button>
    );
  };
  return (
    <div className="menu-bar" role="menubar" ref={bar} onKeyDown={along} onPointerDownCapture={({ clientX: x, clientY: y }) => { pressed.current = { x, y }; }}>
      {menus.slice(0, fit).map(button)}
      {rest.length > 0 && (
        <button key="more" type="button" role="menuitem" aria-haspopup="menu" aria-expanded={under} data-more title={t("tool.more")} aria-label={t("tool.more")}
          onPointerDown={(event) => event.preventDefault()} onClick={() => (open === "more" ? close() : show("more"))} onPointerEnter={() => open !== null && !under && setOpen("more")}>
          <ToolMark name="more" size={18} />
        </button>
      )}
      {rest.map((menu, n) => button(menu, fit + n))}
      {/* Keyed apart from the button for the others, a list of the same name beside it. */}
      {open !== null && at && (
        <Lines key={`list-${open}`} lines={open === "more" ? listed : shownLines(menus[open].lines, page)} here={here} page={page} at={{ start: sidesOf(at).start, top: at.bottom + 2 }}
          label={t(open === "more" ? "tool.more" : menus[open].label)} onClose={close} pictures={open === "more" ? undefined : barPictures} dropped fitted={open === "more" || undefined} still={pressed.current}
          onDo={chosen} />
      )}
    </div>
  );
}

/** How wide the button for the others is (menubar.css). */
const moreWide = 28;
const all = (bar: HTMLElement | null, which: string) => [...(bar?.querySelectorAll<HTMLButtonElement>(which) ?? [])];
/** What can be pressed along the bar: the menus that fit, then the button for the others. */
const tabs = (bar: HTMLElement | null) => all(bar, '[data-menu=""], [data-more]');
