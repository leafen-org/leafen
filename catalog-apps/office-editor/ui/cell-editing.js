// While a cell of a spreadsheet is being typed in, the engine counts the
// workbook unchanged and its Save, Ctrl+S too, does nothing, as Excel's. So
// Leafen holds what is typed as not saved from the first letter, which has
// closing ask, and saving enters the cell first, keeping the selection;
// a value the engine refuses keeps its cell open and nothing is saved.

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

/**
 * Watches the spreadsheet engine's cell editor, telling `saving` while it
 * holds something new, and answers how to save: the cell entered first, then
 * the engine's own Save, which Ctrl+S then does too — or, saving by itself
 * (`byItself`) while a cell holds something new, false: not now.
 */
export function watchCellEditing({ control, canvas, saving }) {
  let cell = null, held = [], looking = false, again = false, keys = 0;
  const editor = async () => (await control.uiInspect()).editor;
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
  const check = async () => {
    const open = await editor();
    if (!open) {
      cell = null;
      return saving.typing(false);
    }
    saving.typing(await holdsNew(open));
  };
  // Looked at once the engine has taken the key or press, at its next frame —
  // not a while after the last key, or a page closed right after a few quick
  // letters was closed as saved, asking nothing. One look at a time, and one
  // more for what came meanwhile.
  const soon = () => {
    if (looking) return void (again = true);
    looking = true;
    const taken = new Promise((resolve) => {
      requestAnimationFrame(() => setTimeout(resolve));
      // A page out of sight draws no frames.
      setTimeout(resolve, 100);
    });
    void taken.then(check).catch(() => undefined).finally(() => {
      looking = false;
      if (again) {
        again = false;
        soon();
      }
    });
  };
  for (const kind of ["keydown", "keyup", "pointerup", "input", "compositionend"]) addEventListener(kind, soon, true);
  addEventListener("keydown", () => void (keys += 1), true);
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
  // A save the page makes by itself leaves a cell being typed in as it is:
  // entering it would end the cell under the person's hands, and what they
  // typed on would go in the cell below; nor is it made over a key pressed
  // while it looked, which may have begun a cell its Save would end. It
  // answers false, not now, and the page saves once the hands rest between
  // cells. Nor does it take the keys from the page to enter one left open
  // while the person writes elsewhere. A save pressed enters the cell first.
  const save = async (byItself = false) => {
    const before = keys;
    const open = await editor();
    if (open && byItself && await holdsNew(open)) {
      saving.typing(true);
      return false;
    }
    if (open && byItself && !engineHasKeys(canvas)) return false;
    if (open && !await enter()) return;
    if (byItself && keys !== before) return false;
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
