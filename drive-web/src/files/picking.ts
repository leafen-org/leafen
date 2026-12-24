// What is picked in a list, as every list of the drive picks: a click picks
// one, ⌘ adds or takes away one, ⇧ adds those up to it; what leaves the list
// is no longer picked, and isn't as it comes back. The details pane and the
// path at the foot follow what is picked.
import { useCallback, useEffect, useMemo, useState, type MouseEvent } from "react";
import type { DriveFile } from "../api";
import { useDrive } from "../state";

// What the person just made here (a new folder) is picked once a list shows
// it: its row selected and holding the keyboard. It is the list's of the place
// it was made in or gone to, and of no other: left without it, it is let go.
let madeNext: { id: string; where: string } | null = null;
let block: ScrollLogicalPosition = "nearest";
/** The places' lists on the screen: one that already shows the item picks it as it is asked to. */
const shownLists = new Set<() => void>();
/** `where`: the folder's ID, or the place's name, whose list shows it; `center`: an item gone to where it is, shown in the list's middle. */
export const pickWhenListed = (id: string, where: string, at: ScrollLogicalPosition = "nearest") => {
  madeNext = { id, where };
  block = at;
  for (const look of shownLists) look();
};
/** The item still to be picked in the list of a place, so that the list goes on to the page it is on. */
export const stillToPick = (where: string) => (madeNext?.where === where ? madeNext.id : null);
/** A place's list left: its item to pick, if it never showed, is let go rather than looked for in another list. */
export const letGoOfPick = (where: string) => {
  if (madeNext?.where === where) madeNext = null;
};

/** The items from one to another, whichever comes first. */
function runOf(list: DriveFile[], from: string, to: string): string[] {
  const [a, b] = [from, to].map((id) => list.findIndex((file) => file.id === id));
  return a < 0 || b < 0 ? [to] : list.slice(Math.min(a, b), Math.max(a, b) + 1).map((file) => file.id);
}

/** What is picked as ⇧ takes the keyboard on from an item to another: the run begun at `anchor` ends there instead, and what was picked apart from it stays. */
export function stretched(list: DriveFile[], picked: DriveFile[], anchor: string | null, from: string, to: string): { picked: Set<string>; anchor: string } {
  const start = anchor !== null && list.some((file) => file.id === anchor) ? anchor : from;
  const next = new Set(picked.map((file) => file.id));
  for (const id of runOf(list, start, from)) next.delete(id);
  for (const id of runOf(list, start, to)) next.add(id);
  return { picked: next, anchor: start };
}

/** What is picked in a list; `where`, the place it lists, for the item to pick that is that place's alone. */
export function usePicking(files: DriveFile[] | null, where?: string) {
  const { setFocused, setPicked } = useDrive();
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [anchor, setAnchor] = useState<string | null>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  // In the order they were picked; a share window puts them in its own (sharing.ts inShareOrder).
  const picked = useMemo(() => {
    const byId = new Map((files ?? []).map((file) => [file.id, file]));
    return [...selected].flatMap((id) => byId.get(id) ?? []);
  }, [files, selected]);
  useEffect(() => (setFocused(picked.length === 1 ? picked[0] : null), setPicked(picked)), [picked, setFocused, setPicked]);
  useEffect(() => () => (setFocused(null), setPicked([])), [setFocused, setPicked]);
  useEffect(() => {
    if (!files) return;
    const listed = new Set(files.map((file) => file.id));
    setSelected((now) => ([...now].every((id) => listed.has(id)) ? now : new Set([...now].filter((id) => listed.has(id)))));
  }, [files]);
  const clear = useCallback(() => setSelected(new Set()), []);
  /** Let go with the pointer, off the items: none is marked as the keyboard's either. */
  const letGo = useCallback(() => (clear(), setCursor(null)), [clear]);
  const [sought, setSought] = useState(0);
  useEffect(() => {
    if (where === undefined) return;
    const look = () => setSought((times) => times + 1);
    shownLists.add(look);
    return () => void shownLists.delete(look);
  }, [where]);
  const select = useCallback(
    (file: DriveFile, event: MouseEvent) => {
      const list = files ?? [];
      if (event.shiftKey && selected.size && anchor) {
        // Added to what is picked, from the item last gone to; one picked already is let go alone.
        const next = new Set(selected);
        if (next.has(file.id)) next.delete(file.id);
        else for (const id of runOf(list, cursor ?? anchor, file.id)) next.add(id);
        setSelected(next);
      } else if (event.metaKey || event.ctrlKey) {
        const next = new Set(selected);
        if (next.has(file.id)) next.delete(file.id);
        else next.add(file.id);
        setSelected(next);
      } else setSelected(new Set([file.id]));
      setAnchor(file.id);
      setCursor(file.id);
    },
    [files, anchor, cursor, selected],
  );
  useEffect(() => {
    const id = madeNext && (where === undefined || madeNext.where === where) ? madeNext.id : null;
    if (!id || !(files ?? []).some((file) => file.id === id)) return;
    madeNext = null;
    setSelected(new Set([id]));
    setAnchor(id);
    setCursor(id);
    requestAnimationFrame(() => {
      const row = document.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`);
      row?.focus({ preventScroll: true });
      row?.scrollIntoView({ block });
    });
  }, [files, where, sought]);
  return { selected, setSelected, clear, letGo, picked, select, anchor, setAnchor, cursor, setCursor, sought };
}
