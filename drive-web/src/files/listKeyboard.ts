// Where the keyboard is in a list, whatever the list does under it: its rows
// drawn anew, the item it is on gone from it, another list in its place. It
// stays in the list — on the same item, on the one after the item gone, or on
// the first of a list gone to — and never falls out to the page's top.
import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import type { DriveFile } from "../api";
import { heldByNone } from "../shell/keyboardPlace";
import { useListCommands } from "../shell/keys";

/** The item the keyboard is on, or was last; `here` till another part of the page has it. A list gone to has it from the one left. */
let on: { id: string; here: boolean } | null = null;
/** Whether the person last pressed a key, not the pointer: only then is an item marked as the one the keyboard is on. */
let byKey = false;

/** The item an arrow starts at where none is picked nor marked: the one after what went, the first of a list gone to. */
export const standing = (): string | null => on?.id ?? null;

/** The list about to come takes the keyboard on its first item, from wherever it is now. */
export function comeToNext(): void {
  on = { id: "", here: true };
}

/** Whether a key pressed on a part of the page is the list's: on its items, its heads, or the empty part under them. */
export function inList(area: HTMLElement | null, part: EventTarget | null): boolean {
  return part !== null && (part === area || (part instanceof Element && area?.contains(part) === true && part.closest("[role=grid], .sort-row") !== null));
}

export const rowOf = (area: HTMLElement | null, id: string): HTMLElement | null => area?.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`) ?? null;

/** Takes the keyboard to an item, so a screen reader reads it; to one of a long list not drawn yet as the next frame draws it (drawnRows.ts). */
export function reach(area: HTMLElement | null, id: string, again = true): void {
  const row = rowOf(area, id);
  if (!row && again) return void window.requestAnimationFrame(() => reach(area, id, false));
  row?.focus({ preventScroll: true });
  row?.scrollIntoView({ block: "nearest" });
}

/** The item to stand on once one is gone: the next of those that were after it, else the one before it; none in another list. */
function besideGone(id: string, before: DriveFile[], files: DriveFile[]): string | undefined {
  const at = before.findIndex((file) => file.id === id);
  if (at < 0) return undefined;
  const left = new Set(files.map((file) => file.id));
  return (before.slice(at + 1).find((file) => left.has(file.id)) ?? before.slice(0, at).reverse().find((file) => left.has(file.id)))?.id;
}

export function useListKeyboard({ files, area, layout, picked, setCursor }: {
  files: DriveFile[] | null; area: RefObject<HTMLDivElement | null>; layout: "list" | "grid"; picked: DriveFile[]; setCursor: (id: string | null) => void;
}): void {
  const was = useRef(files);
  useEffect(() => {
    // The bar over what is picked goes with it, so it counts as on the list.
    const follow = (event: FocusEvent) => {
      const part = event.target instanceof Element && area.current?.contains(event.target) ? event.target.closest<HTMLElement>("[data-id], .selection-bar") : null;
      const id = part && (part.dataset.id ?? on?.id);
      if (id) on = { id, here: true };
      else if (on) on = { ...on, here: false };
    };
    const key = () => void (byKey = true);
    const press = () => void (byKey = false);
    document.addEventListener("focusin", follow);
    window.addEventListener("keydown", key, true);
    window.addEventListener("pointerdown", press, true);
    return () => {
      document.removeEventListener("focusin", follow);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("pointerdown", press, true);
    };
  }, [area]);
  /** With the pointer the list has the keyboard, no item of it marked: an arrow starts at the one stood on. */
  const stand = (id: string) => {
    if (byKey) return setCursor(id), reach(area.current, id);
    setCursor(null);
    area.current?.focus({ preventScroll: true });
    on = { id, here: true };
  };
  // As the list is drawn, before it is seen: what had the keyboard is gone from the page, and nothing else took it.
  const some = picked.length > 0;
  useLayoutEffect(() => {
    if (!files) return;
    const before = was.current ?? [];
    was.current = files;
    if (!on) return;
    const { id: held, here } = on;
    const id = files.some((file) => file.id === held) ? held : besideGone(held, before, files) ?? (here ? files[0]?.id : undefined);
    const lost = here && heldByNone();
    on = id ? { id, here } : null;
    // One gone isn't marked as it comes back.
    if (id !== held) setCursor(null);
    if (!lost) return;
    if (id) stand(id);
    else area.current?.focus({ preventScroll: true });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [files, layout, some]);
  // What took the keyboard from the list gives it back (shell/keyboardPlace.ts).
  useListCommands((command) => {
    if (command !== "back") return;
    const id = [on?.id, picked[0]?.id].find((id) => id !== undefined && files?.some((file) => file.id === id));
    if (id) stand(id);
  });
}
