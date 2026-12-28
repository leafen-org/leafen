// Where the lines of a deck's words end in the light view (light-deck.js): where the deck's editor ends them, so that a
// slide read, shown, printed or published has the lines it was made with. The editor goes by Unicode's rules (UAX #14)
// and has a Korean word go whole to the next line, where a browser ends a line between any two Hangul letters; what is
// written on to one in another writing may stay behind — "Wonderful" and "이라고", "617,283" and "원". A browser goes by
// those rules too, but for a few marks, which are told it here letter by letter. Only a word longer than a line is parted.
//
// A deck may say that its Korean words are parted (latinLnBrk, as PowerPoint's own in Korean has it, or eaLnBrk off):
// they are, as they were before the editor's came. What draws the deck passes over the one and carries the other down
// from its master to its paragraphs; so the first is said to it in the words of the other (partsSaid).
const HANGUL = /\p{Script=Hangul}/u;
/** Chinese and Japanese: a line may end on either side of each letter. */
const EACH = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}ー]/u;
const LETTER = /[\p{L}\p{N}]/u;
/** What no line begins with among them: small kana and the marks that go on from the letter before. */
const GOES_ON = /[ぁぃぅぇぉっゃゅょゎゕゖァィゥェォッャュョヮヵヶー々ゝゞヽヾ]/u;
const LATIN = /[A-Za-z0-9]/u;

const PARAGRAPH = /<\w+:(?:pPr|defPPr|lvl\dpPr)\b[^>]*>/gu;
const says = (tag, name) => new RegExp(`\\s${name}="([^"]*)"`, "u").exec(tag)?.[1];
const isOn = (value) => value === "1" || value === "true" || value === "on";

/** A part of a deck's file with whether its paragraphs' words are parted said in the one word its drawer keeps. */
export const partsSaid = (xml) => (xml.includes("latinLnBrk=")
  ? xml.replace(PARAGRAPH, (tag) => {
    const parted = says(tag, "latinLnBrk");
    if (parted === undefined) return tag;
    const off = says(tag, "eaLnBrk");
    const kept = isOn(parted) || (off !== undefined && !isOn(off)) ? "0" : "1";
    return tag.replace(/\s(?:eaLnBrk|latinLnBrk)="[^"]*"/gu, "").replace(/^<[^\s/>]+/u, (name) => `${name} eaLnBrk="${kept}"`);
  })
  : xml);

/**
 * What a browser is told between two letters, the one before them known: "held" where it would end a line and the editor
 * doesn't, "ends" where it wouldn't and the editor does, or nothing. `whole` says that the Korean words here go whole.
 */
export function between(before, letter, next, whole) {
  if (letter === " ") return "";
  if (next === "—") return "held";
  if (letter === "-" && /\d/u.test(next) && LATIN.test(before)) return "held";
  if (letter === "?" && LATIN.test(next)) return "held";
  if (LATIN.test(letter) && /[「『【〔《〈（［]/u.test(next)) return "held";
  if ((/[“‘]/u.test(next) && LETTER.test(letter)) || (/[”’]/u.test(letter) && LETTER.test(next))) return "held";
  if (letter === "|") return "ends";
  const [here, there] = [letter, next].map((one) => (HANGUL.test(one) ? "word" : EACH.test(one) ? "each" : LETTER.test(one) ? "letter" : ""));
  if (!whole || !here || !there || GOES_ON.test(next)) return "";
  return here === "each" || there === "each" || here !== there ? "ends" : "";
}

/** Has the lines of a paragraph drawn end so. */
function hold(paragraph) {
  const whole = HANGUL.test(paragraph.textContent) && paragraph.style.lineBreak !== "anywhere";
  paragraph.dataset.words = whole ? "whole" : "parted";
  // Of the browser's ways the one that begins no line with a small kana or a long vowel's mark.
  paragraph.style.lineBreak = "strict";
  // Said of the others too: a small slide stands in a button, whose own words the screen may keep whole.
  if (whole || !paragraph.style.wordBreak) paragraph.style.wordBreak = whole ? "keep-all" : "normal";
  const texts = [];
  const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) if (!walker.currentNode.parentElement.closest(".pptx-math")) texts.push(walker.currentNode);
  let [before, last] = ["", ""];
  for (const text of texts) {
    const pieces = [];
    let run = "";
    // What holds the letter before with this one.
    let held = null;
    for (const [nth, letter] of [...text.data].entries()) {
      const told = last && between(before, last, letter, whole);
      // Two letters of one run: between two runs a line ends as the browser has it.
      if (told === "held" && nth > 0) {
        if (!held) {
          held = document.createElement("span");
          held.style.whiteSpace = "nowrap";
          held.append(last);
          pieces.push(run.slice(0, -last.length), held);
          run = "";
        }
        held.append(letter);
      } else {
        if (told === "ends") {
          pieces.push(run, document.createElement("wbr"));
          run = "";
        }
        held = null;
        run += letter;
      }
      [before, last] = [last, letter];
    }
    pieces.push(run);
    if (pieces.length > 1) text.replaceWith(...pieces.filter((piece) => piece !== ""));
  }
}

/** Has the lines of a slide drawn end as the deck's editor ends them; those told once are left. */
export function holdDeckWords(slide) {
  for (const paragraph of slide.querySelectorAll("div[style*='line-break']:not([data-words])")) hold(paragraph);
}
