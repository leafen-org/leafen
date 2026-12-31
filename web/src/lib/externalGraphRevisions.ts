import { request } from "@/apiTransport";
import { graphWireBounds } from "@/contentGraph";
import type { ExternalSince } from "@/lib/authenticatedContentGraph";
import type { Session } from "@/types";

/**
 * Another page a page shows rows of, the position of its changes, whether it
 * is in the trash, and whether a database shown of it is being taken back
 * there (lib/heldDatabases.ts).
 */
export type ExternalPage = { pageId: string; revision: number; inTrash?: boolean; held?: boolean };

/** Where the changes of the other pages a page shows rows of stand now (its linked databases' sources, its relations' targets). */
export async function readExternalRevisions(session: Session, pageId: string): Promise<ExternalPage[]> {
  const result = await request<{ pages: ExternalPage[] }>(
    `/pages/${encodeURIComponent(pageId)}/content-graph/external-revisions`, {}, session,
  );
  return result.pages;
}

/**
 * The pages whose changes moved on, each with the position the page showed,
 * when only that happened; null when a page came or left, went to the trash
 * or came back, was held or is held no more, or its position went back, or more pages moved on than one
 * read takes the changes of (graphWireBounds.externalPages, as the server
 * holds), and the page is read whole (2026-11-25: 101 pages that all changed
 * between two checks were asked for, refused, and asked again every 20
 * seconds, the old values showing till the page was reopened).
 */
export function pagesMovedOn(known: readonly ExternalPage[], now: readonly ExternalPage[]): ExternalSince[] | null {
  if (known.length !== now.length) return null;
  const moved: ExternalSince[] = [];
  for (const [index, page] of now.entries()) {
    const before = known[index];
    if (before.pageId !== page.pageId || Boolean(before.inTrash) !== Boolean(page.inTrash)
      || Boolean(before.held) !== Boolean(page.held) || page.revision < before.revision) return null;
    if (page.revision > before.revision) moved.push({ pageId: page.pageId, since: before.revision });
  }
  return moved.length > 0 && moved.length <= graphWireBounds.externalPages ? moved : null;
}

/** Whether two readings of where the other pages' changes stand differ. */
export const externalPagesDiffer = (known: readonly ExternalPage[], now: readonly ExternalPage[]) => JSON.stringify(known) !== JSON.stringify(now);
