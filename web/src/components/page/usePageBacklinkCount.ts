import { useEffect, useMemo, useState } from "react";
import { BACKLINKS_PAGE_LIMIT, pageReferenceHits, shownBacklinkCount } from "@/lib/backlinks";
import { createPageBacklinksService } from "@/lib/pageBacklinksService";
import { useAccessRevision } from "@/lib/workspaceChangeCheck";
import type { Session } from "@/types";

type BacklinksWindow = Awaited<ReturnType<ReturnType<typeof createPageBacklinksService>>>;

/**
 * A page's backlinks counted as its head counts them (PageBacklinks), read
 * from the server once for the page asked about, and again as what the reader
 * may open may have changed, and shown from what this session last read of it
 * meanwhile: `partial` while more wait beyond the
 * first window ("N개 이상"). No page, or one not yet made, counts none.
 */
export function usePageBacklinkCount(session: Session | undefined, page: { id: string; workspaceId: string } | undefined) {
  const list = useMemo(() => (session ? createPageBacklinksService(session) : null), [session]);
  const access = useAccessRevision();
  const pageId = page?.id ?? "", workspaceId = page?.workspaceId ?? "";
  const key = list && pageId && workspaceId ? `${pageId}:${workspaceId}` : "";
  const [read, setRead] = useState<{ key: string; sources: BacklinksWindow } | null>(null);
  useEffect(() => {
    if (!list || !key) return undefined;
    const controller = new AbortController();
    list(pageId, BACKLINKS_PAGE_LIMIT, workspaceId, { signal: controller.signal })
      .then((sources) => { if (!controller.signal.aborted) setRead({ key, sources }); })
      .catch(() => undefined);
    return () => controller.abort();
  }, [access, key, list, pageId, workspaceId]);
  const sources = read?.key === key ? read.sources : key && list ? list.last(pageId, BACKLINKS_PAGE_LIMIT, workspaceId) : undefined;
  return useMemo(() => {
    if (!sources) return { count: 0, partial: false };
    const pages = Object.fromEntries(sources.pages.map((found) => [found.id, found]));
    const readable = pageReferenceHits(sources.blocks, pages, { targetPageId: pageId }).length;
    return { count: shownBacklinkCount(readable, sources.privateSources), partial: sources.hasPrevious || sources.hasMore };
  }, [pageId, sources]);
}
