import type { GraphBlock } from "@/contentGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

// An empty file block whose file is still on its way says so in its content
// (`uploading`), so that everyone who has the page sees what it waits for, not
// an empty block to fill: the file's name and size, by the ID it goes by on the
// device that sends it, and when that was last said. A copy made of the block
// meanwhile says the same, and takes the same file.

export type ComingFile = { id: string; name: string; size: number; at: number };

// The device that sends it may never come back: after this long without a word of it, the block is an empty one again.
const WAITED_FOR_MS = 24 * 60 * 60 * 1000;

/** The file the block waits for, or null: it holds one, or a link, or waits for none. */
export function comingFile(block: GraphBlock): ComingFile | null {
  const { uploading, fileId, url } = block.content as { uploading?: Partial<ComingFile> | null; fileId?: unknown; url?: unknown };
  if (!uploading || typeof uploading !== "object" || typeof uploading.id !== "string" || typeof uploading.name !== "string") return null;
  if (String(fileId ?? "").trim() || String(url ?? "").trim()) return null;
  return { id: uploading.id, name: uploading.name, size: Number(uploading.size) || 0, at: Number(uploading.at) || 0 };
}

/** Whether the file is waited for still, by when that was last said. */
export const stillComing = (file: ComingFile) => Date.now() - file.at < WAITED_FOR_MS;

/** The block with no word of a file on its way, taken off as no step of the page's undo where it said one. */
export function tellsNoFile(adapter: NativeEditorGraphAdapter, block: GraphBlock): GraphBlock {
  if (block.content.uploading === undefined) return block;
  adapter.fillBlock?.(block, { uploading: undefined });
  const { uploading: _said, ...content } = block.content;
  return { ...block, content };
}
