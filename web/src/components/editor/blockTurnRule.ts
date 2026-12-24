import { isManagedFileBlock, type ContentGraph, type GraphBlock, type GraphBlockType } from "@/contentGraph";
import { graphUnturnedBlockTypes } from "@/contentGraphWire.generated";
import { officeDocumentPreviewable } from "@/lib/documentKinds";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import type { Page } from "@/types";
import { editorBlockById } from "./editorBlockIndex";
import { childPageBlockPageId } from "./pageBlock";

// Whether blocks turn into another kind ("전환"), the one answer for the block menu, a computer's or a phone's, for
// ⌘⌥0–9, Markdown typed at a line's start and the "/" menu, asked where the kinds change (blockTypeChange.ts). A block
// that holds something its words don't say — a synced block's copies on other pages, a file, a database, a table's
// rows, a tab's pages, a button's steps, a link — or that has no words at all turns into nothing: turned, what it holds
// went from the page with no word of it. The kinds are the content graph's (contracts/content-graph-wire.json), which
// the server refuses such a change by too (content_graph_block_turns.go).
const UNTURNED: ReadonlySet<string> = new Set(graphUnturnedBlockTypes);

/** A chosen block's kind among several: a full-page database's line is one of its own (blockMenuSeveral). */
export type SeveralBlockKind = GraphBlockType | "database_page";

/** Whether a block of a kind turns into the kinds "전환" lists. */
export function blockKindTurns(kind: SeveralBlockKind | "mixed") {
  return kind !== "database_page" && !UNTURNED.has(kind);
}

/** What an uploaded file's block turns into, a row and what shows its file one way and the other; nothing for any other. */
export function fileBlockTurnTypes(block: GraphBlock): GraphBlockType[] {
  if (!isManagedFileBlock(block)) return [];
  const mime = String(block.content.contentType ?? "").split(";")[0].trim().toLowerCase();
  if (block.type !== "file") return block.type === "audio" ? [] : ["file"];
  // A Word, Excel or PowerPoint file turns into its embed.
  const type: GraphBlockType | null = mime.startsWith("image/") ? "image" : mime.startsWith("video/") ? "video"
    : mime.startsWith("audio/") ? "audio" : mime === "application/pdf" ? "pdf" : mime === "text/html" ? "embed"
    : officeDocumentPreviewable(String(block.content.name ?? ""), mime) ? "embed" : null;
  return type ? [type] : [];
}

/** The kinds of chosen blocks as "전환" and the menus tell them apart, and whether one's page is locked for the reader. */
export function chosenBlockKinds(blocks: readonly GraphBlock[], pages: readonly Page[] | undefined) {
  const paged = blocks.some((block) => block.type === "child_page");
  const byId = paged ? new Map(pages?.map((page) => [page.id, page])) : null;
  let locked = false;
  const kinds = blocks.map((block): SeveralBlockKind => {
    if (block.type === "child_database") return "database_page";
    if (block.type !== "child_page") return block.type;
    const page = byId?.get(childPageBlockPageId(block));
    locked ||= lockedForMeHere(page);
    return page?.kind === "database" ? "database_page" : "child_page";
  });
  return { kinds, locked };
}

/**
 * Whether these blocks turn into a kind: every one of them turns, or none
 * does — a line chosen with a divider or a synced block stays a line, as
 * their menu has no "전환" — and one uploaded file's block alone turns into
 * what its own menu offers.
 */
export function blocksTurnInto(
  editor: { graph: ContentGraph; moveContext?: { pages: readonly Page[] } }, blockIds: readonly string[], type: GraphBlockType,
) {
  const blocks = blockIds.map((id) => editorBlockById(editor.graph, id)).filter((block) => block !== undefined);
  if (!blocks.length) return false;
  if (blocks.length === 1 && fileBlockTurnTypes(blocks[0]).includes(type)) return true;
  const { kinds, locked } = chosenBlockKinds(blocks, editor.moveContext?.pages);
  return !locked && kinds.every(blockKindTurns);
}
