import { foldedTextWithSourceMap, foldSearchText } from "../../../shared-web/src/searchFold";

export { foldedTextWithSourceMap, foldSearchLetters, foldSearchText } from "../../../shared-web/src/searchFold";

/**
 * A word of the scripts written without spaces between words, or that join
 * them — Hangul, Han, kana, Thai, Lao, Khmer, Myanmar, Tibetan — which
 * search finds anywhere in a run of it (PairedScript in
 * internal/searchengine/words.go).
 */
export const SEARCH_PAIRED = /^[\p{Script=Hangul}\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Thai}\p{Script=Lao}\p{Script=Khmer}\p{Script=Myanmar}\p{Script=Tibetan}\p{M}]+$/u;

/**
 * A word of Hangul alone. Korean is written with spaces between its words
 * and typed joined or spaced as it comes ("주거불평등" for "주거 불평등"):
 * search finds such a word in a run of Hangul that goes on across the spaces
 * between its letters on a line (hangulRunRanges), as the server's index and
 * its check do (HangulRuns in internal/searchengine/words.go).
 */
export const SEARCH_HANGUL = /^[\p{Script=Hangul}\p{M}]+$/u;
const HANGUL_LETTER = /\p{Script=Hangul}/u;
const LINE_SPACE = /[^\S\n\r]/u;

/**
 * Where a folded word of Hangul stands in a text with the spaces between the
 * letters of its runs left out, each range from its first letter to its last
 * in the text; a range within one word too.
 */
export function hangulRunRanges(text: string, folded: string): CanonicalTextRange[] {
  const letters = [...folded];
  if (!letters.length || !text) return [];
  const ranges: CanonicalTextRange[] = [];
  let run: Array<{ letter: string; start: number; end: number }> = [];
  let spaced = false;
  const end = () => {
    for (let at = 0; at + letters.length <= run.length; at += 1) {
      if (letters.every((letter, offset) => run[at + offset].letter === letter)) {
        ranges.push({ start: run[at].start, end: run[at + letters.length - 1].end });
      }
    }
    run = [];
    spaced = false;
  };
  let index = 0;
  for (const character of text) {
    const start = index;
    index += character.length;
    if (HANGUL_LETTER.test(character)) {
      run.push({ letter: foldSearchText(character), start, end: index });
      spaced = false;
    } else if (run.length && LINE_SPACE.test(character)) {
      spaced = true;
    } else if (run.length && !spaced && /\p{M}/u.test(character)) {
      run[run.length - 1].end = index;
    } else {
      end();
    }
  }
  end();
  return ranges;
}

export interface CanonicalTextRange {
  start: number;
  end: number;
}

/**
 * Find non-overlapping matches as search compares text (foldSearchText:
 * compatibility forms, case and diacritics aside) and map them back to valid UTF-16
 * ranges in the untouched source string: "cafe" marks "café" as written.
 * Mapping at grapheme boundaries keeps decomposed Korean, accented letters
 * and case-expanding characters intact. The search window's marks read
 * matches here, and page find keeps those its browser's would
 * (pageFindTextRanges).
 */
export function canonicalTextRanges(text: string, query: string): CanonicalTextRange[] {
  const needle = foldSearchText(query);
  if (!needle || !text) return [];

  const mapped = foldedTextWithSourceMap(text);
  const ranges: CanonicalTextRange[] = [];
  let searchFrom = 0;
  let segmentIndex = 0;
  while (searchFrom <= mapped.folded.length - needle.length) {
    const matchStart = mapped.folded.indexOf(needle, searchFrom);
    if (matchStart < 0) break;
    const matchEnd = matchStart + needle.length;
    while (
      segmentIndex < mapped.segments.length &&
      mapped.segments[segmentIndex].foldedEnd <= matchStart
    ) {
      segmentIndex += 1;
    }
    const first = mapped.segments[segmentIndex];
    let lastIndex = segmentIndex;
    while (
      lastIndex < mapped.segments.length &&
      mapped.segments[lastIndex].foldedEnd < matchEnd
    ) {
      lastIndex += 1;
    }
    const last = mapped.segments[lastIndex];
    if (first && last) {
      const range = { start: first.sourceStart, end: last.sourceEnd };
      const previous = ranges.at(-1);
      if (!previous || previous.start !== range.start || previous.end !== range.end) {
        ranges.push(range);
      }
    }
    searchFrom = matchStart + Math.max(needle.length, 1);
  }
  return ranges;
}
