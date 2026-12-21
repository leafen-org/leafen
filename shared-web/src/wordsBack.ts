// Words sent from a plain field (a box or a one-line field) leave it as they
// go, so what is typed the moment after is the next words': neither sent
// with these nor wiped when the answer comes. Words that didn't go come back
// to the field ahead of any typed since, as the pages' comments do — and only
// once no word is being put together there: a field changed under an input
// method ends a Korean, Chinese or Japanese word half made (안녕 coming out
// as ㅇ ㅏ녕), or drops it.

// Some browsers (Chrome on Linux) end a word with nothing and put its letters
// in a moment after, as an input of its own: how long that is waited for.
const LETTERS_MS = 100;

let composing = false;
const waiting: (() => void)[] = [];

function giveWaiting() {
  if (!composing) for (const give of waiting.splice(0)) give();
}

function ended() {
  composing = false;
  window.setTimeout(giveWaiting, LETTERS_MS);
}

// Heard from the start, so a word begun before words are given back is known.
if (typeof window !== "undefined") {
  window.addEventListener("compositionstart", () => (composing = true), true);
  window.addEventListener("compositionend", ended, true);
  // A word left unfinished as its field loses the caret is ended by the browser, which may not say so.
  window.addEventListener("focusout", () => composing && ended(), true);
}

/** The words sent, ahead of those typed since: a line apart in a box, a space apart in a one-line field. */
export const wordsBack = (sent: string, since: string, between: "\n" | " " = "\n") => (since.trim() ? `${sent}${between}${since}` : sent);

/** Puts words that weren't sent back in their field, ahead of those typed since, once no word is being put together. */
export function giveWordsBack(sent: string, set: (change: (now: string) => string) => void, between: "\n" | " " = "\n") {
  waiting.push(() => set((now) => wordsBack(sent, now, between)));
  giveWaiting();
}
