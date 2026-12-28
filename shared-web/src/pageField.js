// A person may be writing in a field of the page's as an editor beside it comes to be ready — the file's name at its head,
// a comment —, and the keys stay there: given to the editor then, the field let go of them with half of what was being
// written, and the rest went into the file. And what was typed for a box of the page's before it could open is written in it.

/** What on a page a person writes in, or that has keys of its own. */
export const FIELDS = "input:not([type=checkbox], [type=radio], [type=button]), textarea, select, [contenteditable]:not([contenteditable=false]), iframe";

/** The field what is typed before an editor can take it is kept in (keptKeys.js): the editor's to take. */
export const KEPT = ".typed-ahead";

/** Whether the person is in a field of the page's own, and not in one of the editor's, which stand beside its canvas or are in its frame (`editor`). */
export const inPageField = (editor) => {
  const on = document.activeElement;
  return on instanceof Element && on !== editor && on.parentElement !== editor.parentElement && on.matches(FIELDS) && !on.matches(KEPT);
};

/** Once they are in none, or the editor has gone. */
export const leftPageField = async (editor) => {
  while (editor.isConnected && inPageField(editor)) await new Promise((done) => setTimeout(done, 50));
};

/** Presses a key, or a shortcut, on `on`, as it was pressed. */
export const pressKey = (on, pressed) => {
  for (const type of ["keydown", "keyup"]) on.dispatchEvent(new KeyboardEvent(type, { code: pressed.key, ...pressed, bubbles: true, cancelable: true }));
  // What was held with it is let go of too: an engine goes by the last key it heard, and took the letters after it for shortcuts.
  const held = Object.entries({ Meta: pressed.metaKey, Control: pressed.ctrlKey, Alt: pressed.altKey, Shift: pressed.shiftKey }).filter(([, down]) => down);
  for (const [key] of held.slice(-1)) on.dispatchEvent(new KeyboardEvent("keyup", { key, code: `${key}Left`, bubbles: true, cancelable: true }));
};

/** How long a shortcut of the page's may take to open the box or the window it opens. */
export const opensMs = 1_000;

/** Writes in the box a shortcut opened, which has the keys now, what was typed after it. */
export function writeInBox(one) {
  const on = document.activeElement;
  if (typeof one === "string") return void document.execCommand("insertText", false, one);
  if (one.key === "Backspace" && on.matches(FIELDS)) return void document.execCommand("delete");
  // A button is pressed by it, as by the person's own key.
  if (one.key === "Enter" && on instanceof HTMLButtonElement) on.click();
  else pressKey(on, one);
}
