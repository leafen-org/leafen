import { canDuplicate, isStartTab, othersOf, type WindowTab, type WindowTabs } from "./tabs";

/** What a line of a tab's menu does. */
export type TabMenuDoes = "pin" | "unpin" | "duplicate" | "openOnWeb" | "close" | "closeOthers" | "reopen";
/** A line of a tab's menu: what it does — its words are the catalog's of that name —, its keys where the app has some, and whether it can be pressed now. */
export type TabMenuLine = { does: TabMenuDoes; keys?: string; off: boolean };

/** The keys the app gives the menu's lines, as the platform writes them; none said where it has none. */
export type TabKeys = { close?: string; reopen?: string };

/**
 * The menu of a tab's right press, in its two parts: pinning, once more, on the web; then closing it, the others, and
 * the last closed brought back. Whoever draws it — the page, or the window as the system's own menu — draws these.
 */
export function tabMenuLines(tabs: WindowTabs, tab: WindowTab, keys: TabKeys): [TabMenuLine[], TabMenuLine[]] {
  const start = isStartTab(tab);
  return [
    [
      { does: tab.pinned ? "unpin" : "pin", off: start },
      // A place worked on in one tab at a time has no line for a second one.
      ...(canDuplicate(tab) || start ? [{ does: "duplicate" as const, off: start }] : []),
      { does: "openOnWeb", off: start },
    ],
    [
      { does: "close", keys: keys.close, off: false },
      { does: "closeOthers", off: !othersOf(tabs, tab.id).length },
      { does: "reopen", keys: keys.reopen, off: !tabs.closed.length },
    ],
  ];
}
