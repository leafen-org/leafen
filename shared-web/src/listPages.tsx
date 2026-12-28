// The one way the screens of every app on the server read a long list: as
// far as it is looked at — its first page at once, the next when the end of
// those shown comes near —, never the whole of it to show its top. A list
// gone back to shows at once as it was last read, and one ordered anew as the
// list before it said, while the server is asked (keptLists, guess); what the
// screens did to it shows before the server says it (listEdits).
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { KeptLists, ListEdits } from "./listKept";
export { backAsListed, gone, keptLists, listEdits, placed, type Kept, type KeptLists, type ListEdit, type ListEdits } from "./listKept";

/** A page of a list. `cut`: the search found more than it lists, or hasn't read the last changes yet. */
export type Page<T> = { items: T[]; next?: string; cut?: boolean };

export type Pages<T> = {
  /** What was read so far, null before the first page. */
  items: T[] | null;
  /** Reads the next page, undefined when there is none or it is being read. */
  more?: () => void;
  /** Reads to the end and gives all of it, for what is done to everything in the list. */
  all: () => Promise<T[]>;
  /** Whether a page said it isn't all there is. */
  cut: boolean;
};

/** The list a screen leaves for another of its keys: what it had read, and whether that was all of it. */
export type Left<T> = { key: string; items: T[]; whole: boolean };

export type PagesWith<T> = {
  /** Lists by their keys, shared by the screens that show them: one gone back to shows at once. */
  keep?: KeptLists<T>;
  /** What the screens did that the lists show before the server says it. */
  edits?: ListEdits<T>;
  /** What a key never read shows while it is: the list before it ordered anew, say; undefined for nothing. */
  guess?: (key: string, left: Left<T> | null) => T[] | undefined;
};

type Shown<T> = { key: string; items: T[] | null; next?: string; cut?: boolean };

/**
 * The pages `read` gives. A change of `key` starts a new list — shown at once
 * as `given` keeps or guesses it, else empty —; a change of `tick` —
 * something in it changed — reads it again as far as it was shown, what is
 * shown staying until then.
 */
export function usePages<T>(read: (token?: string) => Promise<Page<T>>, key: string, tick: unknown, fail: (error: unknown) => void,
  given: PagesWith<T> = {}): Pages<T> {
  const { keep, edits } = given;
  const [state, setState] = useState<Shown<T>>(() => ({ key, ...(keep?.get(key) ?? { items: given.guess?.(key, null) ?? null }) }));
  const [reading, setReading] = useState(false);
  const turn = useRef(0);
  const reader = useRef(read);
  reader.current = read;
  // A new key shows what is kept or guessed for it in the same frame, never a frame of nothing.
  if (state.key !== key) {
    const left = state.items ? { key: state.key, items: state.items, whole: !state.next } : null;
    const start: Shown<T> = { key, ...(keep?.get(key) ?? { items: given.guess?.(key, left) ?? null }) };
    setState(start);
  }
  const shown = useRef(state);
  shown.current = state;
  // Kept as it is shown, for the next time the key is.
  const show = useCallback((next: Shown<T>) => {
    shown.current = next;
    setState(next);
    if (keep && next.items) keep.set(next.key, { items: next.items, next: next.next, cut: next.cut });
  }, [keep]);
  useEffect(() => {
    const mine = ++turn.current;
    const now = shown.current;
    const again = now.key === key ? (now.items?.length ?? 0) : 0;
    setReading(true);
    void (async () => {
      let items: T[] = [];
      let next: string | undefined;
      let cut = false;
      const since = edits?.reading();
      try {
        do {
          const page = await reader.current(next);
          if (turn.current !== mine) return;
          items.push(...page.items);
          next = page.next;
          cut ||= !!page.cut;
          // A page may come short, or empty, with more after it.
        } while (next && (items.length < again || items.length === 0));
        // What the screens did that the server may not have had as it answered.
        show({ key, items: since?.made(items, key, !!next) ?? items, next, cut });
      } catch (error) {
        if (turn.current !== mine) return;
        fail(error);
        setState((now) => ({ ...now, items: now.items ?? [] }));
      } finally {
        since?.end();
      }
      setReading(false);
    })();
  }, [key, tick, fail, keep, edits, show]);
  useEffect(() => () => void turn.current++, []);
  // What the screens did shows in the list at once.
  useEffect(() => edits?.listen((edit) => {
    const now = shown.current;
    const items = now.items && edit(now.items, now.key, !!now.next);
    if (items) show({ ...now, items });
  }), [edits, show]);
  const { next } = state;
  // From where the list stands: the next page, or every page to the end.
  const go = useCallback(async (toEnd: boolean): Promise<T[]> => {
    const mine = ++turn.current;
    const { key } = shown.current;
    let items = shown.current.items ?? [];
    let at = next;
    setReading(true);
    const since = edits?.reading();
    try {
      do {
        const page = await reader.current(at);
        const now = shown.current;
        if (turn.current !== mine || now.key !== key) return items;
        at = page.next;
        // After those shown by now, which the screens may have changed as it was read.
        items = [...(now.items ?? []), ...page.items];
        items = since?.made(items, key, !!at) ?? items;
        show({ ...now, items, next: at, cut: now.cut || page.cut });
      } while (toEnd && at);
    } catch (error) {
      if (turn.current === mine) (fail(error), setState((now) => ({ ...now, next: undefined })));
    } finally {
      since?.end();
    }
    if (turn.current === mine) setReading(false);
    return items;
  }, [next, fail, show, edits]);
  const mine = state.key === key;
  const more = useCallback(() => void go(false), [go]);
  const all = useCallback(() => (next ? go(true) : Promise.resolve(shown.current.items ?? [])), [next, go]);
  return { items: mine ? state.items : null, more: next && !reading && mine ? more : undefined, all, cut: mine && !!state.cut };
}

/**
 * The end of a list: as it comes near the screen, the next page is read. The
 * last, of a list that isn't all there is, shows `cutNote` — the app's words
 * for it.
 */
export function ListEnd({ more, cut = false, cutNote }: { more?: () => void; cut?: boolean; cutNote?: ReactNode }) {
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!more || !end.current) return;
    const near = new IntersectionObserver((seen) => seen.some((entry) => entry.isIntersecting) && more(), { rootMargin: "800px" });
    near.observe(end.current);
    return () => near.disconnect();
  }, [more]);
  return (
    <>
      <div ref={end} aria-hidden />
      {cut && !more && cutNote}
    </>
  );
}
