import { useCallback, useSyncExternalStore } from "react";
import { openBlockComment } from "@/components/comments/commentPanelEvents";
import { graphTextBlockTypes, type GraphBlock } from "@/contentGraph";
import { BLOCK_TEXT_ROOT_PREFIX } from "@/lib/blockTextEditing";
import { editorBlockChildren } from "./editorBlockIndex";
import { staticProjectionSpans } from "./nativeTiptapGraph";
import type { NativeEditorGraphAdapter } from "./editorRuntimeTypes";

/**
 * A block's own "댓글" — its menu's, its handle's, its mark's, ⌘⇧M with the
 * caret in it, a phone's tools — on its words (openBlockComment). A callout's
 * words are the line it opens with, which Leafen keeps as its first child,
 * so a discussion on a callout carries its text.
 */
export function commentOnOwnBlock(adapter: Pick<NativeEditorGraphAdapter, "pageId" | "graph" | "text">, block: GraphBlock, unmarked = false) {
  const opening = block.type === "callout" ? adapter.graph.blocks.find((candidate) => candidate.parentId === block.id) : undefined;
  openBlockComment(adapter.pageId, block.id, adapter.text(opening ?? block), unmarked, block.type);
}

type WordsAdapter = Pick<NativeEditorGraphAdapter, "graph" | "collaborationDocument">;

const TEXT_KINDS: ReadonlySet<string> = new Set(graphTextBlockTypes);

/** Whether a line holds any character of its own — a space, a mention or an equation too. */
function holdsCharacters(adapter: WordsAdapter, block: GraphBlock) {
  const document = adapter.collaborationDocument;
  if (document) return document.getText(BLOCK_TEXT_ROOT_PREFIX + block.id).length > 0;
  const spans = staticProjectionSpans(block.content.rich);
  if (spans) return spans.some((span) => span.text.length > 0 || span.mention !== undefined || span.equation !== undefined);
  return typeof block.content.text === "string" && block.content.text.length > 0;
}

/** A callout's line it opens with, which holds its words when it has none of its own (commentOnOwnBlock). */
const openingLine = (adapter: WordsAdapter, block: GraphBlock) => block.type === "callout" ? editorBlockChildren(adapter.graph, block.id)[0] : undefined;

/**
 * Whether a block is a line of text of any kind with no character of its own
 * — a callout, none in the line it opens with either: it takes no comment of
 * its own, no "댓글" in its menu, ⌘⇧M with it chosen or the caret in it does
 * nothing and leaves it chosen, and its line has no "💬+" at its end (an
 * empty line, heading, list item, quote, toggle, callout and code, and a
 * toggle or a list item with no words but a line inside it; a line of
 * spaces takes one, as a mention or an equation alone does). Any
 * other block — a picture waiting for its file too — takes one.
 */
export function wordlessBlock(adapter: WordsAdapter, block: GraphBlock) {
  if (!TEXT_KINDS.has(block.type) || holdsCharacters(adapter, block)) return false;
  const opening = openingLine(adapter, block);
  return !opening || !TEXT_KINDS.has(opening.type) || !holdsCharacters(adapter, opening);
}

/**
 * Whether a block is such a line with nothing inside it either — a callout,
 * nothing but the empty line it opens with: its menu has no "여기에서 발표"
 * either, which a toggle or a list item with no words but a line inside it
 * keeps.
 */
export function emptyBlock(adapter: WordsAdapter, block: GraphBlock) {
  if (!wordlessBlock(adapter, block)) return false;
  const inside = editorBlockChildren(adapter.graph, block.id), opening = openingLine(adapter, block);
  return inside.length === 0 || inside.length === 1 && opening !== undefined && TEXT_KINDS.has(opening.type)
    && editorBlockChildren(adapter.graph, opening.id).length === 0;
}

/**
 * wordlessBlock kept up as its words are typed or taken away, while `watching`
 * (a row's "💬+" while its row draws its handles, BlockCommentAdd).
 */
export function useWordlessBlock(adapter: WordsAdapter, block: GraphBlock, watching: boolean) {
  const subscribe = useCallback((change: () => void) => {
    const document = adapter.collaborationDocument;
    if (!watching || !document || !TEXT_KINDS.has(block.type)) return () => {};
    const opening = openingLine(adapter, block);
    const texts = [block, ...opening ? [opening] : []].map((line) => document.getText(BLOCK_TEXT_ROOT_PREFIX + line.id));
    for (const text of texts) text.observe(change);
    return () => { for (const text of texts) text.unobserve(change); };
  }, [adapter, block, watching]);
  return useSyncExternalStore(subscribe, () => watching && wordlessBlock(adapter, block));
}
