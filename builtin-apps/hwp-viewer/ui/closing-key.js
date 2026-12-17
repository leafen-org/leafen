// Leafen gives the screen of an app that edits a file the focus as its window
// shows, so what is typed goes into the document. Escape pressed there then
// closes the window, as it does with the focus on the window, while the screen
// only reads or nothing in it has been typed or pressed; once the person uses
// it, Escape is the app's own.

const modifiers = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);

/**
 * Answers the window's Escape through `leafen` (connect's), which asks about
 * changes not saved before closing. `reading` says the screen shows the file
 * to read, where Escape always closes.
 */
export function closeByEscape(leafen, { reading = () => false } = {}) {
  let used = false;
  const close = () => { leafen.closeEditor().catch(() => undefined); };
  addEventListener("pointerdown", (event) => { if (event.isTrusted && !reading()) used = true; }, true);
  addEventListener("keydown", (event) => {
    if (!event.isTrusted || modifiers.has(event.key)) return;
    if (event.key !== "Escape") {
      if (!reading()) used = true;
      return;
    }
    if (event.isComposing || event.repeat || used && !reading()) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    close();
  }, true);
  return {
    /** A key or press heard from a frame inside the screen; `escape` when it was Escape. */
    heard(escape) {
      if (escape && (reading() || !used)) close();
      else if (!reading()) used = true;
    },
    /** What shows has its own use for Escape from now on, such as a message open in it. */
    taken() { used = true; },
  };
}
