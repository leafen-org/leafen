import { i18next } from "@/i18n";

// The one way a name's first letter is drawn where a picture stands in for
// it — a person's avatar, a workspace's, teamspace's, connection's, service's
// or app's mark, a sign-in wall, a share row, an admin list. Every place reads
// it here, so a name reads the same everywhere and no place draws half a
// character.
//
// - The first letter a reader sees (a grapheme): an emoji whole, with its
//   joined people ("👨‍👩‍👧"), a letter with its marks ("Á" written as A and an
//   accent), a Hindi conjunct with its vowel sign ("क्षि"), a Thai leading
//   vowel ("เ"), a character beyond the basic plane ("𠮷"); cut as one UTF-16
//   unit, the last two drew a broken "�".
// - Upper case as the screen's language writes it ("i" is "İ" in Turkish),
//   unless that turns one letter into two ("ß" stays "ß", not "SS"); a place
//   that draws the letter as written (`asWritten`) keeps its case, as an
//   agent's face does ("h" for "hermes agent") and the workspace marks always have.
// - A name with nothing to show — empty or spaces — shows "?".

const segmenters = new Map<string, Intl.Segmenter | null>();

function firstGrapheme(text: string, language: string): string {
  let segmenter = segmenters.get(language);
  if (segmenter === undefined) {
    try {
      segmenter = typeof Intl.Segmenter === "function" ? new Intl.Segmenter(language || undefined, { granularity: "grapheme" }) : null;
    } catch {
      segmenter = null;
    }
    segmenters.set(language, segmenter);
  }
  if (segmenter) {
    for (const { segment } of segmenter.segment(text)) return segment;
    return "";
  }
  return Array.from(text)[0] ?? "";
}

/** A name's first letter as its picture draws it, "?" for a name with none. */
export function nameInitial(name: string | null | undefined, { asWritten = false }: { asWritten?: boolean } = {}): string {
  const text = (name ?? "").trim();
  if (!text) return "?";
  const language = i18next.resolvedLanguage ?? i18next.language ?? "";
  const letter = firstGrapheme(text, language);
  if (asWritten) return letter;
  let upper = letter;
  try {
    upper = letter.toLocaleUpperCase(language || undefined);
  } catch {
    upper = letter.toUpperCase();
  }
  return Array.from(upper).length > Array.from(letter).length ? letter : upper;
}
