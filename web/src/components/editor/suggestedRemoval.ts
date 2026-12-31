import i18next from "i18next";
import type { GraphBlock } from "@/contentGraph";

/** A piece of the block round it, which goes with that block and not alone (page_suggestion_removals.go). */
const PIECES: ReadonlySet<string> = new Set(["table_row", "column"]);

export const suggestedIn = (block: Pick<GraphBlock, "content"> | undefined) =>
  typeof block?.content.suggestionId === "string" && block.content.suggestionId !== "";

/**
 * The blocks a removal suggests away, from those chosen, in the page's
 * order: any that stand, a table, a divider or a picture as a line of text
 * ("/" "삭제", a block's "⋮⋮" "삭제" and Backspace over chosen blocks make one
 * suggestion of them all, an empty line among them). A block suggested in is
 * left out: its own suggestion is rejected instead
 * (page_suggestion_removals.go), and whoever asks says so.
 */
export function suggestedRemovalBlocks(blocks: readonly GraphBlock[]) {
  return blocks.filter((block) => !PIECES.has(block.type) && !suggestedIn(block)).map((block) => block.id);
}

/** What to say of what was chosen and a removal left as it was, null where it took everything. */
export function suggestionLeftWords(left: { suggested: boolean; inside: boolean }) {
  const words = [left.suggested ? i18next.t("commentsPanel:suggestion.leftSuggested") : "", left.inside ? i18next.t("commentsPanel:suggestion.leftInside") : ""];
  return words.filter(Boolean).join(" ") || null;
}
