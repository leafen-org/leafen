import { DotsHorizontal, SidebarChevronDown } from "@/icons/leafen";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { SidebarLayoutSection } from "@/workspaceMembershipWire.generated";
import { PageTreeItem } from "./PageTreeItem";
import { usePageTreeContext } from "./pageTreeContext";
import { styles } from "./sidebarStyles";
import { pageTrashRoot } from "@/lib/pageTrash";
import { libraryHref, pushRoute } from "@/lib/router";
import { useKeptTeamspaces } from "@/lib/workspaceTeamspaces";
import { teamspaceIdAt } from "@/components/page/TopBarTeamspaceCrumb";
import { useSidebarRecentsRead } from "./useSidebarRecentsRead";
import { RecentPageRow, useRecentsRemoval } from "./useRecentsRemoval";
import { SidebarFavoriteDatabaseRow } from "./SidebarFavoriteDatabaseRow";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DatabaseFavoriteProjection, DatabaseVisit, InlineDatabaseProjection } from "@/workspaceMembershipWire.generated";
import type { DatabaseSourceTitle } from "@/components/editor/databaseTitles";
import type { Page } from "@/types";

type RecentRow = { page: Page } | { database: DatabaseFavoriteProjection & { sourceTitles?: readonly DatabaseSourceTitle[] } };

/**
 * A database a page's body holds that the reader opened alone, as the
 * section lists it: the row its page lists it by under it, as the workspace
 * lists it, or by its visit where the list doesn't hold it (one shared alone);
 * none without either.
 */
function openedAloneRow(containerId: string, visit: DatabaseVisit | undefined, workspaceId: string,
  listed: readonly InlineDatabaseProjection[] | undefined, favorites: readonly DatabaseFavoriteProjection[] | undefined): RecentRow[] {
  const held = listed?.find((database) => database.containerId === containerId);
  const kept = favorites?.find((database) => database.containerId === containerId);
  const known = held ?? (visit && {
    containerId, pageId: visit.database.pageId, workspaceId, title: visit.title, icon: visit.icon, iconType: visit.iconType, viewBlock: visit.viewBlock,
    sourceTitles: visit.database.named ? undefined
      : visit.database.sources?.map(({ title, linked }): DatabaseSourceTitle => (linked ? { title, linked: true } : title)),
  });
  return known ? [{ database: { favorite: kept?.favorite ?? false, revision: kept?.revision ?? 0, ...known } }] : [];
}

/**
 * The sidebar's "최근 항목" section, which Notion's "섹션 추가" puts on it
 * (seen 2026-10-01): the pages the reader opened last, newest first, as many
 * as the section shows, with "··· 모두 보기" past that, which opens the
 * library's recent pages as Notion's does (seen 2026-11-11). Its rows are
 * copies of the pages' rows elsewhere; a page of an archived teamspace the
 * reader still opens is listed with the archive mark, as Notion's (seen
 * 2026-11-14), though no other section lists it. It is read as the sidebar
 * comes up and each time Home shows, not as pages open (useSidebarRecentsRead).
 * A database a page's body holds that the reader opened alone is among them
 * by when, as the database's row under its page, as Notion's (seen
 * 2026-12-08 in Chrome, two tabs at different times: "qzxgivo", its table
 * glyph turning into ">" under the pointer, with "+" and "⋯").
 */
export function SidebarRecentsSection({
  workspaceId,
  section,
  menu,
}: {
  workspaceId: string;
  section: SidebarLayoutSection;
  /** The section's "…" menu. */
  menu: ReactNode;
}) {
  const { t } = useTranslation("sidebar");
  const { pagesById, selectedPageId, session } = usePageTreeContext();
  const { visitsRead, order, openedAlone, visitedAt } = useSidebarRecentsRead(session, workspaceId, selectedPageId);
  const productPages = useProductPages();
  const removal = useRecentsRemoval(session, workspaceId);
  const [collapsed, setCollapsed] = useState(false);
  const inTrash = (page: Page | undefined) => Boolean(page && pageTrashRoot(page, (id) => pagesById[id]));
  // The one the app opened on alone may not be among the visits read yet (useSidebarRecentsRead).
  const pages = order.flatMap((pageId): RecentRow[] => {
    if (removal.hidden(pageId, visitedAt.get(pageId))) return [];
    const page = pagesById[pageId];
    if (page) return inTrash(page) ? [] : [{ page }];
    const visit = openedAlone.get(pageId);
    const rows = openedAloneRow(pageId, visit, workspaceId, productPages?.inlineDatabases, productPages?.databaseFavorites);
    return rows.filter((row) => "database" in row && !inTrash(pagesById[row.database.pageId]));
  });
  const shown = pages.slice(0, section.limit);
  const archivedPlaces = useKeptTeamspaces(session.user.id, workspaceId)?.archived;
  const archived = new Set((archivedPlaces ?? []).map((place) => place.id));
  return (
    <section className={styles.section} data-sidebar-recents-section="true" data-section-folded={collapsed || undefined}>
      <div className={styles.sectionLabel}>
        <button type="button" className={`${styles.sectionToggle} ${styles.privateSectionToggle}`}
          aria-expanded={!collapsed} aria-controls="sidebar-recents-section" onClick={() => setCollapsed((value) => !value)}>
          <span className={styles.sectionTitle}>{t("recents")}</span>
          <SidebarChevronDown className={styles.sectionChevron} size="micro" aria-hidden="true" />
        </button>
        <div className={styles.sectionActions} data-section-actions="recents">{menu}</div>
      </div>
      {collapsed ? null : (
        <div id="sidebar-recents-section" className={styles.tree} role="tree" aria-label={t("recentPages")}>
          {shown.map((row, index) => ("database" in row ? (
            <SidebarFavoriteDatabaseRow key={row.database.containerId} session={session} database={row.database}
              onRemoveRecent={() => removal.remove(row.database.containerId)} />
          ) : (
            <RecentPageRow.Provider key={row.page.id} value={{ pageId: row.page.id, remove: () => removal.remove(row.page.id) }}>
              <PageTreeItem pageId={row.page.id} depth={0} index={index} setSize={shown.length} listCopy="recent"
                inArchivedTeamspace={archived.size > 0 && archived.has(teamspaceIdAt(row.page, (id) => pagesById[id]))} />
            </RecentPageRow.Provider>
          )))}
          {/* Visits not read (before the server answers, or without it) are no empty list. */}
          {pages.length === 0 && visitsRead.state === "ready" ? <p className={styles.sectionEmpty}>{t("noRecents")}</p> : null}
          {pages.length > section.limit ? (
            <button type="button" className={styles.showAll} data-sidebar-show-all="recents" onClick={() => pushRoute(libraryHref("recents"))}>
              <DotsHorizontal size="regular" aria-hidden="true" />
              <span>{t("showAll")}</span>
            </button>
          ) : null}
        </div>
      )}
    </section>
  );
}
