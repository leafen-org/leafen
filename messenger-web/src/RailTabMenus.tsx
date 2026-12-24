// The rail's own menus: More's, which holds the tabs a low window has no room
// for — each its icon on a tile of the theme's, its name, what it is for and
// its key — with the way to choosing the tabs at its foot; and a tab's own (a
// right-click on it): icons with words or alone, hiding it, moving it, choosing
// the tabs.
import type { ReactNode } from "react";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";

import "./rail.css";

import * as I from "./icons";
import { broadcast } from "./liveBus";
import { FIXED_TABS, keepIconsOnly, keepTabs, type RailTab } from "./railTabs";
import { AtPointer } from "./Under";
import type { Word, Words } from "./words";

/** On a Mac Ctrl and a digit go to a tab; elsewhere those are the workspaces' (useShortcuts.ts). */
const MAC = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);

const ABOUT: Partial<Record<RailTab, Word>> = { dms: "dmsAbout", activity: "activityAbout", files: "filesAbout", todos: "todosAbout", tools: "toolsAbout" };
const customize = () => broadcast({ type: "open_preferences", section: "navigation" });

export type FoldedTab = { tab: RailTab; label: string; icon: ReactNode; on: boolean; count?: number; place: number; run?: () => void };

export function MoreTabs({ t, at, tabs, onClose }: { t: Words; at: DOMRect; tabs: FoldedTab[]; onClose: () => void }) {
  return (
    <AtPointer at={{ x: fromStart(sidesOf(at).end + 5), y: at.top - 52 }} label={t("more")} className="m-more-tabs" onClose={onClose}>
      <div className="m-more-title">{t("more")}</div>
      {tabs.map((one) => (
        <button key={one.tab} type="button" role="menuitemradio" aria-checked={one.on} className="m-more-tab" onClick={() => (onClose(), one.run?.())}>
          <span className="m-more-tile">
            {one.icon}
            {one.count ? <span className={`m-rail-badge${one.count < 0 ? " m-rail-dot" : ""}`}>{one.count < 0 ? "" : one.count > 99 ? "99+" : one.count}</span> : null}
          </span>
          <span className="m-more-words">
            <strong>{one.label}</strong>
            {ABOUT[one.tab] && <small>{t(ABOUT[one.tab]!)}</small>}
          </span>
          {/* The tabs' numbers, from ⌃2 (useShortcuts.ts). */}
          {MAC && <kbd>^{one.place + 1}</kbd>}
        </button>
      ))}
      <button type="button" role="menuitem" className="m-more-customize" onClick={() => (onClose(), customize())}>{t("navCustomizeBar")}</button>
    </AtPointer>
  );
}

/** A tab's menu, or More's own (tab absent). */
export function TabMenu({ t, at, tab, shown, iconsOnly, onClose }: {
  t: Words; at: { x: number; y: number }; tab?: RailTab; shown: RailTab[]; iconsOnly: boolean; onClose: () => void;
}) {
  const item = (word: Word, run: () => void, off = false) => (
    <button type="button" role="menuitem" disabled={off} onClick={() => (onClose(), run())}><span>{t(word)}</span></button>
  );
  const look = (word: Word, only: boolean) => (
    <button type="button" role="menuitemradio" aria-checked={iconsOnly === only} onClick={() => (onClose(), keepIconsOnly(only))}>
      <span className="m-menu-check">{iconsOnly === only && <I.Check size={14} />}</span>
      <span>{t(word)}</span>
    </button>
  );
  const here = tab ? shown.indexOf(tab) : -1;
  const move = (by: number) => {
    const next = [...shown];
    next.splice(here + by, 0, ...next.splice(here, 1));
    keepTabs(next);
  };
  return (
    <AtPointer at={at} label={t("navLook")} className="m-tab-menu" onClose={onClose}>
      <div className="m-menu-group">{t("navShow")}</div>
      {look("navIconsText", false)}
      {look("navIconsOnly", true)}
      <div className="m-menu-line" role="separator" />
      {tab && !FIXED_TABS.includes(tab) && item("tabHide", () => keepTabs(shown.filter((one) => one !== tab)))}
      {tab && item("tabMoveUp", () => move(-1), here === 0)}
      {tab && item("tabMoveDown", () => move(1), here === shown.length - 1)}
      {item("navCustomizeTabs", customize)}
    </AtPointer>
  );
}
