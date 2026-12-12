import type { ContentGraph } from "@/contentGraph";
import type { BlockDef } from "./blockDefinitions";
import { editorBlockById } from "./editorBlockIndex";
import { syncedBlockMayGoIn } from "./syncedBlockModel";

/**
 * What the menus that add a block — "/" on a line, a line's "+" — may make
 * inside the block a new one goes in (null: the page): no synced block inside
 * one (keptOutOfSyncedBlocks), and no new list of columns anywhere inside a
 * column, however deep (a toggle's line in a column too). Columns in a
 * column come only of a line there turned into them, so "/2개" in a column
 * lists "2개의 열 · 전환" alone and "+" there finds no "열" row.
 */
export type SlashMadeHere = { syncedBlocks: boolean; columnLists: boolean };

export const MADE_ANYWHERE: SlashMadeHere = { syncedBlocks: true, columnLists: true };

export function slashMadeHere(graph: ContentGraph, holderId: string | null): SlashMadeHere {
  return { syncedBlocks: syncedBlockMayGoIn(graph, holderId), columnLists: !standsInColumn(graph, holderId) };
}

/** Whether a menu adding blocks where `here` says offers this row: a line's "· 전환" row stays offered in a column. */
export function offeredHere(def: BlockDef, here: SlashMadeHere) {
  return (here.syncedBlocks || def.type !== "synced_block")
    && (here.columnLists || def.type !== "column_list" || def.action === "turn_into");
}

function standsInColumn(graph: ContentGraph, holderId: string | null) {
  const seen = new Set<string>();
  for (let at = holderId ? editorBlockById(graph, holderId) : undefined; at && !seen.has(at.id); at = at.parentId ? editorBlockById(graph, at.parentId) : undefined) {
    seen.add(at.id);
    if (at.type === "column") return true;
  }
  return false;
}
