import type { ContentGraph, GraphBlockType } from "@/contentGraph";
import { chooseUnframed } from "./blockOccurrences";
import { selectedRootsInOrder } from "./blockSelectionKeyboard";
import { type EditorGraphChange, spreadInColumns, wrapInColumns } from "./columnLayoutModel";
import { editorBlockMoves, insertEditorBlock } from "./editorGraphModel";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { syncedBlockMayGoIn } from "./syncedBlockModel";

/**
 * A "전환" choice: a block type, or columns — `columns` of them with the
 * block in the first, or a column for each block when it is unset. A page
 * `placeIn` goes inside a page the person picks, leaving a link behind.
 */
export type BlockTurnChoice = { key: string; type: GraphBlockType; columns?: number; placeIn?: true };

const TURN_TYPES: readonly GraphBlockType[] = [
  "paragraph", "heading_1", "heading_2", "heading_3", "heading_4", "child_page",
  "bulleted_list_item", "numbered_list_item", "to_do", "toggle", "code", "quote", "callout", "equation", "synced_block",
];
const TOGGLE_HEADING_TYPES: readonly GraphBlockType[] = ["toggle_heading_1", "toggle_heading_2", "toggle_heading_3", "toggle_heading_4"];

const typeChoice = (type: GraphBlockType): BlockTurnChoice => ({ key: type, type });
// "페이지 위치:" comes right after "페이지".
const turnChoices = (): BlockTurnChoice[] => TURN_TYPES.flatMap((type) => type === "child_page"
  ? [typeChoice(type), { key: "page_in", type, placeIn: true }]
  : [typeChoice(type)]);

/**
 * What blocks turn into, as "전환" lists it in the block menu and the "/"
 * menu: text, the headings, page and "페이지 위치:",
 * the lists, code, quote, callout, block equation and synced block, then for
 * one block the toggle headings and 2–5 columns. For several, one columns
 * item that gives each block a column of its own comes before the toggle
 * headings. Blocks inside a synced block have no synced block (`synced`
 * false, keptOutOfSyncedBlocks).
 */
export function blockTurnChoices(blockCount: number, synced = true): BlockTurnChoice[] {
  const choices = synced ? turnChoices() : turnChoices().filter((choice) => choice.type !== "synced_block");
  if (blockCount > 1) {
    return [...choices, { key: "column_list", type: "column_list" }, ...TOGGLE_HEADING_TYPES.map(typeChoice)];
  }
  return [
    ...choices,
    ...TOGGLE_HEADING_TYPES.map(typeChoice),
    ...[2, 3, 4, 5].map((columns): BlockTurnChoice => ({ key: `column_list_${columns}`, type: "column_list", columns })),
  ];
}

/**
 * What the block menu leaves chosen once "전환" has turned the chosen blocks
 * (`left`, what turnBlocksInto gave back), or null where the choice stands as
 * it was. Turned pages are left unchosen (after "전환 → 페이지" nothing
 * shows chosen and one letter typed goes nowhere; after "제목1" the block
 * stays chosen). A callout stands where its line was, and
 * its lines where a callout was: those stand chosen.
 */
export function chosenAfterTurn(choice: BlockTurnChoice, chosenIds: readonly string[], left: boolean | readonly string[]) {
  if (choice.type === "child_page") return new Set<string>();
  if (typeof left === "boolean") return null;
  // Looked up in a set: in the list, each of 30,000 lines turned walked all of them.
  const chosen = new Set(chosenIds);
  if (!left.some((id) => !chosen.has(id))) return null;
  // A new synced block chosen so stands unframed (chooseUnframed).
  return choice.type === "synced_block" ? chooseUnframed(new Set(left)) : new Set(left);
}

/**
 * Puts blocks, in order, in a new synced block where the first one was; null
 * where that is inside a synced block (keptOutOfSyncedBlocks).
 */
export function wrapInSyncedBlock(graph: ContentGraph, blockIds: readonly string[]): EditorGraphChange | null {
  const [first] = blockIds;
  if (!first || !syncedBlockMayGoIn(graph, graph.blocks.find((block) => block.id === first)?.parentId ?? null)) return null;
  const synced = insertEditorBlock(graph, first, "synced_block");
  const moves = editorBlockMoves(synced.graph);
  // From the last, each block goes first, so no move follows a block moved
  // in the same change: the server checks a move's anchor where it was.
  for (const id of [...blockIds].reverse()) if (!moves.move(id, synced.block.id, null)) return null;
  const moved = moves.done();
  return { graph: moved.graph, operations: [...synced.operations, ...moved.operations] };
}

/**
 * Turns blocks into a choice ("전환"): a
 * synced block or columns take in the outermost of them, in reading order,
 * where the first one was; any other type is each block's new type, a page
 * keeping its text as the title. Returns whether anything changed, or the
 * blocks that stand for the ones asked for.
 */
export function turnBlocksInto(adapter: NativeEditorGraphAdapter, blockIds: readonly string[], choice: BlockTurnChoice) {
  if (choice.type !== "synced_block" && choice.type !== "column_list") return adapter.changeType(blockIds, choice.type);
  const roots = selectedRootsInOrder(adapter.graph, new Set(blockIds));
  if (roots.length === 0) return false;
  const ids = roots.map(({ id }) => id);
  if (choice.type === "synced_block") {
    // A synced block already is one. The new one stands for the blocks it
    // took in, chosen alone (chosenAfterTurn) — one blue box round its lines,
    // no frame — so ⌘C copies it to paste as a copy.
    if (roots.every(({ type }) => type === "synced_block")) return false;
    const made: { id?: string } = {};
    const changed = adapter.changeLayout((graph) => {
      const change = wrapInSyncedBlock(graph, ids);
      made.id = change?.graph.blocks.find((block) => block.type === "synced_block" && !graph.blocks.some((old) => old.id === block.id))?.id;
      return change;
    });
    return changed && made.id ? [made.id] : changed;
  }
  return adapter.changeLayout((graph) => ids.length === 1
    ? wrapInColumns(graph, ids[0], choice.columns ?? 2)
    : spreadInColumns(graph, ids));
}
