// The keys while an editor opens its file. The file is drawn to read the moment it comes (firstLook.ts) and looks like
// one to write in, so what is pressed and typed over it is kept, in its order, and goes into the file once the editor
// has it: each word where the person had pressed before it, as the original has it. Never anywhere else: where that
// place isn't known nothing is written, and nothing is taken until the person presses one. The keys are taken by a field
// of the page's own, unseen, so that an input method writes in it as anywhere; once the editor has them it has all.
// Kept on the device as they come, until the editor has them (typedAhead.ts): a page gone before the file opened leaves
// them to the file's next opening here.
import { windowOver } from "./keysBack";
import { t } from "./i18n";
import { typedAhead } from "./typedAhead";

/** A run of letters typed, a key that moves, breaks or takes away, or a place pressed: null where nothing tells which. */
export type Kept = string | { key: string; shiftKey: boolean } | { place: object | null };
const moves = new Set(["Enter", "Tab", "Backspace", "Delete", "Escape", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown"]);
/** No key is pressed for this long before an editor is given them: one between two letters got the second first. */
const restMs = 150;
/** A letter an input method still makes is waited for this long after its last key. */
const madeMs = 500;

/** What a key, a paste or a drop before the editor came did: kept to go in, or nothing; or that no place for it is known. */
export type Told = "kept" | "nothing" | "where";
/** How it went in: whether the last place pressed is the editor's now, and whether something had none and was let go. */
export type Taken = { there: boolean; dropped: boolean };

export type HeldKeys = {
  /** A place was pressed in what is read: what is typed from now on goes there. */
  press: (place: object | null) => void;
  /**
   * Has the editor take the keys: `take` gives it the keyboard and puts in what was kept, what is pressed meanwhile too,
   * as it is added. Where the last place pressed isn't to be found no key is taken until the stage is pressed.
   */
  hand: (take: (kept: Kept[]) => Promise<Taken>) => Promise<void>;
  release: () => void;
};

const within = (target: EventTarget | null, stage: HTMLElement) => target instanceof Node && (target === document.body || stage.contains(target));

/** Whose keys they are, and over which file: kept on the device, and those a page of it left there taken first. */
export type Own = { user: string; fileId: string };

export function keepKeys(stage: HTMLElement, told: (what: Told) => void, own?: Own): HeldKeys {
  const stop = new AbortController();
  const field = document.createElement("textarea");
  field.className = "typed-ahead";
  field.tabIndex = -1;
  field.autocapitalize = "off";
  field.spellcheck = false;
  field.setAttribute("aria-label", t("editor.typedAhead"));
  stage.append(field);
  const kept: Kept[] = [];
  let state: "keep" | "handing" | "nowhere" | "gone" = "keep";
  let composing = false;
  let lastKey = 0;
  const ahead = own?.user && own.fileId ? typedAhead(own.user, own.fileId, stage) : null;
  // What is kept now goes to the device once whatever changes it at once has: a word being typed, a place pressed.
  let soon = false;
  const remember = () => {
    if (!ahead || soon) return;
    soon = true;
    queueMicrotask(() => {
      soon = false;
      if (state === "keep" || state === "handing") ahead.keep(field.value ? [...kept, field.value] : kept);
    });
  };

  const letters = () => {
    if (field.value) kept.push(field.value);
    field.value = "";
  };
  const press = (place: object | null) => {
    letters();
    kept.push({ place });
    remember();
  };
  const takeKeys = () => {
    const now = document.activeElement;
    if (state !== "handing" && now !== field && !windowOver() && (!now || within(now, stage))) field.focus({ preventScroll: true });
  };
  /** The person's, and the document's: while the editor opens all but the head's and the windows', after that what is pressed over the document. */
  const ours = (event: Event) => event.isTrusted && (state === "nowhere" ? within(event.target, stage)
    : !(event.target instanceof Element && event.target.closest(".office-head, .dialog, .comments, .versions-page")));
  const release = () => {
    state = "gone";
    stop.abort();
    field.remove();
    ahead?.stop();
  };
  const on = <K extends keyof WindowEventMap>(kind: K, heard: (event: WindowEventMap[K]) => void) => window.addEventListener(kind, heard, { capture: true, signal: stop.signal });
  on("keydown", (event) => {
    if (!ours(event)) return;
    event.stopImmediatePropagation();
    const { key, shiftKey, ctrlKey, metaKey } = event;
    if (ctrlKey || metaKey) {
      // The browser's own go on; those that would do something with what is kept don't.
      if (event.target === field && /^[a-z]$/iu.test(key) && !/^[rtwnlpf]$/iu.test(key)) event.preventDefault();
      return;
    }
    lastKey = performance.now();
    if (event.isComposing || key === "Process") return;
    const letter = key.length === 1;
    const writes = letter || ["Enter", "Backspace", "Delete", "Tab"].includes(key);
    if (state === "nowhere") {
      takeKeys();
      if (!letter) event.preventDefault();
      if (writes) told("where");
      return;
    }
    if (writes) told("kept");
    if (letter && state === "keep") return takeKeys();
    if (key === "Backspace" && field.value && state === "keep") return;
    event.preventDefault();
    if (!letter && !moves.has(key)) return;
    letters();
    const last = kept.at(-1);
    if (letter && typeof last === "string") kept[kept.length - 1] = last + key;
    else kept.push(letter ? key : { key, shiftKey });
    remember();
  });
  for (const kind of ["keypress", "keyup"] as const) on(kind, (event) => ours(event) && event.stopImmediatePropagation());
  for (const kind of ["beforeinput", "input", "compositionstart", "compositionupdate", "compositionend"] as const) {
    on(kind, (event) => {
      // A letter made in the field is over however its end comes: on Linux the browser's own comes untrusted, with
      // nothing in it, and the letter after it as words typed.
      if (kind === "compositionend" && event.target === field) composing = false;
      // Once it is the editor's, what an input method makes in the editor's own field is the editor's.
      if (!ours(event) || (state === "handing" && event.target !== field)) return;
      lastKey = performance.now();
      if (kind === "compositionstart") composing = true;
      if (kind === "compositionend") composing = false;
      event.stopImmediatePropagation();
      if (event.target === field && (kind === "input" || kind === "compositionend")) remember();
      if (state !== "nowhere" || kind !== "input") return;
      if (event.target === field) field.value = "";
      told("where");
    });
  }
  for (const kind of ["paste", "drop"] as const) {
    on(kind, (event) => {
      if (!ours(event)) return;
      event.stopImmediatePropagation();
      event.preventDefault();
      told(state === "nowhere" ? "where" : "nothing");
    });
  }
  on("pointerdown", (event) => {
    if (!event.isTrusted || !(event.target instanceof Element) || !stage.contains(event.target)) return;
    if (state === "nowhere") return release();
    // In what is read, whoever draws it tells the place. On the editor itself, seen already but under its cover: there.
    // Anywhere else — on the words that it opens, on a page not drawn yet — nothing tells.
    if (event.target.closest("main.light, main.hwp-pages, nav.sheets")) return;
    press(event.target.closest(".office-opening.seen, .office-stage > canvas") ? { screen: { x: event.clientX, y: event.clientY } } : null);
  });
  // A press in what is read takes the keys from the field: they are its again, unless words were picked there, to copy.
  on("pointerup", () => window.setTimeout(() => state !== "gone" && getSelection()?.isCollapsed !== false && takeKeys()));
  // Pressed in the Hangul studio, whose frame alone hears it, the keys are its.
  field.addEventListener("blur", () => window.setTimeout(() => state === "nowhere" && document.activeElement instanceof HTMLIFrameElement && release()));
  takeKeys();
  return {
    press,
    release: () => state !== "nowhere" && release(),
    hand: async (take) => {
      // Between two letters, or within one being made, the editor isn't given them.
      while (lastKey && performance.now() - lastKey < (composing ? madeMs : restMs)) await new Promise((done) => window.setTimeout(done, 20));
      if (state !== "keep") return;
      // Left first: what an input method was making is written, and an engine starting leaves a field that has the keys them
      // (the package's writing-kept.js).
      field.blur();
      letters();
      state = "handing";
      // What a page of the file gone before kept goes in first, as it was typed first.
      await ahead?.earlier((before) => (kept.unshift(...before), kept)).catch(() => undefined);
      // What the editor takes is taken from what the device keeps too, a word at a time.
      const handed = ahead ? new Proxy(kept, {
        set: (all, at, value) => (Reflect.set(all, at, value), remember(), true),
        deleteProperty: (all, at) => (Reflect.deleteProperty(all, at), remember(), true),
      }) : kept;
      // One that breaks off took what it took: the rest is let go, and the place is for the person to say.
      const { there, dropped } = await take(handed).catch(() => ({ there: false, dropped: true }));
      ahead?.done();
      if (dropped) told("where");
      if (there) return release();
      state = "nowhere";
      takeKeys();
    },
  };
}
