// Where the lines of a cell's words end, in the light view of a sheet (light-sheet-grid.js): as the sheet's editor has
// them, so that the two show a cell alike and its row as high. What stands between two spaces goes whole to the next
// line — a Korean word, a telephone number, "Seoul(round)" —, where a browser ends a line between any two Hangul letters
// and beside most marks. Only what is longer than a line is parted, from a line of its own on: after the last mark of the
// keyboard's that fits in it, or else at its end. Chinese and Japanese, written without spaces, go on from any letter to the next line, also
// where a Korean word begins or ends beside them.
const HANGUL = /\p{Script=Hangul}/u;
const EACH = "\\p{Script=Han}\\p{Script=Hiragana}\\p{Script=Katakana}\\u30fc";
const isEach = (letter) => new RegExp(`^[${EACH}]`, "u").test(letter);
const LETTER = /^[\p{L}\p{M}\p{N}]/u;
const PARTS = new RegExp(`\\s+|[${EACH}]+|[^\\s${EACH}]+`, "gu");
// A mark no browser begins a line with, and the ones it ends none after between two digits.
const CLOSING = /^[.,:;!?)\]}%"'”’]$/u;
const IN_NUMBER = /^\d[.,:]$|^[.,:]\d$/u;
const ON_KEYBOARD = /^[!-/:-@[-`{-~]$/u;

/** A place where a line doesn't end (joined), or always does (apart): by what is drawn, not written, so that it is in no words read or copied (light.css). */
const place = (className) => Object.assign(document.createElement("i"), { className });

/** One word that isn't Chinese or Japanese, held together where a browser would part it; one longer than its line may part after its marks. */
function held(word, fits) {
  const letters = [...word];
  if (letters.every((letter, at) => LETTER.test(letter) || (at === letters.length - 1 && CLOSING.test(letter)))) return [word];
  // One element for a word, not one for each of its marks: a sheet has thousands of cells.
  if (fits(word)) return [Object.assign(document.createElement("span"), { textContent: word, className: "held" })];
  const parts = [""];
  letters.forEach((letter, at) => {
    parts[parts.length - 1] += letter;
    const next = letters[at + 1];
    if (!next || CLOSING.test(next) || (LETTER.test(letter) && LETTER.test(next))) return;
    const ends = ON_KEYBOARD.test(letter);
    if (!ends && IN_NUMBER.test(letter + next)) return;
    parts.push(ends ? document.createElement("wbr") : place("joined"), "");
  });
  return parts.filter((part) => part !== "");
}

/** Has the words written in an element end its lines so; `fits` says whether some are no longer than one. Answers the element. */
export function keepWords(element, fits) {
  const words = element.textContent;
  if (!words.includes("\n") && fits(words)) return element;
  const korean = HANGUL.test(words);
  if (korean) element.style.wordBreak = "keep-all";
  const texts = [];
  const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) texts.push(walker.currentNode);
  for (const text of texts) {
    const parts = text.data.match(PARTS) ?? [];
    const made = parts.flatMap((part, at) => {
      if (!part.trim()) return [part];
      if (!isEach(part)) {
        const letters = held(part, fits);
        const follows = at > 1 && !parts[at - 1].trim() && !parts[at - 1].includes("\n");
        return follows && letters.some(({ tagName }) => tagName === "WBR") ? [place("apart"), ...letters] : letters;
      }
      if (!korean) return [part];
      const each = Object.assign(document.createElement("span"), { textContent: part, style: "word-break: normal" });
      const beside = (letter) => (letter && LETTER.test(letter) ? [document.createElement("wbr")] : []);
      return [...beside([...parts[at - 1] ?? ""].at(-1)), each, ...beside(parts[at + 1]?.[0])];
    });
    // One element in the cell's box of words, as the words alone are.
    if (made.some((part) => typeof part !== "string")) {
      const line = document.createElement("span");
      line.append(...made);
      text.replaceWith(line);
    }
  }
  return element;
}
