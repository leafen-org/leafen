import { useEffect, useRef } from "react";
import type { Key, ListState } from "react-stately";

/**
 * The row the arrows (or the pointer) lit keeps its place as a picker's rows
 * change, `group` naming each row's group: the same row of that group, its
 * last where the group is now shorter, where it then stays — typed words
 * and their erasing move the light by place, not by row (the import place
 * list's second page lit, then a search's second page; a lit fifth page
 * with one page found, that one, and the first page once the search is
 * cleared). A group whose rows are still
 * being read (named in `reading`) shortens nothing for good; one drawn from
 * what the picker already holds is read as soon as it shows, so words erased
 * before another group's answer comes in still find the place it took. With
 * its group gone, no row is lit until it comes back or the person moves.
 * Call what it returns as the person moves the highlight.
 */
export function useKeptRowPlace<T>(state: ListState<T>, group: ((key: Key) => string) | undefined, reading: readonly string[]) {
  const place = useRef<{ group: string; at: number } | null>(null);
  const moved = useRef(false);
  const shownRows = useRef("");
  const focused = state.selectionManager.focusedKey;
  // The rows by their keys: the collection can be made again with the same rows.
  const rows = group ? [...state.collection.getKeys()].join("\n") : "";
  // The groups still being read, by their names: the caller's list can be made again with the same groups.
  const unread = reading.join("\n");
  useEffect(() => {
    if (!group) return;
    const keys = rows.split("\n");
    const rowsOf = (name: string) => keys.filter((key) => group(key) === name);
    // A change of rows is no move of the person's, though the list may move the light with them.
    const sameRows = shownRows.current === rows;
    shownRows.current = rows;
    if (moved.current && sameRows) {
      moved.current = false;
      if (focused != null && state.collection.getItem(focused)) {
        const name = group(focused);
        place.current = { group: name, at: rowsOf(name).indexOf(String(focused)) };
      }
      return;
    }
    moved.current = false;
    const kept = place.current;
    const shown = kept ? rowsOf(kept.group) : [];
    if (!kept || !shown.length) return;
    const at = Math.min(kept.at, shown.length - 1);
    if (!unread.split("\n").includes(kept.group)) kept.at = at;
    if (focused !== shown[at]) {
      state.selectionManager.setFocused(true);
      state.selectionManager.setFocusedKey(shown[at]);
    }
  }, [group, rows, focused, unread]);
  return () => { moved.current = true; };
}
