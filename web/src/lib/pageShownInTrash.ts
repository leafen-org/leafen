import { useEffect } from "react";

// The pages this tab shows in the trash right now: a page's trash band
// (PageTrashBanner.tsx) says so while it shows. A page in the trash may still
// take its person's text — a draft of theirs, written in on a device away from
// the server (the server's page_drafts.go) — so the text this device couldn't
// send is asked of the server a few seconds before it is let go as refused
// (refusedTextLetGo.ts).

const shown = new Map<string, number>();

/** Says, while the caller shows it, that the page is in the trash. */
export function useShowPageInTrash(pageId: string) {
  useEffect(() => {
    if (!pageId) return undefined;
    shown.set(pageId, (shown.get(pageId) ?? 0) + 1);
    return () => {
      const left = (shown.get(pageId) ?? 1) - 1;
      if (left > 0) shown.set(pageId, left);
      else shown.delete(pageId);
    };
  }, [pageId]);
}

/** Whether a view shows the page in the trash now. */
export function pageShownInTrash(pageId: string) {
  return Boolean(pageId) && shown.has(pageId);
}
