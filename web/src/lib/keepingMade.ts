// Whether a field's writing is being run only to keep what it holds, letters an input method still makes with it, on this
// device (typedGraphChanges.ts madeWordsKept): nothing of it is shown, listed or sent then. Apart from what keeps it, as
// the first screens carry the places a name is shown in.
let keeping = false;

export const keepingMade = () => keeping;

export function whileKeepingMade(write: () => void) {
  keeping = true;
  try { write(); } finally { keeping = false; }
}
