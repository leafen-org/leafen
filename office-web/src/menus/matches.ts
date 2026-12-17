// What a search found in a document or a presentation, and how a match is
// shown. A presentation says where each is; the word processor where the
// first 200 are, and steps from one to the next: the rest are reached from
// the nearest whose place is known, round the file's end too, the steps sent
// together (engineCalls.ts).
import { together, type Call, type Control } from "../engineCalls";

type Pos = { story: string; path: number[]; off: number };
type Span = { start: Pos; end: Pos };
type InSlide = { slide: number; shape: number | null; cell: [number, number] | null; para: number; start: number; end: number };
/**
 * The matches of some words: how many, where those are whose place is known,
 * and which is shown first, as the original's: a document's at the caret or
 * the next after it, and none of a presentation's (-1) till one is asked for.
 */
export type Matches = { count: number; first: number; places: Map<number, Span | InSlide>; text: string; how: object };

const isSpan = (place: Span | InSlide): place is Span => typeof place.start === "object";

/** Finds `text`, in the file's order. */
export async function matchesIn(kind: "docx" | "pptx", control: Control, text: string, how: object = {}): Promise<Matches> {
  const none: Matches = { count: 0, first: -1, places: new Map(), text, how };
  if (!text) return none;
  if (kind === "pptx") {
    const found = (await control.execute("text.find", { text, ...how })) as InSlide[];
    const all = Array.isArray(found) ? found.filter((one) => one.shape !== null) : [];
    return { ...none, count: all.length, places: new Map(all.entries()) };
  }
  // From the start of what is chosen, so that the match shown stays as more of it is typed.
  const [, found] = (await together(control, [["select.collapse"], ["edit.find", { text, ...how }]])) as [unknown, { count?: number; matches?: Span[] }];
  if (!found.count) return none;
  // The engine has the next match chosen and says which it is as it steps: on to the next and back.
  const [, back] = (await together(control, [["edit.findNext", { text, ...how }], ["edit.findPrevious", { text, ...how }]])) as { index?: number }[];
  return { ...none, count: found.count, first: back.index ?? 0, places: new Map((found.matches ?? []).entries()) };
}

/** Shows the match at an index, selected and in view; `from` is the one shown before it. */
export async function showMatch(control: Control, matches: Matches, to: number, from = -1): Promise<void> {
  const { count, places, text, how } = matches;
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
      ...Array.from({ length: way.steps }, (): Call => [way.command, { text, ...how }]), ["document.selection"]]);
    const { anchor, focus } = answers[answers.length - 1] as { anchor: Pos; focus: Pos };
    places.set(to, { start: anchor, end: focus });
  }
}

/** The match after one or before it, round the end; from none shown, the first or the last. */
export const stepped = (from: number, by: 1 | -1, count: number) => (from < 0 ? (by > 0 ? 0 : count - 1) : (from + by + count) % count);

/** Replaces the match shown, at an index, and shows the one after it; what the file has then, and which is shown. */
export async function replaceMatch(kind: "docx" | "pptx", control: Control, matches: Matches, at: number, into: string): Promise<{ matches: Matches; at: number }> {
  const { text, how } = matches;
  const place = matches.places.get(at);
  const asked = { text, with: into, ...how };
  const done = (await (kind === "docx" ? control.execute("edit.replace", asked) : control.execute("text.replace", { ...asked, at: place }))) as { selected?: Span | null };
  const now = await matchesIn(kind, control, text, how);
  // What it became may have the words sought in it, as many times as there are more of them now: the one after those.
  const next = at + Math.max(0, now.count - matches.count + 1);
  const to = next < now.count ? next : 0;
  // The word processor says where that is.
  if (done.selected && next < now.count) now.places.set(to, done.selected);
  await showMatch(control, now, to);
  return { matches: now, at: to };
}
