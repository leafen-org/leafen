import { listInParts, type ListPart } from "../../../../shared-web/src/menuOrder";
import { i18next } from "@/i18n";
import { turnChoicesInParts } from "@/lib/menuChoiceParts";
import { menuOrdered, type MenuLine } from "@/lib/menuOrder";
import { menuPartTitle, type MenuPartName } from "../MenuPartTitle";
import { blockDefKey, type BlockDef, type SlashAction } from "./blockDefinitions";
import type { SlashOrderKey } from "./blockDefinitionOrder";

// What "/" and "+" list with nothing typed, by the kind of thing put on the
// page: plain writing first, then boxes, pages, files, code, databases and
// what arranges the page. What is typed finds its rows as before, by how well
// they match (blockDefinitionSearch), under no part.

/** The blocks by the kind of thing they put on the page. */
const BLOCK_PARTS = [
  { title: "text", items: ["paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "bulleted_list_item", "numbered_list_item", "to_do", "toggle"] },
  { title: "boxes", items: ["simple_table", "callout", "quote", "divider"] },
  { title: "pages", items: ["child_page", "link_to_page", "bookmark"] },
  { title: "media", items: ["image", "file", "video", "audio", "pdf"] },
  { title: "code", items: ["code", "code_mermaid", "equation", "inline_equation"] },
] as const satisfies readonly ListPart<SlashOrderKey, MenuPartName>[];
const ARRANGEMENT = { title: "arrangement", items: ["column_list_2", "column_list_3", "column_list_4", "column_list_5", "tab",
  "toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4", "table_of_contents", "breadcrumb", "synced_block", "button"] } as const satisfies ListPart<SlashOrderKey, MenuPartName>;
/** "데이터베이스"'s: what kind of thing to make, then the shape its rows start in, as the shapes of a view are listed (menuChoiceParts), charts last. */
const DATABASE_PARTS = [
  { items: ["inline_database", "child_database", "inline_database_linked", "inline_database_form"] },
  { items: ["inline_database_table", "inline_database_board", "inline_database_list", "inline_database_gallery", "inline_database_feed"] },
  { items: ["inline_database_calendar", "inline_database_timeline", "inline_database_map", "inline_database_dashboard"] },
  { items: ["chart_number", "chart_bar", "chart_horizontal_bar", "chart_line", "chart_donut"] },
] as const satisfies readonly ListPart<SlashOrderKey, MenuPartName>[];

// A block added to "/" is given its part here first — an embed and what goes into the line stand in their own groups.
type Grouped = "inline_person" | "inline_page" | "inline_date" | "inline_emoji" | `embed${string}`;
type Placed = (typeof BLOCK_PARTS | typeof DATABASE_PARTS)[number]["items"][number] | (typeof ARRANGEMENT)["items"][number];
type Unplaced = Exclude<SlashOrderKey, Grouped | Placed>;
type AllPlaced<Left extends never> = Left;
export type EverySlashBlockPlaced = AllPlaced<Unplaced>;

const PART_KEYS: ReadonlySet<string> = new Set([...BLOCK_PARTS, ARRANGEMENT].flatMap((part) => part.items));

/** The groups after the blocks' parts, each in its own order; an installed page plugin's blocks, then a platform app's, stay with the blocks. */
const GROUPS: readonly BlockDef["group"][] = ["Basic", "Media", "Advanced", "Inline", "Embed", "Plugins", "Apps", "Import"];
/** What acts on the line where "/" was typed, on an empty line or after words. */
const LINE_GROUPS: readonly BlockDef["group"][] = ["TurnInto", "Actions", "TextColor", "BackgroundColor"];
/** Each action's line among the menus': what acts on the block goes in the block menu's order, deleting it last. */
const ACTION_LINES: Record<Exclude<SlashAction, "turn_into" | "set_color" | "import">, MenuLine> = { copy_link: "copy-link", present: "present", duplicate: "duplicate", move_to: "move", delete: "delete" };

export function slashGroupLabel(group: BlockDef["group"]) {
  return i18next.t(`slashMenu:groups.${group}`);
}

/**
 * The rows of an untyped menu under their parts' names, a part with no name of its own after a line under the name before
 * it; `line` with what acts on the line, which a phone's sheet leaves out.
 */
export function slashParts(defs: readonly BlockDef[], line: boolean): Array<{ label: string; items: BlockDef[] }> {
  const inPart = defs.filter((def) => PART_KEYS.has(blockDefKey(def)));
  const parts = (of: readonly ListPart<string, MenuPartName>[]) => {
    const keys = new Set(of.flatMap((part) => part.items));
    return listInParts<BlockDef, string, MenuPartName>(of, inPart.filter((def) => keys.has(blockDefKey(def))), blockDefKey)
      .map(({ title, rows }) => ({ label: title ? menuPartTitle(title) : "", items: rows }));
  };
  const group = (name: BlockDef["group"]) => {
    const items = defs.filter((def) => def.group === name && !PART_KEYS.has(blockDefKey(def)));
    const lists = name === "Actions" ? [menuOrdered("block", items, (def) => ACTION_LINES[def.action as keyof typeof ACTION_LINES])]
      : name === "Database" ? listInParts<BlockDef, string>(DATABASE_PARTS, items, blockDefKey).map((part) => part.rows)
      : name === "TurnInto" ? turnChoicesInParts(items, (def) => blockDefKey(def).replace(/^turn_/u, "")).map((part) => part.rows) : [items];
    return lists.map((rows, index) => ({ label: index === 0 ? slashGroupLabel(name) : "", items: rows }));
  };
  return [...parts(BLOCK_PARTS), ...group("Database"), ...parts([ARRANGEMENT]), ...GROUPS.flatMap(group), ...(line ? LINE_GROUPS.flatMap(group) : [])]
    .filter((part) => part.items.length > 0);
}
