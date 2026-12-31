import type { ContentGraph, GraphBlock } from "@/contentGraph";
import { TEXT_BLOCK_TYPES } from "@/lib/blockSemantics";
import { drawnInside } from "./blockOccurrences";
import { editorBlockChildren } from "./editorBlockIndex";

/**
 * The line a press under a page's blocks puts its caret in, at its end, or
 * null where it makes a new line instead: the last line when it is an empty
 * paragraph, everywhere; and on a phone, from a finger, the last
 * line drawn whatever its words — the page's last block, into its last child
 * while it shows its children —, with no new line made (a tap under the body
 * puts the caret after the last line's last letter and raises the
 * keyboard). A page ending in what holds no words (a picture, a database)
 * still gets a new line under it.
 */
export function pageEndLine(graph: ContentGraph, text: (block: GraphBlock) => string, phoneFinger: boolean): string | null {
  let last = editorBlockChildren(graph, null).at(-1);
  if (!phoneFinger) {
    return last?.type === "paragraph" && !text(last) && editorBlockChildren(graph, last.id).length === 0 ? last.id : null;
  }
  for (let deep = 1; last && last.content.collapsed !== true && drawnInside(last.type, deep); deep += 1) {
    const child: GraphBlock | undefined = editorBlockChildren(graph, last.id).at(-1);
    if (!child) break;
    last = child;
  }
  return last && TEXT_BLOCK_TYPES.has(last.type) ? last.id : null;
}
