/**
 * Where a key, an edit or a field meets an input method's composition — the
 * one place, for every app's screens: the documents', the messenger's, the
 * drive's, the office's and the platform's. Korean, Japanese, Chinese,
 * Vietnamese, a Mac's ⌥ accents and a phone keyboard's words are typed
 * through a composition: the letters being composed are the input method's
 * until it ends them, and so is every key it takes meanwhile (keyCode 229,
 * "Process", isComposing).
 *
 * Browsers end a composition differently, and a key that writes a field's
 * value — sends it, confirms it, moves to another cell, closes it with Esc —
 * must find what was typed already in the field's value whichever way it
 * ended. macOS Chrome's Korean (recorded 2026-11-19 on a person's machine)
 * ends each syllable and starts the next in one key press
 * (compositionend, then compositionstart in the same task), and sends an
 * Enter typed while composing as keydown 229, compositionend and keydown 13
 * together; Safari and the Mac app (WebKit) end a composition before the key
 * that ended it comes: compositionend, then its keydown not composing — the
 * key's own code where the input method passed it on (the Korean input
 * method's Enter in marked-text mode, 13, recorded 2026-11-21 in the app's
 * WebKit), 229 where it kept it; Windows sends
 * every key the input method takes as 229 "Process" first. A field that
 * published its words a frame after a composition ended sent a comment with
 * the words up to its last pause: "내가 눈지아니" sent as "내가".
 *
 * So:
 *  - `imeComposing` is the composition check: a key event, an input event
 *    or an editor's view (`imeStarting` and `imeContinuing` part the input
 *    method's first key from those after it, where a key starts typing);
 *  - `fieldKey` is a key's way into a field: while composing it is the
 *    input method's ("ime", nothing done), otherwise a key that ends, sends,
 *    confirms or moves (Enter, Escape, Tab) has the field's words published
 *    at once — not a frame later — before its meaning comes back;
 *  - `fieldGivesUp` is Escape where something is lost by it — an edit left,
 *    a window closed over its words, what is unread read —, which the Escape
 *    that ended a word is not (`endedWord`); where a list alone closes,
 *    `fieldEscape` hears that one too;
 *  - `compositionEnds` publishes what a composition finished before the next
 *    one can start, only the syllable still being composed waiting;
 *  - a key that ended a composition and is not the input method's goes to
 *    an editor's keys in WebKit as in Chrome, past ProseMirror's own guard
 *    for Safari (web/src/components/editor/compositionEndKey.ts).
 *
 * web/scripts/check-composition-keys.mjs keeps every composition check,
 * every Enter and every Escape heard where words are written going through
 * here, in every app's screens.
 */

/** A key event (DOM or React's), an input event or an editor's view (ProseMirror's `composing`). */
export type CompositionSource = {
  key?: string;
  keyCode?: number;
  isComposing?: boolean;
  nativeEvent?: { isComposing?: boolean; keyCode?: number; key?: string };
  composing?: boolean;
} | null | undefined;

type SourceFields = NonNullable<CompositionSource>;

/**
 * A field of the source, read only when the source has it. An editor's view
 * not mounted yet, or taken down (a title's field gone while its save was
 * answered), is tiptap's stand-in: it mimics `composing` (false) and throws
 * on any other field it is asked for, an event's among them. Asked with
 * `in`, it answers without throwing, so such a view is "not composing".
 */
function field<K extends keyof SourceFields>(source: SourceFields, key: K): SourceFields[K] {
  return key in source ? source[key] : undefined;
}

/** Whether the event or editor is the input method's now: a composition runs, or the input method took the key. */
export function imeComposing(source: CompositionSource): boolean {
  if (!source) return false;
  const native = field(source, "nativeEvent");
  return Boolean(field(source, "composing") || field(source, "isComposing") || native?.isComposing
    || field(source, "key") === "Process" || native?.key === "Process"
    || field(source, "keyCode") === 229 || native?.keyCode === 229);
}

/**
 * The input method's first key: one it takes (229, "Process") with no
 * composition running yet — typing begins, as a held cell starts editing at it.
 */
export function imeStarting(source: CompositionSource): boolean {
  if (!source || !imeComposing(source)) return false;
  return !field(source, "composing") && !field(source, "isComposing") && !field(source, "nativeEvent")?.isComposing;
}

/**
 * A composition runs already: the key or input goes on with it. Where a key
 * starts typing — into a chosen cell, into what typing is held for — the
 * input method's first key types as a letter does, and only the keys after
 * it are the composition's.
 */
export function imeContinuing(source: CompositionSource): boolean {
  return imeComposing(source) && !imeStarting(source);
}

/** What Enter does in a field. */
export type EnterMeaning = "send" | "newline" | "confirm";

/**
 * A key's meaning to a field once it passes the boundary: "ime" while it is
 * the input method's; Enter's as the field gives it; "escape" and "tab";
 * "other" for every other key (letters, arrows, shortcuts), which publish nothing.
 */
export type FieldKeyMeaning = "ime" | EnterMeaning | "escape" | "tab" | "other";

type KeyLike = NonNullable<CompositionSource> & { key: string };

/**
 * A key reaching a field. While an input method composes, the key is its
 * ("ime"): the field does nothing with it. Otherwise a key that writes the
 * field's value — Enter, Escape, Tab — first has the words the field holds
 * published now (`publish`: the field's own, as a rich field's engine
 * publishes them), and then its meaning comes back; Enter's is `enter`
 * ("confirm" unless given). A field whose value is read from its element
 * (an input's `value`) has nothing to publish.
 */
export function fieldKey(event: KeyLike, field: {
  publish?: () => unknown;
  enter?: EnterMeaning | ((event: KeyLike) => EnterMeaning);
} = {}): FieldKeyMeaning {
  if (imeComposing(event)) return "ime";
  const key = event.key;
  if (key !== "Enter" && key !== "Escape" && key !== "Tab") return "other";
  field.publish?.();
  if (key === "Escape") return "escape";
  if (key === "Tab") return "tab";
  return typeof field.enter === "function" ? field.enter(event) : field.enter ?? "confirm";
}

/** Enter that is the field's (not the input method's), its words published first: `fieldKey` for Enter. */
export function fieldEnter(event: KeyLike, publish?: () => unknown): boolean {
  return event.key === "Enter" && fieldKey(event, { publish }) !== "ime";
}

/** Escape that is the field's, not the input method's (whose Escape drops what it composes). */
export function fieldEscape(event: KeyLike, publish?: () => unknown): boolean {
  return event.key === "Escape" && fieldKey(event, { publish }) === "escape";
}

/** How long after a word's end its key may still come: a browser's own delay, less than any hand's. */
const SAME_PRESS_MS = 50;

/** The Escapes whose press ended a word, as they are heard. */
const wordEnders = new WeakSet<Event>();

// Safari, the Mac app's and a phone app's window, and every browser of an iPhone or iPad.
const WEBKIT = typeof navigator !== "undefined" && /Apple Computer/u.test(navigator.vendor);
const HELD_WITH_ANOTHER = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);

/** Whether an input is Safari's Korean, typed in place: a letter put in, or the syllable it makes put over it. */
function typedInPlace(event: Event): boolean {
  const { inputType, data, dataTransfer } = event as InputEvent;
  if (inputType !== "insertText" && inputType !== "insertReplacementText") return false;
  // What is put over other words in an editor is told by its dataTransfer, if at all.
  const put = data ?? dataTransfer?.getData("text/plain");
  return put ? /[\u1100-\u11ff\u3130-\u318f\uac00-\ud7a3]$/u.test(put) : inputType === "insertReplacementText";
}

/**
 * Hears, before anyone else on a window, which Escapes ended a word. One press
 * gives two keys where the input method passes the key on: macOS Chrome's
 * Korean an Escape of its own (229), the composition's end and an Escape not
 * composing (27), as its Enter does; Windows the same, its first "Process";
 * WebKit and Android no first one, the word's end and then the key. The second
 * is known by the first, or by the word that ended as it was pressed, and as
 * long as the key is held the ones it repeats are the same press.
 *
 * Safari types Korean in place and tells of no composition (inPlace): its one
 * Escape ends the word where nothing came between the last letter and it — no
 * other key, press or field. A word finished already looks the same, and takes
 * one more Escape too: nothing is lost by that.
 */
export function hearWordEnders(target: Window, inPlace = WEBKIT): void {
  let press: "" | "taken" | "passed" = "", ended = -Infinity, typing = false;
  if (inPlace) {
    target.addEventListener("input", (event) => { typing = typedInPlace(event); }, true);
    for (const kind of ["pointerdown", "focusin"]) target.addEventListener(kind, () => { typing = false; }, true);
  }
  const escape = (event: KeyboardEvent) => event.key === "Escape" || event.code === "Escape";
  target.addEventListener("compositionend", (event) => { ended = event.timeStamp; }, true);
  target.addEventListener("keyup", (event) => { if (press === "taken" || escape(event)) press = ""; }, true);
  target.addEventListener("keydown", (event) => {
    const word = typing;
    if (!HELD_WITH_ANOTHER.has(event.key)) typing = false;
    if (imeComposing(event)) press = escape(event) ? "taken" : "";
    else if (event.key !== "Escape") press = "";
    else if (event.repeat ? press !== "" : press === "taken" || word || event.timeStamp - ended < SAME_PRESS_MS) {
      press = "passed";
      wordEnders.add(event);
    } else press = "";
  }, true);
}

if (typeof window !== "undefined") hearWordEnders(window);

/** Whether an Escape is the input method's as well: its press ended the word being composed, which it did already. */
export function endedWord(event: KeyLike): boolean {
  return wordEnders.has((event.nativeEvent ?? event) as Event);
}

/**
 * Escape that gives something up: `fieldEscape`, but not the one whose press
 * ended a word. That press was for the word: what was written, or a mark, goes
 * by the next.
 */
export function fieldGivesUp(event: KeyLike, publish?: () => unknown): boolean {
  return fieldEscape(event, publish) && !endedWord(event);
}

/**
 * An editor field's compositionend: `ended` runs once the editor has taken
 * the composition's end (its own compositionend handler runs after the
 * field's and reads the last of the composed words in a microtask), and
 * before a next composition can start — macOS Chrome's Korean starts it in
 * the same task — and once more a frame later, for a browser whose last
 * input of the composition comes after its end (Safari). `ended` runs only
 * while no composition runs; what it publishes is the field's to compare.
 */
export function compositionEnds(view: () => { composing: boolean } | null, ended: () => void) {
  // A run asked for before `stop` is called off; a later end asks again.
  let frame = 0, asked = 0;
  const run = (ask: number) => {
    const current = view();
    if (ask === asked && current && !imeComposing(current)) ended();
  };
  return {
    ended() {
      const ask = ++asked;
      queueMicrotask(() => queueMicrotask(() => run(ask)));
      if (frame) cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => { frame = 0; run(ask); });
    },
    /**
     * Ends a composition its editor let go of itself, whose end will not
     * come: Android's editor (ProseMirror) lets one go after five quiet
     * seconds, and a phone keyboard's word left that way — the tools
     * scrolled, a sheet taking the focus — heard no compositionend, what was
     * held for it waiting for the next word typed. Asked where a field holds
     * something for a composition; `ended` runs as an end's would, unless an
     * end is under way or the editor composes.
     */
    settle() {
      if (!frame) run(asked);
    },
    /** Calls off what an end asked for (its field taken down, its editor's view gone). */
    stop() {
      asked += 1;
      if (frame) cancelAnimationFrame(frame);
      frame = 0;
    },
  };
}
