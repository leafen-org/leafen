import * as Y from "yjs";
import { applyHeardText } from "./heardTextApply";

// The longest the words of a change the page didn't draw wait for its blocks.
const WORDS_WAIT_LIMIT_MS = 10_000;
// How often held words look at where the page settled, and how many looks in a row it must stand past them.
const SETTLED_LOOK_MS = 50;
const SETTLED_LOOKS = 2;

// Per writer, the clock ranges [start, end) an update makes or deletes, each run joined to the next it touches.
type Ranges = Map<number, [number, number][]>;

function rangesOf(update: Uint8Array): { made: Ranges; deleted: Ranges } | null {
  let decoded: ReturnType<typeof Y.decodeUpdate>;
  try {
    decoded = Y.decodeUpdate(update);
  } catch {
    return null;
  }
  const made: Ranges = new Map();
  const deleted: Ranges = new Map();
  const add = (ranges: Ranges, client: number, clock: number, length: number) => {
    if (length > 0) ranges.set(client, [...ranges.get(client) ?? [], [clock, clock + length]]);
  };
  for (const struct of decoded.structs) if (!(struct instanceof Y.Skip)) add(made, struct.id.client, struct.id.clock, struct.length);
  for (const [client, items] of decoded.ds.clients) for (const item of items) add(deleted, client, item.clock, item.len);
  for (const ranges of [made, deleted]) for (const [client, runs] of ranges) {
    const joined: [number, number][] = [];
    for (const [start, end] of runs.sort((a, b) => a[0] - b[0])) {
      const last = joined[joined.length - 1];
      if (last && start <= last[1]) last[1] = Math.max(last[1], end);
      else joined.push([start, end]);
    }
    ranges.set(client, joined);
  }
  return { made, deleted };
}

// Whether every run of `inner` lies inside one of `outer`'s.
const within = (outer: Ranges, inner: Ranges) => [...inner].every(([client, runs]) => {
  const around = outer.get(client) ?? [];
  return runs.every(([start, end]) => around.some(([from, to]) => from <= start && end <= to));
});

type Held = { cursor: number; words: Uint8Array; made: Ranges; deleted: Ranges; limit: number; settled: number };

/**
 * The words of a change of lines the page's room told of and the page didn't
 * draw (lib/roomGraphChange.ts) — it stood behind the change, or its own
 * changes were on their way — go into the page's text once its blocks stand
 * at that change or past it (`shownAt`, the position of the blocks drawn),
 * at most WORDS_WAIT_LIMIT_MS: the room brings those words again a moment
 * after the frame, and drawn over the blocks before the change, a line
 * deleted elsewhere stood emptied, or a merged line beside its emptied one,
 * until the page read the change (2026-11-29: a read of the page's changes
 * answering late on a slow network). What the room brings of them waits with
 * them (`take`); anything else of its text goes in at once, as before. Words
 * of this tab's own change are its text already: holding them shows nothing.
 * A page that reaches the change without drawing anew — a read that changed
 * nothing it shows, its own change taken — lets go once its position
 * (`shownAt(true)`) stood past it for SETTLED_LOOKS looks in a row: by then
 * whatever it drew with it is on screen.
 */
export function holdWordsBehindBlocks(document: Y.Doc, origin: unknown, shownAt: (settled?: boolean) => number) {
  let held: Held[] = [];
  let looking = 0;
  const letGo = (hold: Held) => {
    window.clearTimeout(hold.limit);
    held = held.filter((each) => each !== hold);
    if (!held.length) { window.clearInterval(looking); looking = 0; }
    applyHeardText(document, hold.words, origin);
  };
  const look = () => {
    for (const hold of [...held]) {
      hold.settled = shownAt(true) >= hold.cursor ? hold.settled + 1 : 0;
      if (hold.settled >= SETTLED_LOOKS) letGo(hold);
    }
  };
  return {
    holding: () => held.length > 0,
    /** Holds the words of a change at `cursor` the page didn't draw, unless its blocks stand there already. */
    hold: (cursor: number, words: Uint8Array) => {
      const ranges = shownAt() >= cursor ? null : rangesOf(words);
      if (!ranges) return;
      const hold: Held = { cursor, words, ...ranges, limit: 0, settled: 0 };
      hold.limit = window.setTimeout(() => letGo(hold), WORDS_WAIT_LIMIT_MS);
      held.push(hold);
      looking ||= window.setInterval(look, SETTLED_LOOK_MS);
    },
    /** Whether an update the room brings is of words held, which bring it in as they go. */
    take: (update: Uint8Array) => {
      const ranges = held.length ? rangesOf(update) : null;
      return Boolean(ranges && (ranges.made.size || ranges.deleted.size)
        && held.some((hold) => within(hold.made, ranges.made) && within(hold.deleted, ranges.deleted)));
    },
    /** Lets go of the words whose blocks the page now shows. */
    shown: () => { for (const hold of [...held]) if (shownAt() >= hold.cursor) letGo(hold); },
    stop: () => { for (const hold of [...held]) letGo(hold); },
  };
}
