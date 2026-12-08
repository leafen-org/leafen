import { createContext, useContext, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { announcePageVisitsChanged } from "@/components/library/useLibraryData";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { useOptionalProductToast } from "@/lib/productToast";
import type { Session } from "@/types";

/**
 * "최근 항목에서 제거" from a row of the sidebar's recent pages — a page's
 * and a database's opened alone alike, as Notion's (seen 2026-12-08 in
 * Chrome, two tabs at different times: under "즐겨찾기에 추가" in either's
 * "⋯"): the row leaves at the press and the server is told after, the list
 * read again once it has it (announcePageVisitsChanged), as the library's
 * leaves it; refused, the row comes back with why. One taken off stays off
 * here until a visit after it is read (`hidden`).
 */
export function useRecentsRemoval(session: Session, workspaceId: string) {
  const { t } = useTranslation("library");
  const toast = useOptionalProductToast();
  const [removed, setRemoved] = useState<ReadonlyMap<string, number>>(() => new Map());
  const putBack = (id: string) => setRemoved((now) => {
    const next = new Map(now);
    next.delete(id);
    return next;
  });
  return {
    hidden: (id: string, visitedAt: string | undefined) => {
      const at = removed.get(id);
      return at !== undefined && !(visitedAt && Date.parse(visitedAt) > at);
    },
    remove: (id: string) => {
      setRemoved((now) => new Map(now).set(id, Date.now()));
      void api.removePageVisits(session, workspaceId, [id]).then(announcePageVisitsChanged, (error: unknown) => {
        putBack(id);
        toast?.notify(heldRefusalReason(error) || t("library:selection.couldntRemoveRecent"), "error");
      });
    },
  };
}

/**
 * The recent pages' copy of a page's row, whose "⋯" offers "최근 항목에서
 * 제거" (RowMenuSidebarActions); the pages under it, drawn inside it, are not it.
 */
export const RecentPageRow = createContext<{ pageId: string; remove(): void } | null>(null);

/** Taking the page off the recent pages, where its menu is its row's among them. */
export function useRecentPageRemoval(pageId: string) {
  const row = useContext(RecentPageRow);
  return row?.pageId === pageId ? row.remove : undefined;
}
