// The content controls of a Word file — a date, a dropdown, a chip waiting to be filled — as the menus and marks look
// for them, read of the paragraphs they stand in. Asked for one itself, by its tag or at a place, the engine answers
// where there is none by a failure, which it writes in its status line too, in English, where the person sees it as
// the engine is shown whole; a paragraph is there to be read whether it has a control or not.
import { together, type Call, type Control } from "../engineCalls";

export type Place = { story: unknown; path: number[]; off: number };
export type FoundControl = { type?: string; tag?: string; showingPlaceholder?: boolean };

type Marked = { type?: string; control?: { tag?: string; showingPlaceholder?: boolean; kind?: { type?: string } } };
type Read = { paragraph?: { text?: string; objects?: Marked[] } } | null | undefined;

/** The character that stands for each object in a paragraph's text, a control's start and its end among them, and its bytes, which the engine counts in. */
const object = "\uFFFC";
const objectLength = 3;

/** The control a place in a paragraph is in, the innermost; or that beside the place, which its marks are at the edge of. */
export function controlIn(read: Read, off: number): FoundControl | null {
  const { text = "", objects = [] } = read?.paragraph ?? {};
  if (!objects.some(({ type }) => type === "controlStart")) return null;
  const letters = new TextEncoder();
  const controls: { from: number; to: number; found: FoundControl }[] = [];
  const open: number[] = [];
  let at = 0;
  text.split(object).slice(0, -1).forEach((words, n) => {
    at += letters.encode(words).length;
    const { type, control } = objects[n] ?? {};
    // One whose end is in a paragraph after this goes on past this one's.
    if (type === "controlStart") {
      open.push(controls.length);
      controls.push({ from: at, to: Infinity, found: { type: control?.kind?.type, tag: control?.tag, showingPlaceholder: control?.showingPlaceholder } });
    } else if (type === "controlEnd" && open.length) controls[open.pop()!].to = at;
    at += objectLength;
  });
  const inside = [...controls].reverse().find(({ from, to }) => from < off && off <= to);
  return (inside ?? controls.find(({ from }) => from === off) ?? controls.find(({ to }) => to + objectLength === off))?.found ?? null;
}

/** The control at each of some places, null where there is none. */
export async function controlsAt(control: Control, places: Place[]): Promise<(FoundControl | null)[]> {
  const read = (await together(control, places.map(({ path, story }): Call => ["document.paragraph", { path, story }]))) as Read[];
  return places.map(({ off }, n) => controlIn(read[n], off));
}

/** The control the caret is in, and where the caret is; null for none. */
export async function controlHere(control: Control): Promise<{ found: FoundControl | null; at: Place | null }> {
  const { focus = null } = ((await control.execute("document.selection").catch(() => null)) ?? {}) as { focus?: Place | null };
  if (!focus) return { found: null, at: null };
  const read = (await control.execute("document.paragraph", { path: focus.path, story: focus.story }).catch(() => null)) as Read;
  return { found: controlIn(read, focus.off), at: focus };
}
