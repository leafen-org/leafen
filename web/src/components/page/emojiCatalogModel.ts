// The emoji picker's catalog: "최근 사용한 항목", then the groups in their
// order, each emoji named in the reader's language and found by that
// language's name and words and by the English ones (a Chinese screen finds
// 👍 by "赞" and "thumbs up", by no Korean word), hands and people in the
// chosen skin tone. A filter ranks what it finds by the first of the emoji's
// words it matches, a whole word over a word's start over a part, earlier
// words higher, and the person's often used emoji first. A filter in Hangul
// still finds the Korean words on any screen, as every screen did before.

export const EMOJI_GROUPS = ["people", "nature", "food", "activity", "travel", "objects", "symbols", "flags"] as const;
export type EmojiGroup = typeof EMOJI_GROUPS[number];
export type EmojiSectionKey = "recent" | "callout" | EmojiGroup;

const SKIN_TONE_COUNT = 5;
export const SKIN_TONE_STORAGE_KEY = "leafen:emoji-skin-tone";

/** An emoji's words a filter is matched against, folded, in their ranking order, and the single words of them, each once. */
type EmojiWords = { keywords: readonly string[]; words: readonly string[] };

export type EmojiEntry = EmojiWords & {
  emoji: string;
  group: EmojiGroup;
  ko: string;
  en: string;
  /** Its name in the screen's language, its English one where that has none. */
  name: string;
  /** Its five skin tones, lightest first, when it has them. */
  tones?: readonly string[];
  /** Its Korean and English words, for a filter in Hangul on another language's screen. */
  hangul?: EmojiWords;
};

/** A screen language's names and words for the emoji (emojiNames/<language>.json, scripts/generate-emoji-names.mjs): each name, then its other words. */
export type EmojiNames = {
  /** The words hold the name too, cased as this language cases it. */
  nameInWords?: boolean;
  emoji: Readonly<Record<string, [string, string[]] | undefined>>;
};

export type EmojiCatalog = {
  entries: readonly EmojiEntry[];
  /** Every emoji the catalog draws, its tones included, to its entry. */
  byEmoji: ReadonlyMap<string, EmojiEntry>;
};

/** A section's emoji, and under a filter how well each matched it. */
export type EmojiSection = { key: EmojiSectionKey; items: readonly string[]; ranks?: readonly number[] };

/** The catalog's own file (emojiCatalog.generated.json): each emoji's group, Korean and English names and words, and its tones. */
export type RawEmojiCatalog = { groups: string[]; emoji: Array<[string, number, string, string, string[], string[], string[]?]> };

const fold = (value: string) => value.normalize("NFC").toLowerCase();

function wordsOf(keywords: readonly string[]): EmojiWords {
  return { keywords, words: [...new Set(keywords.flatMap((word) => word.split(" ")).filter(Boolean))] };
}

/** The screen language's own words for an emoji: its name first, then the table's others. */
function ownWords(names: EmojiNames, [name, words]: [string, string[]]) {
  return (names.nameInWords ? words : [emojiSearchText(fold(name)), ...words]).map(fold);
}

/**
 * The catalog as a screen language reads it: named in that language, found by
 * its words (the Korean list on a Korean screen, `names` on another's) and the
 * English ones.
 */
export function parseEmojiCatalog(raw: RawEmojiCatalog, language = "ko", names?: EmojiNames): EmojiCatalog {
  const entries: EmojiEntry[] = [];
  const byEmoji = new Map<string, EmojiEntry>();
  const korean = language.startsWith("ko");
  for (const [emoji, groupIndex, ko, en, koWords, enWords, tones] of raw.emoji) {
    const group = raw.groups[groupIndex] as EmojiGroup;
    if (!EMOJI_GROUPS.includes(group)) continue;
    const english = enWords.map(fold);
    const named = names?.emoji[emoji];
    const own = korean ? koWords.map(fold) : named ? ownWords(names!, named) : [];
    const entry: EmojiEntry = {
      emoji, group, ko, en, name: korean ? ko : named?.[0] ?? en,
      ...(tones?.length === SKIN_TONE_COUNT ? { tones } : {}),
      // Each language's list holds a word once; the two follow one another as they are.
      ...wordsOf([...own, ...english]),
      ...(korean ? {} : { hangul: wordsOf([...koWords.map(fold), ...english]) }),
    };
    entries.push(entry);
    byEmoji.set(emoji, entry);
    for (const toned of entry.tones ?? []) byEmoji.set(toned, entry);
  }
  return { entries, byEmoji };
}

/** The emoji as drawn in a skin tone: 0 is the default yellow. */
export function emojiInTone(entry: EmojiEntry, tone: number) {
  return tone > 0 ? entry.tones?.[tone - 1] ?? entry.emoji : entry.emoji;
}

export function emojiName(entry: EmojiEntry | undefined) {
  return entry?.name ?? "";
}

/**
 * A typed filter or a word as the emoji search reads it: lowercase, each "_"
 * a space, a "-" before a letter a space ("woman-boy": "woman boy"), one
 * ending a word after a letter or number dropped, spaces run together and
 * trimmed. The catalog's words are kept so (emoji-search-words.mjs), "-_-"
 * as "- -". A dotted capital "İ" reads as "i", as Turkish lowercases it.
 */
export function emojiSearchText(value: string) {
  return value.toLowerCase().replace(/i\u0307/g, "i").replace(/_/g, " ").replace(/([a-z0-9])-$/g, "$1").replace(/-([a-z])/g, " $1")
    .replace(/\s+/g, " ").trim();
}

/**
 * How well an emoji's words match a filter, or undefined where they don't:
 * the filter holding the emoji itself, then an emoticon typed
 * after ":", a whole word, a word's start — each the higher the earlier the
 * word, so one late in the list can rank below even a part
 * ("indifferent" finds 🤷‍♂️🤷‍♀️ before 😑, whose word comes later) — then
 * several typed words each starting one of its words, those that are whole words counting
 * twice ("japan flag": 🇯🇵, then 🎏 and 🎌 in their order, typed either way
 * round), then a part of a word. The filter is
 * read as emojiSearchText reads it ("o_c" is "o c", a part of the clocks'
 * "twelve o clock" and of "tornado cloud"; "t_t" finds 😛 by "stuck out
 * tongue"), the typed words split as typed; from three letters on with no
 * space, a word is matched without its spaces. A filter of marks alone
 * ("_") finds every emoji.
 */
export function emojiMatchRank(emoji: string | undefined, keywords: readonly string[], words: readonly string[], typed: string) {
  const filter = emojiSearchText(typed);
  if (!filter) return 100;
  const at = emoji ? filter.indexOf(emoji) : -1;
  if (at !== -1) return 100 - at;
  const spaced = filter.length < 3 || filter.includes(" ") ? keywords : keywords.map((word) => word.replaceAll(" ", ""));
  const emoticon = spaced.indexOf(`:${filter}`);
  if (emoticon !== -1) return 100 - emoticon;
  const whole = spaced.indexOf(filter);
  if (whole !== -1) return (10 - whole) * 10;
  const start = spaced.findIndex((word) => word.startsWith(filter));
  if (start !== -1) return 10 - start;
  const parts = typed.split(" ").filter(Boolean);
  if (parts.length > 1 && parts.every((part) => words.some((word) => word.startsWith(part)))) {
    return parts.reduce((sum, part) => sum + (words.includes(part) ? 2 : 1), 0);
  }
  if (spaced.some((word) => word.includes(filter))) return 1;
  return undefined;
}

/**
 * The picker's sections: without a filter the recent emoji and every group;
 * with one, the groups holding what it finds, each in rank order (`bonus`
 * raising the person's often used emoji), in their order.
 */
export function emojiSections(catalog: EmojiCatalog, query: string, recent: readonly string[], tone: number,
  bonus: (emoji: string) => number = () => 0, suggested: readonly string[] = []): EmojiSection[] {
  const filter = fold(query.trim());
  const hangul = /\p{Script=Hangul}/u.test(filter);
  const sections: EmojiSection[] = [];
  if (!filter && recent.length > 0) {
    sections.push({ key: "recent", items: recent.map((emoji) => {
      const entry = catalog.byEmoji.get(emoji);
      return entry ? emojiInTone(entry, tone) : emoji;
    }) });
  }
  // What the thing being given an icon suggests comes next, unfiltered: a
  // callout's "콜아웃" row.
  const suggestedItems = filter ? [] : suggested.flatMap((emoji) => {
    const entry = catalog.byEmoji.get(emoji);
    return entry ? [emojiInTone(entry, tone)] : [];
  });
  if (suggestedItems.length > 0) sections.push({ key: "callout", items: suggestedItems });
  for (const group of EMOJI_GROUPS) {
    const found: Array<{ emoji: string; rank: number }> = [];
    for (const entry of catalog.entries) {
      if (entry.group !== group) continue;
      const searched = hangul ? entry.hangul ?? entry : entry;
      const rank = filter ? emojiMatchRank(entry.emoji, searched.keywords, searched.words, filter) : 0;
      if (rank !== undefined) found.push({ emoji: emojiInTone(entry, tone), rank: rank + (filter ? bonus(entry.emoji) : 0) });
    }
    if (filter) found.sort((left, right) => right.rank - left.rank);
    if (found.length > 0) {
      sections.push({ key: group, items: found.map((item) => item.emoji), ...(filter ? { ranks: found.map((item) => item.rank) } : {}) });
    }
  }
  return sections;
}

/** A stored skin tone, or the default (no tone) for anything else. */
export function skinToneFrom(stored: string | null) {
  const tone = Number(stored);
  return stored !== null && Number.isInteger(tone) && tone >= 0 && tone <= SKIN_TONE_COUNT ? tone : 0;
}
