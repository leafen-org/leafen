// What is typed between a press that makes something to write in (a new canvas, a new list) and that thing's coming: the
// server is asked, its screen's code may be read, and only then is there a field. Typed meanwhile, the keys went to the
// page and nowhere. They are taken by a field of the page's own, unseen, so that an input method makes its syllables in
// it as anywhere, and go into the new thing's field as that takes the caret — never into another: only the place that
// says it is the one waited for (typedInto) is given them, and one who has gone to write elsewhere keeps the keys there.
import { imeComposing } from "./fieldKeyBoundary";
import { waitsHere } from "./waitingWords";

/** The keys rest this long before the caret goes on: between two letters, the second would come first. */
const restMs = 150;
/** A syllable still being made is waited for this long after its last key. */
const madeMs = 500;
/** Nothing that was asked for takes longer: what was typed for it has no place any more. */
const mostMs = 60_000;
/** Its place there, the caret is in it by now: one that comes to be written in later is another. */
const readyMs = 1_000;

type Hold = { field: HTMLTextAreaElement; stop: () => void; rests: () => number; ready: () => void; give: () => void };
let hold: Hold | null = null;

const takesWords = (at: Element | null): at is HTMLElement =>
  at instanceof HTMLInputElement || at instanceof HTMLTextAreaElement || (at instanceof HTMLElement && at.isContentEditable);

/** Whether anything typed now waits for its place. */
export const typingHeld = () => hold !== null;

/** The place waited for went before it had the caret: what was typed for it has none. */
export const letTypingGo = () => hold?.stop();

/** Whether the focus is where what is typed waits, and in no box a person writes in. */
export const typedAheadIn = (at: Element | null) => at !== null && at === hold?.field;

/** Takes what is typed from now on, till its place comes (typedInto); answers what ends it, for one that doesn't come. */
export function holdTyping(label: string): () => void {
  hold?.stop();
  // A touch screen's keyboard rises with the focus: it waits for the field itself.
  if (!waitsHere()) return () => undefined;
  const field = document.createElement("textarea");
  field.setAttribute("aria-label", label);
  field.autocomplete = "off";
  field.spellcheck = false;
  field.style.cssText = "position:fixed;top:0;inset-inline-start:0;width:1px;height:1px;padding:0;border:0;opacity:0;pointer-events:none;resize:none";
  const over = new AbortController(), heard = { signal: over.signal };
  let last = 0, making = false, ready = false, away = false;
  const stop = () => {
    over.abort();
    window.clearTimeout(most);
    if (hold?.field === field) hold = null;
    field.remove();
  };
  const most = window.setTimeout(stop, mostMs);
  field.addEventListener("keydown", (event) => {
    last = Date.now();
    making = imeComposing(event);
    if (event.key === "Tab") event.preventDefault();
  }, heard);
  // Not every input method sends a key for each letter of a syllable: the syllable's own changes count as well.
  for (const step of ["compositionstart", "compositionupdate"] as const) field.addEventListener(step, () => ((last = Date.now()), (making = true)), heard);
  field.addEventListener("compositionend", () => (making = false), heard);
  // What was pressed gives the focus back as it closes, and what is left of the page loses it: it is taken again. One
  // who presses elsewhere, or a box that opens to be written in, has it.
  // Once its place is there, one who presses goes on where they pressed, and nothing typed for the place goes into that.
  document.addEventListener("pointerdown", () => (ready ? stop() : (away = true)), { ...heard, capture: true });
  field.addEventListener("blur", () => window.queueMicrotask(() => {
    if (hold?.field === field && !away && document.hasFocus() && !takesWords(document.activeElement)) field.focus({ preventScroll: true });
  }), heard);
  // Seen to have the focus, its place has what was typed; the field has the keys, and stays, until then.
  const give = () => {
    if (!ready || hold?.field !== field || document.activeElement === field || !takesWords(document.activeElement)) return;
    const typed = field.value;
    stop();
    put(typed);
  };
  // Its caret is put in it as it takes the focus, and what was typed goes in after that.
  document.addEventListener("focusin", () => window.queueMicrotask(give), heard);
  document.body.append(field);
  hold = { field, stop, give, ready: () => ((ready = true), void window.setTimeout(stop, readyMs)), rests: () => (last ? last + (making ? madeMs : restMs) - Date.now() : 0) };
  field.focus({ preventScroll: true });
  return stop;
}

/**
 * The place waited for is there: `caret` puts the caret in it, and what was typed on the way goes in. With nothing waiting,
 * `caret` alone. It moves the focus itself, not a frame later: a syllable begun in between would be made in two places.
 */
export function typedInto(caret: () => void): void {
  const from = hold;
  if (!from) return caret();
  const rest = from.rests();
  if (rest > 0) return void window.setTimeout(() => (hold === from ? typedInto(caret) : caret()), rest);
  // The field stays though nothing was typed yet: a place that takes the focus a frame later left the keys to the page till then.
  from.ready();
  caret();
  // A window that isn't in front moves its focus and says nothing of it.
  window.queueMicrotask(from.give);
}

// As typed there: a new line is an Enter, which may lead on to another field a few frames later, that takes the rest.
function put(typed: string) {
  const [line = "", ...rest] = typed.split("\n");
  if (line) document.execCommand("insertText", false, line);
  if (!rest.length) return;
  document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", code: "Enter", keyCode: 13, which: 13, bubbles: true, cancelable: true }));
  const go = (frames: number) => {
    if (takesWords(document.activeElement)) put(rest.join("\n"));
    else if (frames) window.requestAnimationFrame(() => go(frames - 1));
  };
  go(20);
}
