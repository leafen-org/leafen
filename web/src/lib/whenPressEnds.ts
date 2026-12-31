/**
 * What leaving a field takes off the page — an error's line, a row nothing
 * was typed in — goes once the press that left it is through. Taken off as
 * the button went down, what stood under it came up its height, the button
 * was let go over something else, and the browser made no click: the first
 * press on an answer under a form's error chose nothing.
 */
let down = false;
const waiting = new Set<() => void>();

// The click comes in the same turn as the button's going up.
function settle() {
  window.setTimeout(() => {
    if (down) return;
    for (const then of [...waiting]) {
      waiting.delete(then);
      then();
    }
  }, 0);
}

if (typeof window !== "undefined") {
  const over = () => { down = false; if (waiting.size) settle(); };
  // A right press opens the system's own menu, which may keep its end to itself.
  window.addEventListener("pointerdown", (event) => { down = event.button === 0 && !event.ctrlKey; }, { capture: true, passive: true });
  // A drag and drop ends a press with no button going up; a key finds none under way.
  for (const type of ["pointerup", "pointercancel", "dragend", "keydown"]) window.addEventListener(type, over, { capture: true, passive: true });
}

/**
 * Runs `then` once the press under way is through, its click done; with none
 * under way, in the next turn — a finger's press moves the focus once it is
 * lifted, its click still to come.
 */
export function whenPressEnds(then: () => void) {
  waiting.add(then);
  if (!down) settle();
}
