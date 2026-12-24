import { listInParts, type ListPart } from "../../../shared-web/src/menuOrder";
import type { MenuPartName } from "@/components/MenuPartTitle";
import type { PropertyType, ViewType } from "@/lib/types";

// The lists a person chooses from, in named parts: which kinds a property
// comes in, which shapes a view takes. Every list of them asks here — a table's
// "+", "유형 변경", a page's "속성 추가", the view settings', a phone's sheets —,
// so a kind is found in the same place in each. A search inside one lists what
// it finds as it did, without the parts.

/** The kinds of a property by how its values get there. */
const PROPERTY_TYPE_PARTS = [
  { title: "typed", items: ["rich_text", "number", "date"] },
  { title: "picked", items: ["status", "select", "multi_select", "person", "checkbox", "verification"] },
  { title: "reached", items: ["url", "files", "email", "phone", "place", "location"] },
  { title: "joined", items: ["relation", "rollup", "formula", "button"] },
  { title: "filled", items: ["created_time", "created_by", "last_edited_time", "last_edited_by", "unique_id", "last_visited_time"] },
] as const satisfies readonly ListPart<PropertyType, MenuPartName>[];

/** The shapes of a view: those listing rows one by one, those reading their dates, places or numbers, then a form. */
const VIEW_TYPE_PARTS = [
  { title: "rowByRow", items: ["table", "board", "list", "gallery", "feed"] },
  { title: "byMeasure", items: ["calendar", "timeline", "map", "chart", "dashboard"] },
  { items: ["form"] },
] as const satisfies readonly ListPart<ViewType, MenuPartName>[];

// A kind added to the product is given its part here first: one left out doesn't compile.
type Unplaced<Every, Parts extends readonly { items: readonly unknown[] }[]> = Exclude<Every, Parts[number]["items"][number]>;
type AllPlaced<Left extends never> = Left;
export type EveryPropertyTypePlaced = AllPlaced<Unplaced<Exclude<PropertyType, "title">, typeof PROPERTY_TYPE_PARTS>>;
export type EveryViewTypePlaced = AllPlaced<Unplaced<ViewType, typeof VIEW_TYPE_PARTS>>;

/** Rows that each stand for a kind of property, in the parts a list of them has. */
export function propertyTypesInParts<Row>(rows: readonly Row[], typeOf: (row: Row) => PropertyType) {
  return listInParts<Row, PropertyType, MenuPartName>(PROPERTY_TYPE_PARTS, rows, typeOf);
}

/** The shapes a list of them offers, in its parts. */
export function viewTypesInParts<Type extends ViewType>(types: readonly Type[]) {
  return listInParts<Type, ViewType, MenuPartName>(VIEW_TYPE_PARTS, types, (type) => type);
}

/** What a block turns into ("전환"): text and its headings, the lists right after them, then a page, boxes and code; toggle headings and columns last. */
const TURN_PARTS = [
  { items: ["paragraph", "heading_1", "heading_2", "heading_3", "heading_4"] },
  { items: ["bulleted_list_item", "numbered_list_item", "to_do", "toggle"] },
  { items: ["child_page", "page_in", "synced_block"] },
  { items: ["callout", "quote"] },
  { items: ["code", "equation"] },
  { items: ["toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4"] },
  { items: ["column_list", "column_list_2", "column_list_3", "column_list_4", "column_list_5"] },
] as const satisfies readonly ListPart<string>[];
/** A kind of block "전환" lists, by its key: one added to it is given its part above first. */
export type BlockTurnKey = (typeof TURN_PARTS)[number]["items"][number];

/** "전환"'s rows in its parts, in every menu that lists them; a file's own turn, which no part names, last. */
export function turnChoicesInParts<Row>(rows: readonly Row[], keyOf: (row: Row) => string) {
  return listInParts<Row, string>(TURN_PARTS, rows, keyOf);
}

/**
 * A chart's settings: what it counts, then what it splits that by, the scale the counts stand on, and how it all looks.
 * A kind of chart lists the rows it has, in this order; a donut's values and groups go under one name.
 */
const CHART_SETTING_PARTS = [
  { title: "values", items: ["y", "decimals", "stack", "stackWeekStart", "stackSort", "cumulative", "subitems"] },
  { title: "groups", items: ["x", "weekStart", "sort", "omitZero"] },
  { title: "scale", items: ["range", "lines"] },
  { title: "style", items: ["color", "style"] },
] as const satisfies readonly ListPart<string>[];
export type ChartSettingPart = (typeof CHART_SETTING_PARTS)[number]["title"];
export type ChartSettingLine = (typeof CHART_SETTING_PARTS)[number]["items"][number];

/** A chart's settings rows in its parts. */
export function chartSettingsInParts<Row>(rows: readonly Row[], lineOf: (row: Row) => ChartSettingLine) {
  return listInParts<Row, ChartSettingLine, ChartSettingPart>(CHART_SETTING_PARTS, rows, lineOf);
}
