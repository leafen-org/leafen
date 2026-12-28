// The fonts a deck's East Asian text is drawn in, in the light view (light-deck.js), as its editor has them.
//
// A theme's: one that names no one font for such text, as PowerPoint's own don't, has one for each script — 맑은 고딕,
// ＭＳ Ｐゴシック, 宋体 —, and the editor takes the one of the letters written. What draws the deck here takes the first there
// is, a Chinese one, whatever is written: Korean text was in another face than the editor's, a tenth wider, its lines
// ending elsewhere. So a theme is given a name to stand for the fonts it has, and what is drawn in it the font of its
// own letters.
//
// And that of what is no letter, a number, a mark or a space: the font of the letter before it in its paragraph, or at
// its start of the one after. So "2026년 12월" is whole in the Korean font, where a browser has its numbers in the Latin
// one. A Korean font's space is wider in Korean than in other text: the editor has it so between two Hangul letters
// alone, and a browser wherever the page is in Korean, and nowhere else.
const NAME = "Leafen theme";
const NAMED = new RegExp(`["']?${NAME} (\\d+)["']?(,\\s*)?`, "gu");
const FONTS = /<a:(major|minor)Font>([\s\S]*?)<\/a:\1Font>/gu;
const NONE = /<a:ea\b[^>]*\stypeface=""[^>]*\/>/u;
const HANGUL = /\p{Script=Hangul}/u;
const KANA = /[\p{Script=Hiragana}\p{Script=Katakana}]/u;
const HAN = /\p{Script=Han}/u;

/** What the letters of a text are written in, as a theme names the scripts; Chinese where there are such letters alone. */
const scriptOf = (text) => (HANGUL.test(text) ? "Hang" : KANA.test(text) ? "Jpan" : HAN.test(text) ? "Hans" : "");

/** Has the deck's `themes` (its parts, by their paths) stand so; answers what gives a slide drawn the fonts of its letters. */
export function themeFaces(themes) {
  const kept = [];
  for (const [path, xml] of themes) {
    themes.set(path, xml.replace(FONTS, (block, _, inside) => {
      const fonts = Object.fromEntries([...inside.matchAll(/<a:font script="(Hang|Jpan|Hans)" typeface="([^"]+)"/gu)].map(([, script, font]) => [script, font]));
      if (!NONE.test(inside) || !Object.keys(fonts).length) return block;
      return block.replace(NONE, `<a:ea typeface="${NAME} ${kept.push(fonts) - 1}"/>`);
    }));
  }
  return (slide) => {
    if (!kept.length) return;
    for (const element of slide.querySelectorAll(`[style*="${NAME}"]`)) {
      const script = scriptOf(element.textContent) || element.dataset.marks;
      element.style.fontFamily = element.style.fontFamily.replace(NAMED, (_, at, more = "") => {
        const font = kept[at][script];
        return font ? `"${font.replace(/["\\]/gu, "")}"${more}` : "";
      }).replace(/,\s*$/u, "");
    }
  };
}

const EAST_ASIAN = /[\p{Script=Hangul}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\u3000-\u303f\uff00-\uffef]/u;
const LETTER = /\p{L}/u;

/**
 * Has East Asian text said to be so with the numbers, marks and spaces in it, and the script it is in (data-marks), which
 * light-fonts.js draws whole in the text's face, the Latin letters by it left out: of a slide whose lines are told
 * already (light-deck-words.js), each of its paragraphs once.
 */
export function sayMarks(slide) {
  for (const paragraph of slide.querySelectorAll("[data-words]:not([data-marked])")) {
    paragraph.dataset.marked = "";
    const texts = [];
    const walker = document.createTreeWalker(paragraph, NodeFilter.SHOW_TEXT);
    while (walker.nextNode()) if (!walker.currentNode.parentElement.closest(".pptx-math")) texts.push(walker.currentNode);
    const letters = [...texts.map(({ data }) => data).join("")];
    const first = letters.find((letter) => EAST_ASIAN.test(letter) || LETTER.test(letter));
    if (!letters.some((letter) => EAST_ASIAN.test(letter))) continue;
    let at = 0;
    let within = EAST_ASIAN.test(first); // whether what is read now is East Asian: at first as the first letter there is
    let script = scriptOf(letters.join(""));
    for (const text of texts) {
      const runs = [];
      for (const letter of text.data) {
        if (EAST_ASIAN.test(letter)) [within, script] = [true, scriptOf(letter) || script];
        else if (LETTER.test(letter)) within = false;
        const lang = letter !== " " ? undefined : HANGUL.test(letters[at - 1] ?? "") && HANGUL.test(letters[at + 1] ?? "") ? "ko" : "";
        at += 1;
        const run = runs.at(-1);
        if (run?.within !== within || (lang ?? run.lang ?? lang) !== (run.lang ?? lang)) runs.push({ within, script, lang, words: letter });
        else Object.assign(run, { words: run.words + letter, lang: run.lang ?? lang });
      }
      if (!runs.some((run) => run.within)) continue;
      const say = (element, run) => {
        element.dataset.marks = run.script;
        if (run.lang !== undefined) element.lang = run.lang;
        return element;
      };
      const own = text.parentElement !== paragraph && text.parentElement.childNodes.length === 1;
      if (runs.length === 1 && own) say(text.parentElement, runs[0]);
      else {
        text.replaceWith(...runs.map((run) => {
          if (!run.within) return run.words;
          const said = say(document.createElement("span"), run);
          said.append(run.words);
          return said;
        }));
      }
    }
  }
}
