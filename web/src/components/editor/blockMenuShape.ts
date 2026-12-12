import type { GraphBlockType } from "@/contentGraph";

/** Which of the block menu's common rows a block has. */
export type BlockMenuShape = { turn: boolean; color: boolean; comment: boolean; suggest: boolean };

/** A chosen block's kind among several: a full-page database's line is one of its own (blockMenuSeveral). */
export type SeveralBlockKind = GraphBlockType | "database_page";

const EVERY_ROW: BlockMenuShape = { turn: true, color: true, comment: true, suggest: true };

/**
 * The common rows of a block's handle menu by its type: a divider and a
 * synced block
 * keep only the link, duplicate, move and delete rows; a table of contents
 * and a link to a page add color to those; a breadcrumb has no turn or
 * color; an equation and a code block no color; a bookmark turns only into a
 * mention, and a button into nothing. A tab block neither turns nor colors,
 * from its handle or the other button on its tab row's empty part or between
 * its tabs.
 *
 * Several blocks keep only the rows every one of them has, and none comments
 * or suggests (lines with a divider or a picture neither turn nor color,
 * with a code block they only turn, with a table of contents or a bookmark
 * only color; two lines or a line and a heading both).
 */
export function blockMenuShape(type: GraphBlockType | "mixed" | readonly SeveralBlockKind[]): BlockMenuShape {
  if (typeof type !== "string") {
    const shapes = type.map((one) => SEVERAL_OWN_MENU[one] ?? blockMenuShape(one as GraphBlockType));
    return { turn: shapes.every((shape) => shape.turn), color: shapes.every((shape) => shape.color), comment: false, suggest: false };
  }
  switch (type) {
    case "divider":
    case "synced_block":
      return { turn: false, color: false, comment: false, suggest: false };
    case "table_of_contents":
    case "link_to_page":
      return { turn: false, color: true, comment: false, suggest: false };
    case "breadcrumb":
    case "tab":
      return { turn: false, color: false, comment: true, suggest: true };
    // A column group turns, but neither colors nor takes a comment or a suggestion.
    case "column_list":
      return { turn: true, color: false, comment: false, suggest: false };
    case "equation":
    case "code":
      return { ...EVERY_ROW, color: false };
    // A bookmark turns only into a mention, a row of its own; a button turns
    // into nothing, alone or with a line (its own "버튼" — 색, 효과 클릭,
    // 아이콘 편집 — and "블록 2개" with a line, 색 only).
    case "bookmark":
    case "button":
      return { ...EVERY_ROW, turn: false };
    default:
      return EVERY_ROW;
  }
}

/**
 * Whether a block of this kind takes a color: its own menu has "색" (blockMenuShape, its
 * media's and tables' own menus too). ⌘⇧H colors none other, and a color one keeps from
 * before is not drawn (⌘⇧H from code's caret and on a heading chosen with a
 * code block does nothing, nor on an inline database, a picture or a divider).
 */
export function blockKindsTakeColor(kinds: readonly SeveralBlockKind[]) {
  return kinds.length > 0 && blockMenuShape(kinds).color;
}

/** A block's color as it is drawn: none on a kind that takes none (blockKindsTakeColor). */
export function drawnBlockColor(block: { type: string; content: { color?: unknown } }) {
  return typeof block.content.color === "string" && blockKindsTakeColor([block.type as GraphBlockType]) ? block.content.color : undefined;
}

/**
 * Among several blocks, the rows of those whose own menu draws them
 * (BlockActionMenu): a picture or other media and a simple table or an
 * inline database neither turn nor color; a
 * file colors, as its own menu does, and so does a full-page database's line,
 * which doesn't turn (with a line before or after it, and two of them).
 */
const NEITHER: BlockMenuShape = { turn: false, color: false, comment: false, suggest: false };
const SEVERAL_OWN_MENU: Partial<Record<SeveralBlockKind, BlockMenuShape>> = {
  image: NEITHER, video: NEITHER, audio: NEITHER, pdf: NEITHER, embed: NEITHER, link_preview: NEITHER,
  table: NEITHER, inline_database: NEITHER, file: { ...NEITHER, color: true }, database_page: { ...NEITHER, color: true },
};
