import type { ContentGraph } from "@/contentGraph";
import { editorBlockChildren } from "./editorBlockIndex";

// Tabs chosen among the page's blocks by their names and taken out (Delete
// over a chosen tab's name, useBlockSelectionKeys) leave open the tab that
// comes to stand where the first of them stood — the last tab where none
// follows — whichever tab was open before: taking out "탭 1" with "탭 3"
// open opens "탭 2". The tabs block keeps which tab it shows
// (TabBlockContent), so it is asked.

const OPEN_TAB = "leafen-open-tab";

type OpenTab = { tabs: string; tab: string };

/** Asks each tabs block losing tabs among `ids` to open the one standing in the first's place. */
export function openTabsInPlaceOf(graph: ContentGraph, ids: Iterable<string>) {
  const removed = new Set(ids);
  const holders = new Set(graph.blocks.filter((block) => removed.has(block.id) && block.parentId).map((block) => block.parentId!));
  for (const tabsId of holders) {
    if (removed.has(tabsId) || !graph.blocks.some((block) => block.id === tabsId && block.type === "tab")) continue;
    const tabs = editorBlockChildren(graph, tabsId), first = tabs.findIndex((tab) => removed.has(tab.id));
    const kept = tabs.filter((tab) => !removed.has(tab.id));
    if (first < 0 || !kept.length) continue;
    window.dispatchEvent(new CustomEvent<OpenTab>(OPEN_TAB, { detail: { tabs: tabsId, tab: kept[Math.min(first, kept.length - 1)].id } }));
  }
}

/** Opens a tab of this tabs block when asked to (openTabsInPlaceOf); the returned function stops listening. */
export function onOpenTabInPlace(tabsId: string, open: (tabId: string) => void) {
  const asked = (event: Event) => {
    const { detail } = event as CustomEvent<OpenTab>;
    if (detail?.tabs === tabsId) open(detail.tab);
  };
  window.addEventListener(OPEN_TAB, asked);
  return () => window.removeEventListener(OPEN_TAB, asked);
}
