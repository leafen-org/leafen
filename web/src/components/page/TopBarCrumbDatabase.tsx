import { useRef, type CSSProperties, type MouseEvent as ReactMouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { viewDisplayName, ViewIcon } from "@/components/database/databaseViewShared";
import { inlineDatabaseViews } from "@/components/editor/InlineDatabaseBlock";
import { useHolderGraph } from "@/components/sidebar/sidebarHolderGraph";
import { TableIcon } from "@/icons/leafen";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { placeBesideRow, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { ownWords } from "@/lib/textDirection";
import type { TextSpan } from "@/lib/types";
import type { Page, Session } from "@/types";
import type { InlineDatabaseProjection } from "@/workspaceMembershipWire.generated";
import { PageIconGlyph } from "./PageIcon";
import { TitleWithCustomEmoji } from "./TitleWithCustomEmoji";
import menuStyles from "./TopBarCrumbMenu.module.css";

/** A database whose views a path menu's row lists beside it: one a page's body holds, or, `blockId` left out, a full-page database's own. */
export type CrumbDatabase = { pageId: string; blockId?: string };

/** Where a database a page's body holds opens alone, as its sidebar row's. */
export function crumbDatabaseHref(database: InlineDatabaseProjection) {
  return inlineDatabaseFullPageHref(database.pageId, database.containerId);
}

/**
 * A database a page's body holds, as a path menu's row shows it: its icon, a table where it has none — a linked
 * view's, a dashboard's and a link's still waiting for its source alike, as Notion's path menu draws them (seen
 * 2026-12-08 in Chrome at 1440, dpr 1, two tabs at different times: each the same table glyph, no arrow) — and its
 * name, or what it is called while it has none, as its sidebar row's.
 */
export function CrumbDatabaseFace({ database }: { database: InlineDatabaseProjection }) {
  const untitled = untitledPageDisplayTitle({ kind: "database", viewBlock: database.viewBlock, sourceTitles: database.sourceTitles });
  const titleSpans = database.titleSpans as TextSpan[] | undefined;
  const shown = titleWithClosedMentions(database.title || untitled, titleSpans);
  return <>
    <span className={menuStyles.icon} aria-hidden="true">
      <PageIconGlyph emojiBox={20} page={{ id: database.containerId, workspaceId: database.workspaceId, icon: database.icon ?? "",
        iconType: (database.iconType ?? "none") as Page["iconType"] }} size={18} fallback={<TableIcon size="small" aria-hidden="true" />} />
    </span>
    <span className={menuStyles.label} {...ownWords("words", shown)}>
      <TitleWithCustomEmoji text={shown} named={{ title: database.title, titleSpans }} workspaceId={database.workspaceId} />
    </span>
  </>;
}

/**
 * A database row's views, beside it under "보기", each by its layout's mark and its name, opening the database at
 * it, as Notion's path menu lists them (seen 2026-12-07 in Chrome at 1440, dpr 1, a full-page database and a page's
 * inline one: 240 wide, the head then 28px rows, no view marked; a database of two sources lists the views of both,
 * not its sources). Its structure is read without rows, as its sidebar row reads it, and the list shows once read.
 */
export function CrumbViewsPanel({ row, database, session, layer, onStay, onLeave, onGo }: {
  row: HTMLElement;
  database: CrumbDatabase;
  session: Session;
  layer: number;
  onStay(): void;
  onLeave(): void;
  onGo(event: ReactMouseEvent<HTMLAnchorElement>, href: string): void;
}) {
  const { t } = useTranslation("topBar");
  const ref = useRef<HTMLDivElement>(null);
  const holder = useHolderGraph(session, database.pageId, true, 0, false);
  const graph = holder.status === "ready" ? holder.graph : null;
  const block = graph?.blocks.find((candidate) => candidate.type === "inline_database"
    && (database.blockId ? candidate.id === database.blockId : !candidate.parentId));
  const views = graph && block ? inlineDatabaseViews(graph, block).views : [];
  const place = usePopoverPlacement(ref, block ? (size, viewport) => placeBesideRow(row, size, viewport) : null, [row, block?.id], undefined, false);
  if (!block) return null;
  return (
    <div ref={ref} role="menu" className={menuStyles.menu} data-topbar-crumb-menu data-crumb-menu-views
      style={{ position: "fixed", zIndex: layer, ...popoverPlacementStyle(place) } as CSSProperties}
      onPointerEnter={onStay} onPointerLeave={onLeave}>
      <div className={`${menuStyles.head} ${menuStyles.viewsHead}`}>{t("crumbMenuViews")}</div>
      {views.map((view) => {
        const href = inlineDatabaseFullPageHref(database.pageId, block.id, view.id), name = viewDisplayName(view);
        return (
          <a key={view.id} role="menuitem" tabIndex={-1} className={menuStyles.row} href={href} data-crumb-menu-view={view.id}
            onClick={(event) => onGo(event, href)}>
            <span className={menuStyles.icon} aria-hidden="true"><ViewIcon view={view} size="small" /></span>
            <span className={menuStyles.label} {...ownWords("words", name)}>{name}</span>
          </a>
        );
      })}
    </div>
  );
}
