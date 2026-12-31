// A Korean particle goes by the sound the word before it ends in, so a line with
// a name in it writes the pair of them — "{name}을(를)" — and the one that fits
// is chosen as the name is known: "밤회사를", "봄마을을". A word whose sound isn't
// written in it, as one in Latin letters, keeps the pair. The server's own lines
// go by the same rule (internal/koreanparticles).

// Each pair: what follows a word closed by a consonant, and what an open one.
const PAIRS: Record<string, readonly [string, string]> = {
  "을(를)": ["을", "를"], "이(가)": ["이", "가"], "은(는)": ["은", "는"], "과(와)": ["과", "와"], "와(과)": ["과", "와"], "(으)로": ["으로", "로"],
};
const PAIR = /(?:을\(를\)|이\(가\)|은\(는\)|과\(와\)|와\(과\)|\(으\)로)/;
// What may stand between a word and its particle: what closes a quotation, or what the word is drawn in.
const CLOSING = /(?:["”’'`*\])}]|<\/\w+>)*/;

/** A pair after a place in a line of words: what closes the place's quotation, then the pair. */
export const PAIR_AFTER = `(?:${CLOSING.source}${PAIR.source})`;

// How a digit's name ends: closed, in ㄹ, or open.
const DIGITS = ["closed", "l", "open", "closed", "open", "open", "closed", "l", "l", "open"] as const;

/** How a word's sound ends, "" where the word doesn't say. */
function soundOf(word: string): "closed" | "l" | "open" | "" {
  // A place marked to be drawn (sentencePlaces) has its words later.
  if (word.endsWith("\u0000")) return "";
  const said = word.replace(/[^\p{L}\p{N}]+$/u, "");
  const last = said.at(-1) ?? "";
  if (/[0-9]/.test(last)) return /[\p{L}]/u.test(said.replace(/[0-9.,]+$/, "").at(-1) ?? "") && !/[가-힣][0-9.,]+$/.test(said) ? "" : DIGITS[Number(last)]!;
  const at = last.charCodeAt(0) - 0xac00;
  if (!(at >= 0 && at < 11172)) return "";
  return at % 28 === 0 ? "open" : at % 28 === 8 ? "l" : "closed";
}

/** Whether a word ends in a syllable closed by a consonant, after which Korean says 이 for 가. */
export const closed = (word: string): boolean => /[가-힣]$/.test(word) && soundOf(word) !== "open";

/** The words that follow a word, the pair they begin with (after what closes its quotation) as the one of it that fits. */
export function followed(after: string, word: string): string {
  const pair = new RegExp(`^(${CLOSING.source})(${PAIR.source})`).exec(after);
  const sound = pair && soundOf(word);
  if (!pair || !sound) return after;
  const [shut, open] = PAIRS[pair[2]!]!;
  return pair[1] + (sound === "open" || (sound === "l" && pair[2] === "(으)로") ? open : shut) + after.slice(pair[0].length);
}

/** A line's {names} filled in, one that isn't given left as it is, and the particle after each the one that fits it. */
export const filledLine = (line: string, given: (name: string) => string | undefined): string =>
  line.replace(/\{(\w+)\}([^{]*)/g, (whole, name: string, after: string) => {
    const value = given(name);
    return value === undefined ? whole : value + followed(after, value);
  });

const PAIRS_IN_A_LINE = new RegExp(PAIR.source, "g");
const ONLY_A_PAIR = new RegExp(`^${PAIR.source}$`);
const CLOSED_OFF = new RegExp(`${CLOSING.source}$`);

/**
 * A whole line, its values in it already, each pair as the one that fits what
 * stands before it: the value that ends there, whole, or the word. A value that
 * writes a pair in its own words — a page called "을(를) 고르는 법" — keeps the
 * whole line as it is.
 */
export function particlesOfLine(line: string, given: Iterable<unknown> = []): string {
  if (!PAIR.test(line)) return line;
  const values = [...given].filter((value): value is string => typeof value === "string" && value !== "" && !ONLY_A_PAIR.test(value));
  if (values.some((value) => PAIR.test(value))) return line;
  return line.replace(PAIRS_IN_A_LINE, (pair, at: number) => {
    const before = line.slice(0, at).replace(CLOSED_OFF, "");
    return followed(pair, values.find((value) => before.endsWith(value)) ?? before.split(/\s/).at(-1)!);
  });
}
