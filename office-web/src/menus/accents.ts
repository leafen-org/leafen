// Words sought with the marks on their letters aside: a pattern in which each
// letter stands for itself and for every one of its own with a mark — e for é,
// ê and ẽ, o for ø, ss for ß, ae for æ —, and a letter's marks written apart
// (a combining accent, a Hebrew point, an Arabic vowel, a nukta) are passed
// over. A letter with its mark that is one of its alphabet's own — a Cyrillic
// й, a Greek ά, a kana が — stays itself. The pattern is one the page's
// regular expressions and the word processor's read alike.

/** A mark written after its letter, passed over: any, but in India's scripts the nukta alone, whose other marks are vowels. */
const marks = "\\p{M}*";
const nukta = "[\u093c\u09bc\u0a3c\u0abc\u0b3c\u0cbc]";
const mark = /\p{M}/gu;
/** Those of a stroke or a shape that no mark is written apart for, by their plain letter; and those that are two. */
const strokes: Record<string, string> = { ø: "o", ł: "l", đ: "d", ð: "d", ħ: "h", ŧ: "t", ı: "i" };
const pairs: Record<string, string> = { ß: "ss", æ: "ae", œ: "oe" };
const upper = (letter: string) => (letter === "ß" ? "ẞ" : letter.toUpperCase());

/** Each Latin letter's own with a mark, in its case. */
let own: Map<string, string> | null = null;
function marked(letter: string): string {
  if (!own) {
    own = new Map();
    const add = (plain: string, one: string) => own!.set(plain, (own!.get(plain) ?? "") + one);
    for (const [from, to] of [[0xc0, 0x24f], [0x1e00, 0x1eff]]) {
      for (let code = from; code <= to; code++) {
        const one = String.fromCharCode(code);
        const plain = one.normalize("NFD").replace(mark, "");
        if (plain !== one && /^[a-z]$/iu.test(plain)) add(plain, one);
      }
    }
    for (const [one, plain] of Object.entries(strokes)) {
      add(plain, one);
      if (one !== "ı") add(plain.toUpperCase(), upper(one));
    }
  }
  return own.get(letter) ?? "";
}

/** A letter as it is sought: without its mark, two for one that is two. */
function plainOf(letter: string): string {
  const lower = letter.toLowerCase();
  const plain = pairs[lower] ?? strokes[lower] ?? letter.normalize("NFD").replace(mark, "");
  if (!/^[a-z]+$/iu.test(plain)) return letter;
  return letter === lower ? plain : plain.toUpperCase();
}
const latin = (letter: string) => /^[a-z]$/iu.test(letter);
/** The letter and its own with a mark, any marks after it with it. */
const any = (letter: string) => `[${letter}${marked(letter)}]${marks}`;
const escaped = (words: string) => words.replace(/[\\^$.*+?()[\]{}|]/gu, "\\$&");

/** The alphabets whose letters may have marks written after them. */
const bears = /^[\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Script=Hebrew}\p{Script=Arabic}]$/u;
const indic = /^(?!\p{M})[\p{Script=Devanagari}\p{Script=Bengali}\p{Script=Gurmukhi}\p{Script=Gujarati}\p{Script=Oriya}\p{Script=Kannada}]$/u;
/** The words' letters without the marks put aside. */
const bare = (words: string) => words.normalize("NFC").replace(/([\p{Script=Latin}\p{Script=Greek}\p{Script=Cyrillic}\p{Script=Hebrew}\p{Script=Arabic}])\p{M}+/gu, "$1").replace(new RegExp(nukta, "gu"), "");

/** The pattern that finds some words with marks aside; null where they have no letter that bears any, found as they are. */
export function patternOf(words: string): string | null {
  const letters = [...[...bare(words)].map(plainOf).join("")];
  if (!letters.some((letter) => bears.test(letter) || indic.test(letter))) return null;
  let pattern = "";
  for (let at = 0; at < letters.length; at++) {
    const [one, next = ""] = [letters[at], letters[at + 1]];
    if (!latin(one)) {
      pattern += escaped(one) + (bears.test(one) ? marks : indic.test(one) ? `${nukta}?` : "");
      continue;
    }
    const single = Object.entries(pairs).find(([, two]) => two === (one + next).toLowerCase())?.[0];
    if (single) {
      pattern += `(?:${any(one)}${any(next)}|${one === one.toLowerCase() ? single : upper(single)}${marks})`;
      at++;
    } else pattern += any(one);
  }
  return pattern;
}

/** What finds some words in the page's own, the marks on their letters aside, and their case unless it is minded. */
export const finderOf = (words: string, matchCase = false): RegExp => new RegExp(patternOf(words) ?? escaped(words), matchCase ? "gu" : "giu");
/** The ways some words are written in others, marks aside: each once, one in other letters of its case with it unless the case is minded. */
export function waysIn(words: string, sought: string, matchCase = false): string[] {
  const found = words.match(finderOf(sought, matchCase)) ?? [];
  return [...new Map(found.map((way) => [matchCase ? way : way.toLowerCase(), way])).values()];
}
/** A pattern of just those ways, the longer before one it begins with. */
export const patternFor = (ways: string[]): string => `(?:${[...ways].sort((one, other) => other.length - one.length).map(escaped).join("|")})`;

/** What stands in a regular expression for itself and isn't a letter sought: an escape, a class of a name, a group's opening, a count. */
const written = /^(?:\\(?:[pPxuU]\{[^}]*\}|x[0-9a-f]{2}|u[0-9a-f]{4}|.)|\[:\^?[a-z]+:\]|\(\?(?:P?<[a-z_]\w*>|[a-z-]*[:)])|\{[\d,]+\})/iu;
/** A regular expression a person wrote, its letters found with marks aside too. */
export function patternIn(source: string): string {
  let [pattern, inside] = ["", false];
  for (let at = 0; at < source.length; at++) {
    const kept = written.exec(source.slice(at))?.[0];
    const one = source[at];
    if (kept) {
      pattern += kept;
      at += kept.length - 1;
    } else if (latin(one)) {
      // In a class of letters the marked ones beside it, but at an end of a range.
      const ranged = inside && (source[at + 1] === "-" || source[at - 1] === "-");
      pattern += !inside ? `(?:${any(one)})` : ranged ? one : one + marked(one);
    } else {
      if (one === "[" || one === "]") inside = one === "[";
      pattern += one;
    }
  }
  return pattern;
}
