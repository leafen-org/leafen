import { useCallback } from "react";
import { positionBetween } from "@/lib/ids";
import { keepAndSendPageMetadata, optimisticPageMetadata, type NativePageMetadataChange } from "@/lib/nativePageMetadata";
import type { Page, Session } from "@/types";

type Outbox = Parameters<typeof keepAndSendPageMetadata>[1];

/**
 * Databases a page's body holds, chosen with pages among the library's rows:
 * they follow the pages onto the page they went under (none follows to a
 * place's top, which takes no block), count in the move's notice, and its
 * "실행 취소" puts them back with the pages; `move` gives what puts them back.
 */
export type MovedAlong = { count: number; move(destinationPageId: string): Promise<() => Promise<void>> };

/**
 * The other pages chosen go to the same place one after another, past the
 * first, shown there with it at the press (a press answers on the next frame
 * — each showed once the server had moved the one before it); one the place
 * is inside stays where it is. Each goes to the server in turn (`send`); one
 * refused goes back with those after it, and `back` puts them all back.
 * `undo`, the notice's "실행 취소", shows each back where it stood at the
 * press and then sends back those the server moved.
 */
export function useMoveRest({ session, outbox, pageId, alsoPageIds, localPagesById, searchablePagesById, onPageChange }: {
  session: Session;
  outbox: Outbox;
  pageId: string;
  alsoPageIds: readonly string[];
  localPagesById: Record<string, Page>;
  searchablePagesById: Record<string, Page>;
  onPageChange: (page: Page) => void;
}) {
  return useCallback((parentId: string, place: { teamspaceId?: string }, first: Pick<Page, "position">) => {
    let previous = first.position;
    const rest: { page: Page; change: NativePageMetadataChange; now: Page; sent?: true }[] = [];
    for (const id of alsoPageIds) {
      const other = localPagesById[id];
      let inside = false;
      for (let at = searchablePagesById[parentId], seen = new Set<string>(); at && !inside && !seen.has(at.id); seen.add(at.id), at = searchablePagesById[at.parentId]) inside = at.id === id;
      if (!other || inside || id === pageId) continue;
      const change = { parentId, ...place, position: positionBetween(previous, undefined) };
      previous = change.position;
      const now = optimisticPageMetadata(other, change, session.user.id);
      rest.push({ page: other, change, now });
      onPageChange(now);
    }
    // Taken back before they all went, the rest stay; only those the server moved go back.
    let going: Promise<unknown> = Promise.resolve();
    let undone = false;
    return {
      /** The pages that went, as they stood before. */
      pages: rest.map(({ page }) => page),
      back: () => { for (const { page } of rest) onPageChange(page); },
      send: () => {
        going = (async () => {
          for (const [at, entry] of rest.entries()) {
            if (undone) return;
            try {
              entry.now = await keepAndSendPageMetadata(session, outbox, entry.page, entry.change);
              entry.sent = true;
              if (!undone) onPageChange(entry.now);
            } catch (error) {
              for (const { page: back } of rest.slice(at)) onPageChange(back);
              throw error;
            }
          }
        })();
        return going;
      },
      undo: async () => {
        undone = true;
        const spots = rest.map((entry) => ({ entry, spot: { parentId: entry.page.parentId, teamspaceId: entry.page.teamspaceId ?? "", position: entry.page.position } }));
        for (const { entry, spot } of spots) onPageChange(optimisticPageMetadata(entry.now, spot, session.user.id));
        await going.catch(() => undefined);
        for (const { entry, spot } of spots.filter(({ entry }) => entry.sent)) {
          try {
            entry.now = await keepAndSendPageMetadata(session, outbox, entry.now, spot);
            onPageChange(entry.now);
          } catch (error) {
            onPageChange(entry.now);
            throw error;
          }
        }
      },
    };
  }, [alsoPageIds, localPagesById, onPageChange, outbox, pageId, searchablePagesById, session]);
}
