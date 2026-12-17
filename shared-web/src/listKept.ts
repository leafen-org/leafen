// What the lists of a screen keep beside what they show (listPages.tsx): the
// lists last read, by their keys, so one gone back to shows at once; and the
// edits the screens make to them before the server says so, shown in every
// list at once and laid on each list read until the server has them.

/** A list as it was last shown. */
export type Kept<T> = { items: T[]; next?: string; cut?: boolean };

export type KeptLists<T> = {
  get: (key: string) => Kept<T> | undefined;
  set: (key: string, kept: Kept<T>) => void;
  /** Each list kept, by its key. */
  each: (visit: (key: string, kept: Kept<T>) => void) => void;
  /** Forgets them all: the person's view of the lists changed past what edits say. */
  clear: () => void;
};

/** Lists by their keys, the latest `most` of them. */
export function keptLists<T>(most = 24): KeptLists<T> {
  const lists = new Map<string, Kept<T>>();
  return {
    get: (key) => lists.get(key),
    set: (key, kept) => {
      lists.delete(key);
      lists.set(key, kept);
      for (const old of lists.keys()) {
        if (lists.size <= most) break;
        lists.delete(old);
      }
    },
    // Over those kept as it starts: a list set again while it goes is visited once.
    each: (visit) => [...lists].forEach(([key, kept]) => visit(key, kept)),
    clear: () => lists.clear(),
  };
}

/** An edit of a list: its items as they are to show, or undefined where it changes nothing. `more`: the list has pages not read. */
export type ListEdit<T> = (items: T[], key: string, more: boolean) => T[] | undefined;

export type ListEdits<T> = {
  /** Shows an edit in every list at once, those kept too. */
  show: (edit: ListEdit<T>) => void;
  /** Shows an edit, and lays it on every list read until `release` — the server has it, or refused it. */
  hold: (edit: ListEdit<T>) => () => void;
  /** The edits held, for a list read. */
  held: () => ListEdit<T>[];
  /** Hears each edit shown; answers how to stop. */
  listen: (listener: (edit: ListEdit<T>) => void) => () => void;
};

/** The edits of the lists `keep` keeps. */
export function listEdits<T>(keep?: KeptLists<T>): ListEdits<T> {
  const listeners = new Set<(edit: ListEdit<T>) => void>();
  const holding = new Set<ListEdit<T>>();
  const show = (edit: ListEdit<T>) => {
    keep?.each((key, kept) => {
      const items = edit(kept.items, key, !!kept.next);
      if (items) keep.set(key, { ...kept, items });
    });
    for (const listener of listeners) listener(edit);
  };
  return {
    show,
    hold: (edit) => {
      holding.add(edit);
      show(edit);
      return () => void holding.delete(edit);
    },
    held: () => [...holding],
    listen: (listener) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}
