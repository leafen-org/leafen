// Commands sent to an engine together. An engine answers as it draws its next
// frame everything asked of it by then, in the order it was asked: commands
// that follow one another and need no answer in between are sent at once, so
// that they take a frame whatever their number, and nothing a person types
// comes between them. No more than 64 may wait for an answer: the page's wait
// their turn past those (engineRoom.ts), rather than be turned away.
export type Control = { execute: (command: string, parameters?: object) => Promise<unknown> };
export type Call = [command: string, parameters?: object];

/** How many are sent to a frame: fewer than may wait, so that what else asks the engine meanwhile is heard too. */
export const perFrame = 48;

/** Sends commands in order, as many to a frame as may be; their answers, in that order. */
export async function together(control: Control, calls: Call[]): Promise<unknown[]> {
  const answers: unknown[] = [];
  for (let from = 0; from < calls.length; from += perFrame) {
    answers.push(...(await Promise.all(calls.slice(from, from + perFrame).map(([command, parameters]) => control.execute(command, parameters ?? {})))));
  }
  return answers;
}

/**
 * Once what has changed on the page by now is drawn: what holds the next frame — a document worked out whole — is
 * asked for after it, so that a press shows first. A page out of sight draws nothing, and waits no longer than a moment.
 */
export const drawn = (): Promise<void> => new Promise((next) => {
  const late = window.setTimeout(next, 100);
  window.requestAnimationFrame(() => window.setTimeout(() => (window.clearTimeout(late), next())));
});

type Spot = { story: unknown; path: number[]; off: number };
type Chosen = { anchor: Spot; focus: Spot };
type Read = { paragraph?: { text?: string } } | null;
/** Past any paragraph's end: the engine puts the caret at its end. */
export const END = 1e9;
const same = (one: unknown, other: unknown) => JSON.stringify(one) === JSON.stringify(other);

/** How many letters a paragraph has after a place in it, counted in the bytes the engine counts in. */
export function lettersAfter(text: string, off: number): number {
  return [...new Intl.Segmenter().segment(new TextDecoder().decode(new TextEncoder().encode(text).slice(off)))].length;
}
/** The most of a frame that steps the caret back over the letters after it: with a group's commands and what is read, a frame takes it whole. */
const steps = perFrame / 3;
/** The letters after the caret, where nothing is chosen and few enough of them to step back over; null otherwise. */
function fewAfter(chosen: Chosen, read: Read): number | null {
  if (!same(chosen.anchor, chosen.focus) || read?.paragraph?.text === undefined) return null;
  const letters = lettersAfter(read.paragraph.text, chosen.focus.off);
  return letters > steps ? null : letters;
}

/**
 * Does things at other places of a document than where the person is. Each group of commands goes to where it works
 * first; a frame takes whole groups, and ends with the caret where the person has it, so that what they type meanwhile
 * goes where they type: letters typed are stepped over by those after them, which they don't change, and a press or
 * another key taken in the same frame is followed in the next. Answers what each group's commands did, null for one
 * the engine refused.
 */
export async function aside(control: Control, groups: Call[][]): Promise<unknown[][]> {
  const ask: Control = { execute: (command, parameters) => control.execute(command, parameters).catch(() => null) };
  const answers: unknown[][] = [];
  const where = ({ focus }: Chosen): Call => ["document.paragraph", { path: focus.path, story: focus.story }];
  // Where the caret is to be, and the letters after it, read in a frame before anything is moved: a letter typed by then is before them.
  let at = (await ask.execute("document.selection")) as Chosen | null;
  let after: number | null = null;
  for (let read = false; at && !read; ) {
    const [now, text] = (await together(ask, [["document.selection"], where(at)])) as [Chosen | null, Read];
    read = !now || same(now.focus.path, at.focus.path);
    after = now && read ? fewAfter(now, text) : null;
    at = now;
  }
  // Where it was left last.
  let left = at;
  for (let next = 0; at && (next < groups.length || !same(at, left)); ) {
    const now: Call[][] = [];
    for (let calls = 0; next < groups.length && (!now.length || calls + groups[next].length <= perFrame / 2); calls += groups[next++].length) now.push(groups[next]);
    const back: Call[] = after === null ? [["select.range", { anchor: at.anchor, focus: at.focus }]]
      : [["caret.set", { pos: { ...at.focus, off: END } }], ...Array.from({ length: after }, (): Call => ["caret.left"])];
    const told = await together(ask, [["document.selection"], where(at), ...now.flat(), ...back, ["document.selection"], where(at)]);
    for (let from = 2, n = 0; n < now.length; from += now[n++].length) answers.push(told.slice(from, from + now[n].length));
    const [before, had] = told as [Chosen | null, Read];
    const [put, has] = told.slice(-2) as [Chosen | null, Read];
    if (!before || !put) break;
    const typed = after !== null && same(before.focus.path, at.focus.path) && fewAfter(before, had) === after;
    if (same(before, left) || typed) [at, after] = [put, fewAfter(put, has)];
    else [at, after] = [before, null];
    left = put;
  }
  return answers;
}
