"use client";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { pagesByIdOf } from "@/lib/pageIndex";

import type { ProductStatusSink } from "@/lib/productStatus";
import {
  type MouseEvent as ReactMouseEvent,
  useCallback,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useTranslation } from "react-i18next";
import { deletedDatabaseGoneWords, isLegalHoldPermanentDeleteError, restoredBeforeDeletedForever } from "@/lib/nativeTrashLifecycle";
import { sayPageChangeFailure } from "@/lib/pageChangeFailureWords";
import { useDeletionUnderWay } from "@/lib/deletionUnderWay";
import { pagePermanentDeleteErrorCodes } from "@/pagePermanentDeleteWire.generated";
import { openPageInNewTab } from "@/lib/databasePageLink";
import { inlineDatabaseFullPageHref } from "@/lib/inlineDatabaseFullPage";
import { pushRoute } from "@/lib/router";
import { pagePath, pagePlace, placeText, placeUnder, type Place } from "@/lib/pagePath";
import { knownPathAboveId, knownPathPage, pathParent } from "@/lib/pagePathPieces";
import { usePagePathsAbove } from "@/lib/usePagePathsAbove";
import { pageNamesNow } from "@/lib/pageNames";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { placeAround, popoverPlacementStyle, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import type { Page, Session, Workspace } from "@/types";
import { DatabaseCylinderIcon, RestoreIcon, TableIcon, Trash } from "@/icons/leafen";
import { SearchClearButton } from "./PageActionSearch";
import { deleteDeletedDatabase, deletedDatabaseName, restoreDeletedDatabase, useDeletedDatabases } from "@/lib/deletedDatabases";
import type { DeletedDatabase, DeletedDatabaseRestored } from "@/databaseDataSourceWire.generated";
import { PageIconGlyph } from "@/components/page/PageIcon";
import { confirmAction } from "./ConfirmActionDialog";
import { HoverTip } from "./IconTipButton";
import { GuideHelpButton } from "./GuideHelp";
import { PlaceLine } from "./PlaceLine";
import { TrashFilterBar } from "./TrashFilters";
import { TrashPhoneSheet, type TrashEntry } from "./TrashPhoneSheet";
import { TrashNoMatches } from "./TrashNoMatches";
import { TouchSheetLayout, useSidebarLayout } from "@/components/shell/AppShell";
import { initialTrashFilters, privatePageOwner, searchTrash, trashedPageLine, trashFilterMatches, trashLineMoment, trashSearchHits, type TrashFilterState } from "./trashFilterModel";
import trashStyles from "./TrashView.module.css";
import { untitledPageDisplayTitle } from "../lib/pageTitle";
import { unansweredReadText } from "@/lib/unansweredRead";
import { heldDatabaseKey, useTrashLegalHolds } from "@/lib/trashLegalHolds";
import { errorField } from "@/lib/errorField";
import { restoreClosedFor, restoreClosedWords } from "@/lib/pageTrash";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { ownWords } from "@/lib/textDirection";

function pageTitle(page: Page) {
  return pageNamesNow.title(page);
}

/** A database's line, named as its database is everywhere (its own name,
 * else its sources' — "A 및 B"); a source kept in its database by its own. */
function databaseLineTitle(item: DeletedDatabase) {
  return item.inPlace ? titleWithClosedMentions(item.title) || untitledPageDisplayTitle("database") : deletedDatabaseName(item.title, item.sourceTitles);
}

/** The sidebar's "더 보기" the trash opens from, when the sidebar shows it
 * (a closed one stays in the page, slid away and inert). */
function sidebarMoreButton() {
  const button = document.querySelector<HTMLElement>("[data-sidebar-more]");
  return button && !button.closest("[inert]") && button.getClientRects().length ? button : null;
}

/**
 * The trash: a window over the sidebar's
 * foot with a search, the last editor (the reader at first), where to look
 * and teamspace filters, a row per deleted page with its place and buttons
 * to restore it or delete it forever, and at its foot how long pages stay,
 * with a "?" at its end to the guide's chapter on the trash.
 * A deleted inline database is there too: restoring it puts
 * its block back at the end of its page, where it opens alone as a page.
 */
export function TrashView({
  initialQuery = "",
  onClose,
  onDeletePage,
  onOpenPage,
  onRestorePage,
  onStatus,
  pages,
  session,
  workspace,
  locationOf,
  restoresToPrivatePages,
  onDatabaseRestored,
}: {
  /** What it opens searching for, as from search's "삭제된 페이지 검색". */
  initialQuery?: string;
  onClose(): void;
  onDeletePage(page: Page): Promise<void>;
  onOpenPage(page: Page): void;
  onRestorePage(page: Page): Promise<void>;
  onStatus: ProductStatusSink;
  pages: Page[];
  session: Session;
  workspace: Workspace;
  /** Where a page sits where its parents don't say it, as a database page in an inline database. */
  locationOf?(page: Page, pagesById: Record<string, Page>): Place | undefined;
  /** A page whose restore takes it to the reader's private pages, its parent
   *  being deleted: a page of a data source in the trash. */
  restoresToPrivatePages?(page: Page): boolean;
  /** Opens a database the trash brought back, `restored` naming where it is now. */
  onDatabaseRestored?(restored: DeletedDatabaseRestored, item: DeletedDatabase): Promise<void>;
}) {
  const { t } = useTranslation(["trashView", "common"]);
  // A phone's trash is a sheet over the whole screen;
  // a wider touch screen's the sheet in its middle.
  const { phone: phoneScreen, touch } = useSidebarLayout(true);
  const phone = phoneScreen || touch;
  const workspaceId = workspace.id;
  const pagesById = pagesByIdOf(pages);
  const trashed = useMemo(
    () => pages
      .filter((page) => (
        page.workspaceId === workspaceId
        && page.inTrash
        // A full-page database's page left as a signpost stays out of the list,
        // and so does a page holding nothing, which shows in the trash at its address alone.
        && !page.movedDatabase
        && !page.holdsNothing
      ))
      .sort((a, b) => trashLineMoment(b.trashedAt) - trashLineMoment(a.trashedAt) || a.id.localeCompare(b.id)),
    [pages, workspaceId],
  );
  const [query, setQuery] = useState(initialQuery);
  const [filters, setFilters] = useState<TrashFilterState>(
    () => initialTrashFilters({ userId: session.user.id, label: t("trashView:filters.me") }),
  );
  const deletedDatabases = useDeletedDatabases(session, workspaceId);
  // A page a legal hold keeps says so on its delete before the press.
  // The hold first: it keeps the page from everyone, its owners too (a compliance admin is told of it).
  const held = useTrashLegalHolds(session, workspaceId, true);
  // One the server keeps from the reader says it takes more (deleteClosed).
  const refusedWhy = (key: string, database = false, closed?: Page["deleteClosed"]) => held.has(key)
    ? t(database ? "trashView:confirm.legalHoldErrorDatabase" : "trashView:confirm.legalHoldError")
    : closed ? t("trashView:deleteForeverNotAllowed") : undefined;
  const [actionBusy, setActionBusy] = useState(false);
  const underWay = useDeletionUnderWay();
  const popoverRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  // The trash is a layer over the page; its delete confirmation, the app's
  // own over it, takes Escape first.
  const { zIndex: popoverLayer } = useOverlayLayer(!phone, { kind: "panel", ref: popoverRef, onEscape: onClose });
  // It stands over the sidebar's "더 보기": its left
  // edge at the button's, its foot 6px over it, kept 12px inside the window.
  // With no button on screen (a closed sidebar, a phone) it keeps its place.
  const [moreButton] = useState(() => (phone ? null : sidebarMoreButton()));
  const placement = usePopoverPlacement(popoverRef, moreButton
    ? (size, viewport) => placeAround(popoverRectOf(moreButton)!, size, viewport, { prefer: "above", gap: 6 })
    : null, [moreButton], undefined, false);
  const listRef = useRef<HTMLDivElement>(null);

  // The search takes the keys as soon as the trash opens.
  useLayoutEffect(() => {
    searchRef.current?.focus();
  }, []);

  // A line is found by the words it shows: its name, an untitled one's too, and where it was.
  const pageText = useCallback((page: Page) => `${pageTitle(page)} ${pagePath(page, pagesById)}`, [pagesById]);
  // A database sits where the page holding it is, named down to that page; a
  // full-page database's page where that page sits. A data source kept in its database sits
  // through that database.
  // One a database's page holds — a row's body, a template's — sits below
  // that page, which the page list doesn't hold: the path the server reads
  // above it, then its name.
  const pathsRead = usePagePathsAbove(useMemo(() => deletedDatabases.items
    .filter((item) => item.holderRow && !pagesById[item.pageId]).map((item) => ({ id: item.pageId, workspaceId })),
  [deletedDatabases.items, pagesById, workspaceId]));
  const databasePlace = useCallback((item: DeletedDatabase) => {
    const holder = pagesById[item.pageId];
    if (!holder && item.holderRow) {
      return placeUnder(knownPathAboveId(item.pageId) ?? "", pagesById, titleWithClosedMentions(item.holderTitle ?? "") || untitledPageDisplayTitle("page"));
    }
    if (!holder) return undefined;
    if (item.inPlace) {
      if (holder.kind === "database") return placeUnder(holder.id, pagesById);
      return placeUnder(holder.id, pagesById, deletedDatabaseName(item.databaseTitle, item.sourceTitles));
    }
    return holder.kind === "database" ? pagePlace(holder, pagesById) : placeUnder(holder.id, pagesById);
  }, [pagesById, pathsRead]);
  // A database sits in its page to the filters as its line's place says; a full-page database's is where that page sits.
  const databaseFilterLine = useCallback((item: DeletedDatabase) => {
    const holder = pagesById[item.pageId];
    return { editor: item.deletedBy, owner: privatePageOwner(holder), teamspaceId: item.teamspaceId,
      parentId: holder?.kind === "database" && !item.inPlace ? holder.parentId : item.pageId };
  }, [pagesById]);
  // What a database's row holds sits below that row's page, which the page list doesn't hold, nor the database over the row.
  const above = useCallback((pageId: string) => pathParent(pagesById[pageId] ?? knownPathPage(pageId) ?? { id: pageId, parentId: "" }, (id) => pagesById[id])?.id, [pagesById, pathsRead]);
  const databaseText = useCallback((item: DeletedDatabase) =>
    `${databaseLineTitle(item)} ${placeText(databasePlace(item) ?? [])}`, [databasePlace]);
  // A line being restored leaves the list at the press (below).
  const [leaving, setLeaving] = useState<ReadonlySet<string>>(() => new Set());
  const filtered = useMemo(() => searchTrash(trashed.filter((page) => !leaving.has(page.id) && trashFilterMatches(trashedPageLine(page), filters, above)),
    query, pageText), [above, filters, leaving, pageText, query, trashed]);
  const databases = useMemo(() => searchTrash(deletedDatabases.items.filter((item) => trashFilterMatches(databaseFilterLine(item), filters, above)), query, databaseText),
    [above, databaseFilterLine, databaseText, deletedDatabases.items, filters, query]);
  // Pages and databases rank together, the lines holding more of the words
  // first, then the latest sent there, a data source listed
  // between the pages that went there before and after it —
  // what went there with what holds it at its own last edit ("L inline"
  // below the rows added to it after); of those at one
  // moment, a page before what went with it databases and rows in it.
  const hits = new Map<string, number>([...filtered.map((page) => [page.id, trashSearchHits(query, pageText(page))] as const),
    ...databases.map((item) => [`database:${item.blockId}`, trashSearchHits(query, databaseText(item))] as const)]);
  const sentAt = new Map<string, number>([...filtered.map((page) => [page.id, trashLineMoment(page.trashedAt)] as const),
    ...databases.map((item) => [`database:${item.blockId}`, item.editedAt || item.deletedAt] as const)]);
  const depthOf = (pageId: string) => {
    let depth = 0;
    const seen = new Set<string>();
    for (let id = pagesById[pageId]?.parentId; id && !seen.has(id); id = pagesById[id]?.parentId) {
      seen.add(id);
      depth += 1;
    }
    return depth;
  };
  const depth = new Map<string, number>([...filtered.map((page) => [page.id, depthOf(page.id)] as const),
    ...databases.map((item) => [`database:${item.blockId}`, depthOf(item.pageId) + 1] as const)]);

  async function restoreDatabase(item: DeletedDatabase) {
    if (actionBusy) return;
    // A database in a page in the trash comes back as a full-page database in
    // private pages.
    if (item.inTrashedPage && !(await confirmAction({
      message: t("trashView:confirm.restoreToPrivate"), detail: t("trashView:confirm.restoreToPrivateDetail"),
      confirmLabel: t("trashView:actions.restore"), accent: true,
    }))) return;
    // The trash closes at the press, as a page's restore closes it; the
    // database opens once the server has it back, or a notice says it couldn't.
    onClose();
    try {
      await onDatabaseRestored?.(await restoreDeletedDatabase(session, workspaceId, item.blockId), item);
    } catch (error) {
      // Deleted for good elsewhere since the trash read it, said so; the trash reads its lines again.
      const gone = deletedDatabaseGoneWords(error);
      if (gone) deletedDatabases.reload();
      onStatus(heldRefusalReason(error) || (gone ? t(gone) : t("trashView:toast.couldntRestore")), "error");
    }
  }

  // A page asks before it goes for good in its
  // confirmation card, the red-outlined
  // "영구 삭제하기" taking focus above "취소". The focus goes back on the list once it is
  // gone.
  async function deleteForever(run: () => Promise<void>) {
    if (actionBusy) return;
    const confirmed = await confirmAction({
      message: t("trashView:confirm.deletePage"), detail: t("trashView:confirm.deletePageDetail"), confirmLabel: t("trashView:rowBanner.deleteForever"), danger: true,
    });
    if (!confirmed) return;
    setActionBusy(true);
    try {
      // One whose answer the connection lost is asked again once the server
      // answers (sendUntilAnswered), saying meanwhile it is under way.
      await underWay(run);
      onStatus(t("trashView:toast.deletedForever"), "default");
      window.requestAnimationFrame(() => listRef.current?.focus());
    } catch (error) {
      // The trash closed meanwhile: what the server did shows as it opens again.
      if (error instanceof DOMException && error.name === "AbortError") return;
      // One restored elsewhere since the trash was read says so; the trash reads its lines again (AuthenticatedTrashView).
      // A database restored elsewhere since says so, as a page does; one deleted for good meanwhile says that (nativeTrashLifecycle.ts).
      onStatus(t(isLegalHoldPermanentDeleteError(error) ? "trashView:confirm.legalHoldError"
        : restoredBeforeDeletedForever(error) ? "trashView:toast.restoredMeanwhile" : deletedDatabaseGoneWords(error)
          || (errorField(error, "code") === pagePermanentDeleteErrorCodes.conflict ? "trashView:toast.deletingAlready" : "trashView:toast.couldntDelete")), "error");
    } finally {
      setActionBusy(false);
    }
  }

  async function restoreFromTrash(page: Page) {
    if (actionBusy) return;
    // A page asks first when it comes back to private pages: "복원" in blue
    // above "취소".
    if (restoresToPrivatePages?.(page) && !(await confirmAction({
      message: t("trashView:confirm.restoreToPrivate"), detail: t("trashView:confirm.restoreToPrivateDetail"),
      confirmLabel: t("trashView:actions.restore"), accent: true,
    }))) return;
    setActionBusy(true);
    // Its line leaves the list at the press; the trash closes and what came
    // back opens once it can (a page at once, a database's row once the
    // server has it back).
    // A refusal puts the line back.
    setLeaving((ids) => new Set(ids).add(page.id));
    try {
      await onRestorePage(page);
      // The trash closes and what came back opens, without a notice
      onOpenPage(page);
      onClose();
    } catch (error) {
      setLeaving((ids) => {
        const next = new Set(ids);
        next.delete(page.id);
        return next;
      });
      // Why, unless said already: changed or gone elsewhere since the trash was read, which it reads again.
      sayPageChangeFailure(onStatus, error, t("trashView:toast.couldntRestore"));
    } finally {
      setActionBusy(false);
    }
  }

  function openTrashedPage(page: Page, event: ReactMouseEvent<HTMLElement>) {
    if (event.metaKey || event.ctrlKey) {
      openPageInNewTab(page, session.user.id);
      return;
    }
    onOpenPage(page);
    onClose();
  }

  // A database's line opens it alone, under the trash's banner: at its own
  // address in its page (lib/trashedDatabaseAlone.ts). A source kept in its
  // database, and one in a database page's body, have no line to open.
  function openTrashedDatabase(item: DeletedDatabase, newTab: boolean) {
    const href = inlineDatabaseFullPageHref(item.pageId, item.blockId);
    if (newTab) {
      window.open(href, "_blank", "noopener,noreferrer");
      return;
    }
    pushRoute(href);
    onClose();
  }

  // A line per trashed page and deleted database, the lines holding more of
  // the searched words first.
  const entries: TrashEntry[] = [
    ...filtered.map((page): TrashEntry => {
      const deleteRefused = refusedWhy(page.id, false, page.deleteClosed), restoreClosed = restoreClosedFor(page, null);
      return {
        key: page.id, title: pageTitle(page), page, place: locationOf?.(page, pagesById) ?? pagePlace(page, pagesById),
        restore: () => void restoreFromTrash(page),
        restoreRefused: restoreClosed && t(restoreClosedWords(restoreClosed)),
        deleteForever: deleteRefused ? undefined : () => void deleteForever(() => onDeletePage(page)),
        deleteRefused,
      };
    }),
    ...databases.map((item): TrashEntry => {
      const deleteRefused = refusedWhy(heldDatabaseKey(item.blockId), true, item.deleteClosed);
      return {
        key: `database:${item.blockId}`, title: databaseLineTitle(item), databaseId: item.blockId,
        source: item.inPlace, place: databasePlace(item),
        restore: () => void restoreDatabase(item),
        open: item.inPlace || item.holderRow ? undefined : (newTab) => openTrashedDatabase(item, newTab),
        // A database a legal hold keeps, by its page, says so as a page does.
        // Refused or not, the lines are read again: one restored or deleted for good elsewhere since leaves.
        deleteForever: deleteRefused ? undefined : () => void deleteForever(async () => {
          await deleteDeletedDatabase(session, workspaceId, item.blockId).finally(deletedDatabases.reload);
        }),
        deleteRefused,
      };
    }),
  ].sort((a, b) => (hits.get(b.key) ?? 0) - (hits.get(a.key) ?? 0) || (sentAt.get(b.key) ?? 0) - (sentAt.get(a.key) ?? 0)
    || (depth.get(a.key) ?? 0) - (depth.get(b.key) ?? 0));
  const emptyTrash = trashed.length === 0 && deletedDatabases.items.length === 0;

  if (phone) {
    return (
      <TouchSheetLayout>
        <TrashPhoneSheet query={query} onQuery={setQuery} filters={filters} onFilters={setFilters} entries={entries}
          unanswered={emptyTrash && deletedDatabases.unanswered} wide={!phoneScreen}
          busy={actionBusy} listRef={listRef} pages={pages} session={session} workspace={workspace} onClose={onClose}
          onOpen={(page) => { onOpenPage(page); onClose(); }} />
      </TouchSheetLayout>
    );
  }

  return (
    <>
      <Backdrop under="menu" className={trashStyles.popoverBackdrop}
        style={popoverLayer === undefined ? undefined : { zIndex: popoverLayer - 1 }}
        onClick={onClose} />
      <div ref={popoverRef} className={trashStyles.popover} role="dialog" aria-label={t("trashView:trash")}
        data-trash-popover data-anchored={moreButton ? "true" : undefined}
        style={{ ...(moreButton ? popoverPlacementStyle(placement) : {}), zIndex: popoverLayer }}>
        <div className={trashStyles.search}>
          <input
            ref={searchRef}
            value={query}
            aria-label={t("trashView:searchTrash")}
            placeholder={t("trashView:searchTrash")}
            onChange={(e) => setQuery(e.target.value)}
          />
          {/* Words in it bring the shared "입력 값 지우기": it empties the search, the keys staying in it. */}
          <SearchClearButton value={query} inputRef={searchRef} onClear={() => setQuery("")} />
        </div>
        <TrashFilterBar filters={filters} onChange={setFilters} pages={pages} session={session} workspace={workspace} />
        <div
          ref={listRef}
          className={trashStyles.list}
          role="list"
          tabIndex={-1}
          aria-label={t("trashView:deletedPages")}
        >
          {emptyTrash && deletedDatabases.unanswered ? (
            // Its databases the server wasn't there to list: not an empty trash.
            <div className={trashStyles.empty} role="status" data-read-unanswered>
              <Trash size="wide" />
              <p>{unansweredReadText()}</p>
            </div>
          ) : entries.length === 0 ? (
            // An empty trash says so as a list its filters leave empty: the
            // window opens filtered to the pages its reader last edited.
            <TrashNoMatches searched={Boolean(query.trim())} />
          ) : entries.map((entry) => {
            // A data source kept in its database shows a data source's icon;
            // a page its own icon at the page size, 18 in the row's 20px box, as the sidebar's.
            const glyph = entry.page ? <PageIconGlyph emojiBox={20} page={entry.page} size={18} />
              : entry.source ? <DatabaseCylinderIcon size="regular" aria-hidden="true" /> : <TableIcon size="regular" aria-hidden="true" />;
            const text = (
              <>
                <span className={trashStyles.icon}>{glyph}</span>
                <span className={trashStyles.pageText}>
                  <span className={trashStyles.title} {...ownWords()}>{entry.title}</span>
                  {entry.place?.length ? <PlaceLine place={entry.place} className={trashStyles.meta} /> : null}
                </span>
              </>
            );
            const page = entry.page;
            return (
              <div key={entry.key} className={trashStyles.row} role="listitem" data-trash-database={entry.databaseId}
                data-trash-placed={entry.place?.length ? "" : undefined}>
                {page ? (
                  <button
                    type="button"
                    className={trashStyles.page}
                    aria-label={t("trashView:aria.openFromTrash", { title: entry.title })}
                    onClick={(e) => openTrashedPage(page, e)}
                    onAuxClick={(e) => {
                      if (e.button === 1) {
                        e.preventDefault();
                        openPageInNewTab(page, session.user.id);
                      }
                    }}
                  >
                    {text}
                  </button>
                ) : entry.open ? (
                  <button type="button" className={trashStyles.page} aria-label={t("trashView:aria.openFromTrash", { title: entry.title })}
                    onClick={(e) => entry.open?.(e.metaKey || e.ctrlKey)}
                    onAuxClick={(e) => { if (e.button === 1) { e.preventDefault(); entry.open?.(true); } }}>
                    {text}
                  </button>
                ) : <span className={trashStyles.page}>{text}</span>}
                <span className={trashStyles.actions}>
                  {entry.restoreRefused ? (
                    // It goes back to the top of a teamspace its reader may
                    // not put a page at: dim, saying why, as its band.
                    <HoverTip label={entry.restoreRefused} className={trashStyles.refused} wide>
                      <button type="button" className={trashStyles.restore} aria-disabled="true"
                        aria-label={t("trashView:aria.restorePage", { title: entry.title })}
                        aria-description={entry.restoreRefused} data-trash-restore>
                        <RestoreIcon size="small" aria-hidden="true" />
                      </button>
                    </HoverTip>
                  ) : (
                    <button
                      type="button"
                      className={trashStyles.restore}
                      disabled={actionBusy}
                      aria-label={t("trashView:aria.restorePage", { title: entry.title })}
                      title={t("trashView:actions.restore")}
                      data-trash-restore
                      onClick={entry.restore}
                    >
                      <RestoreIcon size="small" aria-hidden="true" />
                    </button>
                  )}
                  {entry.deleteForever ? (
                    <button
                      type="button"
                      className={trashStyles.delete}
                      disabled={actionBusy}
                      aria-label={t("trashView:aria.deletePageForever", { title: entry.title })}
                      title={t("trashView:actions.deleteForever")}
                      data-trash-delete
                      onClick={entry.deleteForever}
                    >
                      <Trash size="small" aria-hidden="true" />
                    </button>
                  ) : entry.deleteRefused ? (
                    // Dim to all but the workspace's owner and one's own
                    // private pages, and on what a legal hold keeps, saying
                    // why, as the trashed page's band.
                    <HoverTip label={entry.deleteRefused} className={trashStyles.refused} wide>
                      <button type="button" className={trashStyles.delete} aria-disabled="true"
                        aria-label={t("trashView:aria.deletePageForever", { title: entry.title })}
                        aria-description={entry.deleteRefused} data-trash-delete>
                        <Trash size="small" aria-hidden="true" />
                      </button>
                    </HoverTip>
                  ) : null}
                </span>
              </div>
            );
          })}
        </div>
        {/* Pages go for good 30 days after they went into the trash, but for what a legal hold keeps. */}
        <div className={trashStyles.retention} data-trash-retention>
          <span><span>{t(held.size > 0 ? "trashView:retentionWithHeld" : "trashView:retention")}</span>
            <GuideHelpButton place="trash" words="help" /></span>
        </div>
      </div>
    </>
  );
}
