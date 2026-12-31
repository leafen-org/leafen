// How search compares text, for every screen that looks through what is written
// or lights what was found in it: the workspace's search and the messenger's.
// Past ASCII: text the fold may take apart.
const PAST_ASCII = /[^\u0000-\u007f]/u;
const NONSPACING_MARK = /\p{Mn}/gu;
const DIACRITIC = /^\p{Diacritic}$/u;
// The kana voicing marks, which search keeps ("かくせい" doesn't find "がくせい").
const KANA_VOICING = /^[\u3099\u309a]$/u;
// The Hebrew and Arabic marks the Diacritic property leaves out that search
// leaves out too: Hebrew points, the hamza and madda an alef, waw or yeh
// carries ("أ" is "ا" and a hamza above, decomposed), the dagger alef and
// the Quran's marks.
const SCRIPT_MARK = /^[\u0591-\u05c7\u0610-\u061a\u064b-\u065f\u0670\u06d6-\u06ed\u08d3-\u08ff]$/u;
// The lower-case letters no decomposition takes apart, as search reads them;
// and the Arabic letters a reader writes alike, as search engines read
// Arabic and Persian (Lucene's normalizers): alef maksura and Persian yeh as
// yeh ("دبى" finds "دبي"), teh marbuta as heh ("شركه" finds "شركة"), keheh
// as kaf, and the tatweel that only stretches a word left out.
const FOLDED_LETTERS: Record<string, string> = {
  ß: "ss", ς: "σ", æ: "ae", œ: "oe", þ: "th", ð: "d",
  đ: "d", ħ: "h", ı: "i", ł: "l", ø: "o", ŧ: "t",
  "\u0649": "\u064a", "\u06cc": "\u064a", "\u0629": "\u0647", "\u06a9": "\u0643", "\u0640": "",
};
const FOLDED_LETTER = new RegExp(`[${Object.keys(FOLDED_LETTERS).join("")}]`, "gu");

/**
 * Text as search compares it — across the workspace (⌘K), in a database
 * view's search and its filters' "contains" alike — as the server folds it
 * (Fold in internal/searchengine/fold.go), either side, before its
 * letters are composed again: in its compatibility form ("ｃａｆｅ" is "cafe",
 * "ﬁle" "file", "ﾘｽﾃｨﾝｸﾞ" "リスティング"), lower case, the final sigma as σ
 * and ß as ss, without the nonspacing diacritic marks of any script —
 * accents, the Cyrillic breve ("иод" finds "йод"), Greek tonos, Hebrew
 * points, Arabic vowel marks and hamza ("اسعار" finds "أسعار", "مورد"
 * "مُورِّد"), the Devanagari virama and nukta, Thai tone marks — but the kana
 * voicing marks, and with the Latin letters that carry a stroke as their
 * letter (ł l, đ d, ø o, ħ h, ŧ t, ı i), those written as two as their two
 * (æ ae, œ oe, þ th, ð d) and the Arabic letters written alike as one: "strasse"
 * finds "Straße", "lodz" "Łódź", "aero" "Ærø", "cafe" "café". It folds the
 * same everywhere, so a Japanese input method's full-width letters and
 * Arabic typed without its marks find what they name.
 */
export function foldSearchLetters(value: string) {
  if (!PAST_ASCII.test(value)) return value.toLowerCase();
  return value
    .normalize("NFKD")
    .toLowerCase()
    .replace(NONSPACING_MARK, (mark) => ((DIACRITIC.test(mark) && !KANA_VOICING.test(mark)) || SCRIPT_MARK.test(mark) ? "" : mark))
    .replace(FOLDED_LETTER, (letter) => FOLDED_LETTERS[letter]);
}

/**
 * Text as search across the workspace (⌘K) compares it (foldSearchLetters),
 * its letters composed again. The search window's marks read matches so too,
 * and page find those of them the browser's find holds the same
 * (pageFindTextRanges).
 */
export function foldSearchText(value: string) {
  return PAST_ASCII.test(value) ? foldSearchLetters(value).normalize("NFC") : value.toLowerCase();
}

/** One grapheme of a source text and where its folded text sits in the folded whole. */
export interface FoldedSegment {
  foldedStart: number;
  foldedEnd: number;
  sourceStart: number;
  sourceEnd: number;
}

const graphemeSegmenter =
  typeof Intl.Segmenter === "function"
    ? new Intl.Segmenter("und", { granularity: "grapheme" })
    : null;

function sourceSegments(value: string) {
  if (graphemeSegmenter) {
    return Array.from(graphemeSegmenter.segment(value), (item) => ({
      text: item.segment,
      start: item.index,
      end: item.index + item.segment.length,
    }));
  }

  const segments: Array<{ text: string; start: number; end: number }> = [];
  for (let start = 0; start < value.length; ) {
    const codePoint = value.codePointAt(start);
    const width = codePoint !== undefined && codePoint > 0xffff ? 2 : 1;
    const end = start + width;
    segments.push({ text: value.slice(start, end), start, end });
    start = end;
  }
  return segments;
}

/**
 * A text folded a grapheme at a time, each grapheme's folded text placed in
 * the folded whole, so a match found there maps back to the text as written.
 */
export function foldedTextWithSourceMap(value: string, fold: (text: string) => string = foldSearchText) {
  let folded = "";
  const segments: FoldedSegment[] = [];
  for (const source of sourceSegments(value)) {
    const foldedSegment = fold(source.text);
    if (!foldedSegment) continue;
    const foldedStart = folded.length;
    folded += foldedSegment;
    segments.push({
      foldedStart,
      foldedEnd: folded.length,
      sourceStart: source.start,
      sourceEnd: source.end,
    });
  }
  return { folded, segments };
}
