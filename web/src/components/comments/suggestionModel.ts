import { i18next } from "@/i18n";
import { lineWithClosedMentions } from "@/lib/closedMentions";
import type { NativeComment } from "@/lib/commentService";

export type SuggestionKind = "insert" | "delete" | "replace" | "format";
export type SuggestionState = "accepted" | "rejected" | "withdrawn";

/** What a suggestion thread's root holds: the suggestion's kind, its text
 * (the start of a long one; a replacement's new words, `replaced` its old
 * ones), a formatting suggestion's marks, the blocks it
 * suggests in, its text at the end of the block it started in when it grew
 * from text suggested there ("" for none) and the blocks' text block by
 * block (none for a thread kept before the server wrote them), whether its
 * block is one "/" picked on a suggested line, how many blocks it suggests
 * away or takes words from (a removal's, its lines their words), by line the
 * kind of one without words of its own ("" for a line of text), and once it
 * is settled, how. */
export type SuggestionFacts = {
  kind: SuggestionKind;
  text: string;
  replaced: string;
  marks: Readonly<Record<string, boolean | string>>;
  blocks: number;
  head: string;
  lines: readonly string[] | null;
  picked: boolean;
  removes: number;
  types: readonly string[];
  state: SuggestionState | null;
};

// Formatting a suggestion turns on, each with its own summary.
const SUMMARIZED_MARKS = new Set(["bold", "italic", "underline", "strikethrough", "code"]);

/**
 * A thread root's suggestion, when the thread holds one: its words as their
 * reader reads them, a mention closed to them "사용 권한 없음"
 * (page_suggestion_words_kept.go).
 */
export function suggestionFacts(comment: Pick<NativeComment, "body" | "parentId">): SuggestionFacts | null {
  if (comment.parentId) return null;
  const suggestion = (comment.body as { suggestion?: unknown } | null | undefined)?.suggestion;
  if (!suggestion || typeof suggestion !== "object") return null;
  const { kind, text, replaced, marks, blocks, head, lines, picked, removed, struck, types, state } = suggestion as Record<string, unknown>;
  if (kind !== "insert" && kind !== "delete" && kind !== "replace" && kind !== "format") return null;
  return {
    kind,
    text: factWords(text),
    replaced: factWords(replaced),
    marks: marks && typeof marks === "object" ? marks as Record<string, boolean | string> : {},
    blocks: typeof blocks === "number" && Number.isSafeInteger(blocks) && blocks > 0 ? blocks : 0,
    head: factWords(head),
    lines: Array.isArray(lines) && lines.every((line) => typeof line === "string") ? lines.map(factWords) : null,
    picked: picked === true,
    removes: [removed, struck].reduce((total: number, blocks) => total + (Array.isArray(blocks) ? blocks.length : 0), 0),
    types: Array.isArray(types) ? types.map((type) => typeof type === "string" ? type : "") : [],
    state: state === "accepted" || state === "rejected" || state === "withdrawn" ? state : null,
  };
}

function factWords(words: unknown) {
  return typeof words === "string" ? lineWithClosedMentions(words) : "";
}

/** A suggestion's summary: what it does, to which text. */
export function suggestionSummary(facts: SuggestionFacts): string {
  return suggestionSummaryParts(facts).map(({ label, quote }) => label + quote).join(" | ");
}

/**
 * A part of a suggestion's summary: what it does ("추가: ") and the text it
 * quotes ("“더함”"), none for a line break, in the colors of words suggested
 * in or away (`kind`); the quote also as its marks and the words between
 * them (`open`, `words`, `close`).
 */
export type SuggestionSummaryPart = {
  label: string; quote: string; kind: SuggestionKind; open: string; words: string; close: string;
};

// Stands for the quoted text while a summary is read, to find where it goes.
const QUOTED = "\u2063";
// The opening quote mark a language writes just before the quoted text.
const OPENING_QUOTE = /[\p{Pi}\p{Ps}"']$/u;

/**
 * A suggestion's summary in its parts: what it
 * does in one color and the quoted text with its quote marks in another
 * (MarginDiscussions, SuggestionSummary).
 */
export function suggestionSummaryParts(facts: SuggestionFacts): SuggestionSummaryPart[] {
  return summaryEntries(facts).map(({ key, text, type, kind = facts.kind }) => {
    if (text === undefined) return { label: i18next.t(key, type ? { type } : {}), quote: "", kind, open: "", words: "", close: "" };
    const [before = "", after = ""] = i18next.t(key, { text: QUOTED }).split(QUOTED);
    const open = OPENING_QUOTE.exec(before)?.[0] ?? "";
    return { label: before.slice(0, before.length - open.length), quote: open + text + after, kind, open, words: text, close: after };
  });
}

// Kinds the "/" menu names by another, or by several.
const TYPE_NAMES: Readonly<Record<string, string>> = {
  table: "blocks:defs.simple_table.label", link_preview: "blocks:defs.bookmark.label",
  inline_database: "blockItem:database.label", child_database: "blockItem:database.label",
};

/** What a removal's card says of a block without words: its kind ("삭제: 표"), or that it is a block (as suggestedAwayBlockName of suggestion_thread_words.go). */
function removedTypeEntry(type: string) {
  const name = i18next.t(TYPE_NAMES[type] ?? `blocks:defs.${type}.label`, { defaultValue: "" });
  return name ? { key: "commentsPanel:suggestion.deleteType", type: name } : { key: "commentsPanel:suggestion.deleteBlock" };
}

type SummaryEntry = { key: string; text?: string; type?: string; kind?: SuggestionKind };

function summaryEntries(facts: SuggestionFacts): SummaryEntry[] {
  const text = facts.text;
  // A replacement reads its old words as a deletion's, then its new words as
  // an addition's.
  // One whose new words are still to come — a character typed over a table
  // cell's words they hold, kept (page_suggestion_cell_kept.go) — reads as a
  // deletion of its old words ("삭제: “ech foxtrot”")
  // until the next characters come.
  if (facts.kind === "replace" && !text) return [{ key: "commentsPanel:suggestion.delete", text: facts.replaced, kind: "delete" }];
  if (facts.kind === "replace") {
    return [
      { key: "commentsPanel:suggestion.replaceOld", text: facts.replaced, kind: "delete" },
      { key: "commentsPanel:suggestion.replaceNew", text, kind: "insert" },
    ];
  }
  // Blocks suggested away read each one's words, or its kind, and none for
  // an empty line.
  if (facts.removes > 0) {
    return (facts.lines ?? [text]).flatMap<SummaryEntry>((line, index) => line ? [{ key: "commentsPanel:suggestion.delete", text: line }]
      : facts.types[index] ? [removedTypeEntry(facts.types[index])] : []);
  }
  // New blocks read: the line
  // break they start with — none when they go on from text suggested at the
  // end of the line before ("추가: “gh”", "추가: “jk”") — each line's
  // words, then a line break for each line without words that another line
  // follows: the breaks a "⏎" marks (suggestedBreakAfter), one after words
  // suggested before it being part of them. A thread kept before its
  // blocks' text was reads its words as one block's, or its blocks as empty
  // without words.
  // A block "/" picked on a suggested line is a card of its own after the
  // break's: "추가: 블록" while it is empty, then its words ("추가: “hd”").
  if (facts.blocks > 0) {
    const lines = facts.lines ?? (text ? [text] : Array.from({ length: facts.blocks }, () => ""));
    if (facts.picked && !lines.some(Boolean)) return [{ key: "commentsPanel:suggestion.block" }];
    return [
      ...(facts.head || facts.picked ? [] : [{ key: "commentsPanel:suggestion.lineBreak" }]),
      ...[facts.head, ...lines].filter(Boolean).map((line) => ({ key: "commentsPanel:suggestion.insert", text: line })),
      ...lines.slice(0, -1).filter((line) => !line).map(() => ({ key: "commentsPanel:suggestion.lineBreak" })),
    ];
  }
  if (facts.kind !== "format") return [{ key: `commentsPanel:suggestion.${facts.kind}`, text }];
  const marks = Object.entries(facts.marks);
  const [mark, value] = marks[0] ?? [];
  if (marks.length === 1 && value === true && mark && SUMMARIZED_MARKS.has(mark)) {
    return [{ key: `commentsPanel:suggestion.${mark}`, text }];
  }
  return [{ key: "commentsPanel:suggestion.format", text }];
}
