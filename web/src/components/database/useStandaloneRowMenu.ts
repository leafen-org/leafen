import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { serverUrl } from "@/lib/serverOrigin";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import { createDatabaseRowPageService } from "@/lib/databaseRowPageService";
import { moveRowPageAsking } from "./rowPagesMove";
import { createPageAnalyticsPanelService } from "@/lib/pageAnalyticsPanelService";
import { chosenViewHref } from "@/lib/databaseViewChoice";
import { pageHref } from "@/lib/navigation";
import { openInPlaceOf } from "@/lib/pagePeek";
import { archivesPages, useWorkspaceGuest } from "@/lib/pageReaderChrome";
import { libraryHref, pushRoute } from "@/lib/router";
import { newId } from "@/lib/ids";
import { restoreDatabaseRowPage } from "@/databaseRowPageApi";
import { confirmAction } from "../ConfirmActionDialog";
import { copyText } from "@/lib/copyText";
import { isLegalHoldPermanentDeleteError, restoredBeforeDeletedForever } from "@/lib/nativeTrashLifecycle";
import { useDeletionUnderWay } from "@/lib/deletionUnderWay";
import { useProductToast } from "@/lib/productToast";
import { createRelationDatabaseSearch } from "@/lib/relationDatabaseSearch";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { holdRowsGone, holdRowsShown, rowsDrawn, rowsHolderPage, withRowsArchived, withRowsAsDrawn, writeRowPage } from "@/lib/rowsShownAtPress";
import { searchWorkspacePages } from "@/lib/workspacePageSearch";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import type { DatabaseRowMoveTarget, DatabaseRowNotifications } from "./DatabaseRowMenu";
import { collectContentGraphStructure } from "@/lib/authenticatedContentGraph";
import { pageGoneAnswer } from "@/lib/pageGoneNotice";
import { readUntilServerAnswers } from "@/lib/serverReach";
import { heldRowPathDatabase, holdRowPathDatabase, keptRowPathDatabase, notePageHoldingRows, pageHoldingRowsClosed, rowPathDatabaseListed } from "@/lib/rowPathDatabaseHere";
import { dataSourceDisplayTitle } from "@/components/editor/databaseTitles";
import { noteChangeStep, takeNoticedBack } from "@/components/editor/pageChangeSteps";
import { trashRowPageAsStep } from "./rowPageSteps";
import type { RowPathDatabase } from "./RowPagePath";
import { useProductPages } from "@/components/product/productPagesContext";
import { useRowContextMenu } from "./useRowContextMenu";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import { askRowsTrash } from "./rowTrashAsk";
import { createRowTrashAlong } from "./rowTrashAlong";

/**
 * The inline database a page opened at its own address is in, as a piece of
 * its path. A full-page database is its page's own, and its page is that
 * piece: its rows' path names it once.
 */
export function useRowPathDatabase(session: Session, pageId: string, dataSourceId: string, fallbackTitle: string) {
  const key = `${pageId}\u0000${dataSourceId}`, principalId = session.user.id;
  const [read, setRead] = useState<{ key: string; database: RowPathDatabase | undefined }>();
  // A full-page database's page is its piece, and so is a wiki's: its database
  // is no piece of its own, as the server's path names it ("… / 〈wiki〉 /
  // 〈page〉", page_path_route.go).
  const product = useProductPages(), listed = product?.inlineDatabases;
  const container = product?.pages.find(({ id }) => id === pageId);
  const databasePage = container?.kind === "database" || container?.isWiki === true;
  useEffect(() => {
    if (!pageId || !dataSourceId || databasePage) return;
    let live = true, answered = false;
    const take = (database: RowPathDatabase | undefined) => { if (live) setRead({ key: `${pageId}\u0000${dataSourceId}`, database }); };
    // Till the server answers, as the page's copy on this device holds it,
    // where none is held here yet but from a linked view of it.
    const held = heldRowPathDatabase(principalId, pageId, dataSourceId);
    if (!held || held.linked) {
      void keptRowPathDatabase(principalId, pageId, dataSourceId).then((database) => { if (!answered && database) take(database); });
    }
    // Its block and source, without the database's rows; read while the server was out of reach, read again once it may answer.
    const stop = readUntilServerAnswers(() => collectContentGraphStructure(session, pageId, () => live).catch((error: unknown) => {
      if (pageGoneAnswer(error)) notePageHoldingRows(principalId, pageId, true);
      throw error;
    }), (graph) => {
      if (!live || !graph) return;
      notePageHoldingRows(principalId, pageId, false);
      answered = true;
      take(holdRowPathDatabase(principalId, pageId, dataSourceId, graph.graph, true));
    });
    return () => { live = false; stop(); };
  }, [dataSourceId, databasePage, pageId, principalId, session]);
  // From its first frame as last known here — as the page it was just made
  // in held it, for a page made here (rowMadeHere.ts) — till it is read; one
  // a linked view showed, as the workspace's list names it.
  const database = databasePage || !pageId || !dataSourceId ? undefined
    : read?.key === key ? read.database : heldRowPathDatabase(principalId, pageId, dataSourceId);
  return useMemo(() => {
    const named = database && rowPathDatabaseListed(database, listed);
    return named && (named.title ? named : { ...named, title: fallbackTitle, unnamed: true });
  }, [database, fallbackTitle, listed]);
}

/**
 * The name of the source a database's page is in, as its path names it: its
 * database's while that holds one, the source's own under it while it holds
 * several, as the layout builder is named (severalSourcesRowSourceTitle).
 */
export function rowPathSourceTitle(database: RowPathDatabase | undefined) {
  return database?.several ? database.source?.title : database?.title;
}

/**
 * Where a page at its own address goes once it is gone: the piece its path
 * has right over it — its inline database's, at the view its reader last
 * chose there, or its source's while that holds several — and the page
 * holding them where the path names none, a full-page database's among them,
 * or where its source is in the trash too. One shared by itself out of a
 * page closed to its reader has neither to go to: they go to the list of
 * the pages shared with them.
 */
export function rowPageLeavesTo(row: DatabaseRowPageSnapshot["row"], database: RowPathDatabase | undefined, userId: string) {
  if (pageHoldingRowsClosed(userId, row.containerPageId)) return libraryHref("shared");
  if (!database || row.sourceInTrash) return pageHref(row.containerPageId);
  return database.several && database.source ? database.source.href : chosenViewHref(database.href, database.blockId, userId);
}

/**
 * The name of a full-page database's source while the database holds
 * several: the layout builder is named by the source the page is in, as
 * its path names it under the database. One source shares its database's
 * name, so nothing then.
 */
export async function severalSourcesRowSourceTitle(session: Session, pageId: string, dataSourceId: string) {
  const read = await collectContentGraphStructure(session, pageId);
  const own = read?.graph.dataSources.filter((source) => (source.pageId ?? pageId) === pageId) ?? [];
  const source = own.find(({ id }) => id === dataSourceId);
  return own.length > 1 && source ? dataSourceDisplayTitle(source, own.length) : undefined;
}

/**
 * The "⋯" menu of a database's page opened at its own address: the same as
 * when it opens over its database — it copies, moves, archives and goes to
 * trash from here too.
 */
export function useStandaloneRowMenu({ session, rowId, snapshot, rowTitle, readOnly, notifications, publish, onFavorite, onLeave, docked = false }: {
  session: Session;
  rowId: string;
  snapshot: DatabaseRowPageSnapshot | null;
  rowTitle: string;
  readOnly: boolean;
  notifications: DatabaseRowNotifications;
  publish: (snapshot: DatabaseRowPageSnapshot) => void;
  onFavorite: (favorite: boolean) => Promise<void>;
  /** Goes where a page that left its address goes. */
  onLeave: () => void;
  /** The row is open as a page: its updates and analytics dock beside it. */
  docked?: boolean;
}) {
  const { t } = useTranslation(["rowMenu", "pageTreeItem", "pageArchive", "trashView"]);
  const product = useProductPages();
  const { notify, dismissMessage } = useProductToast();
  const underWay = useDeletionUnderWay();
  const latest = useRef(snapshot);
  latest.current = snapshot;
  const [busy, setBusy] = useState(false);
  const service = useMemo(() => createDatabaseRowPageService(session, publish), [publish, session]);
  useEffect(() => () => service.dispose(), [service]);
  const trashAlong = useMemo(() => createRowTrashAlong(session), [session]);
  // Opened beside a page that draws its database (a peek), the row leaves or
  // is archived there at the press too (lib/pageGraphStore.ts).
  const store = useOpenPageGraphStore();
  const analyticsService = useMemo(() => createPageAnalyticsPanelService(session), [session]);
  const workspaceId = snapshot?.workspaceId ?? "";
  // A guest archives no row (archivesPages).
  const archives = archivesPages(useWorkspaceGuest(workspaceId));
  const dataSourceId = snapshot?.row.dataSourceId ?? "";
  const moveTargets = useMemo<DatabaseRowMoveTarget[]>(() => [{ id: "", title: t("rowMenu:moveTopLevel"), kind: "page" }], [t]);
  const searchMoveTargets = useMemo(() => {
    if (readOnly || !workspaceId) return undefined;
    const search = createRelationDatabaseSearch(session, workspaceId, { addsRows: true });
    return async (query: string, signal: AbortSignal) => {
      const [databases, pages] = await Promise.all([
        search(query, signal),
        query ? searchWorkspacePages(session, query, 20, workspaceId, { signal, places: true }) : Promise.resolve({ pages: [] }),
      ]);
      return [
        ...databases.filter(({ id }) => id !== dataSourceId).map(({ id, title }) => ({ id, title, kind: "database" as const })),
        ...pages.pages.map(({ id, title }) => ({ id, title, kind: "page" as const })),
      ];
    };
  }, [dataSourceId, readOnly, session, workspaceId]);
  async function run(action: () => Promise<unknown>, done: string | null, failed: string | ((error: unknown) => string),
    undo?: { label: string; onClick: () => void }) {
    setBusy(true);
    try {
      await action();
      if (done) notify(done, "success", undo);
      return true;
    } catch (error) {
      notify(typeof failed === "string" ? failed : failed(error), "error");
      return false;
    } finally {
      setBusy(false);
    }
  }
  // Archiving shows on the page at once — its banner comes or goes at the press,
  // and its notice — and the server is written after, kept on the device for one
  // out of reach (rowValuesKept.ts); one it refuses puts the
  // page back as it was and takes the notice away, the toast saying why.
  // "보관 취소" waits for the write, whose hold would
  // archive it again meanwhile.
  function setArchived(archived: boolean) {
    const archiving = writeArchived(archived);
    noteChangeStep(rowId, archiving, (forward) => writeArchived(forward ? archived : !archived, false), { shown: true, ...(archived ? { notice: "archive" } : {}) });
    return archiving;
  }
  async function writeArchived(archived: boolean, saying = true) {
    const before = latest.current;
    if (before?.row.id === rowId) {
      publish({ ...before, row: { ...before.row, archivedAt: archived ? new Date().toISOString() : "", archivedBy: archived ? session.user.id : "" } });
    }
    const drawn = rowsDrawn(store, [rowId]), release = holdRowsShown(store, withRowsArchived(new Set([rowId]), archived, session.user.id), withRowsAsDrawn(drawn));
    const writing = writeRowPage(session, rowId, archived ? "archive" : "unarchive", { pageId: before?.row.containerPageId || rowsHolderPage(store, drawn) });
    const said = t("rowMenu:toast.archivedPage");
    if (archived && saying) notify(said, "success", { label: t("pageArchive:unarchive"),
      onClick: () => { void writing.then(() => takeNoticedBack("archive", rowId, () => writeArchived(false)), () => undefined); } });
    try {
      release(await writing === "kept" ? "kept" : false);
    } catch (error) {
      release(true);
      if (before?.row.id === rowId) publish(before);
      if (archived) dismissMessage(said);
      notify(heldRefusalReason(error) || t(archived ? "rowMenu:toast.couldntArchivePage" : "rowMenu:toast.couldntUnarchivePage"), "error");
      return false;
    }
    void service.refresh(rowId).catch(() => {});
    return true;
  }
  const trashRefused = (error: unknown) => notify(heldRefusalReason(error) || t("rowMenu:toast.couldntRestorePage"), "error");
  const menu = useRowContextMenu({
    analytics: snapshot ? { workspaceId, pageId: snapshot.row.containerPageId, service: analyticsService, session, docked } : undefined,
    busy,
    moveTargets,
    searchMoveTargets,
    readOnly,
    rowId,
    rowTitle,
    snapshot,
    notifications: () => notifications,
    onArchive: readOnly || !archives ? undefined : async (_, archived) => { await setArchived(archived); },
    onOpenMode: () => undefined,
    // What its "휴지통으로 이동" asks by is read as the menu opens.
    onWarm: () => { if (!readOnly) trashAlong.readAhead(snapshot?.row); },
    onCopyLink: async () => {
      if (await copyText(serverUrl(pageHref(rowId)))) notify(t("rowMenu:toast.copiedLink"), "success");
      else notify(t("rowMenu:toast.couldntCopyLink"), "error");
    },
    onFavorite: (_, favorite) => onFavorite(favorite),
    // The page goes to its copy, whole or in its peek.
    onDuplicate: async () => { await run(async () => {
      const copy = await service.duplicate(rowId);
      if (copy) openInPlaceOf(rowId, copy.rowId);
    }, null, (error) => moveRefusalWords(error, t("rowMenu:toast.couldntDuplicatePage"))); },
    onMove: async (_, target) => {
      await run(async () => { if (await moveRowPageAsking(service, rowId, target)) notify(t("pageTreeItem:movedPage"), "success"); }, null,
        (error) => moveRefusalWords(error, t("pageTreeItem:couldntMovePage")));
    },
    // The page leaves at the press, as a page sent to the trash does, said so at
    // once ("휴지통으로 이동됨 · 복원하기"), its write going on past it; one the server
    // refuses opens again, the notice gone and the toast saying why. Kept for a
    // server out of reach (rowTrashKept.ts), it stays gone. One taking sub-items
    // with it asks first, as from its database (rowTrashAsk.ts); kept, the page
    // stays as it was.
    onTrash: async () => {
      if (!await askRowsTrash(t, 1, await trashAlong.of(snapshot?.row))) return;
      // Gone from the page beside it in the drawing that closes it (holdRowsShown).
      const drawn = rowsDrawn(store, [rowId], true), release = holdRowsGone(store, drawn, false, true);
      const place = { pageId: snapshot?.row.containerPageId || rowsHolderPage(store, drawn), drawn };
      const trashing = writeRowPage(session, rowId, "trash", place), said = t("rowMenu:toast.movedToTrash");
      // "복원하기" puts it back where it was drawn, at the press — once the
      // trash is written, whose hold would take it out again meanwhile.
      const restore = trashRowPageAsStep({ session, rowId, store, place, refused: trashRefused }, trashing);
      onLeave();
      notify(said, "success", { label: t("rowMenu:trashDatabase.restore"), onClick: restore });
      try {
        release(await trashing === "kept" ? "kept" : false);
      } catch (error) {
        release(true);
        dismissMessage(said);
        notify(heldRefusalReason(error) || t("rowMenu:toast.couldntMoveToTrash"), "error");
        pushRoute(pageHref(rowId));
      }
    },
  });
  return {
    ...menu,
    /** An archived page comes back from its banner's "보관 취소", as from its menu's; none for a reader or guest. */
    unarchive: readOnly || !archives ? undefined : () => setArchived(false),
    /** A page in trash comes back, or goes for good, from its banner. */
    restore: async () => {
      if (!snapshot?.row.sourceInTrash) return run(() => service.restore(rowId), null, t("rowMenu:toast.couldntRestorePage"));
      // A page of a data source in the trash comes back to the reader's
      // private pages, after asking first, and opens there as a page.
      if (!(await confirmAction({
        message: t("trashView:confirm.restoreToPrivate"), detail: t("trashView:confirm.restoreToPrivateDetail"),
        confirmLabel: t("trashView:actions.restore"), accent: true,
      }))) return false;
      const restored = await run(() => restoreDatabaseRowPage(session, rowId, {
        requestId: newId(), expectedAuthorityRevision: snapshot.row.authorityRevision,
      }), null, t("rowMenu:toast.couldntRestorePage"));
      if (restored) {
        await product?.refreshPages?.();
        pushRoute(pageHref(rowId));
      }
      return restored;
    },
    deleteForever: async () => {
      setBusy(true);
      try {
        // One the connection lost the answer of waits for the server, saying meanwhile it is under way.
        await underWay(() => service.deletePermanently(rowId));
        notify(t("rowMenu:toast.deletedPageForever"), "success");
        onLeave();
        return true;
      } catch (error) {
        notify(t(isLegalHoldPermanentDeleteError(error) ? "rowMenu:toast.legalHoldKeepsPage"
          : restoredBeforeDeletedForever(error) ? "trashView:toast.restoredMeanwhile" : "rowMenu:toast.couldntDeletePageForever"), "error");
        // Restored elsewhere since its banner was drawn: the page is read again, which takes the banner away.
        if (restoredBeforeDeletedForever(error)) void service.refresh(rowId).catch(() => {});
        return false;
      } finally {
        setBusy(false);
      }
    },
  };
}
