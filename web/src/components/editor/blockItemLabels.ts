import { i18next } from "@/i18n";
import { activeDateLocale, activeNumberLocale } from "@/lib/i18n";
import type { BlockType } from "@/lib/types";
import { BLOCK_DEFS } from "./blockDefinitions";
import { blockDefLabel, blockDefPlaceholder } from "./blockDefinitionLabels";
import { getDef } from "./blockDefinitionOrder";
import type { BlockTurnChoice } from "./blockTurnInto";

// Resolve at call time so locale changes also apply to non-hook helpers.
export { blockItemText } from "./blockItemText";

export function blockTypeLabel(type: BlockType) {
  return blockDefLabel(getDef(type));
}

function columnListTypeLabel(columnCount: number) {
  const definition = BLOCK_DEFS.find(
    (candidate) =>
      candidate.type === "column_list" && candidate.columnCount === columnCount
  );
  if (definition) return blockDefLabel(definition);

  // The palette intentionally offers only the common 2–5 quick starts, while
  // an existing layout can keep adding columns. Reuse the localized five-column
  // plural form as the grammatical template for higher visible counts so every
  // locale stays aligned without inventing an English-only fallback.
  if (columnCount > 5) {
    const pluralDefinition = BLOCK_DEFS.find(
      (candidate) => candidate.type === "column_list" && candidate.columnCount === 5
    );
    if (pluralDefinition) {
      const template = blockDefLabel(pluralDefinition);
      const formatter = new Intl.NumberFormat(activeNumberLocale());
      const localizedFive = formatter.format(5);
      if (template.includes(localizedFive)) {
        return template.replace(localizedFive, formatter.format(columnCount));
      }
      if (template.includes("5")) {
        return template.replace("5", String(columnCount));
      }
    }
  }

  return blockDefLabel(getDef("column_list"));
}

/** A "전환" choice's name: its type's, "페이지 위치:", its number of columns, or "Columns" for a column each. */
export function blockTurnChoiceLabel(choice: BlockTurnChoice) {
  if (choice.placeIn) return i18next.t("blockHandle:turnMenu.pageIn");
  if (choice.type !== "column_list") return blockTypeLabel(choice.type as BlockType);
  return choice.columns ? columnListTypeLabel(choice.columns) : i18next.t("blockHandle:turnMenu.columns");
}

export function blockTypePlaceholder(type: BlockType) {
  return blockDefPlaceholder(getDef(type));
}

// Blocks that name themselves while empty wherever the caret is (a toggle
// heading by its heading's name); an empty text
// line shows its hint only under the caret, so a line nested in one of these
// doesn't take its parent's. An empty code block shows none.
// An empty to-do shows its hint only on the caret's line, as a paragraph,
// while a list item, a heading, a quote or a toggle shows its own always.
const NAMED_WHILE_EMPTY: ReadonlySet<string> = new Set(["heading_1", "heading_2", "heading_3", "heading_4", "toggle_heading_1", "toggle_heading_2",
  "toggle_heading_3", "toggle_heading_4", "bulleted_list_item", "numbered_list_item", "quote", "callout", "toggle"]);

export const namedWhileEmpty = (type: string) => NAMED_WHILE_EMPTY.has(type);

/**
 * What such an empty block says to someone who can't write in it, on the page
 * and in a version of it: the same name, a quote's and a callout's their own
 * in place of the words that ask to type; undefined for any other block.
 */
export function blockTypeReadPlaceholder(type: BlockType) {
  if (!namedWhileEmpty(type)) return undefined;
  return type === "quote" || type === "callout" ? blockDefLabel(getDef(type)) : blockTypePlaceholder(type);
}

export function blockItemLabels() {
  const t = i18next.t;
  return {
    addView: t("blockItem:addView"),
    cantCopyBlockHere: t("blockItem:cantCopyBlockHere"),
    cantMoveBlockHere: t("blockItem:cantMoveBlockHere"),
    copyViewLink: t("blockItem:copyViewLink"),
    dateDisplayLocale: activeDateLocale(),
    duplicateView: t("blockItem:duplicateView"),
    editIcon: t("blockItem:editIcon"),
    editLayout: t("blockItem:editLayout"),
    editTitle: t("blockItem:editTitle"),
    groupDate: t("blockItem:groupDate"),
    groupLinkToPage: t("blockItem:groupLinkToPage"),
    groupNewPage: t("blockItem:groupNewPage"),
    groupPeople: t("blockItem:groupPeople"),
    hideTitle: t("blockItem:hideTitle"),
    mentionToday: t("blockItem:mentionToday"),
    mentionTomorrow: t("blockItem:mentionTomorrow"),
    mentionYesterday: t("blockItem:mentionYesterday"),
    undo: t("blockItem:undo"),
    uploadFailed: (fileName: string) =>
      fileName
        ? t("blockItem:uploadFailed", { fileName })
        : t("blockItem:uploadFailedUnknown"),
    uploadingFile: (fileName: string) => t("blockItem:uploadingFile", { fileName }),
    viewDataSource: t("blockItem:viewDataSource"),
  };
}
