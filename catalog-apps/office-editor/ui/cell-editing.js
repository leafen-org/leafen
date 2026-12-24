// While a cell of a spreadsheet is being typed in, the engine counts the
// workbook without it. So Leafen holds what is typed as not saved from the
// first letter, which has closing ask. Pressed, a save enters the cell first,
// keeping the selection; a value the engine refuses keeps its cell open and
// nothing is saved. One the page makes by itself saves the workbook as it is
// without what is being typed, whose cell stays open as it is — its letters,
// its caret, a letter still being put together: entered, what is typed on
// would go to the cell below.

const enterKey = { key: "Enter", code: "Enter", keyCode: 13, bubbles: true, cancelable: true };

/** Whether the engine has the keys: its canvas, or the hidden box beside it it hands them on to. */
const engineHasKeys = (canvas) => {
  const on = document.activeElement;
  return on === canvas || (on?.tagName === "INPUT" && on.parentElement === canvas.parentElement);
};

/**
 * Presses Enter on what the engine reads keys from. The engine takes a key
 * only while it has the focus: where the page has it — the Log out button
 * pressed, a window's field, the name at the head — the canvas is given it
 * first, or the Enter would go to the page's own and the cell would stay open.
 * Answers how to give the focus back to what had it, once the Enter is taken.
 */
export function pressEnter(canvas) {
  const had = engineHasKeys(canvas) ? null : document.activeElement;
  if (had) canvas.focus({ preventScroll: true });
  const field = engineHasKeys(canvas) ? document.activeElement : canvas;
  for (const type of ["keydown", "keyup"]) field.dispatchEvent(new KeyboardEvent(type, enterKey));
  return () => {
    if (had && had !== document.body && had.isConnected && engineHasKeys(canvas)) had.focus({ preventScroll: true });
  };
}

/** Whether a save the page makes by itself leaves what is being typed as it is: the page need not wait for the cell to be entered. */
export const savesUnderDraft = true;

const modifiers = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);
const movesCaret = new Set(["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End", "F2", "Escape"]);

/**
 * Watches the spreadsheet engine's cell editor, telling `saving` while it
 * holds something new, and answers how to save: the cell entered first, then
 * the engine's own Save, which Ctrl+S then does too — or, saving by itself
 * (`byItself`), all but what is being typed, or false: there is nothing but that.
 */
export function watchCellEditing({ control, canvas, saving }) {
  let cell = null, held = [], looking = false, again = false;
  // What wrote something, a letter or a paste, and how much of it had come when nothing was last seen open to type in:
  // of a text box the engine says no words.
  let wrote = 0, shut = 0;
  const editor = async () => (await control.uiInspect()).editor;
  // What is open to type in: a cell, or a text box over the sheet, of which the
  // engine says only that something is.
  const inHand = async () => {
    const { editor: open, mode, selectedObject } = await control.uiInspect();
    return open ?? (selectedObject && mode && mode !== "Ready" ? { box: true } : null);
  };
  // Whether the open cell holds something new: F2 or a double click opens a
  // cell as it is, which changes nothing yet.
  const holdsNew = async (open) => {
    if (open.cell !== cell) {
      cell = open.cell;
      const kept = await control.request("cell.get", { cell });
      held = [kept?.input ?? "", kept?.text ?? ""];
    }
    return !held.includes(open.text);
  };
  const check = async (before) => {
    const open = await inHand();
    if (!open?.cell) cell = null;
    if (!open) {
      shut = before;
      return saving.typing(false);
    }
    saving.typing(await typedIn(open));
  };
  const typedIn = async (open) => (open.box ? wrote > shut : holdsNew(open));
  // Looked at once the engine has taken the key or press, at its next frame —
  // not a while after the last key, or a page closed right after a few quick
  // letters was closed as saved, asking nothing. One look at a time, and one
  // more for what came meanwhile.
  const soon = () => {
    if (looking) return void (again = true);
    looking = true;
    const before = wrote;
    const taken = new Promise((resolve) => {
      requestAnimationFrame(() => setTimeout(resolve));
      // A page out of sight draws no frames.
      setTimeout(resolve, 100);
    });
    void taken.then(() => check(before)).catch(() => undefined).finally(() => {
      looking = false;
      if (again) {
        again = false;
        soon();
      }
    });
  };
  for (const kind of ["keydown", "compositionstart", "paste", "drop"]) {
    addEventListener(kind, (event) => {
      if (event.isTrusted && !modifiers.has(event.key) && !movesCaret.has(event.key)) wrote += 1;
    }, true);
  }
  for (const kind of ["keydown", "keyup", "pointerup", "input", "compositionend"]) addEventListener(kind, soon, true);
  const frame = () => new Promise((resolve) => setTimeout(resolve, 50));
  // Enter commits the cell alone (Ctrl+Enter would put what is typed in every
  // selected cell) and moves the selection on, which then goes back.
  const enter = async () => {
    const { selection, activeCell } = await control.docInspect();
    const back = pressEnter(canvas);
    // The engine takes the key at its next frame.
    for (let waited = 0; waited < 20 && await editor(); waited++) await frame();
    back();
    if (await editor()) return false;
    await control.execute("selection.set", { range: selection, active: activeCell }).catch(() => undefined);
    await frame();
    return true;
  };
  // Saving by itself, what is typed stays said to be unsaved, and a workbook
  // with nothing else changed has nothing to save. A save pressed enters the
  // cell first; a text box the engine's Save enters itself.
  const save = async (byItself = false) => {
    const open = await inHand();
    if (byItself) {
      if (open && await typedIn(open)) {
        saving.typing(true);
        if (!(await control.docInspect()).dirty) return false;
      }
      return control.execute("file.save", { draft: "keep" });
    }
    if (open?.cell && !await enter()) return;
    if (open) saving.typing(false);
    await control.execute("file.save");
  };
  addEventListener("keydown", (event) => {
    if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey || event.code !== "KeyS") return;
    event.preventDefault();
    event.stopImmediatePropagation();
    void save().catch(() => undefined);
  }, true);
  return save;
}
