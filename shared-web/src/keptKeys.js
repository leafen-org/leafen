// The keys while an editor opens its file. The file is drawn to read the moment it comes and looks like one to write in,
// so what is pressed and typed over it is kept, in its order, and goes into the file once the editor has it: each word
// where the person had pressed before it. Never anywhere else: where that place isn't known nothing is written until the
// person presses one, and then what they typed goes in there. A shortcut of the editor's pressed among them is done in its
// place among them too, once the editor and its menus are there to do it. The keys are taken by a field of the page's own, unseen,
// so that an input method writes in it as anywhere; once the editor has them it has all. The office's editors keep them
// so (office-web keptKeys.ts), and a page's file opened in one (office-editor/ui/app.js), whose window does the same till
// the editor's frame is there to have them (web AppFileOpener.tsx).

const moves = new Set(["Enter", "Tab", "Backspace", "Delete", "Escape", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown"]);
/** Those of them that change something, or may: the others only move, and scroll what is read. */
const changes = new Set(["Enter", "Backspace", "Delete", "Tab"]);
/** No key is pressed for this long before an editor is given them: one between two letters got the second first. */
const restMs = 150;
/** A letter an input method still makes is waited for this long after its last key. */
const madeMs = 500;

const noPlace = { place: null };
export const untold = { untold: true };
/** A press that moves further than this chooses something, and is no place to write: what stands there would go. */
const movesPx = 4;
/** How long the Hangul studio may take to say that a press in its frame ended (its leafen-bridge.js). */
const pressMs = 1_500;
/** How long an editor may take to have its caret where it was pressed. */
const takenMs = 120;

/** Whether a press on the editor's canvas ended where it began. */
const pressEnds = (down) => new Promise((done) => {
  const stop = new AbortController(), at = { capture: true, signal: stop.signal };
  const ends = (plain) => (stop.abort(), done(plain));
  addEventListener("pointerup", ({ clientX, clientY }) => ends(Math.hypot(clientX - down.clientX, clientY - down.clientY) <= movesPx), at);
  addEventListener("pointercancel", () => ends(false), at);
});
const studioPressEnds = (frame) => new Promise((done) => {
  const stop = new AbortController();
  const ends = () => (stop.abort(), clearTimeout(timer), done(true));
  const timer = setTimeout(ends, pressMs);
  addEventListener("message", ({ source, data }) => source === frame.contentWindow && data?.leafenStudio === "input" && ends(), { signal: stop.signal });
});

/** Lets go of the keys kept in this page last: it opens one file at a time, and what waited there for a place waits past the page. */
let keeping = null;

export function wordsOf(kept) {
  const words = [];
  for (const one of kept) {
    const last = words.at(-1);
    if (!one) continue;
    if (typeof one === "string") {
      if (typeof last === "string") words[words.length - 1] = last + one;
      else words.push(one);
    } else if ("place" in one) continue;
    else if (one.key === "Enter" || one.key === "Tab") words.push(one);
    else if (one.key === "Backspace" && last !== undefined) {
      const less = typeof last === "string" ? last.replace(/.$/su, "") : "";
      if (less) words[words.length - 1] = less;
      else words.pop();
    }
  }
  return words;
}
const written = (words) => words.map((one) => (typeof one === "string" ? one : " ")).join("").trim();

const within = (target, stage) => target instanceof Node && (target === document.body || stage.contains(target));
const none = () => null;
/** What of it is kept past the page: a shortcut is for the editor it was pressed for, not for one opened later. */
const lasting = (kept) => kept.filter((one) => typeof one === "string" || !("command" in one));

export function keepKeys(stage, told, { over = {}, label = "", windowOver = () => false, ahead = null, view = none, byKey = false, commands = () => false } = {}) {
  const isIn = (target, selector) => Boolean(selector) && target instanceof Element && target.closest(selector) !== null;
  const stop = new AbortController();
  const field = document.createElement("textarea");
  field.className = "typed-ahead";
  field.tabIndex = -1;
  field.autocapitalize = "off";
  field.spellcheck = false;
  field.setAttribute("aria-label", label);
  stage.append(field);
  const kept = [];
  /** How many of them were typed elsewhere, before the keys came here. */
  let first = 0;
  /** "keep", "handing", "nowhere" or "gone". */
  let state = "keep";
  let composing = false;
  let lastKey = 0;
  /**
   * The last press picked words in what is read, and nothing was pressed since: the editor has them picked only where the
   * place it told says so (`picks`), with which they are (`words`, but for a sheet's cells). Known by
   * the press, dragged or made twice: what is read may be drawn anew right after, its words picked no more. `down`, where it began.
   */
  let picked = false, down = null, picks = false, words = "";
  // What is kept now is told once whatever changes it at once has: a word being typed, a place pressed.
  let soon = false;
  const remember = () => {
    if (!ahead || soon) return;
    soon = true;
    queueMicrotask(() => {
      soon = false;
      const now = lasting(field.value ? [...kept, field.value] : kept);
      if (state !== "gone") ahead.keep(state === "nowhere" && now.length ? [noPlace, ...now] : now);
    });
  };

  const letters = () => {
    if (field.value) kept.push(field.value);
    field.value = "";
  };
  const press = (place) => {
    letters();
    picks = Boolean(place?.picks);
    words = place?.words ?? "";
    kept.push({ place });
    remember();
  };
  /** Says of what is typed that it is kept, or that it waits for a place. */
  const says = () => (state === "nowhere" ? told("where", written(wordsOf([...kept, field.value]))) : told("kept"));
  const takeKeys = (pressed = false) => {
    const now = document.activeElement;
    if (byKey && !pressed) return;
    if (state !== "handing" && now !== field && !windowOver() && (!now || within(now, stage))) field.focus({ preventScroll: true });
  };
  /**
   * The person's, and the document's: while the editor opens all but what has its own keys, and once it is given them all but
   * a box's of the page's, which a shortcut may have opened by then — but while what was typed for that box before it came is
   * still to be written in it (`toBox`), what is typed in it too waits for its turn; after that what is typed over the document. A key that nothing on the page has, as Safari leaves the first one in a frame, is that of a window over it.
   */
  const ours = (event) => event.isTrusted && stage.isConnected && !(event.target === document.body && windowOver()) && (state === "nowhere" ? within(event.target, stage) && !ownBox(event.target)
    : (state === "handing" && handed.toBox && kept.length > 0) || (!isIn(event.target, over.apart) && !(state === "handing" && ownBox(event.target))) && (!over.within || within(event.target, stage)));
  /** A box beside the document, which has its own keys: the field here and the editor's stand in the stage itself. */
  const ownBox = (target) => target instanceof Element && target.parentElement !== stage && target.matches("input, textarea, select, [contenteditable]")
    && !(over.canvas && target.parentElement === stage.querySelector(over.canvas)?.parentElement);
  const release = () => {
    if (state === "gone") return;
    state = "gone";
    if (keeping === release) keeping = null;
    stop.abort();
    field.remove();
    ahead?.stop();
  };
  /** What was picked in what is read has been told to do something: it is picked there no more, and an editor that waits for that comes. */
  const letsGo = () => getSelection()?.isCollapsed === false && takeKeys(true);
  /** A shortcut waits for its turn: what was typed before it is in the file when it is done, and what is typed after it isn't. */
  const command = ({ key, code, shiftKey, altKey, ctrlKey, metaKey, cut }) => {
    // A letter still being made is ended by the keys' leaving it, as the editor ends one for its shortcuts.
    if (composing && document.activeElement === field) (field.blur(), field.focus({ preventScroll: true }));
    letters();
    picked = false;
    kept.push({ command: { key, code, shiftKey, altKey, ctrlKey, metaKey, ...(cut ? { cut } : {}) } });
    letsGo();
    // Only that the editor isn't there yet: nothing was typed by it.
    told("nothing");
  };
  /**
   * What is picked, and the editor will have picked too, is cut: it is out of the file in its turn, as the editor cuts it, and
   * on the clipboard at once, which a browser lets a page do only as the person asks. As words alone: how they are drawn to
   * be read, some over a page's picture and not to be seen themselves, isn't how they are written.
   */
  const cuts = (event) => {
    event.stopImmediatePropagation();
    event.preventDefault();
    if (!picks || state === "nowhere" || event.repeat) return;
    const alone = (copy) => words && (copy.preventDefault(), copy.clipboardData.setData("text/plain", words));
    addEventListener("copy", alone, true);
    const copied = document.execCommand("copy");
    removeEventListener("copy", alone, true);
    if (!copied) return;
    command({ key: "x", code: "KeyX", shiftKey: false, altKey: false, ctrlKey: false, metaKey: false, cut: true });
    picks = false;
  };
  const on = (kind, heard) => addEventListener(kind, heard, { capture: true, signal: stop.signal });
  on("keydown", (event) => {
    // Wherever on the page the keys are: whose the shortcut is there, `commands` says.
    if (event.isTrusted && stage.isConnected && state !== "nowhere" && commands(event)) {
      event.preventDefault();
      event.stopImmediatePropagation();
      lastKey = performance.now();
      return event.repeat ? undefined : command(event);
    }
    if (!ours(event)) return;
    // The editor has the keys already: what an input method makes there is its own from the first key on.
    if (state === "handing" && event.target !== field && (event.isComposing || event.keyCode === 229)) return;
    const { key, shiftKey, ctrlKey, metaKey } = event;
    // Taking out what is picked here only, it took the letter beside it in the editor.
    if (picked && !picks && (key === "Backspace" || key === "Delete")) return (event.preventDefault(), event.stopImmediatePropagation());
    const nothing = state === "keep" && !kept.length && !field.value;
    if (over.within && (key === "Escape" || (key === "Tab" && nothing))) return;
    // Nothing typed or pressed yet, what only moves is for what is read.
    const read = nothing && moves.has(key) && !changes.has(key) && !ctrlKey && !metaKey ? view() : null;
    if (read) return read.focus({ preventScroll: true });
    // Once the editor is there and only a place is waited for, its shortcuts are heard by its menus.
    if (state !== "nowhere" || !(ctrlKey || metaKey)) event.stopImmediatePropagation();
    if (ctrlKey || metaKey) {
      if (/^x$/iu.test(key) && !shiftKey && !event.altKey) return cuts(event);
      // The browser's own go on, a copy of what is picked too; those that would do something with what is kept don't.
      if (event.target === field && /^[a-z]$/iu.test(key) && !(picks && /^c$/iu.test(key)) && !/^[rtwnlpf]$/iu.test(key)) event.preventDefault();
      return;
    }
    lastKey = performance.now();
    const letter = key.length === 1;
    if (letter || moves.has(key) || key === "Process") picked = picks = false;
    if (event.isComposing || key === "Process") return;
    if (state !== "nowhere" && (letter || changes.has(key))) told("kept");
    // The keys are the field's still while the editor is given what was kept: written there, by an input method too.
    const here = state !== "handing" || event.target === field;
    if (letter && here) return takeKeys(true);
    if (key === "Backspace" && field.value && here) return;
    event.preventDefault();
    if (!letter && !moves.has(key)) return;
    letters();
    const last = kept.at(-1);
    if (letter && typeof last === "string") kept[kept.length - 1] = last + key;
    else kept.push(letter ? key : { key, shiftKey });
    if (changes.has(key)) letsGo();
    remember();
    if (state === "nowhere") says();
  });
  for (const kind of ["keypress", "keyup"]) on(kind, (event) => ours(event) && event.stopImmediatePropagation());
  for (const kind of ["beforeinput", "input", "compositionstart", "compositionupdate", "compositionend"]) {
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
      if (event.target !== field || (kind !== "input" && kind !== "compositionend")) return;
      remember();
      if (state === "nowhere") says();
    });
  }
  for (const kind of ["paste", "drop"]) {
    on(kind, (event) => {
      if (!ours(event)) return;
      event.stopImmediatePropagation();
      event.preventDefault();
      if (state === "nowhere") says();
      else told("nothing");
    });
  }
  // By the browser's menu; by the keys, a browser with nothing of its own picked tells of no cut.
  on("cut", (event) => ours(event) && cuts(event));
  on("pointerdown", (event) => {
    if (!event.isTrusted || !(event.target instanceof Element) || !stage.contains(event.target)) return;
    picked = picks = false;
    down = isIn(event.target, over.read) ? event : null;
    if (state === "nowhere") {
      // With nothing waiting, a press anywhere in the editor is its own, and so are the keys after it.
      if (!waits()) return release();
      return over.canvas && event.target.matches(over.canvas) ? void placed(pressEnds(event)) : undefined;
    }
    // In what is read, whoever draws it tells the place. On the editor itself, seen already but under its cover: there.
    // On its cover before anything of the file was drawn nothing tells. What has its own keys is no place in the file.
    if (isIn(event.target, over.read) || isIn(event.target, over.apart)) return;
    press(isIn(event.target, over.shown) ? { screen: { x: event.clientX, y: event.clientY } } : untold);
  });
  // A press in what is read takes the keys from the field: they are its again, unless words were picked there, to copy.
  on("pointerup", ({ clientX, clientY }) => {
    picked ||= Boolean(down) && (down.shiftKey || Math.hypot(clientX - down.clientX, clientY - down.clientY) > movesPx);
    setTimeout(() => state !== "gone" && getSelection()?.isCollapsed !== false && takeKeys());
  });
  on("dblclick", () => (picked ||= Boolean(down)));
  // The editor takes the keys from the field: what was written in it till then goes in too.
  field.addEventListener("blur", () => state === "handing" && field.value && (letters(), remember()));
  // Pressed in the Hangul studio, whose frame alone hears it, the keys are its.
  field.addEventListener("blur", () => setTimeout(() => state === "nowhere" && document.activeElement instanceof HTMLIFrameElement && void placed(studioPressEnds(document.activeElement))));

  let takes = async (all) => ({ there: false, left: all });
  // What the editor takes is taken from what is kept past the page too, a word at a time.
  const handed = ahead ? new Proxy(kept, {
    set: (all, at, value) => (Reflect.set(all, at, value), remember(), true),
    deleteProperty: (all, at) => (Reflect.deleteProperty(all, at), remember(), true),
  }) : kept;
  /** Whether anything typed waits for a place. */
  const waits = () => wordsOf([...kept, field.value]).length > 0;
  /**
   * Till no key was pressed for a moment: between two letters, or within one being made, the editor isn't given them.
   * Looked at in a turn of its own: asked as a key is being told — a page may show its frame just then —, that key was told
   * neither here, where it wasn't heard yet, nor by whoever listens next.
   */
  const rests = async () => {
    await new Promise((done) => setTimeout(done));
    while (lastKey && performance.now() - lastKey < (composing ? madeMs : restMs)) await new Promise((done) => setTimeout(done, 20));
  };
  /** Gives the editor what is kept. What has no place in it waits for one, past the page too, and the keys with it. */
  const gives = async () => {
    // What an input method was making is written as the field is left, and only for that is it: it has the keys till the
    // editor takes them from it. With them nowhere between, or given anew, an input method wrote the first letter after apart.
    if (composing && document.activeElement === field) (field.blur(), field.focus({ preventScroll: true }));
    letters();
    if (state === "nowhere") kept.push(...wordsOf(kept.splice(0)));
    state = "handing";
    const { there, left } = await takes(handed).catch(() => ({ there: false, left: [] }));
    // One that breaks off took what it took.
    const words = wordsOf([...left, ...kept.splice(0)]);
    kept.push(...words);
    if (there && !words.length) {
      ahead?.done();
      told("placed");
      return release();
    }
    state = "nowhere";
    remember();
    if (words.length) says();
    // Typed already, a keyboard is there (`byKey`), and a press in the Hangul studio is known by the field's losing the keys.
    takeKeys(words.length > 0);
  };
  let last = null;
  /** Once a press in the editor ended, where it is a place to write, that is where what waited goes: at the last of several. */
  const placed = async (ended) => {
    if (!waits()) return release();
    last = ended;
    const plain = await ended;
    // The engine takes a press at its next pictures.
    await new Promise((done) => setTimeout(done, takenMs));
    await rests();
    if (last === ended && state === "nowhere" && plain) await gives();
  };
  keeping?.();
  keeping = release;
  takeKeys();
  return {
    press,
    waits,
    focus: () => takeKeys(),
    before: (typed) => {
      kept.unshift(...typed);
      first += typed.length;
      remember();
    },
    after: (more) => {
      // One told late was pressed before any of those that came here themselves.
      if (state === "keep") {
        kept.splice(first, 0, ...more);
        first += more.length;
      } else {
        letters();
        kept.push(...more);
      }
      remember();
      if (state === "nowhere") says();
    },
    release: (whole = false) => (whole || state !== "nowhere") && release(),
    hand: async (take, drawn = Promise.resolve()) => {
      // While the keys are the field's still: once it is left, a letter put together has nowhere to be made whole.
      await ahead?.drawnFor?.(drawn).catch(() => undefined);
      await rests();
      if (state !== "keep") return;
      takes = async (all) => {
        // What a page of the file gone before kept goes in first, as it was typed first.
        await ahead?.earlier?.((before) => (kept.unshift(...before), lasting(kept))).catch(() => undefined);
        takes = (more) => take(more, rests);
        return takes(all);
      };
      await gives();
    },
  };
}
