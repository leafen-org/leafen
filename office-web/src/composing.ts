// A letter being put together out of several keys — Korean, Japanese, Chinese
// — isn't in the document until it is done: the browser ends it, and the
// document is told (compositionend), as the keys go elsewhere on the page.
// What reads the document with no such going — a print by its keys — would
// have all but the letter just written, so it has it ended first.

/** What a letter is being put together in, if one is. */
let box: HTMLElement | null = null;
for (const kind of ["compositionstart", "compositionend"]) {
  window.addEventListener(kind, (event) => (box = event.type === "compositionstart" && event.target instanceof HTMLElement ? event.target : null), true);
}

const frame = () => new Promise((next) => window.requestAnimationFrame(next));

/** Has the letter being put together, if there is one, in the document as it stands; the keys stay where they are. */
export async function endLetter(): Promise<void> {
  const typed = box;
  if (!typed) return;
  typed.blur();
  typed.focus({ preventScroll: true });
  // An engine takes what it was told with the next picture it draws.
  await frame();
  await frame();
}
