import { useCallback, type MouseEvent as ReactMouseEvent, type ReactNode } from "react";
import type { GraphDataSource } from "@/contentGraph";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { pageHref } from "@/lib/navigation";
import { useSourceName } from "@/lib/pageNames";
import { pushRoute } from "@/lib/router";
import { useProductPages } from "@/components/product/productPagesContext";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { hasExplicitPageIcon, PageIcon } from "../page/PageIcon";
import { inlineDatabasePlaceholderTitle } from "../editor/databaseTitles";
import { INLINE_TITLE_ICON } from "./DatabaseTitleIcon";
import styles from "./InlineDatabaseLinkedTitle.module.css";

/**
 * A database's title while its view shows a source another database owns,
 * as Notion's (seen 2026-10-11): "↗" and that source's name, a link to its
 * database — its own page, or the page holding it opened at it — not a
 * field to rename it here. A source with an icon shows it with a small "↗"
 * over its lower right corner, inline and opened alone (seen 2026-11-08);
 * the icon in its 22px slot as a database's own title draws it
 * (INLINE_TITLE_ICON): a built-in icon 0.96 of it, an emoji 0.9, centred
 * (Notion's in Chrome at 1440, dpr 2: People's person in a ring 21.11 seen
 * 2026-11-19, a checkmark 21.12 and an emoji 19.8 on 2026-11-20). Its
 * title's "⋯ › 제목 편집" names the source there (`field`, the source's own
 * name field, its words chosen), the "↗" staying before it 4px on, as
 * Notion's (seen 2026-11-28 in Chrome in two tabs at two times); its own
 * name, which "이름 바꾸기" gives it, shows in that box alone, the head
 * keeping the source's (seen the same days). The source is named as the
 * screen names it now (useSourceName): a full-page database's renamed from its
 * sidebar row or its title, at each key, as Notion's follows in the frame its
 * sidebar row does (seen 2026-12-07 in Chrome, two tabs at two times).
 */
export function InlineDatabaseLinkedTitle({ source, containerId, className, workspaceId, field }: {
  source: GraphDataSource;
  /** The database block that owns the source. */
  containerId: string;
  className: string;
  workspaceId?: string;
  /** The source's name field, drawn in place of its name while "제목 편집" names it. */
  field?: ReactNode;
}) {
  const pages = useProductPages();
  const sourcePage = source.pageId ? pages?.pages.find((page) => page.id === source.pageId) : undefined;
  // A database page keeps its icon on the page; an inline database's is its source's.
  const icon = sourcePage?.kind === "database" && hasExplicitPageIcon(sourcePage) ? sourcePage
    : { icon: source.icon ?? "", iconType: source.iconType ?? "none", workspaceId };
  const href = useLinkedSourceHref()(source, containerId);
  const name = useSourceName(source);
  const open = (event: ReactMouseEvent<HTMLAnchorElement>) => {
    if (!href || event.metaKey || event.ctrlKey || event.shiftKey) return;
    event.preventDefault();
    pushRoute(href);
  };
  const mark = hasExplicitPageIcon(icon) ? (
    <span className={styles.icon} data-linked-source-icon>
      <PageIcon className={INLINE_TITLE_ICON.className} page={icon} size={INLINE_TITLE_ICON.size(icon)} fallback="none" />
      <ArrowUpRightIcon className={styles.iconArrow} size="small" aria-hidden="true" />
    </span>
  ) : <ArrowUpRightIcon className={styles.arrow} size="regular" aria-hidden="true" />;
  if (field) return <span className={styles.naming} data-linked-source={source.id}>{mark}{field}</span>;
  return (
    <a className={`${className} ${styles.linked}`} href={href} onClick={open}
      data-inline-database-title data-linked-source={source.id}>
      {mark}
      <span className={styles.name}>{name.trim() || inlineDatabasePlaceholderTitle()}</span>
    </a>
  );
}

/**
 * Where a linked source opens — its database's own page, or the page holding
 * it opened at it: its title, the tab menu's "소스 데이터베이스 열기" and the
 * title menu's "데이터 소스 보기", as Notion's (seen 2026-11-04).
 */
export function useLinkedSourceHref() {
  // The database pages, which a list read again leaves as they were: a
  // database asking draws again only when they change (productPagesStore.tsx).
  const databasePages = useProductPagesSelect((pages) => (pages?.pages ?? []).flatMap((page) => page.kind === "database" ? [page.id] : []).join("\n"));
  return useCallback((source: GraphDataSource, containerId: string) => {
    if (!source.pageId) return undefined;
    return databasePages.split("\n").includes(source.pageId) ? pageHref(source.pageId) : inlineDatabaseFullPageHref(source.pageId, containerId);
  }, [databasePages]);
}
