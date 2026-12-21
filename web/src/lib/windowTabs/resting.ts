import { isStartTab, type WindowTab, type WindowTabs } from "./tabs";

// When a tab rests: by how much memory the tabs' pages use together, against
// what this computer has, and by how long each has not been looked at — not
// by how many tabs there are. A chat's page uses a tenth of what a document's
// editor does, so ten of the one and one of the other weigh the same. Letting
// the page go is the one way that gives its memory back: a page merely hidden
// or taken out of the window keeps nearly all of it.

const MB = 1024 * 1024;

/**
 * How much the tabs' pages may use together before one rests: an eighth of
 * the computer's memory, no less than keeps a document's editor and a few
 * lighter pages awake at once, and no more than anyone needs kept.
 */
export function pagesMay(computerMemory: number): number {
  return Math.min(6144 * MB, Math.max(1536 * MB, computerMemory / 8));
}

// How long a tab stays awake after it was looked at, whatever the others use: going back and forth between two never
// opens one again. Where the computer itself runs short, only as long as a glance elsewhere takes.
const AWAKE_FOR_MS = 5 * 60_000;
const AWAKE_FOR_SHORT_MS = 30_000;
// A page that frees less than this isn't worth opening again.
const WORTH = 48 * MB;

/** Whether a tab may ever rest: never the one shown, a pinned one, one in a call, saving or sending files, or the start screen. */
export function mayRest(tabs: WindowTabs, tab: WindowTab): boolean {
  const { callSince, saving, uploading } = tab.state;
  return tab.id !== tabs.shown && !tab.resting && !tab.pinned && !callSince && !saving && !uploading && !isStartTab(tab);
}

/**
 * The tabs to ask to rest now, the first to go first; none while the pages
 * use no more than they may. Those that give the most back for how long they
 * went unseen go first, so one heavy page let go spares many light ones.
 * `memory` is each tab's page's, in bytes, as the system says; one it doesn't
 * know is left. `short`: the system says the computer runs short of memory.
 * Each is still asked (shared-web tabRest.ts), and one that says no stays.
 */
export function tabsToRest(tabs: WindowTabs, { memory, computerMemory, short, now }: {
  memory: ReadonlyMap<string, number>;
  computerMemory: number;
  short: boolean;
  now: number;
}): string[] {
  let used = 0;
  for (const tab of tabs.tabs) if (!tab.resting) used += memory.get(tab.id) ?? 0;
  const may = short ? pagesMay(computerMemory) / 2 : pagesMay(computerMemory);
  const stays = short ? AWAKE_FOR_SHORT_MS : AWAKE_FOR_MS;
  const unseen = (tab: WindowTab) => now - tab.leftAt;
  const resting: string[] = [];
  const candidates = tabs.tabs
    .filter((tab) => mayRest(tabs, tab) && tab.leftAt > 0 && unseen(tab) >= stays && (memory.get(tab.id) ?? 0) >= WORTH)
    .sort((a, b) => unseen(b) * (memory.get(b.id) ?? 0) - unseen(a) * (memory.get(a.id) ?? 0));
  for (const tab of candidates) {
    if (used <= may) break;
    resting.push(tab.id);
    used -= memory.get(tab.id) ?? 0;
  }
  return resting;
}
