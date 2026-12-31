"use client";

import { Activity, type ComponentProps, memo, type ReactNode, type RefObject, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import { popoverRectOf, type PopoverRect } from "@/lib/popoverPlacement";
import { useProductToast } from "@/lib/productToast";
import type { TitleValue } from "@/lib/titleMerge";
import type { TextSpan } from "@/lib/types";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { rowMenuDocumentStats } from "@/lib/rowMenuDocumentStats";
import { usePageLastEditVia } from "@/lib/pageEditedActivity";
import { canPresentPage, requestPresentation } from "@/lib/pageSlides";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import { roleOpensPageUpdates } from "@/lib/pageAnalyticsPanelService";
import { CommentsPanel } from "../CommentsPanel";
import { AnchoredIconPicker, PICKER_WIDTH as SELECTED_ROWS_PICKER_WIDTH } from "../page/AnchoredEmojiPicker";
import type { PagePresentationChange } from "../page/pagePresentation";
import { PageRenamePopover, renamePopoverUnder } from "../page/PageRenamePopover";
import type { SuggestingMode } from "../editor/suggestingMode";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { usePageMenuWarm, VIEW_ROW_MENUS } from "../page/TopBarPageMenu";
import { openWholeWithUpdates } from "../page/usePageSidePanel";
import { WikiPageMenu } from "../product/WikiPageMenu";
import { wikiPageMenuHost } from "../product/wikiPageMenuHost";
import { DatabaseRowMenu, type DatabaseRowPageLockControl, type RowMenuAnchor, type RowPageMenuExtras } from "./DatabaseRowMenu";
import haloStyles from "./PeekHalo.module.css";
import { rowMenuChoosesRow } from "./rowMenuByKey";
import { databaseRowMoveSubject, databaseViewRowMoveSubject, databaseViewRowsMoveSubject, DatabaseRowMovePopover, type DatabaseRowMoveSubject } from "./DatabaseRowMovePopover";
import { DatabaseRowPropertyPopover } from "./DatabaseRowPropertyPopover";
import { galleryPresentationProperty } from "./galleryViewModel";
import { rowMenuFoot, rowPageMenuFoot, viewRowMenuFoot } from "./rowMenuFoot";
import { SelectedRowsPropertyEditor, selectionEditableProperties } from "./TableSelectionProperties";
import type { RowContextMenuOptions, SelectedRowsMenu } from "./useRowContextMenu";
import { useRowDisplayTitle } from "./untitledRowName";
import { listed } from "@/lib/sentenceGap";
import { wordAndCharacterCounts } from "@/lib/wordAndCharacterCounts";
import { useMoveDimmedTip, usePageMoveTip, useSayDimmed } from "@/lib/dimmedRowTips";
import { usePageAccessHold } from "@/lib/pageActionAccessContext";
import { useAheadMenuKey } from "@/lib/aheadMenuKey";
import { keepsViewChoice } from "./viewChoiceSteps";
import { escapeForWindowOver } from "./viewWindowEscape";

/** A row's menu as opened: by its row or card, by several rows, or by its open page's "…". */
export type RowMenuState = {
  rowId: string;
  /** Several rows a table's selection opened it for. */
  rows?: SelectedRowsMenu;
  anchor: RowMenuAnchor;
  /** The row or card the menu was opened from, where its icon picker, value editor and comment field open. */
  element?: HTMLElement | null;
  /** The row's open page asked for it from its …, with its suggesting mode and lock. */
  rowPage?: RowPageMenuExtras & { lock?: DatabaseRowPageLockControl };
  /** The view's own duplicate, from the line the menu was opened on, which leaves the copy chosen (TableView, cardSelection copyHere). */
  duplicate?: () => void;
  /** Opened by ⌘/ over the row or card alone: the page item menu (rowMenuByKey.ts). */
  pageItem?: boolean;
};

/** What a menu line opened by its row: the icon picker, a value's editor, a new comment's field, the rename, or by its key alone the move. */
export type ByRow = { kind: "icon" | "property" | "comment" | "rename" | "move"; rowId: string; element: HTMLElement; anchor: PopoverRect; propertyId?: string;
  /** Several selected rows the icon or value goes to, opened where their menu was. */
  rows?: SelectedRowsMenu; at?: { x: number; y: number } };

type Shown = { menu: RowMenuState | null; byRow: ByRow | null };

/**
 * Which row menu is open, kept apart from the view that opens it: a press
 * that opens or closes one draws the menu alone, not the view, its open row
 * page or the toolbar holding the hook (a press redraws only what changed: a
 * row's ⋮⋮ drew 146 parts of the view in its press frame, an open row page's
 * "…" 285 with its page).
 */
export type RowMenuStore = {
  get(): Shown;
  set(change: Partial<Shown>): void;
  subscribe(listener: () => void): () => void;
};

export function createRowMenuStore(): RowMenuStore {
  let shown: Shown = { menu: null, byRow: null };
  const listeners = new Set<() => void>();
  return {
    get: () => shown,
    set(change) {
      shown = { ...shown, ...change };
      for (const listener of listeners) listener();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
  };
}

/**
 * The open page's lock as the page now holds it: its "…" stays open as its
 * lock switch turns, so it shows the lock the page was read again with,
 * not the one it opened with.
 */
function liveLock(lock: DatabaseRowPageLockControl | undefined, snapshot: DatabaseRowPageSnapshot | null) {
  return lock && snapshot ? { ...lock, locked: snapshot.row.locked, unlockedForMe: snapshot.row.unlockedForMe } : lock;
}

const ROW_ITEMS = "[data-row-card], [data-table-row-id], [data-list-row-id], [data-timeline-row-id], [data-feed-post]";

/**
 * Where ⌘/'s page item menu stands under the row or card, and its "이름 바꾸기"
 * opens: from a card's start, or 8 before a row's first cell as several rows'
 * (TableView); the menu turns over to its `top` (DatabaseRowMenu). The move ⌘⇧P opens
 * stands at the row's own start, none before it.
 */
export function underItem(element: HTMLElement, beforeRow = 8) {
  const item = element.closest<HTMLElement>(`${ROW_ITEMS}, [data-card-choice]`) ?? element;
  const start = item.querySelector<HTMLElement>("[data-table-cell]");
  const from = (start ?? item).getBoundingClientRect(), before = start ? beforeRow : 0;
  const { top, bottom } = item.getBoundingClientRect();
  return { left: from.left - before, right: from.right + before, top, bottom };
}

/** The row, card or feed post a menu opened from — a table row's title cell — else the element itself. */
export function rowElementOf(element: HTMLElement | null | undefined) {
  const row = element?.closest<HTMLElement>(ROW_ITEMS) ?? element ?? null;
  return row?.querySelector<HTMLElement>("[data-table-cell][data-title='true']") ?? row;
}

// Put away, a menu drawn ahead keeps what it was drawn with: each new
// drawing of the view or the page doesn't draw it again too (a new language
// draws a new one, aheadMenuKey.ts).
const HeldRowMenu = memo(function HeldRowMenu({ shown, ...props }: ComponentProps<typeof DatabaseRowMenu> & { shown: boolean }) {
  return <DatabaseRowMenu {...props} ahead={!shown} />;
}, (_before, next) => !next.shown);

const AHEAD_AT = { x: 0, y: 0 };

/**
 * The row menu and what its lines open by the row (in its view), or the
 * menu an open row page's "…" opened (`page`), drawn from the store alone.
 */
export function RowContextMenuSurface({ store, options, close, onAnalytics, suggesting, returnToRef, page = false }: {
  store: RowMenuStore;
  options: RowContextMenuOptions;
  close: () => void;
  onAnalytics?: (rowId: string) => void;
  suggesting: SuggestingMode;
  returnToRef: RefObject<HTMLElement | null>;
  page?: boolean;
}) {
  const { t } = useTranslation(["blockHandle", "rowMenu"]);
  const { notify } = useProductToast();
  const shown = useSyncExternalStore(store.subscribe, store.get, store.get);
  // Each place draws its own: the view a row's, the open page's bar its "…".
  const open = page ? (shown.menu?.rowPage ? shown.menu : null) : (shown.menu?.rowPage ? null : shown.menu);
  const byRow = page ? null : shown.byRow;
  // A wiki's page's "…" is the page menu, the one it has opened whole, in a
  // peek too — the sidebar's and its wiki's view's alike (WikiPageMenu).
  const wikiHost = page && options.snapshot?.wiki && !options.snapshot.template ? wikiPageMenuHost() : null;
  const wikiPage = wikiHost?.pages.find(({ id }) => id === options.snapshot?.row.id);
  const footSession = options.comments?.session ?? options.analytics?.session;
  const workspaceId = options.comments?.workspaceId ?? options.analytics?.workspaceId;
  // Once the pointer or focus reaches the view's rows (warmViewRowMenus) or
  // the open page's "…", or the start has settled, the menu is drawn ahead,
  // hidden (Activity), as the page's "…" is (TopBarPageMenu): its press shows
  // what is there and draws what is the row's, the open page's or the
  // selection's. Each opening is a new menu, the one drawn ahead after the
  // last one closed. Not on a phone, whose menus are sheets.
  const { phone } = useSidebarLayout(true);
  const [warm] = usePageMenuWarm(page ? options.snapshot?.row.id : VIEW_ROW_MENUS);
  const ahead: RowMenuState | null = open || !warm || phone || wikiPage ||
    (page ? options.pageReadOnly ?? options.readOnly : options.readOnly) ?
    null : !page ? { rowId: options.rowId, anchor: AHEAD_AT }
    : options.snapshot && footSession && workspaceId ? { rowId: options.snapshot.row.id, anchor: AHEAD_AT, rowPage: { page: {
      id: options.snapshot.row.id, title: options.rowTitle, workspaceId, session: footSession, dataSourceId: options.snapshot.row.dataSourceId,
    } } } : null;
  const menu = open ?? ahead;
  // A new one after each closing, and in the language the screen moved to while it was put away (aheadMenuKey.ts).
  const round = useAheadMenuKey(Boolean(open));
  const rowSnapshot = rowPageReadOf(options, menu?.rowId);
  // A row's "옮기기" in its view, several rows' by the one it opened on, needs its page's full access (usePageMoveTip).
  const moveByKey = byRow?.kind === "move" ? byRow : null;
  // By its key it waits for that access as a menu does (usePageAccessHold): its window stood 59 ms, then went, for one without it.
  const moveHeld = usePageAccessHold(moveByKey?.rowId);
  const moveTip = usePageMoveTip(moveByKey ? [moveByKey.rowId] : menu && !menu.rowPage ? [menu.rowId] : []);
  const refusedTip = moveByKey ? moveTip : undefined, sayDimmed = useSayDimmed();
  // Refused, it says why and is let go of: the menu opened next asks about its own row.
  useEffect(() => {
    if (!refusedTip) return;
    sayDimmed(refusedTip);
    store.set({ byRow: null });
  }, [refusedTip, sayDimmed, store]);
  // A row's menu is called by the row it was opened on, as its view names it
  // ("새 페이지", a task tracker's "새 작업" when untitled), not by the row open
  // beside the view: every row's read "새 페이지의 데이터베이스 행 작업". The open row's page
  // menu keeps the page's own title.
  const pressedRow = menu && !menu.rows && !menu.rowPage ? options.viewRowPage?.(menu.rowId) : undefined;
  const rowName = useRowDisplayTitle();
  const menuTitle = pressedRow ? rowName(pressedRow) : options.rowTitle;
  // Until the row's page is read (onWarm), its view's row names its last edit.
  const viewRow = !rowSnapshot && menu && !menu.rows ? options.viewRow?.(menu.rowId) : undefined;
  const footRow = rowSnapshot?.row ?? viewRow;
  const rowVia = usePageLastEditVia(footSession, open?.rowId ?? "",
    footRow ? footRow.lastEditedBy || footRow.createdBy || null : null, Boolean(open && footRow));
  const onArchive = options.onArchive;
  // A line that takes the row out of its view — to the trash, archived, moved
  // elsewhere — gives the focus back to nothing: the cell it was opened on
  // goes with the row, and handed back to it the choice would pass to the
  // next row's cell, which the next letter would then write over. So no cell
  // is left chosen and the next letter goes nowhere; "복원하기" brings
  // the row back chosen. The open row page's own "…" keeps its way: its page
  // stays open there.
  const closeTakingRowAway = () => { if (!shown.menu?.rowPage) returnToRef.current = null; close(); };
  const notificationsFor = options.notifications;
  const notifications = useMemo(
    () => (open && notificationsFor ? notificationsFor(open.rowId) : undefined),
    // Each opened row reads its own level once.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [open?.rowId],
  );
  // The lines a row's menu in its view adds, each opening by the row it was opened from.
  const openByRow = (kind: ByRow["kind"], propertyId?: string) => {
    const element = menu?.element, anchor = popoverRectOf(element);
    if (!menu || !element?.isConnected || !anchor) return;
    // Several rows' icon picker and value editor open where their menu
    // opened: the picker centred 4px under that point, the editor at it.
    store.set({ byRow: menu.rows
      ? { kind, rowId: menu.rowId, element, propertyId, rows: menu.rows, at: menu.anchor,
        anchor: { top: menu.anchor.y, bottom: menu.anchor.y, left: menu.anchor.x - SELECTED_ROWS_PICKER_WIDTH / 2,
          right: menu.anchor.x - SELECTED_ROWS_PICKER_WIDTH / 2 } }
      : { kind, rowId: menu.rowId, element, anchor, propertyId } });
  };
  const cells = options.cells;
  // A row's name, as its title cell writes it, from ⌘/'s "이름 바꾸기".
  const titleAt = cells ? cells.properties.findIndex(({ type }) => type === "title") : -1;
  const renameRow = cells && titleAt >= 0 && !options.readOnly ? (rowId: string, title: string, spans: TextSpan[] | undefined, typedOn: TitleValue) => void cells.environment.operations
    .setTextValue(rowId, galleryPresentationProperty(cells.properties[titleAt], titleAt), title, cells.environment.context, spans, typedOn) : undefined;
  // "여기에서 발표" presents the page the view stands in from its block, as the block's own menu does.
  const presentFrom = (element: HTMLElement) => {
    const pageId = element.closest<HTMLElement>("[data-editor-page]")?.dataset.editorPage;
    const blockId = element.closest<HTMLElement>("[data-block-id]")?.dataset.blockId;
    return pageId && canPresentPage(pageId) ? () => requestPresentation({ pageId, blockId }) : undefined;
  };
  // A timeline's bars and rows open.
  const timelineRow = Boolean(menu?.element?.closest("[data-timeline-row-id], [data-timeline-table-row-id]"));
  // One who only reads the rows has the page's lines they may use (useRowContextMenu): "즐겨찾기에 추가", "다음에서
  // 열기" and "링크 복사", and a published page's visitor "다음에서 열기" alone (useViewMountRowMenu); on a row shared
  // with them to edit on its own its editor's too, but "복제", which makes a row in the database they only read, and
  // "옮기기" dimmed, it taking the page's full access.
  const reader = Boolean(options.readOnly && menu && !menu.rowPage && !menu.rows);
  const readerEdits = reader && Boolean(menu && options.viewRow?.(menu.rowId)?.editableForMe);
  const editsRow = !reader || readerEdits;
  const readerMoveTip = useMoveDimmedTip(readerEdits && menu ? menu.rowId : "");
  const selectedRows = menu?.rows;
  const rowLines = selectedRows ? {
    byKey: selectedRows.byKey,
    onEditIcon: options.onPresentation ? () => openByRow("icon") : undefined,
    onViewSettings: selectedRows.byKey ? undefined : options.viewSettings,
    editProperties: cells && selectedRows.onValue && !options.readOnly
      ? { properties: selectionEditableProperties(cells.editable?.(selectedRows.rowIds) ?? cells.properties), onEdit: (propertyId: string) => openByRow("property", propertyId) } : undefined,
  } : menu?.element && !menu.rowPage ? {
    onEditIcon: options.onPresentation && editsRow ? () => openByRow("icon") : undefined,
    editProperties: cells?.row(menu.rowId) && (!options.readOnly || readerEdits)
      ? { properties: cells.editable?.([menu.rowId]) ?? cells.properties, onEdit: (propertyId: string) => openByRow("property", propertyId) } : undefined,
    onViewSettings: menu.pageItem || reader ? undefined : options.viewSettings,
    onComment: options.comments && editsRow && (!timelineRow || menu.pageItem) ? () => openByRow("comment") : undefined,
    openInline: timelineRow || menu.pageItem,
    byKey: menu.pageItem,
    pageItem: menu.pageItem ? {
      onRename: renameRow && cells?.row(menu.rowId) ? () => openByRow("rename") : undefined,
      onSuggest: suggesting.onChange ? () => suggesting.onChange?.(!suggesting.active) : undefined,
      onPresent: presentFrom(menu.element),
    } : undefined,
  } : undefined;
  const closeByRow = () => store.set({ byRow: null });
  const byRowSnapshot = rowPageReadOf(options, byRow?.rowId);
  const presentation = options.onPresentation;
  const changeIcon = (change: PagePresentationChange) => {
    // Several rows take the icon one after another, as each row's page saves it.
    const rowIds = byRow?.rows?.rowIds ?? (byRow ? [byRow.rowId] : []);
    void (async () => { for (const rowId of rowIds) await presentation?.(rowId, change); })();
    closeByRow();
  };
  const cellIndex = byRow?.kind === "property" && cells ? cells.properties.findIndex(({ id }) => id === byRow.propertyId) : -1;
  const cellRow = cellIndex >= 0 && byRow ? cells?.row(byRow.rowId) : undefined;
  const byRowsProperty = byRow?.kind === "property" && byRow.rows?.onValue && byRow.at && cells
    ? cells.properties.find(({ id }) => id === byRow.propertyId) : undefined;
  const renamed = byRow?.kind === "rename" && renameRow ? cells?.row(byRow.rowId) : undefined;
  // "옮기기" by its key: the rows chosen together, or the row, as their menus move them; dimmed there, nothing opens.
  const keyMoved = !moveByKey || !options.onMove || moveHeld || refusedTip ? undefined
    : moveByKey.rows ? databaseViewRowsMoveSubject(moveByKey.rows.rowIds, options.viewRow, options.rowPlace, workspaceId)
      : rowMoved(options, moveByKey.rowId, options.viewRowPage?.(moveByKey.rowId)?.title);
  const byRowSurface = !byRow ? null : moveByKey ? (
    keyMoved ? <DatabaseRowMovePopover subject={{ ...keyMoved, chosen: true }} anchor={{ ...moveByKey.anchor, under: true }} anchorGap={0} onClose={closeByRow} /> : null
  ) : renamed && byRow.kind === "rename" ? (
    // Under the row or card, from its start.
    <PageRenamePopover page={{ ...renamed, icon: renamed.icon ?? "", iconType: renamed.iconType ?? "none" }} title={renamed.title}
      titleSpans={renamed.titleSpans} untitled={untitledPageDisplayTitle(renamed)} at={renamePopoverUnder(byRow.element, underItem(byRow.element))}
      onTitleChange={(title, spans, typedOn) => renameRow?.(byRow.rowId, title, spans, typedOn)} onClose={closeByRow}
      onPresentationChange={presentation ? (change) => void presentation(byRow.rowId, change) : undefined} />
  ) : byRowsProperty && byRow.rows?.onValue && byRow.at && cells && cellRow ? (
    <SelectedRowsPropertyEditor at={byRow.at} environment={cells.environment} page={cellRow} property={byRowsProperty}
      onValue={byRow.rows.onValue} onClose={closeByRow} />
  ) : byRow.kind === "icon" && presentation ? (
    // Several rows' picker is centred under the point by its own left (no `right`).
    <AnchoredIconPicker anchor={byRow.rows ? { top: byRow.anchor.top, bottom: byRow.anchor.bottom, left: byRow.anchor.left } : byRow.anchor}
      marker="row-icon-picker" onClose={closeByRow} picker={{
      // Several rows' picker has no upload tab.
      current: byRow.rows ? undefined : byRowSnapshot?.row,
      uploadTarget: options.comments && !byRow.rows ? { workspaceId: options.comments.workspaceId, pageId: byRow.rowId } : undefined,
      onPick: (emoji) => changeIcon({ icon: emoji, iconType: "emoji" }),
      onPickImage: byRow.rows ? undefined : (url) => changeIcon({ icon: url, iconType: "image" }),
      onPickCustomEmoji: (emoji) => changeIcon({ icon: emoji.id, iconType: "custom_emoji" }),
      onPickBuiltInIcon: (value) => changeIcon({ icon: value, iconType: "icon" }),
      onRemove: byRowSnapshot?.row.icon && !byRow.rows ? () => changeIcon({ icon: "", iconType: "none" }) : undefined,
    }} />
  ) : byRow.kind === "property" && cells && cellRow ? (
    <DatabaseRowPropertyPopover anchor={byRow.anchor} row={cellRow} property={galleryPresentationProperty(cells.properties[cellIndex], cellIndex)}
      environment={cells.environment} onClose={closeByRow} />
  ) : byRow.kind === "comment" && options.comments ? (
    <CommentsPanel key={`row-comment:${byRow.rowId}`} compose anchorElement={byRow.element} rowId={byRow.rowId}
      pageId={byRowSnapshot?.row.containerPageId ?? options.comments.pageId} workspaceId={options.comments.workspaceId}
      session={options.comments.session} canComment={byRowSnapshot?.accessRole !== "view"}
      canEditPage={byRowSnapshot?.accessRole === "edit" || byRowSnapshot?.accessRole === "full_access"}
      onClose={closeByRow} onStatus={(message) => notify(message, "error")} />
  ) : null;
  // Several rows' menu: no favorite, opening or page lines; "모든 링크 복사",
  // duplicating, moving and trashing all of them; its foot counts their
  // titles' words and letters.
  const rows = menu?.rows;
  const rowsCounts = rows ? rowMenuDocumentStats([...rows.titles], 0) : null;
  const { onMove } = options;
  // Several go through the pages' move as one row does, by the rows as their view holds them.
  const rowsMoved = rows && onMove ? databaseViewRowsMoveSubject(rows.rowIds, options.viewRow, options.rowPlace, workspaceId) : undefined;
  const copyRowsLinks = options.onCopyLinks;
  // Rows that are no pages are neither copied, moved nor trashed, nor an app's target (databasePagelessRows.ts).
  const pages = Boolean(options.onTrash);
  const drawn = menu && rows && rowsCounts ? (
    <HeldRowMenu key={round} shown={Boolean(open)}
      anchor={menu.anchor}
      busy={options.busy}
      favorite={false}
      moveTargets={options.moveTargets}
      searchMoveTargets={options.searchMoveTargets}
      readOnly={options.readOnly}
      rowTitle={listed(rows.titles)}
      copyLinkLabel={t("rowMenu:actions.copyAllLinks")}
      onClose={close}
      onCopyLink={copyRowsLinks ? async () => { close(); await copyRowsLinks(rows.rowIds); } : undefined}
      onDuplicate={pages && rows.onDuplicate ? async () => { rows.onDuplicate?.(); close(); } : undefined}
      onMove={rowsMoved ? async () => close() : undefined}
      moveSubject={rowsMoved}
      onMoveLeaves={() => { returnToRef.current = null; }}
      moveTip={moveTip}
      onTrash={pages && rows.onTrash ? async () => { rows.onTrash?.(); close(); } : undefined}
      lines={rowLines}
      foot={rows.byKey ? undefined : { at: "", counts: wordAndCharacterCounts(rowsCounts.words, rowsCounts.characters, t) }}
    />
  ) : menu ? (
    <HeldRowMenu key={round} shown={Boolean(open)}
      anchor={menu.anchor}
      archived={Boolean(rowSnapshot?.row.archivedAt)}
      busy={options.busy}
      favorite={rowSnapshot?.row.favorite ?? false}
      moveTargets={options.moveTargets}
      searchMoveTargets={options.searchMoveTargets}
      notifications={notifications}
      readOnly={menu.rowPage ? options.pageReadOnly ?? options.readOnly : options.readOnly && !reader}
      rowTitle={menuTitle}
      suggesting={menu.rowPage?.suggesting}
      lock={liveLock(menu.rowPage?.lock, rowSnapshot)}
      pageStyle={menu.rowPage?.style}
      onHistory={menu.rowPage?.onHistory}
      onExport={menu.rowPage?.onExport}
      onImport={menu.rowPage?.onImport}
      onCustomizeLayout={menu.rowPage?.onCustomizeLayout}
      page={menu.rowPage?.page}
      variant="database-row"
      onArchive={onArchive && !reader
        ? async (archived) => { if (archived) closeTakingRowAway(); else close(); await onArchive(menu.rowId, archived); }
        : undefined}
      // For one who may open them (opensPageUpdates), a peek's page opens whole for its updates, docked beside it
      // (usePageSidePanel); elsewhere they open here.
      onAnalytics={onAnalytics && roleOpensPageUpdates(rowSnapshot?.accessRole, phone) ? () => {
        const whole = menu.rowPage?.openWhole;
        if (whole) { close(); openWholeWithUpdates(menu.rowId, whole); } else { onAnalytics(menu.rowId); close(); }
      } : undefined}
      onClose={close}
      onCopyLink={options.onCopyLink ? async () => { close(); await options.onCopyLink?.(menu.rowId); } : undefined}
      onDuplicate={options.onDuplicate && !reader ? async () => {
        // The view's duplicate chooses the copy; the cell or item the menu came from isn't focused again.
        if (menu.duplicate) { returnToRef.current = null; close(); menu.duplicate(); return; }
        close(); await options.onDuplicate?.(menu.rowId, Boolean(menu.rowPage));
      } : undefined}
      onFavorite={options.onFavorite ? (favorite) => options.onFavorite!(menu.rowId, favorite) : undefined}
      onMove={onMove && editsRow ? async (target) => { closeTakingRowAway(); await onMove(menu.rowId, target); } : undefined}
      onMoveLeaves={menu.rowPage ? undefined : () => { returnToRef.current = null; }}
      moveTip={readerEdits && rowSnapshot?.accessRole !== "full_access" ? readerMoveTip : moveTip}
      moveSubject={chosenAsMoved(rowMoved(options, menu.rowId, pressedRow?.title), !menu.rowPage && rowMenuChoosesRow())}
      onOpenMode={(mode) => { close(); options.onOpenMode(menu.rowId, mode); }}
      onTrash={options.onTrash && editsRow ? async () => { closeTakingRowAway(); await options.onTrash?.(menu.rowId); } : undefined}
      appTargetId={pages && !reader ? menu.rowId : undefined}
      lines={rowLines}
      foot={!editsRow ? undefined : !rowSnapshot ? options.foot?.(menu.rowId) ?? (viewRow ? { ...viewRowMenuFoot(viewRow, menu.pageItem || menu.rowPage ? null
        : (words, chars) => wordAndCharacterCounts(words, chars, t), footSession?.user.id ?? ""), via: rowVia } : undefined) : menu.pageItem
        // ⌘/'s names when and by whom it was last edited, with no counts.
        ? { ...rowMenuFoot(rowSnapshot, () => "", footSession?.user.id ?? ""), counts: undefined, via: rowVia } : menu.rowPage ? { ...rowPageMenuFoot(rowSnapshot, (count) => t("rowMenu:meta.wordCount", { count }),
          footSession?.user.id ?? ""), via: rowVia }
        : { ...rowMenuFoot(rowSnapshot, (words, chars) => wordAndCharacterCounts(words, chars, t), footSession?.user.id ?? ""), via: rowVia }}
    />
  ) : null;
  const menuSurface = drawn ? <Activity mode={open ? "visible" : "hidden"}>{drawn}</Activity> : null;
  if (page && wikiHost && wikiPage) {
    const whole = open?.rowPage?.openWhole;
    return open ? (
      <WikiPageMenu page={wikiPage} pages={wikiHost.pages} session={wikiHost.session} favorite={wikiHost.favorite(wikiPage.id)}
        menu={wikiHost.actions(wikiPage)} anchor={open.anchor} canEdit={!(options.pageReadOnly ?? options.readOnly)}
        suggesting={open.rowPage?.suggesting} style={open.rowPage?.style} onClose={close}
        // Its updates open with the page whole, docked beside it, as a peek's do (usePageSidePanel).
        onOpenUpdatesPanel={whole ? () => openWholeWithUpdates(open.rowId, whole) : onAnalytics && (() => onAnalytics(open.rowId))} />
    ) : null;
  }
  if (page) return menuSurface;
  return <>{menuSurface}<PostMenuHalo element={open?.element} open={Boolean(open)} />{byRowSurface}</>;
}

/**
 * The updates and analytics of a row's page, which give way to a row's own menu. What holds the view draws them, not the
 * view with its rows' menu: a chart or a form draws no rows, and a row's page opens over it all the same.
 */
export function RowUpdatesPanel({ store, children }: { store: RowMenuStore; children: ReactNode }) {
  const { menu } = useSyncExternalStore(store.subscribe, store.get, store.get);
  return menu && !menu.rowPage ? null : children;
}

/**
 * The feed post a menu was opened on wears a chosen card's halo, and keeps it as the menu closes, until a press elsewhere or
 * Escape lets it go as a view's chosen card's does (cardSelection.tsx); none on a phone, as rowMenuChoosesRow.
 */
function PostMenuHalo({ element, open }: { element: HTMLElement | null | undefined; open: boolean }) {
  const [post, setPost] = useState<Element | null>(null);
  const opened = open ? rowMenuChoosesRow() ? element?.closest("[data-feed-post]") ?? null : null : post;
  if (opened !== post) setPost(opened);
  useEffect(() => {
    if (!post || open) return undefined;
    const press = (event: PointerEvent) => { if (!(event.target instanceof Element && keepsViewChoice(event.target))) setPost(null); };
    const key = (event: KeyboardEvent) => { if (event.key === "Escape" && !escapeForWindowOver(post, event)) setPost(null); };
    document.addEventListener("pointerdown", press, true);
    document.addEventListener("keydown", key, true);
    return () => {
      document.removeEventListener("pointerdown", press, true);
      document.removeEventListener("keydown", key, true);
    };
  }, [post, open]);
  return post ? createPortal(<span className={haloStyles.chosen} style={{ inset: 2, borderRadius: 12 }} data-feed-post-menu-halo aria-hidden="true" />, post) : null;
}

/** A row's page to move. Read or not, "옮기기" opens the pages' move: until the row's page is read, with the row as its view holds it. */
function rowMoved(options: RowContextMenuOptions, rowId: string, title = options.rowTitle) {
  const read = rowPageReadOf(options, rowId), row = options.viewRow?.(rowId);
  return read ? databaseRowMoveSubject(read, title) : row && databaseViewRowMoveSubject(row, options.rowPlace?.(row));
}

/** A row's page to move from its own menu, its row chosen in the view as the menu opened. */
const chosenAsMoved = (subject: DatabaseRowMoveSubject | undefined, chosen: boolean) => subject && { ...subject, chosen };

/** A row's page as last read, for its menu, its comment or its updates: its own read, else the open row's if it is that row. */
export function rowPageReadOf(options: Pick<RowContextMenuOptions, "snapshot" | "snapshotOf">, rowId: string | undefined): DatabaseRowPageSnapshot | null {
  if (!rowId) return null;
  return options.snapshotOf?.(rowId) ?? (options.snapshot?.row.id === rowId ? options.snapshot : null);
}
