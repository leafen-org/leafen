// What changed between two versions of a file, for the version history to
// show on the newer one: words of a text put in and taken out, by whole
// paragraphs first and then inside those that stayed.

/** A piece of a text: the same in both, put in, or taken out. */
export type Piece = { how: "same" | "added" | "removed"; text: string };

/** The longest comparison made in full; past it what differs is taken as one change. */
const most = 4_000_000;

/** Where each thing stands that both lists have, and have once, in the longest run of them that keeps the order of both. */
function onlyOnes<T>(before: T[], now: T[]): [number, number][] {
  const once = (list: T[]) => {
    const at = new Map<T, number>();
    list.forEach((one, index) => at.set(one, at.has(one) ? -1 : index));
    return at;
  };
  const there = once(now);
  const pairs: [number, number][] = [];
  for (const [one, from] of once(before)) {
    const to = there.get(one) ?? -1;
    if (from >= 0 && to >= 0) pairs.push([from, to]);
  }
  // The run that ends lowest of each length, and what each came after.
  const ends: number[] = [];
  const after: number[] = [];
  pairs.forEach(([, to], index) => {
    let [low, high] = [0, ends.length];
    while (low < high) {
      const middle = (low + high) >> 1;
      if (pairs[ends[middle]][1] < to) low = middle + 1;
      else high = middle;
    }
    after[index] = low ? ends[low - 1] : -1;
    ends[low] = index;
  });
  const run: [number, number][] = [];
  for (let at = ends.at(-1) ?? -1; at >= 0; at = after[at]) run.push(pairs[at]);
  return run.reverse();
}

/** The steps from one list to another, the longest run of the same kept. */
function steps<T>(before: T[], now: T[], same: (a: T, b: T) => boolean): { how: Piece["how"]; from: number; to: number }[] {
  let head = 0;
  while (head < before.length && head < now.length && same(before[head], now[head])) head++;
  let tail = 0;
  while (tail < before.length - head && tail < now.length - head && same(before[before.length - 1 - tail], now[now.length - 1 - tail])) tail++;
  const out: { how: Piece["how"]; from: number; to: number }[] = [];
  for (let at = 0; at < head; at++) out.push({ how: "same", from: at, to: at });
  const [rows, columns] = [before.length - head - tail, now.length - head - tail];
  const anchors = rows * columns > most ? onlyOnes(before.slice(head, head + rows), now.slice(head, head + columns)) : [];
  if (anchors.length) {
    // A long text changed in places far apart: compared a stretch at a time, between what each version has once.
    let [row, column] = [0, 0];
    for (const [from, to] of [...anchors, [rows, columns]]) {
      const [left, right] = [head + row, head + column];
      for (const step of steps(before.slice(left, head + from), now.slice(right, head + to), same)) {
        out.push({ how: step.how, from: step.from < 0 ? -1 : step.from + left, to: step.to < 0 ? -1 : step.to + right });
      }
      if (from < rows) out.push({ how: "same", from: head + from, to: head + to });
      [row, column] = [from + 1, to + 1];
    }
  } else if (rows * columns > most) {
    for (let at = 0; at < rows; at++) out.push({ how: "removed", from: head + at, to: -1 });
    for (let at = 0; at < columns; at++) out.push({ how: "added", from: -1, to: head + at });
  } else {
    const width = columns + 1;
    const longest = new Uint32Array((rows + 1) * width);
    for (let row = rows - 1; row >= 0; row--) {
      for (let column = columns - 1; column >= 0; column--) {
        longest[row * width + column] = same(before[head + row], now[head + column])
          ? longest[(row + 1) * width + column + 1] + 1
          : Math.max(longest[(row + 1) * width + column], longest[row * width + column + 1]);
      }
    }
    for (let row = 0, column = 0; row < rows || column < columns;) {
      if (row < rows && column < columns && same(before[head + row], now[head + column])) out.push({ how: "same", from: head + row++, to: head + column++ });
      else if (row < rows && (column === columns || longest[(row + 1) * width + column] >= longest[row * width + column + 1])) out.push({ how: "removed", from: head + row++, to: -1 });
      else out.push({ how: "added", from: -1, to: head + column++ });
    }
  }
  for (let at = tail; at > 0; at--) out.push({ how: "same", from: before.length - at, to: now.length - at });
  return out;
}

const wordsOf = (text: string) => text.match(/\s+|[^\s]+/gu) ?? [];

/** A paragraph's words against the one it was: the same put together, what came and went between. */
export function pieces(before: string, now: string): Piece[] {
  const [old, next] = [wordsOf(before), wordsOf(now)];
  const out: Piece[] = [];
  for (const { how, from, to } of steps(old, next, (a, b) => a === b)) {
    const text = how === "removed" ? old[from] : next[to];
    const last = out.at(-1);
    if (last?.how === how) last.text += text;
    else out.push({ how, text });
  }
  return out;
}

/** How much of two paragraphs is the same, 0 to 1. */
function alike(a: string, b: string): number {
  const held = new Map<string, number>();
  for (const word of wordsOf(a)) if (word.trim()) held.set(word, (held.get(word) ?? 0) + 1);
  let shared = 0;
  let all = 0;
  for (const word of wordsOf(b)) {
    if (!word.trim()) continue;
    all++;
    const left = held.get(word) ?? 0;
    if (left) (shared++, held.set(word, left - 1));
  }
  return shared / Math.max(1, all, wordsOf(a).filter((word) => word.trim()).length);
}

/**
 * One of the newer version's paragraphs that changed, or one of the older's that is gone, put before the paragraph
 * `to` — after it, `after` — and the box it was in (Boxes).
 */
export type Edit = { to: number; pieces: Piece[]; gone?: boolean; after?: boolean; box?: string };

/**
 * What box each paragraph of the two versions is in, as the file holds it: "" for the body, else the table's cell or
 * the slide's shape. What changed in a box is told in it — one paragraph is never taken as another's of another box,
 * nor one gone put in another box than its own where that box is still there.
 */
export type Boxes = { before: string[]; now: string[] };

/** What changed between two versions' paragraphs, in the newer one's order. */
export function editsOf(before: string[], now: string[], boxes?: Boxes): Edit[] {
  const boxBefore = (from: number) => boxes?.before[from] ?? "";
  const boxNow = (to: number) => boxes?.now[to] ?? "";
  // Where each box's paragraphs are in the newer version, to put one gone of it in it.
  const placesOf = new Map<string, number[]>();
  for (let to = 0; to < now.length; to++) {
    if (!boxNow(to)) continue;
    const places = placesOf.get(boxNow(to)) ?? [];
    places.push(to);
    placesOf.set(boxNow(to), places);
  }
  const edits: (Edit & { order: number })[] = [];
  const put = (edit: Edit) => edits.push({ ...edit, order: edit.to + (edit.after ? 0.5 : edit.gone ? -0.5 : 0) });
  let gone: number[] = [];
  let came: number[] = [];
  const settle = (next: number) => {
    // A paragraph that came is one that went, changed: of the same box, mostly the same — or the only one gone of a
    // box where the only one came, as a table's cell or a paragraph written over. The order of both is kept.
    const pairs = new Map<number, number>();
    let after = 0;
    const count = (list: number[], box: (at: number) => string, of: string) => list.filter((at) => box(at) === of).length;
    for (const to of came) {
      const box = boxNow(to);
      const left = gone.slice(after).filter((from) => boxBefore(from) === box);
      let from = left.find((one) => alike(before[one], now[to]) > 0.3);
      if (from === undefined && left.length === 1 && count(gone, boxBefore, box) === 1 && count(came, boxNow, box) === 1) from = left[0];
      if (from === undefined) continue;
      pairs.set(to, from);
      after = gone.indexOf(from) + 1;
    }
    const paired = new Set(pairs.values());
    for (const to of came) {
      const from = pairs.get(to);
      put(from === undefined ? { to, pieces: [{ how: "added", text: now[to] }] } : { to, pieces: pieces(before[from], now[to]) });
    }
    for (const from of gone) {
      if (paired.has(from)) continue;
      // Where it was: before the first that came of one gone after it, else before the next that stayed — in its box
      // where that is another's and its own is still there, after the last of its own before that place.
      let to = came.find((one) => (pairs.get(one) ?? -1) > from) ?? next;
      let behind = false;
      const box = boxBefore(from);
      const places = placesOf.get(box);
      if (box && places?.length && boxNow(to) !== box) {
        const last = places.filter((at) => at < to).at(-1);
        behind = last !== undefined;
        to = last ?? places[0];
      }
      put({ to, gone: true, after: behind, box, pieces: [{ how: "removed", text: before[from] }] });
    }
    gone = [];
    came = [];
  };
  for (const { how, from, to } of steps(before, now, (a, b) => a === b)) {
    if (how === "removed") gone.push(from);
    else if (how === "added") came.push(to);
    else settle(to);
  }
  settle(now.length);
  return edits
    .filter((edit) => edit.pieces.some((piece) => piece.how !== "same" && piece.text.trim()))
    .sort((a, b) => a.order - b.order)
    .map(({ order: _order, ...edit }) => edit);
}
