// What two wrote at once in one text, merged: what each typed since the words both started from stays, and what either
// took away goes. Units are characters, or whatever stands whole in a text (a mention, an equation), as whoever asks
// makes them: a title with its spans (the pages' lib/titleMerge.ts), a field's plain words (leftSaying).
//
// And the one rule for a field saved as it is left: another's words that came while it was written in are no part of
// what was typed. A field left as it was opened says nothing, whatever its place says by then; changed, what was typed
// goes on what its place says now. A field compared with what its place says now wrote its old words back over
// another's, untouched, as it was left.

/** One change of a text: what was between `from` and `to` became `insert`. */
type Change = { from: number; to: number; insert: string[] };

// How many differences the comparison looks for before it calls the changed
// middle one replacement; a title changes by a few characters between saves.
const DIFFERENCE_LIMIT = 128;

/**
 * The changes from `a` to `b`, in order, by their places in `a`. A middle
 * with more differences than `limit` is one change.
 */
export function textChanges(a: readonly string[], b: readonly string[], limit = DIFFERENCE_LIMIT): Change[] {
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start += 1;
  let endA = a.length, endB = b.length;
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) { endA -= 1; endB -= 1; }
  if (endA === start && endB === start) return [];
  const middleA = a.slice(start, endA), middleB = b.slice(start, endB);
  const changes = shortestChanges(middleA, middleB, limit) ?? [{ from: 0, to: middleA.length, insert: middleB }];
  return changes.map((change) => ({ from: change.from + start, to: change.to + start, insert: change.insert }));
}

// Myers' difference: the fewest removals and insertions from a to b, or null
// past the limit.
function shortestChanges(a: readonly string[], b: readonly string[], most: number): Change[] | null {
  const n = a.length, m = b.length, limit = Math.min(n + m, most), offset = limit + 1;
  const reach = new Int32Array(2 * limit + 3);
  const trace: Int32Array[] = [];
  for (let d = 0; d <= limit; d += 1) {
    trace.push(reach.slice());
    for (let k = -d; k <= d; k += 2) {
      let x = k === -d || (k !== d && reach[offset + k - 1] < reach[offset + k + 1]) ? reach[offset + k + 1] : reach[offset + k - 1] + 1;
      let y = x - k;
      while (x < n && y < m && a[x] === b[y]) { x += 1; y += 1; }
      reach[offset + k] = x;
      if (x >= n && y >= m) return changesFromTrace(trace, a, b, offset);
    }
  }
  return null;
}

function changesFromTrace(trace: Int32Array[], a: readonly string[], b: readonly string[], offset: number): Change[] {
  // Each step back is one removal of a[at] or one insertion of b[at] before a's place.
  const steps: { kind: "remove" | "insert"; place: number; at: number }[] = [];
  let x = a.length, y = b.length;
  for (let d = trace.length - 1; d > 0; d -= 1) {
    const reach = trace[d], k = x - y;
    const fromK = k === -d || (k !== d && reach[offset + k - 1] < reach[offset + k + 1]) ? k + 1 : k - 1;
    const fromX = reach[offset + fromK], fromY = fromX - fromK;
    while (x > fromX && y > fromY) { x -= 1; y -= 1; }
    if (x === fromX) steps.push({ kind: "insert", place: x, at: fromY });
    else steps.push({ kind: "remove", place: fromX, at: fromX });
    x = fromX; y = fromY;
  }
  const changes: Change[] = [];
  for (const step of steps.reverse()) {
    const last = changes[changes.length - 1];
    if (step.kind === "remove") {
      if (last && last.to === step.place) last.to += 1;
      else changes.push({ from: step.place, to: step.place + 1, insert: [] });
    } else if (last && last.to === step.place) last.insert.push(b[step.at]);
    else changes.push({ from: step.place, to: step.place, insert: [b[step.at]] });
  }
  return changes;
}

// What a writer changed is told by its words, not by its letters: letter by letter, a text written anew keeps whatever
// letters the old one happened to have too — "Mine" the i of "The first words" — and two such texts came out as one made
// of both's letters, or without one's. A word is a run of letters and digits; where a script writes no spaces between
// its words, each letter is one, and anything else is one by itself, a mention too.
const LETTER = /^[\p{L}\p{N}\p{M}_]/u;
const UNSPACED = /^[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u;
const GOES_ON = /^[\p{M}\p{Emoji_Modifier}\u200D\uFE0E\uFE0F\u1160-\u11FF\uD7B0-\uD7FF]/u;
const FLAG = /^\p{Regional_Indicator}/u;
const SPACE = /^\s/u;

/** Whether the unit at `at` is the rest of the letter before it: an accent, a syllable's vowel written on its own, a joined emoji's next. */
function sameLetter(units: readonly string[], at: number) {
  if (at <= 0 || at >= units.length) return false;
  if (GOES_ON.test(units[at]) || units[at - 1].startsWith("\u200D")) return true;
  let flags = 0;
  while (flags < at && FLAG.test(units[at - 1 - flags])) flags += 1;
  return flags % 2 === 1 && FLAG.test(units[at]);
}

const sameWord = (left: string | undefined, right: string | undefined) =>
  left !== undefined && right !== undefined && LETTER.test(left) && LETTER.test(right) && !UNSPACED.test(left) && !UNSPACED.test(right);

/** Whether a word begins between these two: a letter typed there would begin another one with it. */
export const wordBegins = (before: string | undefined, after: string | undefined) => sameWord(after, after) && !sameWord(before, after);

/** Whether a word goes on over the place before the unit at `at`. */
const goesOn = (units: readonly string[], at: number) => sameLetter(units, at) || sameWord(units[at - 1], units[at]);

/** Where each word of a text begins, and its end. */
function wordPlaces(units: readonly string[]) {
  const places = [0];
  for (let at = 1; at < units.length; at += 1) if (!goesOn(units, at)) places.push(at);
  if (units.length) places.push(units.length);
  return places;
}

const joined = (units: readonly string[]) => units.join("\u0002");
const size = (change: Change) => Math.max(change.to - change.from, change.insert.length);

/**
 * The changes from `a` to `b` as someone made them: whole words, a word with letters put in or taken out by those
 * letters. What stays between two changes that each took something away, no longer than either, stayed by chance — a
 * space, a small word the new text has too — and they are one change.
 */
function writtenChanges(a: readonly string[], b: readonly string[]): Change[] {
  const placesA = wordPlaces(a), placesB = wordPlaces(b);
  const wordsOf = (units: readonly string[], places: readonly number[]) => places.slice(1).map((end, at) => joined(units.slice(places[at], end)));
  const changes: Change[] = [];
  let ahead = 0;
  for (const { from, to, insert } of textChanges(wordsOf(a, placesA), wordsOf(b, placesB))) {
    const at = placesB[from + ahead];
    ahead += insert.length - (to - from);
    const change = { from: placesA[from], to: placesA[to], insert: b.slice(at, placesB[to + ahead]) };
    for (let last = changes.at(-1); last && last.to > last.from && change.to > change.from
      && change.from - last.to <= Math.min(size(last), size(change)); last = changes.at(-1)) {
      change.insert = [...last.insert, ...a.slice(last.to, change.from), ...change.insert];
      change.from = last.from;
      changes.pop();
    }
    changes.push(change);
  }
  return changes.map((change) => lettersOf(a, change));
}

/** A change by its letters alone, where the words it changed are still those: letters only put in, only taken out, or half of them and more as they were. */
function lettersOf(a: readonly string[], change: Change): Change {
  const { from, to, insert } = change, was = a.slice(from, to), shorter = Math.min(was.length, insert.length);
  let start = 0, end = 0;
  while (start < shorter && was[start] === insert[start]) start += 1;
  while (start > 0 && (sameLetter(was, start) || sameLetter(insert, start))) start -= 1;
  while (end < shorter - start && was[was.length - 1 - end] === insert[insert.length - 1 - end]) end += 1;
  while (end > 0 && (sameLetter(was, was.length - end) || sameLetter(insert, insert.length - end))) end -= 1;
  const kept = start + end;
  return kept === shorter || kept * 2 >= Math.max(was.length, insert.length)
    ? { from: from + start, to: to - end, insert: insert.slice(start, insert.length - end) } : change;
}

type Side = "theirs" | "mine";
const OTHER = { theirs: "mine", mine: "theirs" } as const;
/** A stretch of the base one side changed, or both in changes that meet. */
type Stretch = { from: number; to: number } & Record<Side, Change[]>;

/** Whether two sides' changes meet: over the same letters, put in at one place, or one in a word the other took a part of away. */
function meet(base: readonly string[], one: Change, other: Change) {
  const [left, right] = one.from < other.from || one.from === other.from && one.to <= other.to ? [one, other] : [other, one];
  if (left.from === right.from && left.to === right.to) return true;
  const at = right.from;
  if (left.to !== at) return left.to > at;
  return left.to > left.from && sameWord(base[at - 1], right.insert[0] ?? base[right.to])
    || right.to > right.from && sameWord(left.insert.at(-1) ?? base[left.from - 1], base[at]);
}

const typedIn = (changes: readonly Change[]) => changes.some(({ insert }) => insert.length > 0);
/** Whether a side's changes took all of the stretch the other left of it, where it left any. */
function tookWhatIsLeft({ from, to, ...changes }: Stretch, side: Side) {
  const inOne = (place: number) => (change: Change) => change.from <= place && place < change.to;
  let left = false;
  for (let place = from; place < to; place += 1) {
    if (changes[OTHER[side]].some(inOne(place))) continue;
    if (!changes[side].some(inOne(place))) return false;
    left = true;
  }
  return left;
}
/**
 * Whether each wrote the stretch anew: both typed in it, or one did over all
 * the other left of it. "The" left of "The first words" may be the start of
 * other words as well as the old ones cut short, and is no less that one's.
 */
function writtenAnew(stretch: Stretch) {
  const { from, to, theirs, mine } = stretch;
  if (from === to || !theirs.length || !mine.length) return false;
  return typedIn(theirs) ? typedIn(mine) || tookWhatIsLeft(stretch, "theirs") : typedIn(mine) && tookWhatIsLeft(stretch, "mine");
}

function stretches(base: readonly string[], changes: Record<Side, readonly Change[]>): Stretch[] {
  const all = (["theirs", "mine"] as const).flatMap((side) => changes[side].map((change) => ({ side, change })))
    .sort((one, other) => one.change.from - other.change.from || one.change.to - other.change.to);
  const met: Stretch[] = [];
  for (const { side, change } of all) {
    const last = met.at(-1);
    if (last && (change.from < last.to || last[OTHER[side]].some((other) => meet(base, other, change)))) {
      last[side].push(change);
      last.to = Math.max(last.to, change.to);
    } else met.push({ from: change.from, to: change.to, theirs: [], mine: [], [side]: [change] });
  }
  // Written anew by both, a stretch is whole words, with what either put in right beside it.
  const found: Stretch[] = [];
  for (let stretch of met) {
    for (;;) {
      if (writtenAnew(stretch)) {
        while (stretch.from > 0 && goesOn(base, stretch.from)) stretch.from -= 1;
        while (stretch.to < base.length && goesOn(base, stretch.to)) stretch.to += 1;
      }
      const last = found.at(-1);
      if (!last || last.to < stretch.from || last.to === stretch.from && !(writtenAnew(last) && stretch.from === stretch.to || writtenAnew(stretch) && last.from === last.to)) break;
      found.pop();
      stretch = { from: last.from, to: Math.max(last.to, stretch.to), theirs: [...last.theirs, ...stretch.theirs], mine: [...last.mine, ...stretch.mine] };
    }
    found.push(stretch);
  }
  return found;
}

// Typing the other side already holds — a window's earlier save of the same
// words, which a write made on an older title still carries, the other's
// typing going on before, after or between it — is kept once (2026-11-10:
// " X" saved, then " Z" typed before it elsewhere, and a write of " X" on the
// title before made " Z X X").
const holds = (whole: readonly string[], part: readonly string[]) => writtenChanges(part, whole).every(({ from, to }) => from === to);

// A space alone tells nothing of whose it was: it may be where a next word goes, the other's words having come between.
const sentBefore = (whole: readonly string[], part: readonly string[]) => (part.every((unit) => SPACE.test(unit)) ? joined(whole) === joined(part) : holds(whole, part));

/** A unit of the merged text, and where it stands in each side's; nowhere in one that hasn't it. */
type Placed = { unit: string } & Partial<Record<Side, number>>;

/** One side's text of a stretch without what the other took away, but for the rest of a word something was typed in. */
function withoutTaken(stretch: Stretch, side: Side, written: readonly Placed[], says: (unit: string) => string): Placed[] {
  const taken = new Set<number>(), typed = new Set<number>();
  for (const { from, to } of stretch[OTHER[side]]) for (let place = from; place < to; place += 1) taken.add(place);
  const places: number[] = [];
  let at = stretch.from;
  for (const { from, to, insert } of stretch[side]) {
    while (at < from) places.push(at++);
    for (let count = 0; count < insert.length; count += 1) { typed.add(places.length); places.push(-1); }
    at = to;
  }
  while (at < stretch.to) places.push(at++);
  const words = wordPlaces(written.map(({ unit }) => says(unit)));
  return words.slice(1).flatMap((end, word) => {
    const units = Array.from({ length: end - words[word] }, (_, more) => words[word] + more);
    return units.some((unit) => typed.has(unit)) ? units : units.filter((unit) => !taken.has(places[unit]));
  }).map((unit) => written[unit]);
}

/**
 * The units of a text with both sides' edits of `base`: what either took away
 * goes, the typing of both stays, theirs first where both typed at one place.
 * Words both wrote anew stay whole, each side's as it wrote them, one after
 * the other. `unsent`: what `mine` typed went nowhere yet, so none of it is in
 * `theirs`; two people's words at one end share letters, and a " so" of one
 * went where the other's " send those" held it in order. `says`: what a unit
 * says without its look, by which the two are told apart; one both kept looks
 * as whoever changed its look left it, mine where both did.
 */
export function mergeUnits(base: readonly string[], mine: readonly string[], theirs: readonly string[], unsent = false,
  says: (unit: string) => string = (unit) => unit): string[] {
  const texts = { theirs, mine }, was = base.map(says);
  const here = mine.map(says), there = theirs.map(says);
  // Sent before and written on since, or written here on what the other left: one text holds the other whole, and not what that took away.
  if (!unsent && holds(there, here) && !holds(there, was)) return [...theirs];
  if (!unsent && holds(here, there) && !holds(here, was)) return [...mine];
  const changes = { theirs: writtenChanges(was, there), mine: writtenChanges(was, here) };
  const merged: Placed[] = [], ahead = { theirs: 0, mine: 0 };
  // Two words that stood apart for each of them stay apart, the space between them taken away.
  const put = (units: readonly Placed[], asTheyAre = false) => {
    const last = merged.at(-1), next = units[0];
    if (last && next && !asTheyAre && !(["theirs", "mine"] as const).some((side) => last[side] !== undefined && last[side]! + 1 === next[side])
      && sameWord(says(last.unit), says(next.unit))) merged.push({ unit: " " });
    merged.push(...units);
  };
  const kept = (from: number, to: number) => {
    for (let place = from; place < to; place += 1) {
      const at = { theirs: place + ahead.theirs, mine: place + ahead.mine };
      put([{ unit: mine[at.mine] !== base[place] ? mine[at.mine] : theirs[at.theirs], ...at }]);
    }
  };
  let place = 0;
  for (const stretch of stretches(was, changes)) {
    kept(place, stretch.from);
    place = stretch.to;
    const written = (side: Side): Placed[] => {
      const start = stretch.from + ahead[side];
      for (const { from, to, insert } of stretch[side]) ahead[side] += insert.length - (to - from);
      return texts[side].slice(start, stretch.to + ahead[side]).map((unit, at) => ({ unit, [side]: start + at }));
    };
    const said = (units: readonly Placed[]) => units.map(({ unit }) => says(unit));
    const first = written("theirs"), then = written("mine");
    const alone = writtenAnew(stretch) ? undefined : (["theirs", "mine"] as const).find((side) => !typedIn(stretch[OTHER[side]]));
    const atOnePlace = stretch.from === stretch.to;
    if (!stretch.mine.length) put(first);
    else if (!stretch.theirs.length) put(then);
    else if (alone) put(withoutTaken(stretch, alone, alone === "mine" ? then : first, says));
    else if (!atOnePlace && joined(said(first)) === joined(said(then)) || !unsent && sentBefore(said(then), said(first))) put(then);
    else if (!unsent && sentBefore(said(first), said(then))) put(first);
    // Put in at one place of a text, theirs goes first, but letters that go on the word before the place or into the one after it stay with it.
    else if (atOnePlace && base.length) {
      const [theirsSay, mineSay] = [said(first), said(then)], before = was[place - 1], after = was[place];
      const mineFirst = sameWord(before, mineSay[0]) && !sameWord(before, theirsSay[0]) || sameWord(theirsSay.at(-1), after) && !sameWord(mineSay.at(-1), after);
      const [one, other] = mineFirst ? [mineSay, theirsSay] : [theirsSay, mineSay];
      put(mineFirst ? then : first, true);
      // Two words each began there stay two.
      if (sameWord(one.at(-1), other[0]) && !sameWord(before, one[0]) && !sameWord(other.at(-1), after)) merged.push({ unit: " " });
      put(mineFirst ? first : then, true);
    } else {
      put(first);
      // A space the first ends in is where its writer's next word goes: the other's begins after one more.
      if (first.length && then.length && !SPACE.test(says(then[0].unit))) {
        merged.push({ unit: [...said(first), ...said(then)].some((unit) => unit.startsWith("\n")) ? "\n" : " " });
      }
      put(then, true);
    }
  }
  kept(place, base.length);
  return merged.map(({ unit }) => unit);
}

/**
 * Words with each letter written as one, as they are kept: pasted with a
 * letter's parts apart, as a Mac's file names are, they come back so, and
 * that is no one's change of them.
 */
export const composedWords = (words: string) => words.normalize("NFC");

/** Plain words two wrote at once: mine, sent nowhere yet, and theirs, each typed over base. */
export function wordsTogether(base: string, mine: string, theirs: string): string {
  if (mine === theirs || theirs === base) return mine;
  if (mine === base) return theirs;
  const [was, here, there] = [base, mine, theirs].map(composedWords);
  if (here === there || there === was) return here;
  return here === was ? there : mergeUnits(Array.from(was), Array.from(here), Array.from(there), true).join("");
}

/**
 * What a field that is left has to save: opened with `opened`, it says `typed`, and its place says `now`. Null where
 * there is nothing to save: nothing was typed in it, or its place says so already.
 */
export function leftSaying(opened: string, typed: string, now: string): string | null {
  if (typed === opened) return null;
  const said = wordsTogether(opened, typed, now);
  return said === now ? null : said;
}

/** Of the fields a window saves together, those changed in it since it opened: the others may be another's by now, and aren't sent. */
export const changedSince = <T extends Record<string, unknown>>(opened: T, now: T): Partial<T> =>
  Object.fromEntries(Object.entries(now).filter(([name, value]) => value !== opened[name])) as Partial<T>;
