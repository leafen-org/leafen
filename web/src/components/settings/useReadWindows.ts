import { useCallback, useEffect, useMemo, useRef, useState } from "react";

/** The items of one order and words read so far, with which read of the settings, and where the next window starts, null at the list's end. */
type Listed<Item> = { key: string; readAt: unknown; items: Item[]; next: string | null };

/** What a read brings: its items and where the ones after them start, null at the list's end. */
export type ReadWindow<Item> = { items: readonly Item[]; next: string | null };

/** A read that failed: another order or other words, the next window, or the list read again after a change. */
export type WindowsReadFailure = "search" | "more" | "again";

/**
 * A long list read a window at a time, as the settings list an
 * organization's members, a group's and a workspace's people. What opens
 * the settings carries the list's first window; when that is all of it
 * (`whole`) its owner orders and searches it in hand. When there is more,
 * another order or words (`key`) ask the server for the first window of
 * that list — the last one kept meanwhile (`pending`) — and the next window
 * is read as the list's end comes into view (`readMore`).
 *
 * When the settings were read again (`readAt`: a change here or elsewhere),
 * the list is read again as deep as it was, in one read rather than window
 * after window, kept shown meanwhile so it stays where the person was
 * (2026-12-13: 3,000 members down, a role just changed showed its old name
 * for some fourteen seconds and fifty reads). A change made here shows at
 * once, from what the server answered it (`change`).
 *
 * A read that fails is no answer: it is kept with its kind (`failure`) and a
 * way to read again (`retry`) — a search that failed is never "no one
 * found", a list that couldn't go on never its end, and one not read again
 * after a change is said to be old.
 */
export function useReadWindows<Item>({ key, first, firstKey, firstNext, readAt, typed, most, idOf, arrange, read }: {
  /** The order and words to list, as one name for them. */
  key: string;
  /** The window that came with the settings, the order it is in, and where the rest start: null when it is all of the list. */
  first: Item[];
  firstKey: string;
  firstNext: string | null;
  /** Another value each time the settings were read again. */
  readAt: unknown;
  /** The key holds words being typed: asked a moment after the last letter. */
  typed: boolean;
  /** How many items one read gives at most. */
  most: number;
  idOf(item: Item): string;
  /** The key's order and words made from items in hand: all of them, or those read so far where the server couldn't. */
  arrange(items: Item[]): Item[];
  /** Reads the key's list on from a cursor ("" for its start): a window, or `limit` items. The same function while the key is. */
  read(cursor: string, limit: number | undefined, signal: AbortSignal): Promise<ReadWindow<Item>>;
}) {
  const whole = firstNext === null;
  const [listed, setListed] = useState<Listed<Item>>(() => ({ key: firstKey, readAt, items: first, next: firstNext }));
  const [failed, setFailed] = useState<{ key: string; kind: WindowsReadFailure } | null>(null);
  const [rereading, setRereading] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const reading = useRef<AbortController | null>(null);
  // The settings' own list as it was read before a search or another order, shown again as it was after it.
  const before = useRef<Listed<Item> | null>(null);
  const latest = useRef({ first, firstNext, idOf, listed });
  latest.current = { first, firstNext, idOf, listed };
  const join = useCallback((items: readonly Item[], more: readonly Item[]) => {
    const ids = new Set(items.map(latest.current.idOf));
    return [...items, ...more.filter((item) => !ids.has(latest.current.idOf(item)))];
  }, []);

  // A new order or new words, the settings read again, or a failed one tried again: the list's first part, as deep as it was listed.
  useEffect(() => {
    const { first, firstNext, listed } = latest.current;
    reading.current?.abort();
    reading.current = null;
    setFailed(null);
    setRereading(false);
    if (whole) return;
    if (listed.key === firstKey && key !== firstKey) before.current = listed;
    const kept = listed.key !== key && before.current?.key === key && before.current.readAt === readAt ? before.current : null;
    const depth = listed.key === key ? listed.items.length : 0, again = depth > 0;
    if (kept || (key === firstKey && depth <= first.length)) {
      setListed(kept ?? { key, readAt, items: first, next: firstNext });
      return;
    }
    const controller = new AbortController();
    reading.current = controller;
    setRereading(again);
    const timer = window.setTimeout(() => {
      void (async () => {
        let items = key === firstKey ? [...first] : [], next = key === firstKey ? firstNext : "";
        while (next !== null && items.length < Math.max(depth, 1)) {
          const part: ReadWindow<Item> = await read(next, again ? Math.min(depth - items.length, most) : undefined, controller.signal);
          items = join(items, part.items);
          next = part.next;
        }
        if (!controller.signal.aborted) setListed({ key, readAt, items, next });
      })().catch(() => {
        if (!controller.signal.aborted) setFailed({ key, kind: again ? "again" : "search" });
      }).finally(() => {
        if (reading.current !== controller) return;
        reading.current = null;
        setRereading(false);
      });
    }, typed && !again ? 150 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [attempt, firstKey, join, key, most, read, readAt, typed, whole]);

  const failure = !whole && failed?.key === key ? failed.kind : null;
  const next = !whole && listed.key === key && !rereading ? listed.next : null;
  const readNext = useCallback(() => {
    if (!next || reading.current) return;
    const controller = new AbortController();
    reading.current = controller;
    setFailed(null);
    void read(next, undefined, controller.signal).then((part) => {
      if (controller.signal.aborted) return;
      setListed((current) => current.key === key && current.next === next
        ? { ...current, items: join(current.items, part.items), next: part.next } : current);
    }, () => {
      if (!controller.signal.aborted) setFailed({ key, kind: "more" });
    }).finally(() => {
      if (reading.current === controller) reading.current = null;
    });
  }, [join, key, next, read]);
  useEffect(() => () => reading.current?.abort(), []);

  const inHand = whole ? first : failure === "search" ? listed.items : null;
  const shown = useMemo(() => inHand ? arrange(inHand) : listed.items, [arrange, inHand, listed.items]);
  return {
    /** The items to list: the key's own, the last list's while the key's is `pending`, or what is in hand of it when it couldn't be read. */
    shown,
    /** Every item read of the list last answered. */
    read: whole ? first : listed.items,
    /** The items are still another order's or other words', until the server answers. */
    pending: !whole && listed.key !== key && !failure,
    /** Every item came with the settings. */
    whole,
    /** The list was read to its end. */
    ended: whole || (listed.key === key && listed.next === null),
    /** The list is being read again after a change. */
    rereading,
    /** Reads the next window, when there is one and no read of the list failed. */
    readMore: next && !failure ? readNext : undefined,
    failure,
    /** Reads what failed again. */
    retry: useCallback(() => {
      if (failure === "more") readNext();
      else if (failure) setAttempt((count) => count + 1);
    }, [failure, readNext]),
    /** Shows a change made here in the items read, before they are read again. */
    change: useCallback((made: (items: Item[]) => Item[]) => setListed((current) => ({ ...current, items: made(current.items) })), []),
  };
}
