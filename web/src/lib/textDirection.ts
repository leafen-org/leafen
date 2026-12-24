/**
 * A block's text direction: text blocks find their direction from their
 * words unless set to left-to-right
 * or right-to-left from the block menu's "텍스트 방향", which the menu offers
 * when the app speaks a right-to-left language or "텍스트 방향 제어 항상
 * 표시" is on. A code block takes its code's first letter's way, each of
 * its lines reading by its own words. A simple table's cells take the
 * frame's way where the app reads from the left, and read by
 * their own words where it reads from the right, as any value a person wrote
 * (ownWords): an English colour table under a Hebrew screen keeps "63 74 42"
 * and "#C8553D", its columns still laid from the frame's start.
 */
export const TEXT_DIRECTIONS = ["auto", "ltr", "rtl"] as const;
export type TextDirection = (typeof TEXT_DIRECTIONS)[number];

export const TEXT_DIRECTION_BLOCK_TYPES = new Set([
  "paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "bulleted_list_item", "numbered_list_item",
  "to_do", "toggle", "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4", "quote", "callout",
]);

/** The direction a block's content sets; "auto" when it sets none. */
export function blockTextDirection(content: Record<string, unknown> | undefined): TextDirection {
  const value = content?.textDirection;
  return value === "ltr" || value === "rtl" ? value : "auto";
}

// A letter of a script written from the right, or any other letter: the first
// of them in a text sets which way it reads, as a browser's dir="auto" finds it.
const FIRST_STRONG = /(\p{Script=Hebrew}|\p{Script=Arabic}|\p{Script=Syriac}|\p{Script=Thaana}|\p{Script=Nko}|\p{Script=Samaritan}|\p{Script=Mandaic}|\p{Script=Adlam})|\p{L}/u;

/** Which way a text reads by its first letter, left to right with none: the
 * direction a dir="auto" block finds, for what CSS can't ask of it (its
 * marks' sides and arrows, `data-reads`). */
export function wordsDirection(text: string): "ltr" | "rtl" {
  return FIRST_STRONG.exec(text)?.[1] ? "rtl" : "ltr";
}

/** Whether a text has a letter to read its way by: none in an empty line or one of digits and marks. */
export function wordsNameDirection(text: string): boolean {
  return FIRST_STRONG.test(text);
}

const RIGHT_LETTER = /\p{Script=Hebrew}|\p{Script=Arabic}|\p{Script=Syriac}|\p{Script=Thaana}|\p{Script=Nko}|\p{Script=Samaritan}|\p{Script=Mandaic}|\p{Script=Adlam}/u;
const LEFT_LETTER = /(?![\p{Script=Hebrew}\p{Script=Arabic}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}\p{Script=Samaritan}\p{Script=Mandaic}\p{Script=Adlam}])\p{L}/u;

/** Whether a text holds letters read both ways — an Arabic name with an English model number. */
export function wordsReadBothWays(text: string): boolean {
  return RIGHT_LETTER.test(text) && LEFT_LETTER.test(text);
}

/**
 * How a value a person wrote is drawn where the frame lays it out — a page's
 * title in a list or the sidebar, a cell's or a card's value. Where the app
 * reads from the right, its words read their own way (dir="auto"): an English
 * name keeps its full stop at its end and is cut at its end, as the editor's
 * blocks read; it still lines up with the frame's start while it fits
 * (styles.css, `data-own-words`). Where the app reads from the left it takes
 * the frame's way, in table cells, lists and the sidebar alike (an Arabic
 * title in a Korean table reads left to right, cut at its start). A value that reads left to right in every language — a phone
 * number, an email or web address, code, a key — is `ltr` in every frame, so
 * "+971 4 555 0142" never turns into "0142 555 4 971+".
 *
 * A database property's name in its column head and on its row page
 * ("frame") takes the frame's way in every language: under a right-to-left
 * screen an English or Korean name lines up from the right and, too long, is
 * cut at the frame's end, its own start, so the end of a long name shows.
 *
 * A database value in its table cell or on a board's or gallery's card
 * ("cell", "ltrCell" for one that reads left to right) lines up with the
 * column under a right-to-left screen: its line lies from the frame's start
 * and, too long for its cell or card, is cut at the frame's end, as each of
 * the column's values, while its words keep their own
 * order inside it — an English sentence its full stop at its end, a phone
 * number its order (styles.css, `data-own-words="cell"`). Edited, it reads
 * its own way whole, as any field typed in.
 *
 * A card's title on a board or in a gallery ("lines"), which wraps onto lines
 * of its own, reads its own way under any screen: it spans its row beside its
 * icon and sets each line from its words' own start, so an English or Korean
 * title starts at the left and an Arabic one at the right, whichever side the
 * frame starts from (styles.css, `data-own-words="lines"`).
 *
 * Given its `words`, the box also says which way they read (`data-reads`),
 * for what CSS can't ask of a dir="auto" box: the side of the room a sidebar
 * row's title keeps for its "+" and "⋯" (styles.css, --own-words-end-room).
 */
export function ownWords(kind: "words" | "ltr" | "frame" | "cell" | "ltrCell" | "lines" = "words", words?: string): OwnWords {
  if (kind === "ltrCell") return appReadsFromRight() ? LEFT_TO_RIGHT_CELL : LEFT_TO_RIGHT_VALUE;
  if (kind === "lines") return WORDS_ON_THEIR_LINES;
  if (kind === "ltr") return LEFT_TO_RIGHT_VALUE;
  if (kind === "cell") return appReadsFromRight() ? WORDS_IN_A_CELL : WORDS_THE_FRAMES_WAY;
  if (kind === "frame" || !appReadsFromRight()) return WORDS_THE_FRAMES_WAY;
  if (words === undefined) return WORDS_THEIR_WAY;
  // With no letter to read by, a dir="auto" box takes the frame's way, here from the right.
  return wordsNameDirection(words) && wordsDirection(words) === "ltr" ? WORDS_READ_FROM_LEFT : WORDS_READ_FROM_RIGHT;
}
/** A choice's words in a list of the app's own: read from the left where every letter does ("C#", a page's English name), else the frame's way. */
export const choiceWords = (words: string): OwnWords | undefined => (appReadsFromRight() && !RIGHT_LETTER.test(words) ? WORDS_THEIR_WAY : undefined);

/**
 * How a line of a page is drawn where the page itself isn't: in search's preview, on a card or in a feed. It reads the way its block is set to; else, under a screen read from the right, as the page draws it, its own way from its
 * own start, its bullet or box at that side; under any other, the frame's.
 */
export function pageLineWords(content?: Record<string, unknown>): OwnWords | undefined {
  const set = blockTextDirection(content);
  return set !== "auto" ? { dir: set, "data-own-words": "lines" } : appReadsFromRight() ? WORDS_ON_THEIR_LINES : undefined;
}

/**
 * How a line of a page's version is drawn: as its page draws it, under any screen — the way its block is set to, else by its
 * `words`, whose first letter says it and not its number's ("a."). A line read from the right in a screen read from the left
 * starts at the right, its bullet, its box or its quote's line with it.
 */
export function versionLineWords(words: string, content?: Record<string, unknown>): OwnWords | undefined {
  if (blockTextDirection(content) !== "auto" || !wordsNameDirection(words)) return pageLineWords(content);
  if (wordsDirection(words) === "rtl") return LINE_FROM_RIGHT;
  return appReadsFromRight() ? LINE_FROM_LEFT : undefined;
}

type OwnWords = Readonly<{ dir?: TextDirection; "data-own-words": "" | "cell" | "lines"; "data-reads"?: "ltr" | "rtl" }>;
// The same objects each time, so a field given them is not set again at each drawing.
const LEFT_TO_RIGHT_VALUE: OwnWords = Object.freeze({ dir: "ltr", "data-own-words": "" });
const LEFT_TO_RIGHT_CELL: OwnWords = Object.freeze({ dir: "ltr", "data-own-words": "cell" });
const WORDS_IN_A_CELL: OwnWords = Object.freeze({ dir: "auto", "data-own-words": "cell" });
const WORDS_ON_THEIR_LINES: OwnWords = Object.freeze({ dir: "auto", "data-own-words": "lines" });
const LINE_FROM_RIGHT: OwnWords = Object.freeze({ dir: "rtl", "data-own-words": "lines" });
const LINE_FROM_LEFT: OwnWords = Object.freeze({ dir: "ltr", "data-own-words": "lines" });
const WORDS_THEIR_WAY: OwnWords = Object.freeze({ dir: "auto", "data-own-words": "" });
const WORDS_READ_FROM_LEFT: OwnWords = Object.freeze({ dir: "auto", "data-own-words": "", "data-reads": "ltr" });
const WORDS_READ_FROM_RIGHT: OwnWords = Object.freeze({ dir: "auto", "data-own-words": "", "data-reads": "rtl" });
const WORDS_THE_FRAMES_WAY: OwnWords = Object.freeze({ "data-own-words": "" });

// The app's language sets <html dir> (i18n/index.ts), which the page's frame
// reads by; a change of it starts the app again (AccountPreferences).
export function appReadsFromRight() {
  return typeof document !== "undefined" && document.documentElement.dir === "rtl";
}

/**
 * The way a text block's children indent (EditorBlocks.module.css .children):
 * its set direction, or its words' while it finds it from them (an Arabic
 * list item's children in from the right in a left-to-right app); none for
 * other blocks and a callout, whose text alone
 * finds its own. Its words are what the editor holds of its line, or else
 * its content's spans; the way its line is `shown` by the line's own view
 * where given (nativeTiptapLineWay.ts), which follows each letter typed and
 * a line with none.
 */
export function blockChildrenDirection(block: { type: string; content?: Record<string, unknown> }, words?: string,
  shown?: "ltr" | "rtl"): "ltr" | "rtl" | undefined {
  if (!TEXT_DIRECTION_BLOCK_TYPES.has(block.type)) return undefined;
  const set = blockTextDirection(block.content);
  if (set !== "auto") return set;
  const rich = block.content?.rich;
  if (block.type === "callout") return undefined;
  if (shown) return shown;
  if (words !== undefined) return wordsDirection(words);
  return Array.isArray(rich) ? wordsDirection(rich.map((span) => (typeof span?.text === "string" ? span.text : "")).join("")) : undefined;
}

const RIGHT_TO_LEFT_LANGUAGES = new Set(["ar", "he", "fa", "ur"]);

export function isRightToLeftLanguage(language: string) {
  return RIGHT_TO_LEFT_LANGUAGES.has(language.toLowerCase().split(/[-_]/u)[0] ?? "");
}
