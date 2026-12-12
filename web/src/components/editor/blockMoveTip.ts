import type { GraphBlock } from "@/contentGraph";
import { usePageMoveTip, type DimmedRowTip } from "@/lib/dimmedRowTips";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";
import { childPageBlockPageId } from "./useBlockPageMenu";

/**
 * The block menu's "옮기기", and ⌘⇧P, for the blocks in hand: they go to
 * another page only with the full access to the page they leave, and a
 * sub-page's block with its page's too, as the server's moves ask
 * (movesFromPage). Without it the row is dimmed, its reason beside it as the
 * page's "⋯" gives it (usePageMoveTip), whatever the block (a line, a toggle,
 * a synced block, a simple table, a sub-page and an inline database alike).
 * Its tip while dimmed; nothing while the blocks may move, or
 * before the pages' access is read.
 */
export function useBlockMoveTip(adapter: NativeEditorGraphAdapter, blocks: readonly GraphBlock[]): DimmedRowTip | undefined {
  const pageIds = [adapter.pageId, ...blocks.map((block) => block.type === "child_page" ? childPageBlockPageId(block) : "").filter(Boolean)];
  return usePageMoveTip(adapter.readOnly || !adapter.session ? [] : pageIds);
}
