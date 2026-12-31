// A letter still being put together out of several keys — Korean, Japanese, Chinese — done as it stands, for what is asked
// for next to have it: a save, a comment sent, a look, the page left. The keys leave the box it is written in, which has
// the browser end it, and are there again at once.
//
// Whoever has one ended does it by this, and not by the box's own blur(): that is the office's engines' to call, as they
// draw and as they hear a press, and while what is typed waits they are kept from it (office-editor/ui/box-keeps.js). With
// the page kept from it too, the last letter was still being put together after ⌘S, and no part of the document yet.

/** Ends the letter being put together in `box` here and now, the keys staying in it. */
export function endsLetterIn(box) {
  const { blur, focus } = HTMLElement.prototype;
  blur.call(box);
  focus.call(box, { preventScroll: true });
}
