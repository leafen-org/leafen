import type { ContentGraph, GraphBlock, GraphOperation } from "@/contentGraph";
import { newCalloutLook, rememberCalloutLook } from "@/lib/blockDefaults";
import { removeEditorBlockLettingLinesGo } from "./blockLinesLeft";
import { editorBlockById, editorBlockChildren, insertEditorBlock, moveEditorBlock } from "./editorGraphModel";

type Change = { graph: ContentGraph; operations: GraphOperation[] };

// What a callout's content names where its text stands: "line", its first
// line whatever that line's color (notion_block_callout_line.go).
const CALLOUT_TEXT = "calloutText";

// A callout made on the screen has no text of its own: the line that
// becomes one goes inside it as the block it is
// (a heading stays a heading, a line its children with it), and the callout
// takes its person's last callout look (newCalloutLook). A line in a color
// keeps it, and still stands as the callout's text where the block API reads
// one (red and red background lines turn into gray callouts holding them in
// their color, read back as the callout's rich_text with no children), so
// its callout says so.
export function wrapEditorBlocksInCallouts(graph: ContentGraph, blockIds: readonly string[]) {
  let change: Change = { graph, operations: [] };
  const ids: string[] = [];
  for (const id of blockIds) {
    const block = change.graph.blocks.find(candidate => candidate.id === id);
    if (!block) continue;
    if (block.type === "callout") { ids.push(id); continue; }
    const { color } = block.content;
    const painted = typeof color === "string" && color !== "default";
    const made = insertEditorBlock(change.graph, id, "callout", { ...newCalloutLook(), ...(painted ? { [CALLOUT_TEXT]: "line" } : {}) });
    const moved = moveEditorBlock(made.graph, id, made.block.id, null);
    if (!moved) continue;
    change = { graph: moved.graph, operations: [...change.operations, ...made.operations, ...moved.operations] };
    ids.push(made.block.id);
  }
  return { ...change, ids };
}

const heldLines = (graph: ContentGraph, id: string) => editorBlockChildren(graph, id);

// A callout with no text of its own turned into something else lets its lines
// go where it stood, all of them chosen. `turned` are the
// ones the new type falls to; `ids` are all the change leaves for the ones asked for.
export function unwrapEditorCallouts(graph: ContentGraph, blockIds: readonly string[], text: (block: GraphBlock) => string) {
  let change: Change = { graph, operations: [] };
  const ids: string[] = [], turned: string[] = [];
  for (const id of blockIds) {
    // Found by the graph's index of IDs, made again only when a callout let
    // its lines go: searched for through the page, each of 30,000 lines
    // turned into headings looked through it.
    const block = editorBlockById(change.graph, id);
    const lines = block?.type === "callout" && !text(block) ? heldLines(change.graph, id) : [];
    if (!block || !lines.length) { ids.push(id); turned.push(id); continue; }
    const freed = removeEditorBlockLettingLinesGo(change.graph, id);
    change = { graph: freed.graph, operations: [...change.operations, ...freed.operations] };
    ids.push(...freed.lines);
    turned.push(lines[0].id);
  }
  return { ...change, ids, turned };
}

/** What a person gives a callout — its icon or its color — the next one they make takes. */
export function rememberCalloutChange(block: GraphBlock, change: Record<string, unknown>) {
  if (block.type === "callout") rememberCalloutLook(change);
}
