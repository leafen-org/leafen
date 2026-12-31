import { imeContinuing, pressTabBy } from "./fieldKeyBoundary";
import { pressHeldKeys } from "./heldTypingPlayback";

// A Tab that came in the middle of the word it ended is sent on as a held key is, into what holds the typing too.
pressTabBy((keydown) => pressHeldKeys([{ keydown }]));

// How long after the word's end the key itself may come: a browser's own delay, less than any hand's.
const SAME_PRESS_MS = 50;

/**
 * A key that leaves a field — Tab to the next value, a title's Enter to the body — pressed while an input method makes
 * a word comes twice: first as the input method's (229), which ends the word, and then, once that is told, as itself
 * (Chrome and Edge, with Korean on a Mac, on Windows and on Linux). Between the two the field gave its owner the word,
 * and the whole page was drawn again before the key was heard: 8 to 15 ms, more on a slow computer. The next word's
 * first letter pressed by then began where the focus still was, and once the focus went the browser had the input
 * method let go of it: the letter was gone, or came apart from its syllable ("ㅏ무", "ㄴㅏ무").
 *
 * So the word that such a key ended is given as soon as the key has done its work: the focus goes first. `later` says
 * whether it is, `give` called then; where the key never comes, or the page goes, it is called all the same.
 */
export function keyBehindWord(field: HTMLElement, give: () => void, leaves: (code: string) => boolean) {
  let timer = 0, coming = false, owed = false;
  const given = () => { window.clearTimeout(timer); coming = owed = false; };
  const settle = () => {
    const now = owed;
    given();
    if (now) give();
  };
  const heard = (event: KeyboardEvent) => {
    if (!imeContinuing(event) || !leaves(event.code)) return;
    coming = true;
    window.clearTimeout(timer);
    timer = window.setTimeout(settle, SAME_PRESS_MS);
  };
  // The focus goes in the key's own step: what is owed is given after it, the browser told of the focus by then.
  const left = () => { if (owed) queueMicrotask(settle); };
  field.addEventListener("keydown", heard, true);
  field.addEventListener("focusout", left);
  window.addEventListener("pagehide", settle, true);
  return {
    later() { owed ||= coming; return coming; },
    /** The words are given as they stand, the key's own way in (fieldKey) among them: nothing is owed. */
    given,
    /** Gives now what is owed. */
    settle,
    stop() {
      settle();
      field.removeEventListener("keydown", heard, true);
      field.removeEventListener("focusout", left);
      window.removeEventListener("pagehide", settle, true);
    },
  };
}
export type KeyBehindWord = ReturnType<typeof keyBehindWord>;
