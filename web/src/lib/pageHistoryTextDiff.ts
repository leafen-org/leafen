import { textChanges } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";

// A version's changed words as the version history marks them: character by character, in
// every script and in a page's title — "数値は速報値のため" to "数値は11月28日時点の
// 速報値のため" marks "11月28日時点の" alone added, "preliminary" to "final"
// strikes "prelim" and "ry" and tints "f" and "l", "color" to "colour" tints
// "u" — what was taken out before what was put in, and a piece kept between
// changes no shorter than it on both sides folded into them ("午後3時から" to
// "午後4時30分から" strikes "3時" and tints "4時30分", "時" not kept). A mention is
// one piece: changed, the old one is struck whole and the new one put in
// whole, each drawn as its words ("@2026년 11월 30일"), never as its stored
// date. A block's name that isn't its words (a file's, a page's) is compared
// word by word, so a swapped file reads as one name out and another in. Where
// more than one maker changed a text, each changed part keeps who made it
// (pageHistoryMadeBy): words added in their color, taken out struck in it.

export type PageHistoryTextPart = {
  text: string;
  change?: "added" | "removed";
  /** The part's text as the version it comes from held it: its formatting, mentions and equations. */
  spans?: TextSpan[];
  /** Who added or took out a changed part, where more than one maker changed the text (pageHistoryMakerKey). */
  by?: string;
};

/** Who made a text between the version before and the one shown: what it read as after each maker's change, oldest first, and who changed it last. */
export type PageHistoryTextMakers = {
  steps: readonly { by: string; spans: readonly TextSpan[] }[];
  latest?: string;
};

// How many characters put in and taken out the comparison follows before it
// calls the changed middle one replacement, taken out whole and put in whole.
const MOST_CHARACTER_CHANGES = 512;

// What isn't the piece itself: its formatting, comments and suggestions.
const NOT_THE_PIECE = new Set([
  "text", "bold", "italic", "underline", "strikethrough", "code", "color", "background", "link",
  "commentId", "suggestion", "suggestionId", "suggestionBefore", "suggestionAlso",
]);

type Piece = { key: string; text: string; span: TextSpan; whole: boolean };

// The span each written part's span was cut from, so the next character of
// the same span joins it.
const cutFrom = new WeakMap<TextSpan, TextSpan>();

const graphemes = typeof Intl !== "undefined" && "Segmenter" in Intl
  ? new Intl.Segmenter(undefined, { granularity: "grapheme" })
  : null;

function characters(text: string) {
  return graphemes ? Array.from(graphemes.segment(text), (part) => part.segment) : Array.from(text);
}

/** A text's pieces: each character (or word) of its words, each mention or equation whole. */
function pieces(spans: readonly TextSpan[], words: boolean): Piece[] {
  const result: Piece[] = [];
  for (const span of spans) {
    if (span.mention || span.equation !== undefined || span.emptyPiece) {
      const identity = Object.entries(span).filter(([key]) => !NOT_THE_PIECE.has(key)).sort(([a], [b]) => a.localeCompare(b));
      result.push({ key: `\uE000${JSON.stringify(identity)}`, text: span.text, span, whole: true });
      continue;
    }
    for (const part of words ? span.text.match(/\s+|[^\s]+/gu) ?? [] : characters(span.text)) {
      result.push({ key: part, text: part, span, whole: false });
    }
  }
  return result;
}

/**
 * Who added each of `to`'s pieces and took out each of `from`'s, followed
 * through the text as it read after each maker's change and then as it reads
 * now: a piece none of them added or took out has no maker.
 */
function pageHistoryMadeBy(from: readonly Piece[], to: readonly Piece[], makers: PageHistoryTextMakers, words: boolean) {
  const removed: (string | undefined)[] = [];
  let held = from.map((piece, index) => ({ piece, from: index as number | null, by: undefined as string | undefined }));
  const states = [...makers.steps.map((step) => ({ by: step.by, next: pieces(step.spans, words) })), { by: makers.latest, next: [...to] }];
  for (const { by, next } of states) {
    const result: typeof held = [];
    let at = 0;
    for (const change of textChanges(held.map((item) => item.piece.key), next.map((piece) => piece.key), MOST_CHARACTER_CHANGES)) {
      result.push(...held.slice(at, change.from));
      for (const item of held.slice(change.from, change.to)) if (item.from !== null) removed[item.from] = by;
      for (const piece of next.slice(result.length, result.length + change.insert.length)) result.push({ piece, from: null, by });
      at = change.to;
    }
    result.push(...held.slice(at));
    held = result;
  }
  return { added: held.map((item) => item.by), removed };
}

function pushPiece(parts: PageHistoryTextPart[], piece: Piece, change?: PageHistoryTextPart["change"], by?: string) {
  let part = parts.at(-1);
  if (!part || part.change !== change || part.by !== by) {
    part = change ? { text: "", change, spans: [] } : { text: "", spans: [] };
    if (by) part.by = by;
    parts.push(part);
  }
  part.text += piece.text;
  const spans = part.spans!;
  const last = spans.at(-1);
  if (last && !piece.whole && cutFrom.get(last) === piece.span) {
    last.text += piece.text;
    return;
  }
  // Words taken out are struck as the change's, not as a suggestion they
  // were part of (an accepted one's old words).
  const { suggestion: _suggestion, suggestionId: _id, suggestionBefore: _before, suggestionAlso: _shared, ...unsuggested } = piece.span;
  const cut = { ...(change === "removed" ? unsuggested : piece.span), text: piece.text };
  cutFrom.set(cut, piece.span);
  spans.push(cut);
}

// One step from a text to another: characters kept (at `from` in the one
// and `to` in the other), taken out (at `from`) or put in (at `to`).
type Step = { kind: "keep" | "remove" | "add"; from: number; to: number; n: number };

function sameKeys(keys: readonly string[], at: number, other: readonly string[], otherAt: number, n: number) {
  for (let index = 0; index < n; index += 1) if (keys[at + index] !== other[otherAt + index]) return false;
  return true;
}

/** Steps side by side merged: each run of changes one taking out, then one putting in. */
function merged(steps: Step[]) {
  const result: Step[] = [];
  let removed: Step | null = null, added: Step | null = null;
  const flush = () => {
    if (removed) result.push(removed);
    if (added) result.push(added);
    removed = added = null;
  };
  for (const step of steps) {
    if (step.n === 0) continue;
    if (step.kind === "keep") {
      flush();
      const last = result.at(-1);
      if (last?.kind === "keep") last.n += step.n;
      else result.push({ ...step });
    } else if (step.kind === "remove") {
      if (removed) removed.n += step.n;
      else removed = { ...step };
    } else if (added) added.n += step.n;
    else added = { ...step };
  }
  flush();
  return result;
}

/**
 * A lone change between two kept runs slid to keep a run whole
 * ("preliminary" to "final" keeps "ina" whole, not "i" and "na"): a change ending with the
 * run before it moves left, one starting with the run after it moves right.
 */
function slid(steps: Step[], fromKeys: readonly string[], toKeys: readonly string[]) {
  let current = merged(steps);
  for (let moved = true; moved;) {
    moved = false;
    for (let at = 1; at < current.length - 1; at += 1) {
      const before = current[at - 1], change = current[at], after = current[at + 1];
      if (before.kind !== "keep" || after.kind !== "keep" || change.kind === "keep") continue;
      const keys = change.kind === "remove" ? fromKeys : toKeys;
      const start = change.kind === "remove" ? change.from : change.to;
      if (change.n >= before.n && sameKeys(keys, start + change.n - before.n, fromKeys, before.from, before.n)) {
        if (change.kind === "remove") change.from -= before.n;
        else change.to -= before.n;
        after.from -= before.n;
        after.to -= before.n;
        after.n += before.n;
        before.n = 0;
      } else if (change.n >= after.n && sameKeys(keys, start, fromKeys, after.from, after.n)) {
        before.n += after.n;
        if (change.kind === "remove") change.from += after.n;
        else change.to += after.n;
        after.from += after.n;
        after.to += after.n;
        after.n = 0;
      } else continue;
      current = merged(current);
      moved = true;
      break;
    }
  }
  return current;
}

/**
 * A kept piece between changes folded into them when it is no longer than
 * what was taken out or put in on each side of it (the comparison's semantic
 * cleanup), so a change reads as words rather than scattered letters.
 */
function folded(steps: Step[]) {
  let current = steps;
  for (let fold = true; fold;) {
    fold = false;
    let kept = -1, before = 0, after = 0, removed = 0, added = 0;
    for (let at = 0; at < current.length && !fold; at += 1) {
      const step = current[at];
      if (step.kind === "keep") {
        kept = at;
        before = Math.max(removed, added);
        removed = added = 0;
        continue;
      }
      if (step.kind === "remove") removed += step.n;
      else added += step.n;
      after = Math.max(removed, added);
      const keep = current[kept];
      if (keep && keep.n <= before && keep.n <= after) {
        current = merged([
          ...current.slice(0, kept), { ...keep, kind: "remove" }, { ...keep, kind: "add" }, ...current.slice(kept + 1),
        ]);
        fold = true;
      }
    }
  }
  return current;
}

/**
 * The parts of one text against another's, kept, added and removed, in
 * reading order, each with its spans: kept and added ones as `after` holds
 * them, removed ones as `before` did; by words where `words`, else by
 * characters.
 */
export function pageHistorySpanChanges(
  before: readonly TextSpan[], after: readonly TextSpan[], words = false, makers?: PageHistoryTextMakers,
): PageHistoryTextPart[] {
  const from = pieces(before, words), to = pieces(after, words);
  const fromKeys = from.map((piece) => piece.key), toKeys = to.map((piece) => piece.key);
  const steps: Step[] = [];
  let at = 0, atAfter = 0;
  for (const change of textChanges(fromKeys, toKeys, MOST_CHARACTER_CHANGES)) {
    steps.push({ kind: "keep", from: at, to: atAfter, n: change.from - at });
    atAfter += change.from - at;
    steps.push({ kind: "remove", from: change.from, to: atAfter, n: change.to - change.from });
    steps.push({ kind: "add", from: change.to, to: atAfter, n: change.insert.length });
    at = change.to;
    atAfter += change.insert.length;
  }
  steps.push({ kind: "keep", from: at, to: atAfter, n: to.length - atAfter });
  const parts: PageHistoryTextPart[] = [];
  const madeBy = makers ? pageHistoryMadeBy(from, to, makers, words) : null;
  for (const step of slid(folded(slid(steps, fromKeys, toKeys)), fromKeys, toKeys)) {
    if (step.kind === "keep") {
      for (let index = 0; index < step.n; index += 1) pushPiece(parts, to[step.to + index]);
      continue;
    }
    const removed = step.kind === "remove";
    const made = madeBy ? filled((removed ? madeBy.removed : madeBy.added), removed ? step.from : step.to, step.n, makers?.latest) : null;
    for (let index = 0; index < step.n; index += 1) {
      pushPiece(parts, removed ? from[step.from + index] : to[step.to + index], removed ? "removed" : "added", made?.[index]);
    }
  }
  return parts;
}

/**
 * Who made each of a changed run's pieces: one no step marked — a step's
 * comparison placed the change a character over, or kept text folded into it —
 * takes its neighbor's in the run, else the latest maker.
 */
function filled(made: readonly (string | undefined)[], at: number, n: number, latest: string | undefined) {
  const run = Array.from({ length: n }, (_, index) => made[at + index]);
  for (let index = 1; index < n; index += 1) run[index] ??= run[index - 1];
  for (let index = n - 2; index >= 0; index -= 1) run[index] ??= run[index + 1];
  return run.map((maker) => maker ?? latest);
}

/** The parts of one plain text against another's, as pageHistorySpanChanges. */
export function pageHistoryTextChanges(before: string, after: string, words = false, makers?: PageHistoryTextMakers): PageHistoryTextPart[] {
  return pageHistorySpanChanges(before ? [{ text: before }] : [], after ? [{ text: after }] : [], words, makers)
    .map(({ text, change, by }) => (change ? { text, change, ...(by ? { by } : {}) } : { text }));
}
