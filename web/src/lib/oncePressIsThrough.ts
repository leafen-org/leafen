/**
 * Calls `then` at once, or, asked while the mouse is down, once its press is
 * through. The browser and the engine give the page the focus, and a caret,
 * in the middle of a press on a picture or a divider, which chooses the block
 * and lets go of them as it ends (BlockFrame); and a line taken away as a
 * press begins moves what is pressed from under the pointer, its click lost.
 */
export function oncePressIsThrough(then: () => void) {
  let press: { asked: boolean } | null = null;
  const down = () => { press = { asked: false }; };
  const up = () => {
    const ending = press;
    window.setTimeout(() => {
      if (!ending || press !== ending) return;
      press = null;
      if (ending.asked) then();
    });
  };
  // Dragged off, a press ends in a drop, which chooses what it moved itself; a key finds none under way.
  const over = () => { press = null; };
  const events = [["mousedown", down], ["mouseup", up], ["dragend", over], ["keydown", over]] as const;
  for (const [type, listener] of events) window.addEventListener(type, listener, true);
  return {
    ask: () => { if (press) press.asked = true; else then(); },
    stop: () => { for (const [type, listener] of events) window.removeEventListener(type, listener, true); },
  };
}
