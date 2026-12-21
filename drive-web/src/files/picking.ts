// What is picked in a list, as every list of the drive picks: a click picks
// one, ⌘ adds or takes away one, ⇧ picks up to it; the details pane and the
// path at the foot follow what is picked.
import { useCallback, useEffect, useMemo, useState, type MouseEvent } from "react";
import type { DriveFile } from "../api";
import { useDrive } from "../state";

// What the person just made here (a new folder) is picked once a list shows
// it, as the original picks it: its row selected and holding the keyboard.
// It is the list's of the place it was made in or gone to, and of no other:
// left without it, it is let go.
let madeNext: { id: string; where: string } | null = null;
let block: ScrollLogicalPosition = "nearest";
/** `where`: the folder's ID, or the place's name, whose list shows it; `center`: an item gone to where it is, shown in the list's middle. */
export const pickWhenListed = (id: string, where: string, at: ScrollLogicalPosition = "nearest") => {
  madeNext = { id, where };
  block = at;
};
/** The item still to be picked in the list of a place, so that the list goes on to the page it is on. */
export const stillToPick = (where: string) => (madeNext?.where === where ? madeNext.id : null);
/** A place's list left: its item to pick, if it never showed, is let go rather than looked for in another list. */
export const letGoOfPick = (where: string) => {
  if (madeNext?.where === where) madeNext = null;
};

/** What is picked in a list; `where`, the place it lists, for the item to pick that is that place's alone. */
export function usePicking(files: DriveFile[] | null, where?: string) {
  const { setFocused, setPicked } = useDrive();
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [anchor, setAnchor] = useState<string | null>(null);
  const [cursor, setCursor] = useState<string | null>(null);
  // In the order they were picked, as the original keeps them: its share window lists the last picked first.
  const picked = useMemo(() => {
    const byId = new Map((files ?? []).map((file) => [file.id, file]));
    return [...selected].flatMap((id) => byId.get(id) ?? []);
  }, [files, selected]);
  useEffect(() => (setFocused(picked.length === 1 ? picked[0] : null), setPicked(picked)), [picked, setFocused, setPicked]);
  useEffect(() => () => (setFocused(null), setPicked([])), [setFocused, setPicked]);
  const clear = useCallback(() => setSelected(new Set()), []);
  const select = useCallback(
    (file: DriveFile, event: MouseEvent) => {
      const list = files ?? [];
      if (event.shiftKey && anchor) {
        const from = list.findIndex((item) => item.id === anchor);
        const to = list.findIndex((item) => item.id === file.id);
        const [start, end] = from < to ? [from, to] : [to, from];
        setSelected(new Set(list.slice(start, end + 1).map((item) => item.id)));
        return;
      }
      if (event.metaKey || event.ctrlKey) {
        const next = new Set(selected);
        if (next.has(file.id)) next.delete(file.id);
        else next.add(file.id);
        setSelected(next);
      } else setSelected(new Set([file.id]));
      setAnchor(file.id);
      setCursor(file.id);
    },
    [files, anchor, selected],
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
  }, [files, where]);
  return { selected, setSelected, clear, picked, select, anchor, setAnchor, cursor, setCursor };
}
