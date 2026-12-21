import type { TabSeen } from "../../../../shared-web/src/tabRest";
import { NO_TAB_STATE } from "../../../../shared-web/src/tabState";
import { HOME, START_PLACE, startTabs, type WindowTab, type WindowTabs } from "./tabs";
import type { SignInLeft } from "./windowSide";

// The window's tabs kept for the app's next start: in their order, each where
// it was. Only the one shown opens then; the others rest until pressed, so a
// start with thirty tabs costs what one does. What a page said of itself —
// unread, a call — is not kept: it says it again as it opens.

type KeptTab = { id?: string; address: string; profile?: string; user?: string; name: string; icon: string; pinned: boolean; seen?: TabSeen | null };
/** `shown`: which of them was, -1 for home. */
export type KeptTabs = { tabs: KeptTab[]; shown: number };

/** The tabs as they are kept: not a new one still at its start screen, which is home's the next time. */
export function keepTabs(tabs: WindowTabs): KeptTabs {
  const kept = tabs.tabs.filter((tab) => tab.address !== START_PLACE);
  return {
    tabs: kept.map(({ id, address, profile, user, name, icon, pinned, seen }) => ({ id, address, profile, user, name, icon, pinned, ...(seen ? { seen } : {}) })),
    shown: kept.findIndex((tab) => tab.id === tabs.shown),
  };
}

const isKeptTab = (value: unknown): value is KeptTab => {
  const tab = value as Partial<KeptTab> | null;
  return typeof tab === "object" && tab !== null && typeof tab.address === "string" && tab.address !== ""
    && typeof tab.name === "string" && typeof tab.icon === "string" && typeof tab.pinned === "boolean";
};

/** What a tab kept, as it was written: none where it can't be read, the tab opening as its address does. */
function seenOf(value: unknown): TabSeen | null {
  const seen = value as Partial<TabSeen> | null | undefined;
  if (typeof seen !== "object" || seen === null || typeof seen.kept !== "object" || seen.kept === null) return null;
  return Object.values(seen.kept).every((one) => typeof one === "string") ? { state: seen.state ?? null, kept: seen.kept } : null;
}

/** The accounts that left the window whose sign-in at their server's address wasn't ended yet as the tabs were kept. */
export function signInsLeft(kept: unknown): SignInLeft[] {
  const left = (kept as { left?: unknown } | null)?.left;
  return (Array.isArray(left) ? left : []).filter((one): one is SignInLeft => typeof one?.profile === "string"
    && typeof one.user === "string" && typeof one.origin === "string");
}

const word = (value: unknown) => (typeof value === "string" ? value : "");

/**
 * The tabs of the last time, the one shown then opening first; home where
 * nothing was kept, or it can't be read, or the start screen was shown — one
 * kept as a tab before there was home is none any more. `awake` are those
 * whose pages are there already, the row alone having loaded again.
 */
export function restoreTabs(kept: unknown, awake: ReadonlySet<string> = new Set()): WindowTabs {
  const said = kept as Partial<KeptTabs> | null;
  const all = Array.isArray(said?.tabs) ? said.tabs.filter(isKeptTab) : [], list = all.filter((tab) => tab.address !== START_PLACE);
  if (!list.length) return startTabs();
  const shown = typeof said?.shown === "number" ? all[said.shown] : list[0];
  const ids = new Set<string>();
  const tabs = [...list.filter((tab) => tab.pinned), ...list.filter((tab) => !tab.pinned)]
    .map((tab, index): WindowTab & { was: KeptTab } => {
      const id = tab.id && !ids.has(tab.id) ? tab.id : `kept-${index}`;
      ids.add(id);
      return {
        address: tab.address, profile: word(tab.profile), user: word(tab.user), name: tab.name, icon: tab.icon, pinned: tab.pinned, was: tab, id,
        resting: tab !== shown && !awake.has(id), state: NO_TAB_STATE, ground: "", leftAt: 0, seen: seenOf(tab.seen),
      };
    });
  return {
    tabs: tabs.map(({ was: _was, ...tab }) => tab),
    shown: tabs.find((tab) => tab.was === shown)?.id ?? HOME,
    before: [],
    closed: [],
  };
}
