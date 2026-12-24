// The compact mode: the arrow at the toolbar's end, or Ctrl+Shift+F, folds the
// head — the file's name, its buttons and the menu bar — away and back, the
// toolbar left at the top (menubar.css). The person's, as their other View
// toggles are, kept from file to file (viewKept.ts). The keys are a Mac's
// alone: elsewhere Ctrl+Shift+F is the engine's Font, and in the file the keys
// are the engine's.
import { useCallback, useEffect, useState } from "react";
import type { Kind } from "../engine";
import { t } from "../i18n";
import { ToolMark } from "./icons";
import { onMac, pressed, shownKeys } from "./keys";
import { keepView, keptView } from "./viewKept";
import { noted } from "../joined";

/** The menus folded by their keys where the engine has none of them. */
export const foldKeys = onMac ? "Ctrl+Shift+F" : null;
const folded = (kind: Kind | null) => (kind ? Boolean(keptView(kind).menusHidden) : false);

/** The toolbar's last button, which folds the menus; its keys answered while `on`, the editor there to have them. */
export function useMenusFold(kind: Kind | null, on: boolean) {
  const [hidden, setHidden] = useState(() => folded(kind));
  useEffect(() => setHidden(folded(kind)), [kind]);
  const toggle = useCallback(() => {
    if (!kind) return;
    setHidden(!hidden);
    keepView(kind, "menusHidden", !hidden);
  }, [kind, hidden]);
  useEffect(() => {
    if (!kind || !on || !foldKeys) return;
    const keys = foldKeys;
    const press = (event: KeyboardEvent) => {
      if (!pressed(keys, event)) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      toggle();
    };
    window.addEventListener("keydown", press, true);
    return () => window.removeEventListener("keydown", press, true);
  }, [kind, on, toggle]);
  if (!kind) return null;
  const label = foldKeys ? noted(t(hidden ? "menu.showMenus" : "menu.hideMenus"), shownKeys(foldKeys)) : t(hidden ? "menu.showMenus" : "menu.hideMenus");
  return (
    <button type="button" className="tool menus-fold" data-menus={hidden ? "hidden" : "shown"} title={label} aria-label={label} onClick={toggle}>
      <ToolMark name={hidden ? "showMenus" : "hideMenus"} />
    </button>
  );
}
