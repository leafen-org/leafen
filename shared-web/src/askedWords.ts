// What a person is asked before something is done in their name, in the
// language they read. The server sends each line twice (internal/meant): as a
// sentence, in Korean or English, and by what it means — the name of its words
// and what stands in them. A screen that has the words says them
// (locales/<language>/asked.json, one catalog with the server's sentences:
// scripts/generate-asked-words.mjs). A line of a meaning this screen doesn't
// know — a newer server's —, one that lacks a value its words show or brings
// one they don't, and one of a server too old to say what it means read as
// the server's sentence: nothing asked is ever left out.
//
// A name in a line — a file's, a person's, an app's — is someone else's to
// choose, so it comes as a piece of its own, for the screen to set apart from
// the words around it (<bdi>).
import { documentDirectionForLanguage } from "./languages";
import { heldAsSaid, lineWords, numberText } from "./countedWords";
import { fromTo } from "./fromTo";
import { followed } from "./koreanParticles";
import { joinSentences, labelled, listed, noted } from "./sentenceGap";

export type AskedValue = { name?: string; user?: string; count?: number; at?: string; words?: AskedLine; list?: AskedValue[] };
/** A line by its meaning: the name of its words, and what stands in them. */
export type AskedLine = { means: string; of?: Record<string, AskedValue> };
/** A question's lines by their meaning, one for each of its sentences: null for one that has none. */
export type AskedMeans = { does?: AskedLine | null; details?: (AskedLine | null)[] | null; effect?: (AskedLine | null)[] | null };
/** A stretch of a line: words, or a name in them — someone of the messenger's by their ID there (user), whom its screen names. */
export type AskedPiece = string | { name: string; user?: string };
type Named = Exclude<AskedPiece, string>;

type Words = Partial<Record<string, string>>;
/** The words the lines are said in: a language's own, and English's for what it lacks. */
export type AskedWords = { language: string; own: Words; english: Words };

const bundles = import.meta.glob<Words>("./locales/*/asked.json", { import: "default" });
const bundleOf = (language: string) => bundles[`./locales/${language}/asked.json`] ?? bundles[`./locales/${language.split("-")[0]}/asked.json`];

/** Reads the words of a language; null where they don't come, and every line reads as the server's sentence. */
export async function readAskedWords(language: string): Promise<AskedWords | null> {
  try {
    const [own, english] = await Promise.all([bundleOf(language)?.() ?? {}, bundleOf("en")!()]);
    return { language, own, english };
  } catch {
    return null;
  }
}

const placesOf = (words: string): string[] => [...new Set([...words.matchAll(/\{(\w+)\}/gu)].map((match) => match[1]!))].sort();
const same = (one: string[], other: string[]) => one.length === other.length && one.every((each, at) => each === other[at]);

/** A line this screen can't say. */
class Unknown extends Error {}

// A name keeps its place in the line by a mark that no name has in it.
const MARK = /\u0000(\d+)\u0000/;

/** The lines made of others, in the punctuation of the language, by what stands in them. */
const SHAPES: Record<string, { places: string[]; say: (values: Record<string, string>, language: string) => string }> = {
  on: { places: ["does", "what"], say: ({ does, what }) => `${does} · ${what}` },
  only: { places: ["what"], say: ({ what }) => what! },
  within: { places: ["name", "place"], say: ({ place, name }) => `${place} › ${name}` },
  field: { places: ["field", "value"], say: ({ field, value }, language) => labelled(field!, value!, language) },
  change: { places: ["after", "before", "field"], say: ({ field, before, after }, language) => labelled(field!, fromTo(before!, after!), language) },
  noted: { places: ["note", "what"], say: ({ what, note }, language) => noted(what!, note!, language) },
  is: { places: ["role", "who"], say: ({ who, role }) => `${who} — ${role}` },
  turns: { places: ["after", "before", "who"], say: ({ who, before, after }) => `${who} — ${fromTo(before!, after!)}` },
};

function said(line: AskedLine, words: AskedWords, names: Named[]): string {
  const { language } = words;
  const of = line.of ?? {};
  const given = Object.keys(of).sort();
  const values = () => Object.fromEntries(given.map((place) => [place, valueSaid(of[place]!, words, names)]));
  const shape = Object.hasOwn(SHAPES, line.means) ? SHAPES[line.means]! : undefined;
  if (shape) {
    if (!same(shape.places, given)) throw new Unknown(line.means);
    return shape.say(values(), language);
  }
  const count = of.count?.count;
  const held = (bundle: Words) => lineWords(bundle, {}, language, line.means, count);
  const known = (text: string) => text !== line.means && same(placesOf(text), given);
  // A translation that shows other values than the line has is passed over for the English.
  const own = held(words.own);
  const text = known(own) ? own : lineWords({}, words.english, language, line.means, count);
  if (!known(text)) throw new Unknown(line.means);
  const filled = values();
  const right = documentDirectionForLanguage(language) === "rtl";
  // A name stands in the line by its number till it is drawn, and the particle after it goes by the name.
  const sounded = (value: string) => value.replace(/\u0000(\d+)\u0000$/, (_, at: string) => names[Number(at)]!.user ? "" : names[Number(at)]!.name);
  const whole = text.replace(/\{(\w+)\}([^{]*)/gu, (_, place: string, after: string) =>
    (right ? heldAsSaid(filled[place]!) : filled[place]!) + followed(after, sounded(filled[place]!)));
  // English in a line read from the right keeps its own way, its full stop at its end.
  return right && text !== own ? `\u2066${whole}\u2069` : whole;
}

function valueSaid(value: AskedValue, words: AskedWords, names: Named[]): string {
  if (typeof value.name === "string" && value.name) return `\u0000${names.push({ name: seen(value.name) }) - 1}\u0000`;
  if (typeof value.user === "string" && value.user) return `\u0000${names.push({ name: value.user, user: value.user }) - 1}\u0000`;
  if (typeof value.count === "number") return numberText(value.count, words.language);
  if (value.words) return said(value.words, words, names);
  if (value.list?.length) return listed(value.list.map((each) => valueSaid(each, words, names)), words.language);
  const at = value.at ? new Date(value.at) : null;
  if (at && !Number.isNaN(at.getTime())) return new Intl.DateTimeFormat(words.language, { dateStyle: "long", timeStyle: "short", numberingSystem: "latn" }).format(at);
  throw new Unknown("value");
}

// What isn't seen, or turns the line's way, has no place in what someone is asked: a name with such letters reads otherwise than it is.
const UNSEEN = /[\p{Cc}\u00ad\u034f\u061c\u115f\u1160\u17b4\u17b5\u180e\u200b\u200e\u200f\u2028-\u202e\u2060-\u206f\u2800\u3164\ufeff\uffa0\u{e0000}-\u{e0fff}]+/gu;

/** Text someone else wrote, or a sentence with a name in it, on one line and with nothing in it that isn't seen. */
export const seen = (text: string): string => text.replace(UNSEEN, " ").replace(/\s+/gu, " ").trim();

/** A line's pieces in the words' language, or null where this screen can't say it. */
export function askedPieces(line: AskedLine | null | undefined, words: AskedWords | null): AskedPiece[] | null {
  if (!line || !words) return null;
  const names: Named[] = [];
  try {
    return said(line, words, names).split(MARK).map((piece, at) => (at % 2 ? names[Number(piece)]! : piece)).filter((piece) => piece !== "");
  } catch (error) {
    if (error instanceof Unknown) return null;
    throw error;
  }
}

/** Pieces as plain text, for where only text goes. */
export const askedText = (pieces: readonly AskedPiece[]): string => pieces.map((piece) => (typeof piece === "string" ? piece : piece.name)).join("");

/** One line as a screen shows it: known, in its language; else the server's sentence. */
export type AskedSaid = { known: boolean; pieces: AskedPiece[] };

const lineSaid = (line: AskedLine | null | undefined, sentence: string, words: AskedWords | null): AskedSaid => {
  const pieces = askedPieces(line, words);
  return pieces ? { known: true, pieces } : { known: false, pieces: [seen(sentence)] };
};

/** A question as the server sends it: its sentences, and what each means where the server says so. */
export type AskedQuestion = { does: string; details?: string[]; effect?: string; means?: AskedMeans };

/** A question's lines as a screen shows them: what it does, each thing more, and what a yes lets happen. */
export function askedQuestion(question: AskedQuestion, words: AskedWords | null): { does: AskedSaid; details: AskedSaid[]; effect: AskedSaid | null } {
  const { means } = question;
  const details = question.details ?? [];
  // Meanings that don't stand one for one beside the sentences could be another line's.
  const meant = means?.details?.length === details.length ? means.details : [];
  const effects = (means?.effect ?? []).map((line) => askedPieces(line, words));
  const effect = question.effect && effects.length && effects.every((pieces) => pieces !== null)
    ? { known: true, pieces: [joinSentences(effects.map((pieces) => askedText(pieces!)))] }
    : question.effect ? { known: false, pieces: [seen(question.effect)] } : null;
  return { does: lineSaid(means?.does, question.does, words), details: details.map((sentence, at) => lineSaid(meant[at], sentence, words)), effect };
}
