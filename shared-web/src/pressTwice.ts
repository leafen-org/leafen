// A window comes up under the pointer that opened it, and one of its answers may stand where the pressed button did: the
// second of two quick presses — a double click, or a press made again as nothing seemed to come — was meant for that
// button, and answered before anything was read (a page or a file in the trash deleted for good by a double click on its
// "delete"). It is told by its place, where the first was, and by the time the window has stood, and does nothing at all:
// it answers nothing, closes nothing and moves no focus. A press moved there, or made there later, is an answer; so are a
// key's, a screen reader's and a finger's.

type Press = { x: number; y: number };
/** What a mouse or a click event of the page or of React says of itself. */
type Pressed = { clientX: number; clientY: number; detail: number; timeStamp: number; preventDefault(): void; stopPropagation(): void };

/** How long a window stands before a press in the same place answers it: the time two presses make a double click in, as
 *  Windows and macOS come. It runs from when the window is drawn to when the press was made: a slow computer, where more
 *  is pressed twice, may take a while over either, and draws the window or hears of the press long after. */
const TWICE_MS = 500;
/** How far a hand strays between two presses of one place. */
const STRAY_PX = 24;

let last: Press | null = null;

if (typeof window !== "undefined") {
  // Seen first, before anything in the page can stop it.
  window.addEventListener("pointerdown", (event) => {
    if (event.isTrusted) last = event.pointerType === "touch" ? null : { x: event.clientX, y: event.clientY };
  }, true);
}

/** What the outermost element of a window coming up now listens with, its shade among what it holds: made once, as it
 *  comes (`useState(noSecondPress)`). */
export function noSecondPress(): { onMouseDownCapture: (event: Pressed) => void; onClickCapture: (event: Pressed) => void } {
  const by = last;
  let drawnAt = Infinity;
  requestAnimationFrame(() => requestAnimationFrame(() => { drawnAt = performance.now(); }));
  // A press is one from its beginning to its end: let go of later, it is no more an answer.
  let refused = false;
  const refuse = (event: Pressed, ends: boolean) => {
    // A click of no pointer is a key's, or a screen reader's; a finger's press leaves no `last`.
    if (!by || !last || event.detail === 0) return;
    const twice = event.timeStamp - drawnAt <= TWICE_MS && Math.hypot(event.clientX - by.x, event.clientY - by.y) <= STRAY_PX;
    if (!twice && !(ends && refused)) return void (refused = false);
    refused = !ends;
    event.preventDefault();
    event.stopPropagation();
  };
  return { onMouseDownCapture: (event) => refuse(event, false), onClickCapture: (event) => refuse(event, true) };
}
