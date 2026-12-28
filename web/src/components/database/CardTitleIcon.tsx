import type { Page } from "@/lib/types";
import { PageIconGlyph } from "../page/PageIcon";
import mark from "./pageMark.module.css";

/** Whether a view shows its pages' icons: it does unless turned off. */
export function viewShowsPageIcons(config: { showPageIcons?: unknown }) {
  return config.showPageIcons !== false;
}

/** Whether a row has an icon of its own. */
export function rowHasOwnIcon(row: Pick<Page, "icon" | "iconType" | "notionIcon">) {
  return Boolean(row.notionIcon) || (!!row.icon && !!row.iconType && row.iconType !== "none");
}

/**
 * Whether a card shows a page icon before its title: its own, or for a page
 * with content the page-with-text icon; an empty page without one shows
 * none.
 */
export function cardShowsPageIcon(row: Pick<Page, "icon" | "iconType" | "notionIcon" | "hasContent">) {
  return rowHasOwnIcon(row) || Boolean(row.hasContent);
}

/**
 * Whether a timeline's bar shows a page icon before its title: its own
 * alone, a page with content and no icon showing none.
 */
export function barShowsPageIcon(row: Pick<Page, "icon" | "iconType" | "notionIcon">) {
  return rowHasOwnIcon(row);
}

/**
 * A card's page icon before its title, gallery and calendar cards
 * show it while "페이지 아이콘 표시" is on: its own icon, or a page with
 * content's; a timeline's bar (`ownOnly`) its own alone
 * (barShowsPageIcon).
 */
export function CardTitleIcon({ row, show, size = 16, className, ownOnly = false }: {
  row: Pick<Page, "icon" | "iconType" | "workspaceId" | "kind" | "notionIcon" | "hasContent">;
  show: boolean;
  size?: number;
  className?: string;
  ownOnly?: boolean;
}) {
  if (!show || !(ownOnly ? barShowsPageIcon(row) : cardShowsPageIcon(row))) return null;
  return (
    <span className={`${mark.card} ${className ?? ""}`} aria-hidden="true" data-card-title-icon>
      <PageIconGlyph page={{
        icon: row.icon ?? "", iconType: row.iconType, workspaceId: row.workspaceId, kind: row.kind,
        notionIcon: row.notionIcon, hasContent: row.hasContent,
      }} size={size} />
    </span>
  );
}
