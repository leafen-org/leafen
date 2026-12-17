// The menu bar under the file's name, as the original's editors have it:
// one menu open at a time, the pointer moving it along the bar once one is,
// arrow keys between them.
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { t } from "../i18n";
import { barPictures } from "./barPictures";
import { Lines } from "./Lines";
import { menuOff, type Do, type Here, type Menu, type Page } from "./types";

export function MenuBar({ menus, here, page, onDo }: { menus: Menu[]; here: Here; page: Page; onDo: (act: Do) => void }) {
  const bar = useRef<HTMLDivElement>(null);
  const [open, setOpen] = useState<number | null>(null);
  // What had the keys before the bar took them: the engine's page, which they go back to.
  const before = useRef<HTMLElement | null>(null);
  const close = () => {
    setOpen(null);
    before.current?.focus({ preventScroll: true });
    before.current = null;
  };
  const show = (n: number) => {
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
    const on = open ?? tabs(bar.current).indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === "ArrowDown" && open === null && on >= 0) {
      event.preventDefault();
      return show(on);
    }
    if (event.key !== "ArrowRight" && event.key !== "ArrowLeft") return;
    const next = (on + (event.key === "ArrowRight" ? 1 : -1) + menus.length) % menus.length;
    if (open === null) tabs(bar.current)[next]?.focus();
    else setOpen(next);
    event.preventDefault();
  };
  const at = open === null ? null : tabs(bar.current)[open]?.getBoundingClientRect();
  return (
    <div className="menu-bar" role="menubar" ref={bar} onKeyDown={along}>
      {menus.map((menu, n) => {
        const off = menuOff(menu, here);
        return (
          <button key={menu.label} type="button" role="menuitem" aria-haspopup="menu" aria-expanded={open === n} data-menu disabled={off}
            onPointerDown={(event) => event.preventDefault()} onClick={() => (open === n ? close() : show(n))} onPointerEnter={() => !off && open !== null && open !== n && setOpen(n)}>
            {t(menu.label)}
          </button>
        );
      })}
      {open !== null && at && (
        <Lines key={open} lines={menus[open].lines} here={here} page={page} at={{ left: at.left, top: at.bottom + 2 }} label={t(menus[open].label)} onClose={close} pictures={barPictures} dropped
          onDo={(act) => (close(), onDo(act))} />
      )}
    </div>
  );
}

const tabs = (bar: HTMLElement | null) => [...(bar?.querySelectorAll<HTMLButtonElement>("[data-menu]") ?? [])];
