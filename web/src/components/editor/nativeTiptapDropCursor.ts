import { Extension } from "@tiptap/core";
import { PAGE_DRAG_TYPE } from "@/components/dndTypes";
import { isEditorBlockDrag } from "./editorDragModel";
import { externalDragHasFiles, FILE_DROP_BOUNDS } from "./fileDrop";

// What Pragmatic drag and drop marks the app's own drags with, a finger's among them.
const OWN_DRAG_TYPE = "application/vnd.pdnd";

/**
 * Whether a drag in the browser's own way is no text: files, blocks, a page
 * of the sidebar, or anything else of the app a finger drags. The page's drop
 * layer takes these beside a block (EditorDropLayer); the editor takes words.
 */
export function landsBesideBlocks(transfer: DataTransfer) {
  const types = Array.from(transfer.types);
  return externalDragHasFiles(types, FILE_DROP_BOUNDS) || isEditorBlockDrag(transfer) || types.includes(PAGE_DRAG_TYPE)
    || types.includes(OWN_DRAG_TYPE);
}

/**
 * Keeps the editor's drop cursor, the thin line at the letters under the
 * pointer, to dragged words. What lands beside a block has the drop layer's
 * line: with both, a file over a callout showed a place inside it and one
 * under it, and went to the second.
 */
export const NativeTiptapDropCursor = Extension.create({
  name: "nativeTiptapDropCursor",
  extendNodeSchema: () => ({
    disableDropCursor: (_view: unknown, _at: unknown, event: DragEvent) => !!event.dataTransfer && landsBesideBlocks(event.dataTransfer),
  }),
});
