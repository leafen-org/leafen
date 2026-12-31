import type { Node } from "@tiptap/pm/model";
import { TextSelection, type EditorState } from "@tiptap/pm/state";
import type * as Y from "yjs";
import { BLOCK_TEXT_ROOT_PREFIX, localEditorOrigin, writeTypedOver } from "@/lib/blockTextEditing";
import type { NativeProjectedBlock } from "./nativeTiptapBinding";

type WritesWords = (id: string, nativeId: string, before: Node | undefined, after: Node) => void;

/**
 * The line a change left where lines were chosen, and as it is without the
 * words put in their place — a letter typed, a line pasted —, those between
 * where the choice began and the caret. Null where nothing was put in.
 */
export function lineWithoutTypedOver({ selection: chosen }: EditorState, { selection }: EditorState): { line: Node; without: Node } | null {
  if (!(chosen instanceof TextSelection) || chosen.$from.sameParent(chosen.$to) || !selection.empty) return null;
  const from = chosen.$from.parentOffset, to = selection.$from.parentOffset, line = selection.$from.parent;
  if (!line.isTextblock || to <= from || !line.content.cut(0, from).eq(chosen.$from.parent.content.cut(0, from))) return null;
  return { line, without: line.copy(line.content.cut(0, from).append(line.content.cut(to))) };
}

/**
 * Writes the words of blocks made, joined, turned or taken away to their
 * texts, and then, apart, those typed over the lines that went (`typed`):
 * the change of the blocks refused, only what it took comes back.
 */
export function writeBlocksWords(document: Y.Doc, before: readonly NativeProjectedBlock[], after: readonly NativeProjectedBlock[],
  write: WritesWords, typed: ReturnType<typeof lineWithoutTypedOver>) {
  const previousById = new Map(before.map((block) => [block.id, block]));
  const empty = (nativeId: string) => {
    const text = document.getText(BLOCK_TEXT_ROOT_PREFIX + nativeId);
    if (text.length) text.delete(0, text.length);
  };
  const typedIn = typed && after.find((block) => block.node === typed.line);
  document.transact(() => {
    for (const block of after) {
      const previous = previousById.get(block.id)?.node;
      // A line made a block that holds no words — "---" a divider —
      // keeps none in its text either, which nothing shows but
      // counts, search and the page's readers took as its words
      // (2026-11-13: a divider made so held "—-"). Its ⌘Z brings
      // them back with the line.
      if (!block.node.isTextblock && previous?.isTextblock) { empty(block.nativeId); continue; }
      const now = block === typedIn ? typed!.without : block.node;
      if (!now.isTextblock || previous?.content.eq(now.content)) continue;
      write(block.id, block.nativeId, previous, now);
    }
    const remaining = new Set(after.map((block) => block.nativeId));
    for (const block of before) if (block.node.isTextblock && !remaining.has(block.nativeId)) empty(block.nativeId);
  }, localEditorOrigin);
  if (typedIn) writeTypedOver(document, () => write(typedIn.id, typedIn.nativeId, typed!.without, typedIn.node));
}
