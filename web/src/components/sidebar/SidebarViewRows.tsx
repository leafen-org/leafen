import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { viewDisplayName } from "@/components/database/databaseViewShared";
import { inlineDatabaseViews } from "@/components/editor/InlineDatabaseBlock";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { shownDatabaseViewId, useDatabaseViewChoices, writeDatabaseViewChoice } from "@/lib/databaseViewChoice";
import { pushRoute, usePathname, useSearchParams } from "@/lib/router";
import { ownWords } from "@/lib/textDirection";
import type { Page, Session } from "@/types";
import { onTreeRowKeyDown } from "./pageTreeDom";
import { treeEmptyChildrenIndent, treeRowIndent } from "./pageTreeIndent";
import { useHolderGraph } from "./sidebarHolderGraph";
import { styles as treeStyles } from "./sidebarStyles";
import viewStyles from "./SidebarViewRows.module.css";

/** Which list a view's row is in. */
type ViewRowMarker = "data-favorite-database-view" | "data-favorite-people-view" | "data-tree-link-view" | "data-tree-database-view";

/**
 * The views under an open database's row at `depth`, as Notion's sidebar
 * lists them (measured 2026-11-30 in two Chrome tabs): each a row a level
 * further in, a small "•" where a page's icon goes, and, while the address
 * names a view, the view the open page shows lit as the open page is — of a
 * `database` block, the view it shows (shownDatabaseViewId), which a view
 * tab pressed moves with the address; else the one the address names.
 * Pressed, a row opens its view, chosen as a tab's is, whatever view was
 * chosen at that address before, as Notion's (seen 2026-12-07 in Chrome, two
 * tabs at two times: a view tab pressed lights its row, a row pressed opens
 * its view and lights it). In a phone's drawer they are 40px rows starting
 * 22px past their database's row (Android Chrome, 411 wide).
 */
export function SidebarViewRows({ views, depth, href, marker, database }: {
  views: ReturnType<typeof inlineDatabaseViews>["views"];
  depth: number;
  href: (viewId: string) => string;
  marker: ViewRowMarker;
  database?: { blockId: string; userId?: string; savedViewId: unknown };
}) {
  const pathname = usePathname();
  useSearchParams();
  useDatabaseViewChoices(Boolean(database));
  // The address as it is now: a view tab pressed moves it past the router (useDatabaseViewController).
  const named = new URLSearchParams(window.location.search).get("v");
  const shown = named && database ? shownDatabaseViewId(views, database.userId, database.blockId, database.savedViewId) : named;
  const { phone } = useSidebarLayout(true);
  return <>{views.map((view) => {
    const address = href(view.id);
    const current = shown === view.id && new URL(address, window.location.origin).pathname === pathname;
    const open = (newTab: boolean) => {
      if (newTab) window.open(address, "_blank", "noopener");
      else {
        if (database) writeDatabaseViewChoice(database.userId, database.blockId, view.id);
        pushRoute(address);
      }
    };
    return (
      <div key={view.id} className={`${treeStyles.treeRow} ${viewStyles.row} ${current ? treeStyles.treeRowActive : ""}`} role="treeitem"
        aria-level={depth + 2} aria-current={current ? "step" : undefined} {...{ [marker]: view.id }}
        style={{ paddingInlineStart: phone ? `calc(${treeRowIndent(depth)} + 22px)` : treeRowIndent(depth + 1) }} tabIndex={0}
        onClick={(event) => open(event.metaKey || event.ctrlKey)}
        onKeyDown={(event) => onTreeRowKeyDown(event, { open })}>
        <span className={`${treeStyles.treeLeading} ${viewStyles.leading}`} aria-hidden="true"><span className={viewStyles.bullet}>•</span></span>
        <span className={`${treeStyles.treeTitle} ${viewStyles.title}`} {...ownWords("words", viewDisplayName(view))}>{viewDisplayName(view)}</span>
      </div>
    );
  })}</>;
}

/**
 * The views of a database under its row: of one of a page's database blocks,
 * or, `blockId` empty, of the database a full-page database's page is. Its
 * rows aren't read for them.
 */
export function SidebarDatabaseViews({ session, pageId, blockId = "", depth, marker }: {
  session: Session; pageId: string; blockId?: string; depth: number; marker: ViewRowMarker;
}) {
  const holder = useHolderGraph(session, pageId, true, 0, false);
  const graph = holder.status === "ready" ? holder.graph : null;
  const block = graph?.blocks.find((candidate) => candidate.type === "inline_database"
    && (blockId ? candidate.id === blockId : !candidate.parentId));
  if (!graph || !block) return null;
  return <SidebarViewRows views={inlineDatabaseViews(graph, block).views} depth={depth} marker={marker}
    database={{ blockId: block.id, userId: session.user.id, savedViewId: block.content.viewId }}
    href={(viewId) => inlineDatabaseFullPageHref(pageId, block.id, viewId)} />;
}

/**
 * What an open page row at `depth` lists under it: a full-page database's
 * views, as Notion's sidebar lists them, and the rows under the page (none
 * under a database's, whose rows aren't pages of the tree); with neither, a
 * line saying no pages are inside. A wiki lists its pages, not views.
 */
export function SidebarRowContents({ session, page, depth, children }: {
  session: Session | null | undefined; page: Page; depth: number; children: ReactNode;
}) {
  const { t } = useTranslation("pageTreeItem");
  if (page.kind === "database" && !page.isWiki && session) {
    return <><SidebarDatabaseViews session={session} pageId={page.id} depth={depth} marker="data-tree-database-view" />{children}</>;
  }
  return children ?? (
    <div className={treeStyles.treeEmptyChildren} style={{ paddingInlineStart: treeEmptyChildrenIndent(depth) }}
      data-tree-empty-children="true" aria-hidden="true">{t("noPagesInside")}</div>
  );
}
