// The one way a screen reads a list: a page at a time to its end, saying
// while it reads and why it couldn't, with trying again — a failed read is
// never an empty list, and what was read stays when a later page fails. An
// answer to something no longer asked (the filter changed, the place left)
// is let go.
import { useCallback, useEffect, useRef, useState } from "react";

/** What reading a page answered: its items and where the next one starts
 * ("" after the last), or why it couldn't. */
export type Page<T> = { items: T[]; next: string; total?: number; more?: boolean } | { why: string };

export type Read<T> = {
  items: T[];
  // Whether a first answer has come: until then nothing is said of the list.
  known: boolean;
  reading: boolean;
  why: string;
  // Whether a page is left to read, and reading it (as the list's end shows).
  left: boolean;
  next: () => void;
  // Reading again after a failure, and reading what is shown anew (the live
  // line said it changed), the list staying meanwhile.
  again: () => void;
  reload: () => void;
  // Every item to the end, for what is done to all of them ("모두 선택"); null
  // when a page couldn't be read — never some of them as all.
  whole: () => Promise<T[] | null>;
  put: (how: (now: T[]) => T[]) => void;
  // How many there are in all, when the answer says; more: at least that many.
  total: number;
  more: boolean;
};

type Kept<T> = { items: T[]; known: boolean; reading: boolean; why: string; next: string; total: number; more: boolean };
const none = { items: [], known: false, reading: false, why: "", next: "", total: 0, more: false };

// How long changes the live line tells of gather before the list is read
// again, once for all of them.
const GATHER = 500;

// keyOf is what tells an item from another: its id, else its key or time.
function keyOf(item: unknown): string {
  const one = item as { id?: unknown; key?: unknown; ts?: unknown; channel?: unknown };
  const key = one.id ?? one.key ?? (one.ts !== undefined ? `${String(one.channel ?? "")}/${String(one.ts)}` : undefined);
  return key === undefined ? JSON.stringify(item) : String(key);
}

/** The list read anew at its start: the first page in place of what it
 * covers, what was read past it kept, so a change reads a page, not every
 * page read so far. */
export function joined<T>(old: T[], first: T[], key: (item: T) => string = keyOf): T[] {
  const fresh = new Set(first.map(key));
  let covered = -1;
  old.forEach((item, at) => {
    if (fresh.has(key(item))) covered = at;
  });
  if (covered < 0) return first;
  return [...first, ...old.slice(covered + 1).filter((item) => !fresh.has(key(item)))];
}

/** Reads a list by what is asked (key, "" for nothing yet). One read to its
 * end (every, as useEvery's) is read anew to its end too when it changes:
 * reading only its first page again would leave what is past it as it was. */
export function useRead<T>(key: string, read: (cursor: string) => Promise<Page<T>>, every = false): Read<T> {
  const [now, setNow] = useState<Kept<T>>(none);
  const state = useRef(now);
  state.current = now;
  const asked = useRef({ key: "", turn: 0 });
  const readRef = useRef(read);
  readRef.current = read;

  const page = useCallback(async (cursor: string) => {
    const turn = ++asked.current.turn;
    setNow((old) => ({ ...old, reading: true, why: "" }));
    const got = await readRef.current(cursor);
    if (turn !== asked.current.turn) return;
    if ("why" in got) return setNow((old) => ({ ...old, reading: false, why: got.why || "network" }));
    setNow((old) => {
      // A page past the first adds what isn't there yet: what moved onto it
      // since is shown once.
      const had = new Set(old.items.map(keyOf));
      return {
        items: cursor ? [...old.items, ...got.items.filter((item) => !had.has(keyOf(item)))] : got.items,
        known: true,
        reading: false,
        why: "",
        next: got.next,
        total: got.total ?? old.total,
        more: got.more ?? false,
      };
    });
  }, []);
  // What is shown read anew: its first page, joined to what was read past
  // it — or every page (whole), put in at once; answers what is there then.
  const reload = useCallback(async (whole = false): Promise<T[] | null> => {
    if (!state.current.known && !whole) {
      void page("");
      return [];
    }
    const turn = ++asked.current.turn;
    if (!whole) {
      const got = await readRef.current("");
      if (turn !== asked.current.turn) return [];
      if ("why" in got) {
        setNow((old) => ({ ...old, reading: false }));
        return state.current.items;
      }
      const old = state.current;
      const items = old.items.length > got.items.length ? joined(old.items, got.items) : got.items;
      const next = items.length > got.items.length ? old.next : got.next;
      setNow({ items, known: true, reading: false, why: "", next, total: got.total ?? old.total, more: got.more ?? false });
      return items;
    }
    // Reading meanwhile, so the list's end doesn't read on a page of the
    // list being replaced.
    setNow((old) => ({ ...old, reading: true }));
    const items: T[] = [];
    let cursor = "";
    for (;;) {
      const got = await readRef.current(cursor);
      if (turn !== asked.current.turn) return null;
      // A failure leaves what is shown, and says so: what was read is not all.
      if ("why" in got) {
        setNow((old) => ({ ...old, reading: false, why: got.why || "network" }));
        return null;
      }
      items.push(...got.items);
      cursor = got.next;
      if (!cursor) {
        setNow({ items, known: true, reading: false, why: "", next: cursor, total: got.total ?? 0, more: got.more ?? false });
        return items;
      }
    }
  }, [page]);

  useEffect(() => {
    asked.current = { key, turn: asked.current.turn + 1 };
    setNow(none);
    if (key) void page("");
  }, [key, page]);
  // Changes told one after another are read once they stop for a moment.
  const gathering = useRef(0);
  useEffect(() => () => window.clearTimeout(gathering.current), []);
  const soon = useCallback(() => {
    if (gathering.current) return;
    gathering.current = window.setTimeout(() => {
      gathering.current = 0;
      void reload(every);
    }, GATHER);
  }, [reload, every]);

  return {
    items: now.items,
    known: now.known,
    reading: now.reading,
    why: now.why,
    left: now.next !== "",
    next: () => {
      const { next, reading, why } = state.current;
      if (next && !reading && !why) void page(next);
    },
    again: () => void page(state.current.known ? state.current.next : ""),
    reload: soon,
    whole: () => reload(true),
    put: (how) => setNow((old) => ({ ...old, items: how(old.items) })),
    total: now.total,
    more: now.more,
  };
}
