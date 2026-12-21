// A press in the row that moves the window stays down in the row's page where the desktop takes the pointer for the move
// itself, as Linux's does: the button let go of as the window stops never reaches the page, and the next press comes as a
// mousedown alone — the engine's pointer still down, so no pointerdown —, which the row's tabs don't hear: the tab pressed
// isn't shown till the press after. Such a press, with no other button down, is given here the pointerdown it would have
// had, on what it was made on. Where every press has its pointerdown, as on a Mac and on Windows, nothing is given.

// Whether a pointerdown came for the press being dispatched: a press's mousedown follows its pointerdown in the same task.
let pointerDown = false;

/** Has the row's page give a press the engine held back its pointerdown; once, as the page starts. */
export function givePressesHeldBack(): void {
  window.addEventListener("pointerdown", () => {
    pointerDown = true;
    window.setTimeout(() => { pointerDown = false; });
  }, true);
  window.addEventListener("mousedown", (event) => {
    if (pointerDown || !event.isTrusted || event.button !== 0 || event.buttons !== 1 || !(event.target instanceof Element)) return;
    const { clientX, clientY, screenX, screenY, ctrlKey, shiftKey, altKey, metaKey, detail } = event;
    event.target.dispatchEvent(new PointerEvent("pointerdown", {
      pointerId: 1, pointerType: "mouse", isPrimary: true, button: 0, buttons: 1, clientX, clientY, screenX, screenY,
      ctrlKey, shiftKey, altKey, metaKey, detail, bubbles: true, cancelable: true, composed: true,
    }));
  }, true);
}
