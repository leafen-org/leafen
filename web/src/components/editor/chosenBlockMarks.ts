import { graphTextBlockTypes, type GraphBlock } from "@/contentGraph";
import type { BlockTextMark } from "./editorInputModel";
import type { createNativeTiptapController } from "./nativeTiptapController";

const TEXT_BLOCKS = new Set<string>(graphTextBlockTypes);
/** Blocks that hold others: their own lines take the mark, as a chosen synced block's or column's do. */
const HOLDERS = new Set(["synced_block", "column_list", "column"]);

/**
 * ⌘B ⌘I ⌘U ⌘⇧S on chosen blocks mark their own words, a code block's too,
 * not those of blocks inside them; ⌘E marks nothing (a chosen toggle's line
 * goes bold, its open child's not). A chosen block with no words of its own —
 * a table, a divider, a database, a picture — leaves every block as it was:
 * a line, a list item, a toggle and code chosen with a table, a divider or an
 * inline database take no bold or strikethrough; the four alone take both.
 * A code block keeps a strikethrough as its other marks, but draws none where
 * the code has a language (CodeBlock's data-highlighted).
 */
export function markChosenBlocks(core: NonNullable<ReturnType<typeof createNativeTiptapController>>, blocks: readonly GraphBlock[],
  roots: readonly GraphBlock[], chosen: ReadonlySet<string>, mark: BlockTextMark) {
  if (mark === "code" || roots.some((block) => !TEXT_BLOCKS.has(block.type) && !HOLDERS.has(block.type))) return;
  const ids = new Set(blocks.filter((block) => chosen.has(block.id) && TEXT_BLOCKS.has(block.type)).map((block) => block.id));
  if (!ids.size) return;
  core.run(() => {
    const tr = core.editor.state.tr;
    const type = tr.doc.type.schema.marks[mark === "strikethrough" ? "strike" : mark];
    const ranges: Array<{ from: number; to: number }> = [];
    tr.doc.descendants((node, position) => {
      const words = node.firstChild;
      if (node.type.name === "nativeBlock" && ids.has(node.attrs.sourceId || node.attrs.id)
        && (words?.type.name === "nativeText" || words?.type.name === "nativeCode")) {
        ranges.push({ from: position + 2, to: position + 2 + words.content.size });
      }
    });
    const remove = ranges.every(range => tr.doc.rangeHasMark(range.from, range.to, type));
    for (const range of ranges) if (remove) tr.removeMark(range.from, range.to, type); else tr.addMark(range.from, range.to, type.create());
    core.editor.view.dispatch(tr);
  });
}
