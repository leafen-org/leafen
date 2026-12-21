// The engine's title row, cut away over a page's file: its file's name, a
// switch to save by itself, its own start screen, Save, Share and the way to
// its makers. The window in Leafen around it names the file, gives it as a
// download and has the one Save (the bar over the engine), so two of each
// stood there, and the row's own did something else or nothing. Undo and redo,
// which the row has and the ribbon under it hasn't, stand in the bar instead.
// While the engine shows its File screen, one of its windows or a slideshow,
// all of it is shown: what it puts at its top is there.

/** How high each engine draws the row, at its own size. */
const rows = { docx: 32, xlsx: 38, pptx: 38 };
/** How often it is looked at whether the engine shows something whole, and how soon after a key or a press that may have it do so. */
const EVERY_MS = 400, SOON_MS = [20, 60, 200];

/** Cuts the row away from here on, where the engine tells what it shows. */
export function cutTitle(control, canvas, ext) {
  canvas.style.setProperty("--title", `${rows[ext]}px`);
  const look = async () => {
    const seen = await control.uiInspect().catch(() => null);
    if (!seen) return;
    canvas.classList.toggle("untitled", !(seen.showing || seen.backstage || seen.ui?.backstage || seen.dialog || seen.dialogs?.length));
  };
  const soon = (event) => {
    // A letter typed opens none of them.
    if (event instanceof KeyboardEvent && event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) return;
    for (const wait of SOON_MS) setTimeout(look, wait);
  };
  addEventListener("keydown", soon, true);
  addEventListener("pointerup", soon, true);
  setInterval(look, EVERY_MS);
  return look();
}

/** Undo and redo in the bar, named in the person's language; pressed, they leave the engine its keys. */
export function undoButtons(control, buttons, say) {
  for (const [name, button] of Object.entries(buttons)) {
    button.hidden = false;
    button.title = say[name];
    button.setAttribute("aria-label", say[name]);
    for (const kind of ["pointerdown", "mousedown"]) button.addEventListener(kind, (event) => event.preventDefault());
    button.onclick = () => void control.execute(`edit.${name}`).catch(() => undefined);
  }
}
