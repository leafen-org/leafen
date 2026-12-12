import { foldedTextWithSourceMap, foldSearchLetters, type CanonicalTextRange } from "@/lib/textMatch";

/**
 * Text as a database view's search and its filters' "contains" compare it:
 * as search across the workspace folds it (foldSearchLetters — "cafe" finds
 * "café", "line" "ＬＩＮＥ", "リスティング" "ﾘｽﾃｨﾝｸﾞ", "مورد" "مُورِّد", "اسعار"
 * "أسعار", "strasse" "Straße"), either side, its letters left decomposed: a
 * Hangul syllable finds the syllables it begins ("해" finds "행"), as a word
 * being typed does. The server's view search folds alike
 * (foldDatabaseViewSearchText).
 */
export function foldViewSearchText(value: string) {
  return foldSearchLetters(String(value));
}

/**
 * Where a view's search marks what it found in a text, a row's title among
 * them: each match of whole letters as written —
 * "cafe" marks "café", "nang" "Nẵng" — and none that ends inside a letter,
 * as "해" finds "행" with nothing painted.
 */
export function viewSearchTextRanges(text: string, query: string): CanonicalTextRange[] {
  const needle = foldViewSearchText(query);
  if (!needle || !text) return [];
  const { folded, segments } = foldedTextWithSourceMap(text, foldViewSearchText);
  const starts = new Map(segments.map((segment) => [segment.foldedStart, segment]));
  const ends = new Map(segments.map((segment) => [segment.foldedEnd, segment]));
  const ranges: CanonicalTextRange[] = [];
  for (let at = folded.indexOf(needle); at >= 0; ) {
    const first = starts.get(at);
    const last = ends.get(at + needle.length);
    if (first && last) {
      ranges.push({ start: first.sourceStart, end: last.sourceEnd });
      at = folded.indexOf(needle, at + needle.length);
    } else {
      at = folded.indexOf(needle, at + 1);
    }
  }
  return ranges;
}
