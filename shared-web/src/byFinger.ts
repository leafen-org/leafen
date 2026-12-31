// Whether a press is a finger's, for what a finger does otherwise than a mouse
// — a tap opens what a click chooses. The press says so itself, as it comes
// down (pointerdown). What comes of it need not: the click a finger's tap ends
// in says "mouse" on an iPhone, and other browsers' says nothing. So a click,
// a menu asked for or a drag is a finger's where the press it came of was. A
// mouse or a trackpad beside a touch screen presses anew, and is itself again;
// a key pressed is no finger's either, nor the click it makes.
let finger = false;
const hears = { capture: true, passive: true };
window.addEventListener("pointerdown", (event) => void (finger = event.pointerType === "touch"), hears);
window.addEventListener("keydown", () => void (finger = false), hears);

/** Whether an event is of a finger's press: by its own word where it is the pointer's, by its press's where it came of one. */
export function byFinger(event: Event): boolean {
  return event instanceof PointerEvent && event.type.startsWith("pointer") ? event.pointerType === "touch" : finger;
}
