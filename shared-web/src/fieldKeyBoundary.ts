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
 *    one can start, only the syllable still being composed waiting; a word
 *    ended by a key that leaves the field is published once that key has moved
 *    the focus (web/src/lib/keyBehindWord.ts);
 *  - a Tab that comes once, in the middle of the word it ends, is pressed
 *    again as itself once the word has ended (`hearTabInAWord`);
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

// What the browser puts Tab on: what takes the focus in the page's order, shown and not shut.
const TAB_STOPS = "a[href], button, input, select, textarea, summary, [tabindex], [contenteditable='true'], [contenteditable='plaintext-only']";

// Presses a key where the focus is, as the person pressed it there; what nothing there takes moves the focus on, as the browser's Tab does.
function pressTab(keydown: KeyboardEventInit) {
  const at = document.activeElement ?? document.body, key = new KeyboardEvent("keydown", keydown);
  at.dispatchEvent(key);
  if (key.defaultPrevented) return;
  const stops = [...document.querySelectorAll<HTMLElement>(TAB_STOPS)].filter((one) => one.tabIndex >= 0 && !one.matches(":disabled")
    && !one.closest("[inert]") && one.checkVisibility?.({ visibilityProperty: true }) !== false);
  const next = keydown.shiftKey ? stops.filter((one) => at.compareDocumentPosition(one) & Node.DOCUMENT_POSITION_PRECEDING && !one.contains(at)).at(-1)
    : stops.find((one) => at.compareDocumentPosition(one) & Node.DOCUMENT_POSITION_FOLLOWING && !at.contains(one));
  next?.focus();
}
let pressTabAgain = pressTab;
// What takes an input method's letters itself, apart from the browser's own editing (an EditContext, as a table's chosen
// cell has): the browser says of its keys that no word is being made, and tells the page of no word's end.
const apart = new WeakMap<Element, () => boolean>();
let heardEnd: (() => void) | null = null;
/** Says that `field` takes them so, and whether a word is being made in it now; null as it takes them no more. */
export function makesWordsApart(field: Element, making: (() => boolean) | null) {
  if (making) apart.set(field, making); else apart.delete(field);
}
/** Says that a word made so has ended. */
export function wordEndedApart() { heardEnd?.(); }
/** An app that sends keys on in their turn itself (the pages' held typing) presses such a Tab its own way. */
export function pressTabBy(press: typeof pressTab) { pressTabAgain = press; }

/**
 * Hears, before anyone else on a window, a Tab that comes in the middle of a word. Pressed while an input method makes
 * one, Tab comes twice: as the input method's (229), which ends the word, and then as itself, which the field, the row or
 * the list it is in takes. Now and then Windows' Korean in Edge passes it on at once instead: one Tab with its own number
 * (9), the word still being made, and none after it. A key that comes then is the input method's to every field, so
 * nobody took it, and the browser did what it does with a Tab: the focus went on to whatever button stood next, and the
 * next word went nowhere (a row's page, one ⇧Tab in five).
 *
 * Such a Tab waits for its word to end, and is then pressed again as itself. Where it comes as itself after all, that one
 * goes, and one press never goes on twice.
 */
export function hearTabInAWord(target: Window): void {
  // How long a word may take to end once its Tab came (2 ms where it was seen, a busy computer longer: moved on before it,
  // the focus took the word's last letters along), and how long after it was pressed again the same press may still come.
  const endsWithin = 300, samePress = 500;
  let callOff: (() => void) | null = null, pressedAt = -Infinity;
  target.addEventListener("keyup", (event) => { if (event.key === "Tab" || event.code === "Tab") pressedAt = -Infinity; }, true);
  target.addEventListener("keydown", (event) => {
    if (!event.isTrusted || event.key !== "Tab" || event.keyCode === 229) return;
    const active = document.activeElement, itself = Boolean(active && apart.get(active)?.());
    if (!event.isComposing && !itself) {
      callOff?.();
      if (event.timeStamp - pressedAt < samePress && !event.repeat) { event.preventDefault(); event.stopImmediatePropagation(); }
      pressedAt = -Infinity;
      return;
    }
    if (event.ctrlKey || event.altKey || event.metaKey) return;
    event.preventDefault();
    // Nothing on the event tells those it reaches that a word is being made there.
    if (itself) event.stopImmediatePropagation();
    // One that takes it as it comes, the word still being made, has it alone.
    let taken = false;
    Object.defineProperty(event, "preventDefault", { value: () => { taken = true; } });
    callOff?.();
    const { key, code, keyCode, which, shiftKey, timeStamp } = event;
    let timer = 0;
    const stop = () => {
      target.clearTimeout(timer);
      target.removeEventListener("compositionend", ended, true);
      callOff = heardEnd = null;
    };
    const go = () => {
      stop();
      if (taken) return;
      pressedAt = timeStamp;
      pressTabAgain({ key, code, keyCode, which, shiftKey, bubbles: true, cancelable: true });
    };
    // A task on: the field has read the word's last letters by then.
    const ended = () => { target.clearTimeout(timer); timer = target.setTimeout(go); };
    target.addEventListener("compositionend", ended, true);
    timer = target.setTimeout(go, endsWithin);
    callOff = stop;
    heardEnd = ended;
  }, true);
}

if (typeof window !== "undefined") hearTabInAWord(window);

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
