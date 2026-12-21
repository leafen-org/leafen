// Whether the keys go to the screen's frame. Leafen gives an editor's frame the
// focus as its window shows; a browser that runs the frame in a process of its
// own tells it so only as the first key comes, and until then the page inside
// says it has no focus. An editor that waited for that word put its caret
// where it belongs only after the first letter, which found nothing to go to
// and was lost. So Leafen tells the screen too, as it gives the focus
// (web AppFileOpener.tsx), and the editor has its place ready for the first key.
// Putting it there takes the focus from nothing in Leafen around the frame,
// wherever that has gone since.
let given = false;
const waiting = new Set();

addEventListener("message", (event) => {
  if (event.source !== window.parent || event.data?.leafenFrame !== "focus") return;
  given = true;
  for (const tell of waiting) tell();
});
// From its first key on, the browser's own word is right.
addEventListener("blur", (event) => { if (event.target === window) given = false; });

/** Whether what is typed comes to this screen. */
export const hasKeys = () => given || document.hasFocus();

/** Calls `tell` each time Leafen gives the frame the focus. */
export const whenGivenKeys = (tell) => void waiting.add(tell);
