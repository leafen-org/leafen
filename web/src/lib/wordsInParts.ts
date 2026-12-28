/** A part of a translated line: the piece it is (`<name>…</name>`), or none for the words between pieces. */
export interface WordsPart {
  tag: string | null;
  text: string;
  /** Whether a space parts it from what comes before. */
  spaced: boolean;
}

/**
 * A translated line holding pieces, in its order, for a line laid out part by
 * part: a row of boxes drops the spaces at its parts' edges and those between
 * them, wherever a language writes them ("<m>in</m> <db></db>", "<db></db><m>
 * daxilində </m><m>yeni</m>"), and its words ran together. Each part comes
 * without them and says whether one was before it, for its row to leave a gap.
 */
export function wordsInParts(line: string): WordsPart[] {
  const parts: WordsPart[] = [];
  let spaced = false;
  for (const [, tag, inside, between] of line.matchAll(/<(\w+)>(.*?)<\/\1>|([^<]+)/gsu)) {
    const words = tag ? inside : between;
    const text = words.trim();
    if (!tag && !text) {
      spaced = true;
      continue;
    }
    parts.push({ tag: tag ?? null, text, spaced: spaced || /^\s/u.test(words) });
    spaced = /\s$/u.test(words);
  }
  return parts;
}
