import type { ContentGraph } from "@/contentGraph";
import { collectContentGraphWithText } from "@/lib/authenticatedContentGraph";
import { copyText } from "@/lib/copyText";
import { knownPageName } from "@/lib/pageNames";
import type { TextSpan } from "@/lib/types";
import type { Session } from "@/types";
import { pageBlocksCopyText, type BlockCopySource } from "./editor/blockClipboard";
import { SYNCED_SOURCELESS, syncedBlockSource } from "./editor/syncedBlockModel";
import { syncedOriginalPlace } from "./editor/syncedOriginalPlace";

/**
 * "페이지 내용 복사하기": the page's blocks as their copy gives them to other
 * apps (pageBlocksCopyText), one rule with a copy of blocks — a database as
 * its name, a page link as its page's title, a link's words without its
 * address, a synced copy of another page's original as what it holds — read
 * from the page as saved, open or not. Not its title, nor a database page's
 * properties. Resolves false when the page has nothing to copy,
 * which isn't a failure.
 */
export async function copyPageContents(session: Session, page: { id: string; workspaceId: string }, signal: AbortSignal) {
  const read = await collectContentGraphWithText(session, page.id, () => !signal.aborted);
  signal.throwIfAborted();
  if (!read) throw new Error("The page couldn't be read.");
  const originals = await readSyncedOriginals(session, page.id, read.graph, signal);
  const text = pageBlocksCopyText(savedSource(read.graph, page.id, page.workspaceId, originals));
  if (!text.trim()) return false;
  if (!(await copyText(text))) throw new Error("Copy failed.");
  return true;
}

type SyncedOriginals = {
  /** Each original's page read with its words, by its id. */
  pages: Map<string, ContentGraph>;
  /** The original's page of a copy that doesn't name it, by the copy (syncedBlockSource). */
  placed: Map<string, string>;
};

// How many pages, and how deep through copies in originals, a copy reads.
const SYNCED_ORIGINAL_PAGES = 16;
const SYNCED_ORIGINAL_DEPTH = 4;

function savedSource(graph: ContentGraph, pageId: string, workspaceId: string, originals: SyncedOriginals): BlockCopySource {
  return {
    graph, pageId, workspaceId,
    spans: (block) => (Array.isArray(block.content.rich) ? block.content.rich as TextSpan[] : []),
    pageTitle: (id) => knownPageName(id)?.title.trim() || undefined,
    syncedOriginal: (copy, source) => {
      const at = source.pageId || originals.placed.get(copy.id) || "";
      const shown = originals.pages.get(at);
      return shown ? savedSource(shown, at, workspaceId, originals) : undefined;
    },
  };
}

/**
 * The other pages the page's synced copies show their originals from, read
 * with their words, and theirs in turn a few levels down; one this person
 * can't read is left out, its copies giving nothing.
 */
async function readSyncedOriginals(session: Session, pageId: string, graph: ContentGraph, signal: AbortSignal) {
  const originals: SyncedOriginals = { pages: new Map(), placed: new Map() };
  const tried = new Set<string>([pageId]);
  let reading = [{ pageId, graph }];
  for (let depth = 0; depth < SYNCED_ORIGINAL_DEPTH && reading.length; depth += 1) {
    const next: typeof reading = [];
    for (const at of reading) {
      for (const block of at.graph.blocks) {
        const source = block.type === "synced_block" ? syncedBlockSource(block, at.pageId, at.graph.blocks) : null;
        if (!source?.copy || source.pageId === at.pageId || source.blockId === SYNCED_SOURCELESS) continue;
        const placed = source.pageId || (await syncedOriginalPlace(session, at.pageId, block.id, source.blockId).catch(() => null))?.pageId || "";
        if (!source.pageId && placed) originals.placed.set(block.id, placed);
        if (!placed || tried.has(placed) || tried.size > SYNCED_ORIGINAL_PAGES) continue;
        tried.add(placed);
        const read = await collectContentGraphWithText(session, placed, () => !signal.aborted).catch(() => null);
        signal.throwIfAborted();
        if (!read) continue;
        originals.pages.set(placed, read.graph);
        next.push({ pageId: placed, graph: read.graph });
      }
    }
    reading = next;
  }
  return originals;
}
