// The words the block menus — the "/" menu and the block "⋮⋮" menu — find
// their rows by. A row's words stand in the screen catalogs, one key a row
// under slashMenu:searchWords (a block or the type a block turns into by its
// item key, "colors.<color>", "groups.<group>", "recentColor" and
// "recentColorList"), so a language holds its own:
// - English and Korean are Leafen's own words, tuned over a wide set of
//   queries (every row name, common words, and their 1–3 letter starts, on a
//   Korean and an English screen) so the rows come back in a steady order;
//   some words stand twice to keep that order (TURN words below);
// - Japanese and Chinese are Leafen's own short lists: other words for a row
//   (表 for テーブル, 标题 for a heading), kana readings (みだし for 見出し,
//   てーぶる for テーブル), and pinyin and zhuyin without tones, so what an
//   input method shows while a word is still being typed finds its row too;
// - a language with no words of its own finds rows by the names they show
//   and the English.
// A "/" block row's Markdown hint follows its words, and an embed service's
// words are its name in every language (here, not in the catalogs).
// The menus score one line of a row's words (actionMenuScore): the "/" menu's
// line is these words, its group's words and these words again
// (blockDefinitionSearch), the block menu's the same (blockMenuSearch).

import { i18next } from "@/i18n";

/** The language whose search words the menus read: Korean or English, else none (null). */
export function searchWordsLanguage(): "ko" | "en" | null {
  const language = screenLanguage();
  return language.startsWith("ko") ? "ko" : language.startsWith("en") ? "en" : null;
}

const screenLanguage = () => i18next.resolvedLanguage ?? i18next.language ?? "";

/**
 * A row's search words: its key under slashMenu:searchWords, or `every`, its
 * words in every language; and a "/" block row's Markdown hint (`tail`).
 */
export type SearchWords = { key?: string; every?: string; tail?: string };

// A row's words in `language`'s catalog alone, "" where it has none (or no
// catalog is loaded yet).
function catalogWords(key: string, language: string): string {
  const words: unknown = i18next.t(`slashMenu:searchWords.${key}`, { lng: language, fallbackLng: false, defaultValue: "" });
  return typeof words === "string" ? words : "";
}

/** The words of its own the screen's language has for a row, "" where it has none or speaks English. */
export function ownSearchWords({ key, every }: SearchWords): string {
  const language = screenLanguage();
  return key && every === undefined && language && !language.startsWith("en") ? catalogWords(key, language) : "";
}

const englishWords = ({ key, every }: SearchWords) => every ?? (key ? catalogWords(key, "en") : "");

/**
 * The words in `language`'s line: Korean then English in Korean, English in
 * English, and in any other the name it shows, that language's own words
 * where it has some, then English.
 */
export function searchWordsLine(words: SearchWords, language: "ko" | "en" | null, shown: string) {
  const english = englishWords(words), own = ownSearchWords(words);
  const line = words.every !== undefined || language === "en" ? english
    : language === "ko" ? `${own} ${english}` : `${shown} ${own ? `${own} ` : ""}${english}`;
  // A block row of the "/" menu ends with its Markdown hint, or a space where it has none.
  return words.tail === undefined ? line : `${line} ${words.tail}`;
}

// The types a block turns into that have words, by type ("column_list:2" for
// two columns, its key column_list_2). The heading, toggle and toggle heading
// rows' English and Korean words repeat some of their own: a search of two
// words typed apart scores by what lies between them in a row's line
// (actionMenuScore), and those lengths rank Korean and English mixed
// ("/toggle 토글", "/heading 제목", "/제목 heading", "/h1 제목") in the "/"
// and "⋮⋮" menus alike; the repeats add
// no word of their own.
const TURN_TYPES: ReadonlySet<string> = new Set([
  "paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "child_page", "bulleted_list_item", "numbered_list_item", "to_do",
  "toggle", "code", "quote", "callout", "equation", "synced_block", "toggle_heading_1", "toggle_heading_2", "toggle_heading_3",
  "toggle_heading_4", "column_list:2", "column_list:3", "column_list:4", "column_list:5",
]);

/** A type a block turns into's words ("column_list:2" for two columns), and "페이지 위치:"'s. */
export function turnWords(key: string, placeIn = false): SearchWords | undefined {
  if (placeIn) return { key: "pageIn" };
  return TURN_TYPES.has(key) ? { key: key.replace(":", "_") } : undefined;
}

// The colors with words: a background's English words are its name,
// "background" and its name joined with "background", so what lies between
// that "background" and its group's "color" grows with the name:
// "background color" lists 빨간색 배경 first and 초록색 배경 last, and
// "background b" 갈색 배경 and 파란색 배경 first, in the "/" and "⋮⋮" menus
// alike; 기본 배경's first "background" is inside a word, so
// "background" finds it after the others.
const COLORS: ReadonlySet<string> = new Set(["default", "gray", "brown", "orange", "yellow", "green", "blue", "purple", "pink", "red"]);

/** A color's words ("red", "red_background", "default_background"). */
export function colorWords(color: string): SearchWords | undefined {
  return COLORS.has(color.replace(/_background$/u, "")) ? { key: `colors.${color}` } : undefined;
}

// The backgrounds' group words, in the "/" menu and the "⋮⋮" menu alike: no
// "background color" stands in a row's line, so that query ranks the rows
// (colors above) where "color background" and "color b" find them all alike,
// before the text colors; "배경색" finds them by its letters alone, and with
// another word ("배경색 회색", "배경색 color") nothing, in both menus; "배경
// 색상", their shown head,
// finds none.
const BACKGROUND_GROUP: SearchWords = { key: "groups.BackgroundColor" };

// The block menu's last used color row and its list, found by words of their
// own: the row by
// "하이라이트" and "highlight", under "마지막으로 사용한 색" and "color last
// used" — "마지막", "사용한", "last" and "used" find it, its shown head "최근
// 사용" and "recent" don't. A screen in another language finds the lists by
// their shown heads, its own words and the English.
const RECENT_COLOR: SearchWords = { key: "recentColor" };
const RECENT_COLOR_LIST: SearchWords = { key: "recentColorList" };

/** The last used color row's own word: the screen language's, else English. */
export function recentColorWord() {
  return ownSearchWords(RECENT_COLOR) || englishWords(RECENT_COLOR);
}

function listWords(words: SearchWords, shown: string) {
  const language = searchWordsLanguage(), english = englishWords(words), own = ownSearchWords(words);
  return language === "ko" && own ? [own, english] : language === "en" ? [english] : own ? [shown, own, english] : [shown, english];
}

/** The words of the list the last used color stands in, its head `shown`. */
export const recentColorListWords = (shown: string) => listWords(RECENT_COLOR_LIST, shown);

/** The words of the backgrounds' list, its head `shown`. */
export const backgroundListWords = (shown: string) => listWords(BACKGROUND_GROUP, shown);

// The "/" rows that make a block or act on the line, by Leafen's item key,
// with what follows their words: a block's row ends with its Markdown hint,
// or a space (""); an embed service's words are its name in every language,
// "link preview" before those that draw a preview.
const service = (name: string, preview = false): SearchWords => ({ every: preview ? `link preview ${name}` : name, tail: "" });
const SLASH_ROWS: Readonly<Record<string, Omit<SearchWords, "key">>> = {
  paragraph: { tail: "" },
  heading_1: { tail: "#" },
  heading_2: { tail: "##" },
  heading_3: { tail: "###" },
  heading_4: { tail: "####" },
  bulleted_list_item: { tail: "-" },
  numbered_list_item: { tail: "1." },
  to_do: { tail: "[]" },
  toggle: { tail: ">" },
  child_page: { tail: "" },
  callout: { tail: "" },
  quote: { tail: "\"" },
  simple_table: { tail: "" },
  divider: { tail: "---" },
  link_to_page: { tail: "" },
  image: { tail: "" },
  video: { tail: "" },
  audio: { tail: "" },
  code: { tail: "```" },
  file: { tail: "" },
  bookmark: { tail: "" },
  inline_database_table: { tail: "" },
  inline_database_board: { tail: "" },
  inline_database_gallery: { tail: "" },
  inline_database_list: { tail: "" },
  inline_database_feed: { tail: "" },
  inline_database_dashboard: { tail: "" },
  inline_database_calendar: { tail: "" },
  inline_database_timeline: { tail: "" },
  inline_database_map: { tail: "" },
  chart_bar: { tail: "" },
  chart_horizontal_bar: { tail: "" },
  chart_line: { tail: "" },
  chart_donut: { tail: "" },
  chart_number: { tail: "" },
  inline_database_form: { tail: "" },
  inline_database: { tail: "" },
  child_database: { tail: "" },
  inline_database_linked: { tail: "" },
  table_of_contents: { tail: "" },
  equation: { tail: "" },
  button: { tail: "" },
  breadcrumb: { tail: "" },
  tab: { tail: "" },
  synced_block: { tail: "" },
  toggle_heading_1: { tail: "# >" },
  toggle_heading_2: { tail: "## >" },
  toggle_heading_3: { tail: "### >" },
  column_list_2: { tail: "" },
  column_list_3: { tail: "" },
  column_list_4: { tail: "" },
  column_list_5: { tail: "" },
  code_mermaid: { tail: "" },
  inline_person: {},
  inline_page: {},
  inline_date: {},
  inline_emoji: {},
  inline_equation: {},
  embed: { tail: "" },
  embed_html: { tail: "" },
  embed_google_drive: service("Google Drive", true),
  embed_google_maps: service("Google Maps"),
  embed_figma: service("Figma", true),
  embed_miro: service("Miro"),
  embed_excalidraw: service("Excalidraw"),
  pdf: service("PDF"),
  embed_loom: service("Loom"),
  embed_typeform: service("Typeform"),
  embed_codepen: service("CodePen"),
  embed_replit: service("Replit"),
  import_csv: {},
  import_markdown: {},
  import_word: {},
  import_zip: {},
  import_pdf: {},
  action_copy_link: {},
  action_duplicate: {},
  action_move_to: {},
  action_delete: {},
  action_present: {},
};

/** A "/" row's words by Leafen's item key (blockDefKey), if it has its own. */
export function slashWords(key: string): SearchWords | undefined {
  const row = SLASH_ROWS[key];
  return row ? (row.every === undefined ? { key, ...row } : row) : undefined;
}

// The "/" menu's groups that have words (the apps' has none).
const SLASH_GROUPS: ReadonlySet<string> = new Set([
  "Basic", "Media", "Database", "Advanced", "Inline", "Embed", "Import", "TurnInto", "Actions", "TextColor", "BackgroundColor",
]);

/** A "/" group's words, if it has its own. */
export function slashGroupWords(group: string): SearchWords | undefined {
  return SLASH_GROUPS.has(group) ? { key: `groups.${group}` } : undefined;
}
