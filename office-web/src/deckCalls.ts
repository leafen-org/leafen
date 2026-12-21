// What the page does to a slide the person isn't at: a presentation's engine
// changes only what is on the slide shown. The slide is gone to, changed and
// left within the frame the engine draws next, and the person is back on
// theirs, writing where they were, so that neither what they see nor what
// they type goes anywhere (engineCalls.ts's aside, of a document).
import { endLetter } from "./composing";
import { lettersAfter, perFrame, together, type Call, type Control } from "./engineCalls";

type Place = [paragraph: number, off: number];
type Writing = { anchor: Place; caret: Place; shape: number; cell?: [number, number]; notes?: boolean };
type Deck = { selection: { slide: number; slides?: number[]; shapes?: number[]; text: Writing | null }; slides: { id: number }[] };
type Slide = { notes?: string; shapes?: { id: number; text?: string; table?: { cells: string[][] } }[] };

/** The paragraph the person writes in, as far as it is told. */
function writtenIn({ shapes = [], notes }: Slide, { shape, cell, notes: inNotes, caret }: Writing): string | undefined {
  const of = shapes.find(({ id }) => id === shape);
  const text = inNotes ? notes : cell ? of?.table?.cells[cell[0]]?.[cell[1]] : of?.text;
  return text?.split("\n")[caret[0]];
}

/** What puts the person back: on their slide, with what they have chosen there, or writing. Letters typed by then are before the caret, which is told from its paragraph's end. */
function back({ selection: { slide, slides = [], shapes = [], text } }: Deck, written: string | undefined): Call[] {
  const go: Call[] = [["slide.go", { index: slide }]];
  if (!text) {
    if (slides.length > 1) go.push(["slide.selectSlides", { ids: slides }]);
    if (shapes.length) go.push(["selection.select", { ids: shapes }]);
    return go;
  }
  const { anchor, caret, shape, cell, notes } = text;
  go.push(["text.edit", { ...(notes ? { notes } : { id: shape }), ...(cell ? { cell } : {}), at: caret }]);
  const after = written === undefined ? perFrame : lettersAfter(written, new TextEncoder().encode([...written].slice(0, caret[1]).join("")).length);
  if (String(anchor) !== String(caret)) go.push(["text.select", { anchor, caret }]);
  else if (after <= perFrame / 2) go.push(["text.move", { to: "paraEnd" }], ...Array.from({ length: after }, (): Call => ["text.move", { to: "left" }]));
  return go;
}

/** Does things on one of a presentation's slides, by its number, the person left where they are. Answers what each did, null for one the engine refused. */
export async function onSlide(control: Control, index: number, calls: Call[]): Promise<unknown[]> {
  const ask: Control = { execute: (command, parameters) => control.execute(command, parameters).catch(() => null) };
  // A letter being put together is the slide's only once it is done: left half made, it was written twice.
  await endLetter();
  const [deck, slide] = (await together(ask, [["document.inspect"], ["slide.inspect"]])) as [Deck | null, Slide | null];
  if (!deck || deck.selection.slide === index) return together(ask, calls);
  const { selection: { text } } = deck;
  const told = await together(ask, [["slide.go", { index }], ...calls, ...back(deck, text && slide ? writtenIn(slide, text) : undefined)]);
  return told.slice(1, 1 + calls.length);
}
