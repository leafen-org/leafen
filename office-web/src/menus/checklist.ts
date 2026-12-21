// A document's checklist, as the original's toolbar makes one: each line of
// it starts with a box to tick; Enter at the end of an item starts the next
// with its own box, and Enter in an empty one ends the list; a ticked item's
// words are struck through — or, a checklist of the kind that isn't, left as
// they are: its boxes say so by their tag. The boxes are Word's own check box controls
// (w14:checkbox), which Word opens as boxes to tick too, ticked with "☑"
// (U+2611) — a mark the editor's faces have, where Word's default "☒"
// isn't. The engine ticks a box pressed itself; the page strikes its words
// through after. Offsets are the engine's, counted in UTF-8 bytes. An item
// in a table's cell is the engine's alone: Enter and a tick there do as
// Word's.
//
// The engine has an Enter as it comes and the page's part follows a few
// frames later, while the person types on: what the page does to a paragraph
// goes to the engine in one frame (engineCalls.ts), and the caret is put back
// by what is after it, which letters typed meanwhile don't change. An Enter or a
// tick and what the page does after it are one thing to undo (oneUndo.ts),
// unless the person typed in between.
import { END, lettersAfter, perFrame, together, type Call, type Control } from "../engineCalls";
import { asOne } from "../pageEngine";

type Pos = { story: string; path: number[]; off: number };
type Selection = { anchor: Pos; focus: Pos };
type Paragraph = {
  paragraph?: {
    text?: string;
    runs?: { len: number; props?: { strike?: boolean } }[];
    objects?: { type: string; control?: { tag?: string; kind?: { type?: string; checked?: boolean } } }[];
  };
};

const encoder = new TextEncoder();
const bytes = (text: string) => encoder.encode(text).length;
// A box: the control's start, its mark and its end, then a space before the item's words.
const OBJECT = "\uFFFC";
const boxLength = bytes(`${OBJECT}☐${OBJECT} `);

async function paragraphsAt(control: Control, paths: number[][]): Promise<Paragraph[]> {
  return (await together({ execute: (command, parameters) => control.execute(command, parameters).catch(() => ({})) }, paths.map((path): Call => ["document.paragraph", { path }]))) as Paragraph[];
}

/** The tag of a box whose item isn't struck through as it is ticked. */
export const PLAIN = "checklist-plain";

/** The box a paragraph starts with, or null; `plain` where its item isn't struck through. */
function boxOf(found: Paragraph | undefined): { checked: boolean; plain: boolean } | null {
  const text = found?.paragraph?.text ?? "";
  const first = found?.paragraph?.objects?.[0];
  if (!text.startsWith(OBJECT) || first?.type !== "controlStart" || first.control?.kind?.type !== "checkBox") return null;
  return { checked: Boolean(first.control.kind.checked), plain: first.control.tag === PLAIN };
}

/** Where an item's words start, after its box and the space after it. */
function wordsStart(found: Paragraph): number {
  const text = found.paragraph?.text ?? "";
  const end = text.indexOf(OBJECT, 1);
  return bytes(text.slice(0, end + 1)) + (text[end + 1] === " " ? 1 : 0);
}

const lengthOf = (found: Paragraph) => (found.paragraph?.runs ?? []).reduce((sum, run) => sum + run.len, 0);

/** What puts a box before a paragraph's words, of a plain checklist's or not; the caret is left in it. */
function boxed(story: string, path: number[], plain = false): Call[] {
  const at = (off: number) => ({ pos: { story, path, off } });
  return [["caret.set", at(0)], ["text.insert", { text: " " }], ["caret.set", at(0)], ["developer.checkBox", plain ? { tag: PLAIN } : {}],
    ["caret.set", at(bytes(OBJECT))], ["developer.properties", { checkedSymbol: "☑" }]];
}

/** Takes the boxes of items away, and what struck their words through. */
async function unboxed(control: Control, story: string, paths: number[][]): Promise<void> {
  await together(control, paths.map((path): Call => ["developer.removeControl", { at: { story, path, off: bytes(OBJECT) } }]));
  // What the control leaves, its mark and the space after it, goes too.
  const marks = (await paragraphsAt(control, paths)).map((left) => bytes((left.paragraph?.text ?? "").match(/^[☐☑☒] ?/u)?.[0] ?? ""));
  await inFrames(control, paths.map((path, n): Call[] => {
    const range = (to: number): Call => ["select.range", { anchor: { story, path, off: 0 }, focus: { story, path, off: to } }];
    return [...(marks[n] ? [range(marks[n]), ["text.insert", { text: "" }] as Call] : []), range(END), ["format.strikethrough", { value: false }]];
  }));
}

/** Sends groups of commands, as many whole groups to a frame as it takes: a group is never cut between two. */
async function inFrames(control: Control, groups: Call[][]): Promise<void> {
  for (let next = 0; next < groups.length; ) {
    const calls = [...groups[next++]];
    while (next < groups.length && calls.length + groups[next].length <= perFrame) calls.push(...groups[next++]);
    await together(control, calls);
  }
}

/**
 * The toolbar's checklist: the paragraphs chosen made items — struck through as they are ticked, or not —, or, all
 * being items already, plain again.
 */
export async function toggleChecklist(control: Control, strike = true): Promise<void> {
  const { anchor, focus } = (await control.execute("document.selection")) as Selection;
  const flat = anchor.path.length === 1 && focus.path.length === 1 && anchor.story === focus.story;
  const paths = flat
    ? Array.from({ length: Math.abs(focus.path[0] - anchor.path[0]) + 1 }, (_, n) => [Math.min(anchor.path[0], focus.path[0]) + n])
    : [focus.path];
  const found = await paragraphsAt(control, paths);
  // What is no paragraph among them, a table, stays as it is.
  const words = paths.filter((_, n) => found[n].paragraph);
  const plain = paths.filter((_, n) => found[n].paragraph && !boxOf(found[n]));
  if (plain.length) await inFrames(control, plain.map((path) => boxed(focus.story, path, !strike)));
  else await unboxed(control, focus.story, words);
  await control.execute("caret.set", { pos: { story: focus.story, path: paths[paths.length - 1], off: END } });
}

/** The caret put back where it was in a paragraph since changed before it, by the letters after it. */
function caretBack({ story, path, off }: Pos, found: Paragraph, longer: number): Call[] {
  const letters = lettersAfter(found.paragraph?.text ?? "", off);
  // So many letters after it that stepping back over them takes more than the frame: where it was when last read.
  if (letters > perFrame / 2) return [["caret.set", { pos: { story, path, off: off + longer } }]];
  return [["caret.set", { pos: { story, path, off: END } }], ...Array.from({ length: letters }, (): Call => ["caret.left"])];
}

/** The engine's steps the page finishes, by its names for them: a box ticked, and an Enter. */
const ticked = "Toggle Check Box";
const entered = "New Paragraph";

type Block = { index: number; type: string; text?: string; objects?: NonNullable<Paragraph["paragraph"]>["objects"]; len?: number; runs?: { start: number; end: number; props?: { strike?: boolean } }[] };

/** Strikes ticked items' words through, and unticked ones' back: all a document has that aren't as their boxes say. */
async function strikeAsTicked(control: Control & { docInspect?: () => Promise<unknown> }): Promise<void> {
  const { undo = [] } = (await control.execute("edit.undoHistory")) as { undo?: string[] };
  if (undo[0] !== ticked) return;
  const { blocks = [] } = ((await control.docInspect?.()) ?? {}) as { blocks?: Block[] };
  const wrong = blocks.flatMap((block) => {
    const first = block.objects?.[0];
    if (block.type !== "paragraph" || first?.type !== "controlStart" || first.control?.kind?.type !== "checkBox" || !/^[☐☑☒]/u.test(block.text ?? "")) return [];
    if (first.control.tag === PLAIN) return [];
    const checked = Boolean(first.control.kind.checked), end = block.len ?? 0;
    const start = boxLength - (block.text?.[1] === " " ? 0 : 1);
    const struck = (block.runs ?? []).reduce((sum, run) => sum + (run.props?.strike ? Math.max(0, run.end - Math.max(run.start, start)) : 0), 0);
    return end > start && (checked ? struck < end - start : struck > 0) ? [{ path: [block.index], start, checked }] : [];
  });
  if (!wrong.length) return;
  const { anchor, focus } = (await control.execute("document.selection")) as Selection;
  await inFrames(asOne(control, ticked), wrong.map(({ path, start, checked }): Call[] => [
    ["select.range", { anchor: { story: "body", path, off: start }, focus: { story: "body", path, off: END } }],
    ["format.strikethrough", { value: checked }],
    ["select.range", { anchor, focus }],
  ]));
}

/**
 * Keeps a document's checklists as the original does while it is edited:
 * the next item's box after Enter, an empty item's Enter ending the list,
 * and a ticked item struck through. Returns what stops it.
 */
export function keepChecklists(control: Control & { docInspect?: () => Promise<unknown> }, stage: () => HTMLElement | null): () => void {
  /** The Enters the engine has had and the page hasn't followed yet. */
  let enters = 0;
  let pressed = false;
  /** Whether a key that isn't a letter, or a press, has come since the paragraphs were read: they aren't what was read. */
  let stale = false;
  let working = false;
  const inFile = (target: EventTarget | null) => target instanceof Node && Boolean(stage()?.contains(target));
  const follow = async () => {
    for (let left = 0, tries = 0; tries < 40; tries += 1) {
      left += enters;
      enters = 0;
      stale = false;
      if (!left) return;
      let { focus } = (await control.execute("document.selection")) as Selection;
      if (focus.path.length !== 1 || focus.path[0] === 0) return;
      const first = Math.max(0, focus.path[0] - left);
      // The caret read again in the frame its paragraph is, as a letter may have come between.
      const [again, found] = await Promise.all([control.execute("document.selection") as Promise<Selection>,
        paragraphsAt(control, Array.from({ length: focus.path[0] - first + 1 }, (_, n) => [first + n]))]);
      focus = again.focus;
      if (stale) continue;
      const item = found.findIndex((one, n) => n < found.length - 1 && boxOf(one) && !boxOf(found[n + 1]));
      if (item < 0) return;
      const next = [first + item + 1], here = item + 1 === found.length - 1;
      const current = found[found.length - 1];
      const ends = wordsStart(found[item]) >= lengthOf(found[item]) && !(here && focus.off < lengthOf(current));
      const one = asOne(control, entered);
      if (ends) {
        // Enter in an empty item: it goes, and the list ends with the line the Enter made, plain.
        await together(one, [["select.range", { anchor: { story: focus.story, path: [first + item], off: 0 }, focus: { story: focus.story, path: next, off: 0 } }],
          ["text.delete"], ...caretBack({ ...focus, path: [focus.path[0] - 1] }, current, 0)]);
      } else {
        await together(one, [...boxed(focus.story, next, boxOf(found[item])?.plain), ...caretBack(focus, current, here ? boxLength : 0)]);
      }
      left = focus.path[0] - next[0];
    }
  };
  const work = () => {
    if (working) return;
    working = true;
    void (async () => {
      while (enters || pressed) {
        if (enters) await follow();
        if (!pressed) continue;
        pressed = false;
        await strikeAsTicked(control);
      }
    })().catch(() => undefined).finally(() => (working = false));
  };
  const key = (event: KeyboardEvent) => {
    if (!inFile(event.target) || event.isComposing) return;
    const held = event.metaKey || event.ctrlKey || event.altKey;
    if (held || (event.key.length > 1 && !["Shift", "Process", "Unidentified"].includes(event.key))) stale = true;
    if (event.key !== "Enter" || event.shiftKey || held) return;
    enters += 1;
    window.setTimeout(work);
  };
  const press = (event: PointerEvent) => {
    if (!inFile(event.target)) return;
    stale = true;
    pressed = true;
    // The engine ticks the box as it takes the press, in the frame after it.
    window.setTimeout(work, 40);
  };
  document.addEventListener("keydown", key, true);
  document.addEventListener("pointerup", press, true);
  return () => {
    document.removeEventListener("keydown", key, true);
    document.removeEventListener("pointerup", press, true);
  };
}
