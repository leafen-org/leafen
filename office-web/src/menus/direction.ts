// The original's right-to-left controls: the homes' Settings show them always
// ("Always show right-to-left controls"), and then a document's Format menu
// opens with its paragraph's two directions, the engine's, as the original's
// does. Kept in this browser, as the homes' other settings are (Home.tsx).
import { runs, type Line, type Menu } from "./types";

const kept = "leafen:office:rtl";

export const rtlShown = (): boolean => window.localStorage.getItem(kept) === "1";
export const showRtl = (shown: boolean): void => window.localStorage.setItem(kept, shown ? "1" : "0");

const directions: Line[] = [runs("tool.ltr", "para.ltr"), runs("tool.rtl", "para.rtl"), "line"];

/** A document's menus with the directions at the head of Format, where they are shown. */
export const withDirections = (menus: Menu[]): Menu[] =>
  menus.map((menu) => (menu.label === "menu.format" ? { ...menu, lines: [...directions, ...menu.lines] } : menu));
