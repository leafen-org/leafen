// A way through the screens ("Server admin → Backups") said in a line is read
// as one name: a line of the screen ends before it or after it, not at its
// arrow, and one longer than the line folds between its names, each arrow
// after the name before it. The words stay as they are written, and only the
// words' own ways are held: a range of dates or a person's "A → B" is drawn
// as before. An app tells the words it speaks (waysIn), and what it draws
// is held by the elements it is built with (jsx-runtime.ts).

const ARROW = /([\s\u200f]*[→←][\s\u200f]*)/u;
/** Whether a line has an arrow at all, asked of every line drawn. */
export const hasArrow = (line: string): boolean => line.includes("→") || line.includes("←");

// Languages that write a sentence without spaces: its words nearest the arrow stand for the name, up to a few letters.
const UNSPACED = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}]/u;
const FEW = 8;
const QUOTED_LAST = /[「“‘„«][^「“‘„«」”’»]{1,30}[」”’»]$/u;
const QUOTED_FIRST = /^[「“‘„«][^「“‘„«」”’»]{1,30}[」”’»][^\s\p{L}（(「“‘]?/u;
// A name with its English beside it, "애플리케이션(Applications)".
const NOTED_LAST = /[^\s(、。]*\([^()]{1,20}\)$/u;

// Marks no line parts from what they open or close.
const OPENED = /[（(「『“‘„«"'[]+$/u;
const CLOSED = /^[)）」』”’»"'\],.:;!?…、。，！？：；]+/u;

let words: Intl.Segmenter | null | undefined;
/** The words of a run of letters, for a browser that tells them; none else, so none is cut in two. */
function wordsIn(run: string): string[] {
  words ??= typeof Intl.Segmenter === "function" ? new Intl.Segmenter(undefined, { granularity: "word" }) : null;
  return words ? [...words.segment(run)].map((each) => each.segment) : run.length <= FEW ? [run] : [];
}
function few(run: string, last: boolean): string {
  let name = "";
  for (const word of last ? wordsIn(run).reverse() : wordsIn(run)) {
    if (name && name.length + word.length > FEW) break;
    name = last ? word + name : name + word;
  }
  return name;
}

/** The name before a way's first arrow, as far as a line alone tells: the word there, with the one before it. */
function lastName(text: string): string {
  const whole = QUOTED_LAST.exec(text)?.[0] ?? NOTED_LAST.exec(text)?.[0];
  if (whole) return whole;
  const word = /[^\s(、。]+$/u.exec(text)?.[0] ?? "";
  if (UNSPACED.test(word)) return few(word, true).replace(CLOSED, "");
  const before = /([^\s(、。]*[^\s(、。.,:;!?…]) $/u.exec(text.slice(0, text.length - word.length))?.[1] ?? "";
  return before && before.length <= 12 ? `${before} ${word}` : word;
}

/** The name after its last arrow: the word there. */
function firstName(text: string): string {
  const quoted = QUOTED_FIRST.exec(text)?.[0];
  if (quoted) return quoted;
  const word = /^[^\s(、。]+/u.exec(text)?.[0] ?? "";
  return UNSPACED.test(word) ? few(word, false) : word;
}

/** The ways a line of the words says. One whose name is filled in later, or drawn apart from the rest, is not told of. */
export function waysOf(line: string): string[] {
  const parts = line.split(ARROW), ways: string[] = [];
  for (let at = 1; at < parts.length; at += 2) {
    let way = lastName(parts[at - 1]) + parts[at];
    if (way === parts[at]) continue;
    // What stands between two arrows is a name whole, but where a sentence ends in it or it is too long for one.
    while (at + 2 < parts.length && parts[at + 1].length <= 24 && !/[.!?。\n]/u.test(parts[at + 1])) {
      way += parts[at + 1] + parts[at + 2];
      at += 2;
    }
    const last = firstName(parts[at + 1]);
    if (last && !/[{}<>*`\n]/u.test(way + last)) ways.push(way + last);
  }
  return ways;
}

const told = new WeakSet<object>();
let untold: object[] = [];
const ways = new Set<string>();

/** Takes the words an app speaks, a catalog of lines or of catalogs. They are read when a line with an arrow is first drawn. */
export function waysIn(words: object | null | undefined): void {
  if (!words || told.has(words)) return;
  told.add(words);
  untold.push(words);
}

function known(): Set<string> {
  const read = (words: object): void => {
    for (const line of Object.values(words) as unknown[]) {
      if (typeof line === "string") {
        if (hasArrow(line)) for (const way of waysOf(line)) ways.add(way);
      } else if (line && typeof line === "object") read(line);
    }
  };
  for (const words of untold) read(words);
  untold = [];
  return ways;
}

/** Where the words' first way in a line is, the longest of those that begin there. */
function wayIn(line: string): [number, string] | null {
  let found: [number, string] | null = null;
  for (const way of known()) {
    const at = line.indexOf(way);
    if (at >= 0 && (!found || at < found[0] || (at === found[0] && way.length > found[1].length))) found = [at, way];
  }
  return found;
}

/** A way as its names, each with its arrow, and what stands between two: the space after the arrow, where a long way folds. */
export function namesOf(way: string): string[] {
  const parts = way.split(ARROW), names: string[] = [];
  for (let at = 0; at < parts.length; at += 2) {
    const arrow = parts[at + 1] ?? "", held = arrow.trimEnd();
    names.push(parts[at] + held);
    if (arrow) names.push(arrow.slice(held.length));
  }
  return names;
}

/** A way with the marks beside it, which no line parts it from: "(" before it, a full stop after it. */
export const wayWithMarks = (line: string, from: number, to: number): [number, number] => [
  from - (OPENED.exec(line.slice(0, from))?.[0].length ?? 0),
  to + (CLOSED.exec(line.slice(to))?.[0].length ?? 0),
];

/** A line cut at its ways, each way as its names with their arrows: null where it says none. */
export function waysCut(line: string): (string | string[])[] | null {
  const cut: (string | string[])[] = [];
  let left = line;
  for (let next = wayIn(left); next; next = wayIn(left)) {
    const [from, to] = wayWithMarks(left, next[0], next[0] + next[1].length);
    if (from) cut.push(left.slice(0, from));
    cut.push(namesOf(left.slice(from, to)));
    left = left.slice(to);
  }
  if (!cut.length) return null;
  return left ? [...cut, left] : cut;
}
