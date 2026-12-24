// What a search found in a document or a presentation, and how a match is
// shown. A presentation says where each is; the word processor where the
// first 200 are, and steps from one to the next: the rest are reached from
// the nearest whose place is known, round the file's end too, the steps sent
// together (engineCalls.ts). The marks on letters are put aside by a pattern
// (accents.ts), which the word processor finds by itself; a presentation finds
// words alone, so each way they are written in its slides is found one by one.
import { together, type Call, type Control } from "../engineCalls";
import { patternFor, patternIn, patternOf, waysIn } from "./accents";

type Pos = { story: string; path: number[]; off: number };
type Span = { start: Pos; end: Pos };
type InSlide = { slide: number; shape: number | null; cell: [number, number] | null; para: number; start: number; end: number; /** As it is written there, where that isn't as it was sought. */ written?: string };
/** How words are sought: their case minded or not, as a regular expression a person wrote (a document's alone), and letters with and without marks as the same. */
export type How = { matchCase?: boolean; regex?: boolean; ignoreAccents?: boolean };
/**
 * The matches of some words: how many, where those are whose place is known,
 * and which is shown first: a document's at the caret or the next after it, and none of a
 * presentation's (-1) till one is asked for.
 */
export type Matches = { count: number; first: number; places: Map<number, Span | InSlide>; /** As the engine was asked for them. */ asked: Asked };
type Asked = { text: string; matchCase?: boolean; regex?: boolean; /** A pattern the page made of the words, whose own words in place are to be taken as they are. */ made?: true };

/** The longest words the word processor seeks. */
const longest = 1024;
/** What the word processor is asked for: the words, or the pattern that finds them with marks aside. */
async function askedOf(control: Control, text: string, { matchCase, regex, ignoreAccents }: How): Promise<Asked> {
  const as: Asked = { text, matchCase, regex };
  if (!ignoreAccents) return as;
  if (regex) {
    const pattern = patternIn(text);
    return pattern.length > longest ? as : { ...as, text: pattern };
  }
  const pattern = patternOf(text);
  if (pattern === null) return as;
  if (pattern.length <= longest) return { text: pattern, matchCase, regex: true, made: true };
  // Too long for every letter's own with a mark: the ways the words are written in the document alone.
  const read = (await control.execute("document.text", {})) as string | { text?: string } | null;
  const ways = waysIn(typeof read === "string" ? read : read?.text ?? "", text, matchCase);
  const those = patternFor(ways);
  return ways.length && those.length <= longest ? { text: those, matchCase, regex: true, made: true } : as;
}
const sent = ({ text, matchCase, regex }: Asked) => ({ text, ...(matchCase === undefined ? {} : { matchCase }), ...(regex === undefined ? {} : { regex }) });
/** What takes the place of a match of a pattern the page made: the words alone, none of them a pattern's. */
const instead = (into: string, { made }: Asked) => (made ? into.replace(/[\\$]/gu, (one) => (one === "$" ? "$$" : "\\\\")) : into);

type Shape = { id: number; text?: string | null; table?: { cells?: string[][] }; children?: Shape[]; shapes?: Shape[] };
const within = (shapes: Shape[]): Shape[] => shapes.flatMap((shape) => [shape, ...within(shape.children ?? shape.shapes ?? [])]);

/** The matches of some words in a presentation's slides with marks aside: every way they are written there, sought as it is. */
async function inSlides(control: Control, text: string, matchCase?: boolean): Promise<InSlide[]> {
  const find = async (words: string) => ((await control.execute("text.find", sent({ text: words, matchCase }))) as InSlide[]).filter((one) => one.shape !== null);
  if (patternOf(text) === null) return find(text);
  const { slides = [] } = ((await control.execute("document.inspect")) ?? {}) as { slides?: unknown[] };
  const read = (await together(control, slides.map((_, index): Call => ["slide.inspect", { index }]))) as ({ shapes?: Shape[] } | null)[];
  const shapes = read.map((slide) => within(slide?.shapes ?? []));
  const words = shapes.flat().flatMap((shape) => [shape.text ?? "", ...(shape.table?.cells?.flat() ?? [])]).join("\n");
  const ways = waysIn(words, text, matchCase);
  const found = (await Promise.all(ways.map(async (written) => (await find(written)).map((place) => ({ ...place, written }))))).flat();
  // In the file's order; where one way begins another — a letter, and the letter with a mark written after it — the longer.
  const orders = shapes.map((all) => new Map(all.map(({ id }, n) => [id, n])));
  const order = ({ slide, shape, cell, para, start }: InSlide) => [slide, orders[slide]?.get(shape!) ?? 0, cell?.[0] ?? 0, cell?.[1] ?? 0, para, start];
  const compare = (one: InSlide, other: InSlide) => {
    const [a, b] = [order(one), order(other)];
    const at = a.findIndex((n, index) => n !== b[index]);
    return at < 0 ? other.end - one.end : a[at] - b[at];
  };
  return found.sort(compare).filter((one, n, all) => !n || order(one).some((at, index) => at !== order(all[n - 1])[index]));
}

const isSpan = (place: Span | InSlide): place is Span => typeof place.start === "object";

/** Finds `text`, in the file's order. */
export async function matchesIn(kind: "docx" | "pptx", control: Control, text: string, how: How = {}): Promise<Matches> {
  if (kind === "pptx") {
    const { matchCase, ignoreAccents } = how;
    const none: Matches = { count: 0, first: -1, places: new Map(), asked: { text, matchCase } };
    if (!text) return none;
    const all = ignoreAccents ? await inSlides(control, text, matchCase) : ((await control.execute("text.find", sent({ text, matchCase }))) as InSlide[]).filter((one) => one.shape !== null);
    return { ...none, count: all.length, places: new Map(all.entries()) };
  }
  const asked = await askedOf(control, text, how);
  const none: Matches = { count: 0, first: -1, places: new Map(), asked };
  if (!text) return none;
  const words = sent(asked);
  // From the start of what is chosen, so that the match shown stays as more of it is typed.
  const [, found] = (await together(control, [["select.collapse"], ["edit.find", words]])) as [unknown, { count?: number; matches?: Span[] }];
  if (!found.count) return none;
  // The engine has the next match chosen and says which it is as it steps: on to the next and back.
  const [, back] = (await together(control, [["edit.findNext", words], ["edit.findPrevious", words]])) as { index?: number }[];
  return { ...none, count: found.count, first: back.index ?? 0, places: new Map((found.matches ?? []).entries()) };
}

/** Shows the match at an index, selected and in view; `from` is the one shown before it. */
export async function showMatch(control: Control, matches: Matches, to: number, from = -1): Promise<void> {
  const { count, places } = matches;
  const place = places.get(to);
  if (place && !isSpan(place)) {
    await together(control, [["slide.go", { index: place.slide }],
      ["text.edit", { id: place.shape, at: [place.para, place.start], ...(place.cell ? { cell: place.cell } : {}) }],
      ["text.select", { anchor: [place.para, place.start], caret: [place.para, place.end] }]]);
  } else if (place) {
    await control.execute("select.range", { anchor: place.start, focus: place.end });
  } else if (to < count) {
    const known = [from, 0, 199].filter((one) => places.has(one));
    const [way] = known.flatMap((start) => [{ start, steps: (to - start + count) % count, command: "edit.findNext" }, { start, steps: (start - to + count) % count, command: "edit.findPrevious" }])
      .sort((one, other) => one.steps - other.steps);
    if (!way) return;
    const { start, end } = places.get(way.start) as Span;
    const answers = await together(control, [["select.range", { anchor: start, focus: end }],
      ...Array.from({ length: way.steps }, (): Call => [way.command, sent(matches.asked)]), ["document.selection"]]);
    const { anchor, focus } = answers[answers.length - 1] as { anchor: Pos; focus: Pos };
    places.set(to, { start: anchor, end: focus });
  }
}

/** The match after one or before it, round the end; from none shown, the first or the last. */
export const stepped = (from: number, by: 1 | -1, count: number) => (from < 0 ? (by > 0 ? 0 : count - 1) : (from + by + count) % count);

/** Replaces the match shown, at an index, and shows the one after it; what the file has then, and which is shown. */
export async function replaceMatch(kind: "docx" | "pptx", control: Control, matches: Matches, at: number, into: string, text: string, how: How): Promise<{ matches: Matches; at: number }> {
  const done = (await (kind === "docx" ? control.execute("edit.replace", { ...sent(matches.asked), with: instead(into, matches.asked) })
    : control.execute("text.replace", inPlace(matches, at, into)))) as { selected?: Span | null };
  const now = await matchesIn(kind, control, text, how);
  // What it became may have the words sought in it, as many times as there are more of them now: the one after those.
  const next = at + Math.max(0, now.count - matches.count + 1);
  const to = next < now.count ? next : 0;
  // The word processor says where that is.
  if (done.selected && next < now.count) now.places.set(to, done.selected);
  await showMatch(control, now, to);
  return { matches: now, at: to };
}

/** What replaces a presentation's match at an index: sought there as it is written there. */
function inPlace({ places, asked }: Matches, at: number, into: string): object {
  const { written, ...place } = places.get(at) as InSlide;
  return { ...sent(asked), ...(written === undefined ? {} : { text: written }), with: into, at: place };
}

/** Replaces every match; `control` the engine for one thing done, which one undo takes back. */
export async function replaceMatches(kind: "docx" | "pptx", control: Control, matches: Matches, into: string): Promise<void> {
  const { places, asked } = matches;
  if (kind === "docx") return void (await control.execute("edit.replaceAll", { ...sent(asked), with: instead(into, asked) }));
  // A presentation's engine undoes a command at a time: each way the words are written is replaced by one, wherever it
  // is, where none is sought in what another became, nor in another. Else each match at its own place, from the last.
  const said = (words: string) => (asked.matchCase ? words : words.toLowerCase());
  const has = (words: string, way: string) => said(words).includes(said(way));
  const ways = [...new Set([...places.values()].map((place) => said((place as InSlide).written ?? asked.text)))]
    .sort((one, other) => Number(has(into, other)) - Number(has(into, one)) || other.length - one.length);
  const apart = ways.every((way, n) => !n || (!has(into, way) && !ways.slice(0, n).some((before) => has(way, before))));
  await together(control, apart ? ways.map((way): Call => ["text.replace", { ...sent(asked), text: way, with: into }])
    : [...places.keys()].reverse().map((at): Call => ["text.replace", inPlace(matches, at, into)]));
}
