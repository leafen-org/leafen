import type { Node } from "@tiptap/pm/model";
import type { Transaction } from "@tiptap/pm/state";
import { graphLeafBlockTypes } from "@/contentGraphWire.generated";

const LEAF_TYPES: ReadonlySet<string> = new Set(graphLeafBlockTypes);

/** Whether a kind of block holds no blocks: code, a divider, a block equation, a picture, a page's block… */
export const holdsNoBlocks = (type: string) => LEAF_TYPES.has(type);

/**
 * Lets go of what the block at `position` holds once it has turned into a
 * kind that holds none, as "전환" does (editorGraphModel.ts
 * changeEditorBlockTypes): its blocks stand right after it, in their order
 * — a toggle turned into code by "```" typed at its head kept its lines in the
 * code (2026-12-13). Answers the place after the last of them.
 */
export function letLinesGoAfter(tr: Transaction, position: number) {
  const block = tr.doc.nodeAt(position)!, after = position + block.nodeSize, held = block.lastChild;
  if (held?.type.name !== "nativeChildren") return after;
  tr.delete(after - 1 - held.nodeSize, after - 1);
  tr.insert(after - held.nodeSize, held.content);
  return after - held.nodeSize + held.content.size;
}

/**
 * Whether a line gives its place to what is put on it — a paste, files, a
 * phone's pictures, a copied database: an empty line of text with no blocks
 * under it. One that holds some stays with them, and what is put on it goes
 * after it: taken away, it took its blocks along, and in a pasted code
 * block's place they stood inside the code (2026-12-13).
 */
export function givesItsPlace(line: Node | null | undefined) {
  return line?.type.name === "nativeBlock" && line.attrs.kind === "paragraph" && line.childCount === 1 && !line.firstChild!.content.size;
}
