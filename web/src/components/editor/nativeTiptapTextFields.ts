import type { Node } from "@tiptap/pm/model";
import type { NativeProjectedBlock } from "./nativeTiptapBinding";

export type NativeTextField = "text" | "caption" | number;
export type NativeProjectedText = { block: NativeProjectedBlock; node: Node; contentFrom: number; field: NativeTextField };
const indexes = new WeakMap<readonly NativeProjectedBlock[], NativeProjectedText[]>();

/** Finds engine text fields without making graph captions/cells Y.Text roots. */
export function nativeTiptapTextFields(blocks: readonly NativeProjectedBlock[]) {
  const cached = indexes.get(blocks);
  if (cached) return cached;
  const fields: NativeProjectedText[] = [];
  for (const block of blocks) addFields(block, fields);
  indexes.set(blocks, fields);
  return fields;
}

function addFields(block: NativeProjectedBlock, fields: NativeProjectedText[]) {
  block.container.forEach((node, offset) => {
    const contentFrom = block.contentFrom + offset;
    if (node.type.name === "nativeTableCells") node.forEach((cell, cellOffset, index) => {
      fields.push({ block, node: cell, contentFrom: contentFrom + 1 + cellOffset, field: index });
    });
    else if (node.isTextblock) fields.push({ block, node, contentFrom,
      field: node.type.name === "nativeCaption" ? "caption" : "text" });
  });
}

/**
 * The text field a place of the document is in, if any. The blocks stand in
 * the document's order, a block's own fields before the blocks inside it, so
 * the place is in the last block that starts before it or in none: the caret
 * of a page of 30,000 lines is found without reading them all.
 */
export function nativeTiptapFieldAt(blocks: readonly NativeProjectedBlock[], position: number): NativeProjectedText | undefined {
  let low = 0, high = blocks.length;
  while (low < high) {
    const middle = (low + high) >>> 1;
    if (blocks[middle].contentFrom <= position) low = middle + 1; else high = middle;
  }
  if (!low) return undefined;
  const fields: NativeProjectedText[] = [];
  addFields(blocks[low - 1], fields);
  return fields.find(({ contentFrom, node }) => contentFrom <= position && position <= contentFrom + node.content.size);
}

/**
 * The caption or table cell holding a range, if one does. A range in a
 * block's own words is in neither, which its line says without reading the
 * page's every block (a letter typed in a page of 30,000 lines read them all
 * twice).
 */
export function nativeTiptapFieldHolding(doc: Node, from: number, to: number, blocks: () => readonly NativeProjectedBlock[]) {
  const $from = doc.resolve(from), line = $from.parent;
  if (line.isTextblock && line.type.name !== "nativeCaption" && $from.depth > 0 && $from.node($from.depth - 1).type.name === "nativeBlock"
    && to <= $from.end()) return undefined;
  return nativeTiptapTextFields(blocks()).find(field => field.field !== "text" && from >= field.contentFrom && to <= field.contentFrom + field.node.content.size);
}

/**
 * Whether a document holds any words (its text read whole, atoms' text with
 * it), read only up to the first: a page's whole text was read at each letter
 * typed to know whether it was still empty.
 */
export function docHoldsWords(node: Node): boolean {
  if (node.isText) return !!node.text;
  if (node.isLeaf) return !!node.type.spec.leafText?.(node);
  for (let index = 0; index < node.childCount; index++) if (docHoldsWords(node.child(index))) return true;
  return false;
}
