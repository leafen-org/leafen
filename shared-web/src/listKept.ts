// What the lists of a screen keep beside what they show (listPages.tsx): the
// lists last read, by their keys, so one gone back to shows at once; and the
// edits the screens make to them before the server says so, shown in every
// list at once and laid on each list read until the server has them — and on
// one being read as they were made, whose answer may be from before them.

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
  /**
   * Begins a read of a list: `made` lays on what was read the edits held as it began and those shown since, in turn —
   * the server may have answered it before it had them, however long since it has —, and `end` ends the read.
   */
  reading: () => { made: (items: T[], key: string, more: boolean) => T[]; end: () => void };
  /** Hears each edit shown; answers how to stop. */
  listen: (listener: (edit: ListEdit<T>) => void) => () => void;
};

/** Items no longer in any list, by their IDs. */
export function gone<T extends { id: string }>(ids: string[]): ListEdit<T> {
  const away = new Set(ids);
  return (items) => (items.some((item) => away.has(item.id)) ? items.filter((item) => !away.has(item.id)) : undefined);
}

/** An item put where an order puts it among items in it: first without one. */
export function placed<T>(items: T[], item: T, compare: ((one: T, other: T) => number) | undefined): T[] {
  const at = compare ? items.findIndex((one) => compare(item, one) < 0) : 0;
  return at < 0 ? [...items, item] : [...items.slice(0, at), item, ...items.slice(at)];
}

/**
 * Items back where they stand now in the lists `each` visits, once an edit that takes them out is undone or refused: an
 * edit made before it. Each comes after the one it follows, or as far down as it was where that is gone; `out` says of
 * a list that it no longer holds one.
 */
export function backAsListed<T extends { id: string }>(items: T[], each: KeptLists<T>["each"], out?: (key: string, item: T) => boolean): ListEdit<T> {
  const going = new Set(items.map((item) => item.id));
  const places = new Map<string, { item: T; at: number; after?: string }[]>();
  each((key, { items: listed }) => {
    const here = listed.flatMap((item, at) => (going.has(item.id) ? [{ item, at, after: listed[at - 1]?.id }] : []));
    if (here.length) places.set(key, here);
  });
  return (listed, key) => {
    const away = (places.get(key) ?? []).filter(({ item }) => !out?.(key, item) && !listed.some((one) => one.id === item.id));
    if (!away.length) return undefined;
    const back = [...listed];
    for (const { item, at, after } of away) {
      const before = back.findIndex((one) => one.id === after);
      back.splice(before < 0 ? at : before + 1, 0, item);
    }
    return back;
  };
}

/** The edits of the lists `keep` keeps. */
export function listEdits<T>(keep?: KeptLists<T>): ListEdits<T> {
  const listeners = new Set<(edit: ListEdit<T>) => void>();
  const holding = new Set<ListEdit<T>>();
  // Of each read under way, the edits it may have been answered before.
  const reads = new Set<ListEdit<T>[]>();
  const show = (edit: ListEdit<T>) => {
    for (const read of reads) read.push(edit);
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
    reading: () => {
      const since = [...holding];
      reads.add(since);
      return {
        made: (items, key, more) => since.reduce((laid, edit) => edit(laid, key, more) ?? laid, items),
        end: () => void reads.delete(since),
      };
    },
    listen: (listener) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}
