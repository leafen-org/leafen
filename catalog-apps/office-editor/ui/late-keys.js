// A letter put together out of several keys — Korean, Japanese, Chinese — and the key that ended it, for the engines.
// They take what came since they last drew all at once, and then an Enter, an arrow or a Tab right after such a letter
// is dropped as a part of its writing: on Windows, where the input method ends the letter and lets the key go on in one
// go, lines typed in Korean ran together. So the engine draws in between: the letter taken first, then the key, then
// the next letter's beginning.
//
// On Linux the input method lets such a key go on apart from the letter, and to one who types on at once it comes when
// the next letter has begun: a key while a letter is put together, which the engines leave to the input method. Lines
// ran together, in a sheet's cells too, and an arrow pressed after a letter didn't move. So the engine is told the
// letter has nothing written yet, then the key, then the letter again, as they were typed; the input method goes on with
// it all the while. Only a key it gave back is one: what it keeps, as the Enter that picks a Japanese word, comes as no
// key of any name (229), and reaches the engine no more than it did. The letter is told as the box shows it to the
// engine, which keeps a letter being put together while the engine empties it (letter-kept.js): a
// sheet's Enter, ending the cell, empties it, and the next cell takes that letter alone. Both pages that start an
// engine (craft-host.js startEngine) have it: the office's own and a page's file opened in this package (app.js).
//
// The spreadsheet has more to be through with once an entry ends. One that gives the workbook a look it had none of — its
// first time of day, date, share or sum with its thousands set apart — has it make its letters ready anew, and in the
// drawing it does so in it looks at nothing that came since the one before: the first letter of the next cell was lost
// (12 went in as 2), all that was typed meanwhile where the computer is slow, or a whole cell that came at once. So
// before the spreadsheet is handed what comes next, it draws what it still has to of the entry before.

/** The keys an input method lets go on as it ends a letter, which may come once the next has begun. */
const lateKeys = new Set(["Enter", "Tab", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "PageUp", "PageDown"]);

// What this page tells an engine itself, which is no input method's. Not told by the browser's own word, `isTrusted`: on
// Linux the browser's end of a letter comes untrusted, with nothing in it, and so the end of one a program types as an
// input method would, with the letter.
const told = new WeakSet();
/** Whether this page told it to an engine: of a letter that has nothing written yet, and the key that came late. */
export const toldByPage = (event) => told.has(event);

/** Whether it is what an engine takes keys by: its canvas, or its own hidden box beside it. */
export const takenByEngine = (target) => (target instanceof HTMLCanvasElement ? Boolean(target.dataset.host)
  : target instanceof HTMLInputElement && Boolean(target.parentElement?.querySelector(":scope > canvas[data-host]")));

/** The keys that end an entry whatever it is; an arrow does only one being written. */
const endsEntry = new Set(["Enter", "Tab"]);
const arrows = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"]);
const modifiers = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);
/**
 * How many drawings the spreadsheet may take over what ends an entry: the entry's last letters, its end, the letters made
 * ready anew, one for a Tab, which waits for the letters before it — and over a language or a font given to it, for which
 * it makes them ready twice. One it has no need of costs nothing.
 */
const drawingsOfEnd = 5;
/** What only asks the spreadsheet something, which the page does as each letter comes. */
const asks = /^document\.|\.(commands|get|inspect|list|read|state|stats)$/;
/** The drawings the spreadsheet may still take over entries that ended, and over what the page had it do. */
let owed = 0;

let watching = false;
let wordProcessor = false;
let spreadsheet = false;

/** Has any engine started in the page from now on draw between them, and this one take a key that comes late. */
export function drawBetweenLetterAndKey(app) {
  wordProcessor = app === "wordcraft";
  spreadsheet = app === "gridcraft";
  if (watching) return;
  watching = true;
  const ask = window.requestAnimationFrame.bind(window);
  const drop = window.cancelAnimationFrame.bind(window);
  // The engine's next drawing, asked for and not come yet; and what it was told since the last.
  let next = null;
  let letterEnded = false;
  let keyCame = false;
  // Whether the spreadsheet was handed anything since it last drew, a shortcut among it; and whether anything was written
  // since an entry ended.
  let handed = false;
  let shortcut = false;
  let writing = false;
  const drawn = () => {
    next = null;
    letterEnded = keyCame = handed = shortcut = false;
    if (owed > 0) owed -= 1;
  };
  window.requestAnimationFrame = (draw) => {
    // The engine's own are the ones its WebAssembly made.
    if (!("_wbg_cb_unref" in draw)) return ask(draw);
    const id = ask((time) => {
      drawn();
      draw(time);
    });
    next = { id, draw };
    return id;
  };
  window.cancelAnimationFrame = (id) => {
    if (next?.id === id) next = null;
    drop(id);
  };
  const drawNow = () => {
    if (!next) return;
    const { id, draw } = next;
    drop(id);
    drawn();
    draw(performance.now());
  };
  const its = ({ target }) => takenByEngine(target);
  // What comes in the same drawing as an entry's end the spreadsheet keeps in its turn itself.
  const readyFor = (ends) => {
    if (!handed) while (owed > 0 && next) drawNow();
    handed = true;
    if (ends) owed += drawingsOfEnd;
  };
  const ending = ({ key, code, ctrlKey, metaKey }) => ctrlKey || metaKey || endsEntry.has(key) || endsEntry.has(code) || (writing && arrows.has(code));
  window.addEventListener("keydown", (event) => {
    if (!spreadsheet || !its(event) || modifiers.has(event.key)) return;
    // In a drawing with a shortcut in it no letter is taken: it may be the shortcut's own.
    if (shortcut) handed = false;
    const ends = ending(event);
    readyFor(ends);
    shortcut = event.ctrlKey || event.metaKey;
    writing = !ends && (writing || event.key.length === 1 || event.keyCode === 229 || event.key === "F2");
  }, true);
  // A press elsewhere ends an entry too, and its letting go is handed on after it; so are words that come with no key.
  for (const kind of ["pointerdown", "pointerup", "paste"]) {
    window.addEventListener(kind, (event) => spreadsheet && its(event) && readyFor(true), true);
  }
  window.addEventListener("beforeinput", (event) => spreadsheet && its(event) && readyFor(false), true);
  // The letter now put together, as far as it is: none while no letter is. What this page tells the engine itself, it
  // doesn't hear.
  let letter = null;
  window.addEventListener("compositionend", (event) => {
    if (told.has(event)) return;
    letterEnded ||= its(event);
    letter = null;
  }, true);
  window.addEventListener("compositionupdate", (event) => {
    if (!told.has(event) && its(event)) letter = event.data;
  }, true);
  window.addEventListener("compositionstart", (event) => {
    if (told.has(event) || !its(event)) return;
    letter = "";
    if (keyCame) drawNow();
  }, true);
  const composing = () => new InputEvent("input", { isComposing: true, inputType: "insertCompositionText", bubbles: true });
  const send = (target, event) => {
    told.add(event);
    target.dispatchEvent(event);
  };
  const tell = (box, event) => {
    send(box, event);
    drawNow();
  };
  // How an engine is told the letter has nothing written yet: the word processor drops a key that comes right after a
  // letter ended, as the one that picks a Japanese word, so it is told the letter is taken away as it is being written;
  // the others are told it ended, and that it begins again after the key — the presentations, told it was taken away,
  // put a new box in for a key that came while a letter was being written, and the letter typed on was lost.
  const keyBeforeLetter = (box, { key, code, shiftKey, ctrlKey, altKey, metaKey }) => {
    const canvas = box.parentElement?.querySelector(":scope > canvas[data-host]");
    if (!canvas || letter === null) return;
    const ends = !wordProcessor;
    // The engine reads the box as the package shows it (letter-kept.js), the letter at its end, and is shown it as it
    // was before the letter, which the input method goes on with meanwhile.
    const own = Object.getOwnPropertyDescriptor(box, "value");
    const read = own ?? Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value");
    const shown = String(read?.get?.call(box) ?? "");
    const held = shown.endsWith(letter) ? shown.slice(0, shown.length - letter.length) : shown;
    Object.defineProperty(box, "value", { configurable: true, get: () => held, set: (text) => read?.set?.call(box, text) });
    tell(box, ends ? new CompositionEvent("compositionend", { data: "", bubbles: true }) : composing());
    if (own) Object.defineProperty(box, "value", own);
    else Reflect.deleteProperty(box, "value");
    // To the canvas: what comes to the box empties it, and the letter with it.
    for (const type of ["keydown", "keyup"]) {
      send(canvas, new KeyboardEvent(type, { key, code, shiftKey, ctrlKey, altKey, metaKey, bubbles: true, cancelable: true }));
    }
    drawNow();
    if (ends) tell(box, new CompositionEvent("compositionstart", { data: "", bubbles: true }));
    tell(box, composing());
  };
  window.addEventListener("keydown", (event) => {
    if (event.isComposing && event.keyCode !== 229 && lateKeys.has(event.key) && its(event) && event.target instanceof HTMLInputElement) {
      return keyBeforeLetter(event.target, event);
    }
    // One the input method has yet is no key of the engine's.
    if (event.isComposing || event.keyCode === 229 || !its(event)) return;
    if (letterEnded) drawNow();
    keyCame = true;
  }, true);
}

/**
 * Has the spreadsheet through with what the page has it do too — make a cell bold, a share, take a font that came late —
 * before it is handed what is typed next. Once it has said it is ready: it puts its control calls on the page right after.
 */
export function drawAfterCommands(app) {
  const control = globalThis[app];
  if (app !== "gridcraft" || !control) return;
  // With nothing pressed it draws a command and no more: what is left of it waited for the next key, and took it along.
  // So it is asked something once it has answered, which has it draw again.
  let asked = false, again = false;
  const drawOn = () => {
    if (asked) return void (again = true);
    asked = true;
    again = false;
    void control.uiInspect().catch(() => undefined).finally(() => {
      asked = false;
      if (again) drawOn();
    });
  };
  for (const name of ["execute", "request"]) {
    const ask = control[name];
    control[name] = (command, ...rest) => {
      const answer = ask.call(control, command, ...rest);
      if (!asks.test(command)) {
        owed += drawingsOfEnd;
        void answer.then(drawOn, drawOn);
      }
      return answer;
    };
  }
}
