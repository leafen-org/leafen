// What is picked in a list, as every list of the drive picks: a click picks
// one, ⌘ adds or takes away one, ⇧ picks up to it; the details pane and the
// path at the foot follow what is picked.
import { useCallback, useEffect, useMemo, useState, type MouseEvent } from "react";
import type { DriveFile } from "../api";
import { useDrive } from "../state";

// What the person just made here (a new folder) is picked once a list shows
// it, as the original picks it: its row selected and holding the keyboard.
let madeNext: string | null = null;
let block: ScrollLogicalPosition = "nearest";
/** `center`: an item gone to where it is, shown in the list's middle. */
export const pickWhenListed = (id: string, at: ScrollLogicalPosition = "nearest") => {
  madeNext = id;
  block = at;
};
/** The item still to be picked, so that a list goes on to the page it is on. */
export const stillToPick = () => madeNext;

export function usePicking(files: DriveFile[] | null) {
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
    const id = madeNext;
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
  }, [files]);
  return { selected, setSelected, clear, picked, select, anchor, setAnchor, cursor, setCursor };
}
