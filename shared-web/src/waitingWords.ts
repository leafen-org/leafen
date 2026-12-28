// Something chosen that is typed on — a table's cell, a list's — takes no text itself, and an input method makes letters
// only in what does: its first key came as a letter of its own, and the syllable was apart ("바로" read "ㅂㅏ로"). So a
// place that takes text waits in what is chosen, unseen, with the focus, and what is typed is made there from the first
// key on. Until then the keys, a paste and the like are what is chosen's own.

/** Whether what is chosen is typed on where it stands: with a pointer that hovers, as a touch screen's keyboard would rise. */
export const waitsHere = () => window.matchMedia("(pointer: fine)").matches;

// The edits that write words: a key's, the emoji window's or a voice's, and an input method's — as it makes them, and as
// it takes away what it was making to put it there whole.
const WORDS = /^(insert(Text|CompositionText|FromComposition|ReplacementText)|delete(CompositionText|ByComposition))$/;

/** Has a place that waits take words alone: a paste, a word deleted, a new line do nothing in it. What ends that. */
export function takesWordsAlone(place: HTMLElement): () => void {
  const only = (event: InputEvent) => !WORDS.test(event.inputType) && event.preventDefault();
  place.addEventListener("beforeinput", only);
  return () => place.removeEventListener("beforeinput", only);
}
