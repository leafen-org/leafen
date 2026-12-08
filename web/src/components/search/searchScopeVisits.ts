import { useEffect, useMemo, useState } from "react";
import { api } from "@/api";
import type { Page, Session } from "@/types";
import { workspaceMembershipBounds, type LibraryPage, type PageVisit } from "@/workspaceMembershipWire.generated";
import { libraryRowPage } from "../library/libraryModel";
import type { SearchHit } from "./searchModel";
import type { SearchScope } from "./searchScope";
import type { SearchVisit } from "./searchVisits";

// As many visits as one workspace's list holds, the newest of them all.
const VISITS_LISTED = 100;

type OtherVisits = { workspaceId: string; visits: PageVisit[]; unlisted: Map<string, LibraryPage> };

// What the other workspaces' visits were when last read, for the person, so a window opened again lists them at once.
const lastRead = new Map<string, OtherVisits[]>();

/**
 * The pages the person visited, newest first, in every workspace the search
 * searches (searchScope.ts): the open workspace's as the window reads them
 * (useSearchVisits) and the others' as the server keeps them for that person
 * (page_visits.go), read side by side each time the window opens — a listed
 * page the search may show, or a database row's page by what the library read
 * of it. Before a search they are its "오늘"·"어제" groups, the globe's choice
 * followed; with words, they lead it (searchLead.ts).
 */
export function useScopeVisits(here: SearchVisit[], { session, scope, open, pagesById, searchable, outOfTrash }: {
  session: Session;
  scope: Pick<SearchScope, "everywhere" | "others">;
  /** Read again as the window opens (open, and the command search window coming with it). */
  open: string | null;
  pagesById: Readonly<Record<string, Page>>;
  searchable: (page: Page) => boolean;
  outOfTrash: (page: Page) => boolean;
}): SearchVisit[] {
  const others = useMemo(() => [...scope.others].sort(), [scope.others]);
  const key = `${session.user.id}\u0000${others.join(",")}`;
  const [read, setRead] = useState<{ key: string; visits: OtherVisits[] } | null>(null);
  useEffect(() => {
    if (!scope.everywhere || !open || others.length === 0) return;
    const controller = new AbortController();
    const readOne = async (workspaceId: string): Promise<OtherVisits> => {
      const { visits } = await api.readPageVisits(session, workspaceId, controller.signal);
      // A row's page isn't in the page list: the library reads what it shows.
      const unlistedIds = visits.map((visit) => visit.pageId).filter((id) => !pagesById[id]).slice(0, workspaceMembershipBounds.libraryPagesLimit);
      const unlisted = new Map<string, LibraryPage>();
      if (unlistedIds.length) {
        const found = await api.readLibraryPages(session, workspaceId, unlistedIds, controller.signal).catch(() => ({ pages: [] as LibraryPage[] }));
        for (const page of found.pages) unlisted.set(page.pageId, page);
      }
      return { workspaceId, visits, unlisted };
    };
    void Promise.all(others.map((id) => readOne(id).catch(() => null))).then((reads) => {
      if (controller.signal.aborted) return;
      const visits = reads.filter((one): one is OtherVisits => one !== null);
      lastRead.set(key, visits);
      setRead({ key, visits });
    });
    return () => controller.abort();
    // Read as the window opens, not as its pages change.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, open, scope.everywhere]);
  const otherVisits = read?.key === key ? read.visits : lastRead.get(key);
  return useMemo(() => {
    if (!scope.everywhere || !otherVisits?.length) return here;
    const elsewhere = otherVisits.flatMap(({ workspaceId, visits, unlisted }) => visits.flatMap((visit): SearchVisit[] => {
      const listed = pagesById[visit.pageId];
      const shown = listed && searchable(listed) ? listed : null;
      const detail = unlisted.get(visit.pageId);
      const page = shown ?? (detail ? libraryRowPage(detail, workspaceId) : null);
      if (!page || !outOfTrash(page)) return [];
      const hit: SearchHit = { match: "title", page, preview: "", score: 0,
        ...(visit.database && shown ? { database: visit.database } : {}),
        ...(detail?.row && !shown ? { row: { rowId: page.id, containerPageId: detail.row.containerPageId, dataSourceId: detail.row.dataSourceId,
          ...(detail.row.template ? { template: true } : {}) } } : {}) };
      return [{ hit, visitedAt: visit.visitedAt, listed: Boolean(shown) }];
    }));
    return [...here, ...elsewhere]
      .sort((left, right) => Date.parse(right.visitedAt) - Date.parse(left.visitedAt))
      .slice(0, VISITS_LISTED);
  }, [here, otherVisits, outOfTrash, pagesById, scope.everywhere, searchable]);
}
