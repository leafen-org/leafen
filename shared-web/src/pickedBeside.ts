// Picking the words laid over the drawing of a document's pages — a PDF's, a Hangul file's (pickedWords.js) — by a drag
// begun beside them, in the room at a line's side or between two pages: it picks from the nearest of them, as in any
// document. The room is no word, and the browser would pick from the page's end.

/** Where the words nearest a press beside them start or end: those of the line pressed, or else of the nearest line. */
function placeBeside(pages: Element, { clientX, clientY }: MouseEvent): { word: Element; text: Text; at: number } | null {
  const off = (from: number, to: number, value: number) => Math.max(from - value, value - to, 0);
  const near = [...pages.children].map((page) => {
    const { top, bottom } = page.getBoundingClientRect();
    return { page, away: off(top, bottom, clientY) };
  }).sort((one, other) => one.away - other.away);
  let found: { word: Element; text: Text; at: number } | null = null, line = Infinity, along = Infinity;
  for (const { page, away } of near) {
    if (away > line) break;
    for (const word of page.querySelectorAll("span")) {
      const text = word.firstChild;
      if (!(text instanceof Text)) continue;
      const box = word.getBoundingClientRect(), down = off(box.top, box.bottom, clientY), across = off(box.left, box.right, clientX);
      if (down > line || (down === line && across >= along)) continue;
      const past = down ? clientY > box.bottom : (clientX > box.right) !== (word.getAttribute("dir") === "rtl");
      [found, line, along] = [{ word, text, at: past ? text.length : 0 }, down, across];
    }
  }
  return found;
}

/** Whether a press is on a bar that scrolls the pages, not on them. */
function onBar(pages: Element, { target, clientX, clientY }: MouseEvent): boolean {
  if (target !== pages) return false;
  const box = pages.getBoundingClientRect(), x = clientX - box.left - pages.clientLeft, y = clientY - box.top - pages.clientTop;
  return x < 0 || x >= pages.clientWidth || y < 0 || y >= pages.clientHeight;
}

function press(event: MouseEvent) {
  const pages = event.currentTarget as Element, target = event.target as Element;
  if (event.button !== 0 || event.shiftKey || target.closest("span, a, button") || onBar(pages, event)) return;
  const from = placeBeside(pages, event);
  // Words no one may pick, as of a file only seen, aren't picked from beside them either.
  if (!from || getComputedStyle(from.word).userSelect === "none") return;
  // It lets go of the words picked before, as a press beside any words does: they would be dragged off with it.
  window.getSelection()?.removeAllRanges();
  let moved = false;
  // A hand's shake is no drag, nor is a caret in no word yet the end of one.
  const move = (to: MouseEvent) => { moved ||= Math.hypot(to.clientX - event.clientX, to.clientY - event.clientY) > 4; };
  const hold = () => {
    const picked = window.getSelection();
    if (!moved || !picked?.focusNode || (picked.isCollapsed && !(picked.focusNode instanceof Text))) return;
    if (picked.anchorNode === from.text && picked.anchorOffset === from.at) return;
    picked.setBaseAndExtent(from.text, from.at, picked.focusNode, picked.focusOffset);
  };
  const over = () => {
    window.removeEventListener("mousemove", move, true);
    document.removeEventListener("selectionchange", hold);
    window.removeEventListener("mouseup", released, true);
    window.removeEventListener("dragstart", over, true);
  };
  const released = () => {
    hold();
    over();
  };
  window.addEventListener("mousemove", move, true);
  document.addEventListener("selectionchange", hold);
  window.addEventListener("mouseup", released, true);
  window.addEventListener("dragstart", over, true);
}

/** Has a drag begun beside the words of the pages in `pages`, one element each, pick from the nearest of them, till what it gives back is called. */
export function pickFromBeside(pages: HTMLElement): () => void {
  pages.addEventListener("mousedown", press);
  return () => pages.removeEventListener("mousedown", press);
}
