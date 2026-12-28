import { useId, useState, type MouseEvent } from "react";
import { useTranslation } from "react-i18next";
import { useSidebarLayout, useSidebarRoom } from "@/components/shell/AppShell";
import { untitledDatabaseSourcesName } from "@/components/editor/databaseTitles";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { markFreshPage } from "@/components/page/freshPages";
import { TitleWithCustomEmoji, usePageDisplayTitle } from "@/components/page/TitleWithCustomEmoji";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { DotsHorizontal, Plus, SidebarChevronRight, TableIcon } from "@/icons/leafen";
import { addInlineDatabaseRow } from "@/lib/fullPageDatabase";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { pageHref } from "@/lib/navigation";
import { usePageActionAccess } from "@/lib/pageActionAccessContext";
import { hidePageBlockHalo, showPageBlockHalo } from "@/lib/pageBlockHalo";
import { inlineDatabasePeekHref, newPagePeekHref, openPagePeek } from "@/lib/pagePeek";
import { holdTypingWhile, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { useProductToast } from "@/lib/productToast";
import { pushRoute } from "@/lib/router";
import { ownWords } from "@/lib/textDirection";
import type { Page } from "@/types";
import { addFailedNotice } from "./addFailedNotice";
import { usePageTreeRowContext } from "./pageTreeContext";
import { onTreeRowKeyDown } from "./pageTreeDom";
import { treeRowIndent } from "./pageTreeIndent";
import { treeMenuPoint } from "./pageTreeModel";
import { onRowContextMenu } from "./sidebarRowPress";
import type { PageTreeRowLink } from "./pageTreeRowStore";
import { useSettledPage } from "./settledPage";
import { beginLinkMadePage } from "./linkMadePages";
import { SidebarLinkMadePages } from "./SidebarLinkMadePages";
import { SidebarPageLinkMenu } from "./SidebarPageLinkMenu";
import linkStyles from "./SidebarPageLinkRow.module.css";
import { styles as treeStyles } from "./sidebarStyles";
import { SidebarDatabaseViews } from "./SidebarViewRows";
import { inlineStartX } from "@/lib/readingDirection";

/**
 * A link to a page or a database under the row of the page holding it:
 * the linked one's icon with the link's arrow, its name, a
 * level in. Under the pointer the icon turns into a chevron keeping the arrow,
 * and the row shows "+" and "⋯". The chevron lists what is under the link's
 * own block: under a page's, the pages its "+" made, else "하위 페이지 없음"
 * whatever the page holds; under a database's, the database's views. "+" adds
 * into the linked page, or a row to the linked database; "⋯" is the link
 * block's own menu (SidebarPageLinkMenu). A press goes to what it links to,
 * ⌘-press in a new tab and ⌥-press in the side peek.
 */
export function SidebarPageLinkRow({ link, depth }: { link: PageTreeRowLink; depth: number }) {
  const { session, canCreateRoot, onCreateSubpage, onOpenPage, onPageChange } = usePageTreeRowContext();
  const { t } = useTranslation("pageTreeItem");
  const { notify } = useProductToast();
  const titleId = useId();
  // A database in a page is named by its block, a full-page one by its page,
  // which the page list holds.
  const fullPage = link.target?.kind === "database" ? link.target : undefined;
  const held = link.databaseId && !fullPage ? link.databaseId : "";
  const database = Boolean(held || fullPage);
  // Drawn again when that database's own entry changes, not at each list read.
  const listedDatabase = useProductPagesSelect((pages) => (held ? pages?.inlineDatabases?.find((database) => database.containerId === held) : undefined));
  const listed = usePageDisplayTitle(held ? undefined : link.target);
  const sourceTitles = listedDatabase?.sourceTitles ?? link.sourceTitles;
  const databaseTitle = (listedDatabase?.title ?? link.title) || (sourceTitles && sourceTitles.length > 1
    ? untitledDatabaseSourcesName(sourceTitles) : untitledPageDisplayTitle({ kind: "database", viewBlock: listedDatabase?.viewBlock }));
  const title = held ? databaseTitle : link.target ? listed : link.title || untitledPageDisplayTitle("page");
  const icon = held ? { id: held, workspaceId: link.workspaceId, icon: listedDatabase?.icon ?? link.icon ?? "",
    iconType: (listedDatabase?.iconType ?? link.iconType ?? "none") as Page["iconType"] }
    : link.target ?? { id: link.targetPageId, workspaceId: link.workspaceId, title, icon: link.icon ?? "",
      iconType: (link.iconType ?? "none") as Page["iconType"], kind: "page" as const, hasContent: link.hasContent };
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const { phone, touch } = useSidebarLayout(true), { sidebarOpen, sidebarCollapsed } = useSidebarRoom();
  // As a page row's, a touch screen's shown sidebar reads who may add here once the page has come up.
  const touchReads = useSettledPage(phone ? sidebarOpen : touch && !sidebarCollapsed);
  const access = usePageActionAccess(link.targetPageId, touchReads);
  const adds = access.canEdit && canCreateRoot && !link.target?.inTrash;

  const open = (newTab: boolean, peek = false) => {
    if (held) {
      const href = inlineDatabaseFullPageHref(link.targetPageId, held);
      if (newTab) window.open(href, "_blank", "noopener");
      else pushRoute(peek ? inlineDatabasePeekHref(link.targetPageId, held, "side") : href);
    } else if (peek) openPagePeek(link.targetPageId);
    else if (link.target) onOpenPage(link.target, newTab);
    else if (newTab) window.open(pageHref(link.targetPageId), "_blank", "noopener");
    else pushRoute(pageHref(link.targetPageId));
  };

  // "+" adds into what the link names, the new page over the one open (a
  // phone opens it as the page). A page link's row opens at the press on the
  // new page's line.
  function add(event: MouseEvent) {
    event.stopPropagation();
    const inPeek = !event.currentTarget.closest('[data-phone="true"]'), touch = Boolean(event.currentTarget.closest('[data-touch="true"]'));
    const settle = database ? undefined : beginLinkMadePage(link.blockId);
    if (settle) setExpanded(true);
    void holdTypingWhile(async () => {
      try {
        if (held && session) {
          const rowId = await addInlineDatabaseRow(session, link.targetPageId, held, link.workspaceId);
          requestPageTitleFocus(rowId);
          if (inPeek) markFreshPage(rowId);
          pushRoute(inPeek ? newPagePeekHref(rowId) : pageHref(rowId));
          return;
        }
        const created = await onCreateSubpage(link.targetPageId, link.workspaceId);
        settle?.(created?.id ?? null);
        // A full-page database took a row, which opened in it.
        if (!created) return;
        setExpanded(true);
        onPageChange(created);
        requestPageTitleFocus(created.id);
        // A touch screen opens a sub-page as the page, as PageTreeItem's "+" does.
        if (!inPeek || touch) {
          onOpenPage(created, false);
          return;
        }
        markFreshPage(created.id);
        pushRoute(newPagePeekHref(created.id));
      } catch (error) {
        settle?.(null);
        notify(...addFailedNotice(error, t("pageAccessRequired")));
      }
    });
  }

  // While its menu is open, the link's block in the page open beside washes blue.
  function openMenu(at: { x: number; y: number }) {
    setMenu(at);
    showPageBlockHalo(link.blockId);
  }
  function closeMenu() {
    setMenu(null);
    hidePageBlockHalo(link.blockId);
  }

  return (
    <>
      <div className={`${treeStyles.treeRow} ${linkStyles.row}`} role="treeitem" aria-level={depth + 1} aria-expanded={expanded} tabIndex={0}
        data-tree-page-link={link.targetPageId} data-tree-link-block={link.blockId} data-hover-leading="chevron"
        style={{ paddingInlineStart: treeRowIndent(depth) }} onMouseEnter={access.approach} onFocus={access.approach}
        onClick={(event) => open(event.metaKey || event.ctrlKey, event.altKey)}
        onAuxClick={(event) => { if (event.button === 1) { event.preventDefault(); open(true); } }}
        onContextMenu={(event) => onRowContextMenu(event, openMenu)}
        onKeyDown={(event) => {
          const row = event.currentTarget;
          onTreeRowKeyDown(event, { open, expanded, setExpanded, menu: () => {
            const rect = row.getBoundingClientRect();
            openMenu({ x: inlineStartX(rect, 24, row), y: rect.bottom });
          } });
        }}>
        <span className={treeStyles.treeLeading} data-tree-leading="true">
          <button type="button" className={`${treeStyles.disclosure} ${expanded ? treeStyles.disclosureOpen : ""}`}
            aria-label={t(expanded ? "hideInside" : "showInside")} aria-describedby={titleId} aria-expanded={expanded}
            data-tree-disclosure="true" onClick={(event) => { event.stopPropagation(); setExpanded(!expanded); }}>
            <SidebarChevronRight size="micro" />
          </button>
          <span className={linkStyles.arrow} aria-hidden="true" />
          <span className={`${treeStyles.treeIcon} ${linkStyles.icon}`} data-tree-icon="true"
            data-tree-emoji={icon.iconType === "emoji" && icon.icon ? "true" : undefined}>
            <PageIconGlyph page={icon} size={18} fallback={held ? <TableIcon size="small" aria-hidden="true" /> : undefined} /></span>
        </span>
        <span id={titleId} className={treeStyles.treeTitle} data-tree-title="true" {...ownWords("words", title)}>
          <TitleWithCustomEmoji text={title} named={held ? undefined : link.target} workspaceId={link.workspaceId} />
        </span>
        <span className={treeStyles.treeActions}>
          {adds ? (
            <button type="button" className={treeStyles.iconBtn} title={t("addInsideTitle")} aria-label={t("addInside", { title })}
              data-tree-link-add data-types-next="" onClick={add}><Plus size="small" /></button>
          ) : null}
          <button type="button" className={treeStyles.iconBtn} data-tree-more="true" aria-label={t("openActions", { title })}
            onClick={(event) => { event.stopPropagation(); openMenu(treeMenuPoint(event)); }}>
            <DotsHorizontal size="small" />
          </button>
        </span>
      </div>
      {expanded ? (database ? (session ? (
        <SidebarDatabaseViews session={session} pageId={link.targetPageId} blockId={held} depth={depth} marker="data-tree-link-view" />
      ) : null) : (
        <div role="group" aria-label={t("subpages", { title })}>
          <SidebarLinkMadePages linkBlockId={link.blockId} targetPageId={link.targetPageId} workspaceId={link.workspaceId} depth={depth} />
        </div>
      )) : null}
      {menu && session ? <SidebarPageLinkMenu session={session} link={link} anchor={menu} title={title} onClose={closeMenu}
        onOpenInNewTab={() => open(true)} onOpenInSidePeek={() => open(false, true)} /> : null}
    </>
  );
}
