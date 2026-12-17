import type { ContentGraph, GraphBlock, GraphOperation } from "@/contentGraph";
import { newCalloutLook, rememberCalloutLook } from "@/lib/blockDefaults";
import { removeEditorBlocksLettingLinesGo } from "./blockLinesLeft";
import { editorBlockById, editorBlockMoves, editorBlockNeighbors, insertEditorBlocksAfter } from "./editorGraphModel";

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
export function wrapEditorBlocksInCallouts(graph: ContentGraph, blockIds: readonly string[]): Change & { ids: string[] } {
  const blocks = blockIds.flatMap((id) => editorBlockById(graph, id) ?? []);
  const lines = blocks.filter((block) => block.type !== "callout");
  const made = insertEditorBlocksAfter(graph, lines.map(({ id, content: { color } }) => ({
    afterId: id, type: "callout",
    content: { ...newCalloutLook(), ...(typeof color === "string" && color !== "default" ? { [CALLOUT_TEXT]: "line" } : {}) },
  })));
  const callouts = new Map(lines.map(({ id }, index) => [id, made.blocks[index]!.id]));
  const moves = editorBlockMoves(made.graph);
  for (const { id } of lines) moves.move(id, callouts.get(id)!, null);
  const moved = moves.done();
  return {
    graph: moved.graph,
    // Each callout is made, then takes its line.
    operations: made.operations.flatMap((operation, index) => [operation, moved.operations[index]!]),
    ids: blocks.map(({ id }) => callouts.get(id) ?? id),
  };
}

// A callout with no text of its own turned into something else lets its lines
// go where it stood, all of them chosen. `turned` are the
// ones the new type falls to; `ids` are all the change leaves for the ones asked for.
export function unwrapEditorCallouts(graph: ContentGraph, blockIds: readonly string[], text: (block: GraphBlock) => string) {
  const { lines, ...change } = removeEditorBlocksLettingLinesGo(graph, blockIds.filter((id) => {
    const block = editorBlockById(graph, id);
    return block?.type === "callout" && !text(block) && editorBlockNeighbors(graph, block).firstChild;
  }));
  const freed = (id: string) => lines.get(id) ?? [id];
  return { ...change, ids: blockIds.flatMap(freed), turned: blockIds.map((id) => freed(id)[0] ?? id) };
}

/** What a person gives a callout — its icon or its color — the next one they make takes. */
export function rememberCalloutChange(block: GraphBlock, change: Record<string, unknown>) {
  if (block.type === "callout") rememberCalloutLook(change);
}
