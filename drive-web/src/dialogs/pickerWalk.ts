// Where one stands in the folder picker and how one came there: a tab, a place
// or a folder walked into with the way down to it, or a search. The way back
// goes to what was shown before, whichever way one came: up to a folder, by
// its line among the suggestions, out of a search, or by the place the items
// are in now.
import { useState } from "react";
import type { DriveFile } from "../api";
import { wayTo } from "../files/wayTo";
import type { Place } from "./pickerPlaces";

export type Tab = "suggested" | "starred" | "all";

/** Where a search begun inside a place or a folder looks: its name, and what keeps the search there. */
export type Scope = { name: string; term?: string; drives?: boolean; none?: boolean };
export type Finding = { words: string; /** Begun inside a place or a folder, it looks there until told to look everywhere. */ scope: Scope | null; everywhere: boolean };

/** `place` is the one of "All locations" walked into, `trail` the folders from there down. */
export type Stand = { tab: Tab; place: Place | null; trail: DriveFile[]; finding: Finding | null };

const PLACES = { mine: "my-drive", drives: "drives", shared: "shared", apps: null } as const;
const atTabs = (stand: Stand) => !stand.finding && !stand.place && !stand.trail.length;

/** `moved` is told as one goes anywhere. */
export function useWalk(root: string, moved: () => void) {
  const [{ stand, past }, setWalk] = useState<{ stand: Stand; past: Stand[] }>({ stand: { tab: "suggested", place: null, trail: [], finding: null }, past: [] });
  const goTo = (to: Partial<Stand>) => {
    moved();
    setWalk((now) => ({ stand: { ...now.stand, finding: null, ...to }, past: [...now.past, now.stand] }));
  };
  const back = () => {
    moved();
    setWalk((now) => (now.past.length ? { stand: now.past[now.past.length - 1], past: now.past.slice(0, -1) } : now));
  };
  const { place, trail } = stand;
  /** Opens a folder not reached by walking: shown at once, the way down to it once known. `facts` reads the folder where only its ID and name are given. */
  const openAt = (given: DriveFile, facts?: () => Promise<DriveFile>) => {
    if (given.id === root) return goTo({ tab: "all", place: "my-drive", trail: [] });
    const alone = [given];
    goTo({ place: null, trail: alone });
    void (async () => {
      const folder = (await facts?.()) ?? given;
      const { top, folders } = await wayTo(folder, root);
      const whole = (one: Stand): Stand => (one.trail === alone ? { ...one, place: PLACES[top], trail: [...folders, folder] } : one);
      setWalk((now) => ({ stand: whole(now.stand), past: now.past.map(whole) }));
      // Not read, the folder is still open, with no way over it.
    })().catch(() => undefined);
  };
  return {
    stand,
    /** What the way back leads to is the tabs, not another folder or a search. */
    toTabs: !past.length || atTabs(past[past.length - 1]),
    goTo, back, openAt,
    open: (folder: DriveFile) => (stand.finding || (!place && !trail.length) || folder.id === root ? openAt(folder) : goTo({ trail: [...trail, folder] })),
    /** One folder up: back, where that is where one came from. */
    up: () => {
      const before = past[past.length - 1];
      const from = before && !before.finding && before.place === place && before.trail.length === trail.length - 1 && before.trail.every((folder, at) => folder.id === trail[at].id);
      if (from) back();
      else goTo({ trail: trail.slice(0, -1) });
    },
    /** A tab chosen begins anew. */
    choose: (tab: Tab) => {
      moved();
      setWalk({ stand: { tab, place: null, trail: [], finding: null }, past: [] });
    },
    /** What is searched for, or where, as it changes in the search one is in. */
    find: (change: Partial<Finding>) => setWalk((now) => (now.stand.finding ? { ...now, stand: { ...now.stand, finding: { ...now.stand.finding, ...change } } } : now)),
  };
}
