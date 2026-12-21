// What the drive shows beside its items — shared drives, workspaces — and
// what is done to them: it shows wherever each is shown at once, then the
// server is asked; what it answered shows in its place, and what it refused
// goes back as it was, as what is done to items does (files/doing.ts).
import { keptLists, listEdits, type KeptLists, type ListEdit, type ListEdits } from "@leafen/shared-web/listPages";

export type Things<T extends { id: string }> = {
  /** Their lists by their keys, as each was last shown. */
  kept: KeptLists<T>;
  edits: ListEdits<T>;
  /** Shows what a change makes of one, asks the server for it, then shows its answer, where it gives one. Throws what refused it, shown as it was. */
  change: (thing: T, now: Partial<T>, ask: () => Promise<Partial<T> | void>) => Promise<void>;
  /** One the server deleted leaves every list. */
  gone: (id: string) => void;
};

/** An edit of the one of an ID: its facts changed, or, with none, out of its lists. */
const edit = <T extends { id: string }>(id: string, facts: Partial<T> | null): ListEdit<T> => (items) =>
  !items.some((item) => item.id === id) ? undefined : facts ? items.map((item) => (item.id === id ? { ...item, ...facts } : item)) : items.filter((item) => item.id !== id);

export function shownThings<T extends { id: string }>(): Things<T> {
  const kept = keptLists<T>();
  const edits = listEdits<T>(kept);
  return {
    kept, edits,
    async change(thing, now, ask) {
      const release = edits.hold(edit(thing.id, now));
      try {
        const answer = await ask();
        if (answer) edits.show(edit(thing.id, answer));
      } catch (error) {
        edits.show(edit(thing.id, Object.fromEntries(Object.keys(now).map((key) => [key, thing[key as keyof T]])) as Partial<T>));
        throw error;
      } finally {
        release();
      }
    },
    gone: (id) => edits.show(edit<T>(id, null)),
  };
}

/** The one thing a screen shows, as an edit leaves it; null once it is gone. */
export const editedThing = <T extends { id: string }>(thing: T, made: ListEdit<T>): T | null => {
  const left = made([thing], "", false);
  return left ? (left[0] ?? null) : thing;
};
