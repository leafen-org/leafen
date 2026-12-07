import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { viewDisplayName } from "@/components/database/databaseViewShared";
import { inlineDatabaseViews } from "@/components/editor/InlineDatabaseBlock";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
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
 * further in, a small "•" where a page's icon goes, and the view the address
 * names lit as the open page is. In a phone's drawer they are 40px rows
 * starting 22px past their database's row (Android Chrome, 411 wide).
 */
export function SidebarViewRows({ views, depth, href, marker }: {
  views: ReturnType<typeof inlineDatabaseViews>["views"];
  depth: number;
  href: (viewId: string) => string;
  marker: ViewRowMarker;
}) {
  const pathname = usePathname();
  const named = useSearchParams().get("v");
  const { phone } = useSidebarLayout(true);
  return <>{views.map((view) => {
    const address = href(view.id);
    const current = named === view.id && new URL(address, window.location.origin).pathname === pathname;
    const open = (newTab: boolean) => {
      if (newTab) window.open(address, "_blank", "noopener"); else pushRoute(address);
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
