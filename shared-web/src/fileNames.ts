// A file's name as every service's screens show it, by the one rule a name is
// kept under on the server (internal/filenames): the letters and marks of
// every script, digits, punctuation, symbols, emoji with the joiners that
// build them and a region's flag with its tag letters show; what shows
// nothing, or turns the rest of the name around, does not. A name kept
// before that rule, or one a person's own computer gives an upload, may still
// hold a right-to-left override — "invoice\u202Efdp.exe" reads as
// "invoiceexe.pdf", a program shown as a document — and a screen shows it as
// the rule would keep it, the name kept as it was.

/** A tab or a line break, which a name shows as a space. */
const BREAK = /[\t\n\v\f\r\u0085\u2028\u2029]/u;
/** A control, an invisible format character, a private-use character or a surrogate on its own. */
const HIDDEN = /[\p{Cc}\p{Cf}\p{Co}\p{Cs}]/u;
/** A letter read from the right: a name holding one could turn the words around it. */
const RIGHT_LETTER = /[\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}\p{Script=Samaritan}\p{Script=Mandaic}\p{Script=Adlam}]/u;

/**
 * Whether a character shows in a name after `last`, the code point shown
 * before it (-1 for none): every letter, mark, digit, punctuation mark,
 * symbol and space does, and so do the zero-width joiner and non-joiner and
 * the tag letters after a black flag; controls, the other format characters
 * (direction marks, embeddings, overrides and isolates), private-use
 * characters, surrogates on their own and noncharacters do not.
 */
function shows(last: number, current: string): boolean {
  const point = current.codePointAt(0) ?? 0;
  if (point === 0x200c || point === 0x200d) return true;
  if (point >= 0xe0020 && point <= 0xe007f) return last === 0x1f3f4 || (last >= 0xe0020 && last <= 0xe007f);
  if (point < 0x80) return point >= 0x20 && point !== 0x7f;
  if (HIDDEN.test(current)) return false;
  return !(point >= 0xfdd0 && point <= 0xfdef) && (point & 0xfffe) !== 0xfffe;
}

/**
 * A file's name as it shows: each tab or line break a space (a "\r\n" one),
 * what shows nothing taken out, and the spaces at either end trimmed. A
 * name of nothing that shows is "".
 */
export function shownFileName(name: string): string {
  let shown = "";
  let last = -1;
  for (const current of name) {
    if (current === "\n" && last === 0x0d) {
      // The second half of a "\r\n", one space already.
    } else if (BREAK.test(current)) {
      shown += " ";
    } else if (shows(last, current)) {
      shown += current;
    } else {
      continue;
    }
    last = current.codePointAt(0) ?? 0;
  }
  return shown.trim();
}

/**
 * What may make a name show otherwise, in an answer's JSON text: a control,
 * a format or private-use character or a noncharacter as it is, or one the
 * JSON writes as an escape (a tab, a line break, a control, a surrogate).
 */
const MAY_SHOW_OTHERWISE = /[\p{Cc}\p{Cf}\p{Co}\p{Cs}\p{Noncharacter_Code_Point}\u2028\u2029]|\\(?:[btnfr]|u00[01]|u007f|u202[89]|ud[89a-f])/iu;

/**
 * An answer's JSON text read with the name of every file it tells of as it
 * shows (shownFileName): an object `isFile` takes has each of its `fields`
 * that holds text shown so, wherever it stands in the answer. A service's
 * screens read their answers so, and show and say a file's name as it
 * shows wherever they take it from; the server keeps the name as it is.
 */
export function readShowingFileNames(text: string, isFile: (one: Record<string, unknown>) => boolean, fields: readonly string[]): unknown {
  if (!MAY_SHOW_OTHERWISE.test(text)) return JSON.parse(text);
  return JSON.parse(text, (_key, value: unknown) => {
    if (value === null || typeof value !== "object" || Array.isArray(value)) return value;
    const one = value as Record<string, unknown>;
    if (!isFile(one)) return value;
    for (const field of fields) {
      const name = one[field];
      if (typeof name === "string") one[field] = shownFileName(name);
    }
    return value;
  });
}

/**
 * A file's name put into a line of words a person reads — a notice, a
 * question, a tooltip —, as it shows (shownFileName) and, where its
 * direction could mix with the line's, set apart as a run of its own
 * (U+2068 … U+2069, as <bdi> sets one apart): a name holding a letter read
 * from the right, or any name in a screen that reads from the right, so
 * "Couldn't upload تقرير 2.pdf." or an Arabic line's "report.pdf." keeps its
 * words, its full stop and its brackets where they belong. A left-to-right
 * name in a left-to-right screen goes in as it is.
 */
export function fileNameInLine(name: string): string {
  const shown = shownFileName(name);
  const screenReadsFromRight = typeof document !== "undefined" && document.documentElement.dir === "rtl";
  return shown && (screenReadsFromRight || RIGHT_LETTER.test(shown)) ? `\u2068${shown}\u2069` : shown;
}
