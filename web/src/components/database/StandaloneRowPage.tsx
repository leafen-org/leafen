import { setDocumentChrome } from "@/lib/documentChrome";
import { usePageFaviconHref } from "@/components/page/pageFavicon";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useClosedWhileCopiesStand } from "@/components/product/useClosedWhileCopiesStand";
import { usePageVisitRecorder } from "@/components/product/usePageVisitRecorder";
import { usePageAnalyticsObservation } from "@/components/page/PageAnalyticsObserver";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { setDatabaseRowPageFavorite, setDatabaseRowPageLockForMe, writeDatabaseRowPageValues } from "@/databaseRowPageApi";
import type { DatabaseRowPageNewOption, DatabaseRowPageSnapshot, DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { databaseRowCommentServiceFor } from "@/lib/commentService";
import { copyText } from "@/lib/copyText";
import { databasesAsked, databasesAskedOn, databasesCame } from "@/lib/databasesComing";
import { newId } from "@/lib/ids";
import { pageHref } from "@/lib/navigation";
import { itemHeldForNow, whenItemLetGo } from "@/lib/itemHeld";
import { pushRoute, replaceRoute } from "@/lib/router";
import { pageHoldingRowsClosed } from "@/lib/rowPathDatabaseHere";
import { TEMPLATE_PAGE_PARAM } from "./useTemplateAddress";
import { createRelationDatabaseSearch } from "@/lib/relationDatabaseSearch";
import { commitRelationProperty, RELATION_CREATION_BOUNDS } from "@/lib/relationPropertyCreationModel";
import { useProductToast } from "@/lib/productToast";
import { heldRefusalReason } from "@/lib/productErrorHeldMeaning";
import type { Page, PropertyType, TextSpan } from "@/lib/types";
import type { TitleValue } from "@/lib/titleMerge";
import { isRowValueChanged } from "@/lib/rowTitleSave";
import { lockForMeShownFirstIn } from "@/lib/lockForMeShownFirst";
import { rowLockShownFirstIn, withRowLockPressed } from "@/lib/rowPageLockShownFirst";
import type { Session } from "@/types";
import { useHeldSignIn } from "@/lib/heldSignIn";
import { runSayingShut } from "@/lib/heldThings";
import { rowPreviewPages, useDatabasePageLayoutBuilder } from "./useDatabasePageLayoutBuilder";
import { RowPageCommentsPanels } from "./RowPageCommentsPanels";
import type { PageSuggestingControl } from "../RowMenu";
import { useCommentLinkOpen } from "../comments/commentLinks";
import { useOpenedDiscussions } from "../comments/openedDiscussions";
import { nativeBoardQueryBounds } from "./boardViewModel";
import {
  rowPageActionsAnchor, type DatabaseRowNotifications, type DatabaseRowPageLockControl,
  type RowPageMenuExtras,
} from "./DatabaseRowMenu";
import type { DatabasePropertyEditing } from "./DatabasePropertyEditPanel";
import type { DatabaseViewOpenMode } from "./DatabaseView";
import { DatabaseRowPage } from "./DatabaseRowPage";
import { DatabaseTaskRowsContext, rowPageUntitledName } from "./untitledRowName";
import { databasesMissing } from "./computedReach";
import { RelatedDatabaseReadContext, useRelatedDatabaseRead } from "./formulaDraftReads";
import { DatabaseStructureLockContext } from "./databaseStructureLock";
import { useRowLeftToItsView } from "./databaseRowOpeners";
import { CellCommentsProvider } from "./CellComments";
import { rowPagePresentationSaver, rowPageStyle } from "./rowPageStyleSave";
import { newRowPageProperty, WIKI_NEW_PROPERTY_SETTINGS, writeNewRowPageProperty } from "./rowPagePropertyAdd";
import { galleryPresentationPage, galleryPresentationProperty } from "./galleryViewModel";
import type { PropertyCellEnvironment } from "./propertyCellTypes";
import { ReadButtonCells } from "./readButtonCells";
import type { PropertyValueReadContext } from "./PropValue";
import { serverUrl } from "@/lib/serverOrigin";
import { uploadDatabaseRowFile } from "@/lib/databaseRowFileUpload";
import { FILE_DROP_BOUNDS } from "../editor/fileDrop";
import { graphFilePropertyValue, normalizeFileAttachments } from "./files";
import { buttonExecutionCanRestart, databaseButtonResultFromWire } from "@/lib/buttonExecution";
import { withButtonLabelSettled } from "@/lib/databaseButtonConfig";
import { useProductPages } from "@/components/product/productPagesContext";
import { recordRowDateCommand, rowDatesShown } from "@/lib/databaseDateCommandHistory";
import { dependencyShiftNoticesLeave, sayDependencyShift } from "@/lib/dependencyShiftNotice";
import { requestDatabaseTemplate } from "@/lib/databaseTemplateRequests";
import { StandaloneRowTemplates, templateBandDatabase } from "./StandaloneRowTemplates";
import { rowLockAsStep } from "./rowPageSteps";
import { rowPageLeavesTo, rowPathSourceTitle, severalSourcesRowSourceTitle, useRowPathDatabase, useStandaloneRowMenu } from "./useStandaloneRowMenu";
import { useRowPageDockedPanel } from "./useRowPageDockedPanel";
import { inlineDatabasePlaceholderTitle } from "../editor/databaseTitles";
import { RowPageDatabaseAlone, rowPageDatabaseOpenedAlone } from "./RowPageDatabaseAlone";
import { standaloneRow, standaloneRowProperties, useStandalonePropertyWrites } from "./useStandalonePropertyWrites";
import { useRowPageValueSteps, type RowValueStep } from "./standaloneRowValueSteps";
import { useStandaloneRelationRows } from "./useStandaloneRelationRows";
import { useRowBodyEdits } from "@/lib/rowBodyEdits";
import { useRowPageAsListed } from "./useRowPageAsListed";
import { useRowPageReadAgain } from "./useRowPageReadAgain";
import { propertyDeletion } from "@/lib/relatedPropertyDeletion";
import { answeredUnlessAway, isServerUnreachable } from "@/lib/serverReach";
import { readGraphAhead } from "@/lib/graphReadAhead";
import { keepRowPage, rowPageReadLately } from "@/lib/keptRowPage";
import { readOverMadeHere, rowPageWhileNotYetMade } from "@/lib/rowMadeHere";
import { readRowPageWithKept, rowPageInPlaceWithKept, rowValueOf, sendRowLock, sendRowValues } from "@/lib/rowValuesKept";
import { selectOptionsAdded } from "@/lib/selectOptionsAdded";
import { HANDED_PAGE_READ_AFTER_MS, rowPageHandedOver } from "@/lib/rowPageHandoff";
import { useReadAgainWhenAnswered } from "@/lib/unansweredRead";
import { holdTypedRowValue, keepMadeRowValue, withTypedRowValues } from "@/lib/rowValuesTyped";
import { heldTypedWrites } from "@/lib/typedWrites";
import { RowPageUnavailable } from "./RowPageUnavailable";
import { RowPageReading } from "./RowPageReading";
import { PageMoveKey } from "./RowPeekAddTo";
import type { MovePopoverAnchor } from "../movePopoverPlacement";
import { PageLayoutTabHolderContext } from "./pageLayoutTabEnvironment";
import { standaloneHydratedIds, standaloneRelatedProperties, standaloneRowPages, useStandaloneSchemaReadOwner } from "./standaloneRowPages";

// The numbers typed in a row's page, a digit at a time, each sent once.
const heldNumbers = heldTypedWrites();

/**
 * A database page opened on its own, for someone its database's page does
 * not open to: the row page's properties and body from the row page read,
 * with values and body editable when its share allows, its discussion, and
 * the actions that need no database. Without the row page, the fallback
 * shows. It may open in a peek over the page that is open, beside it or
 * over its center, as a sidebar database view opens its rows; the open
 * page's own database peeks its own rows.
 */
export function StandaloneRowPage({
  session,
  rowId,
  organizationId,
  fallback,
  onClose,
  onShown,
  peek,
  pageMenu,
  pageMove,
}: {
  session: Session;
  rowId: string;
  /** The organization whose people a person property picks from. */
  organizationId?: string | null;
  fallback: ReactNode;
  onClose: () => void;
  /** At its own address: the workspace it is in, its name and the page holding its database, which the page around it follows. */
  onShown?(shown: { workspaceId: string; title: string; inTrash: boolean; parentId: string }): void;
  peek?: {
    mode: "side" | "center";
    onOpenMode: (mode: DatabaseViewOpenMode) => void;
    /** The open page, whose database peeks the rows it holds. */
    openPageId?: string;
  };
  /**
   * The page's own "⋯" menu, for a page of the workspace that a database
   * holds — a wiki's page — which takes the page menu (duplicate,
   * move, archive, trash, updates and analytics), not a row's; its updates are the bar's edit time's (`openUpdates`).
   */
  pageMenu?: (anchor: { x: number; y: number }, close: () => void,
    context: { canEdit: boolean; suggesting?: PageSuggestingControl; style?: RowPageMenuExtras["style"]; openUpdates?: () => void }) => ReactNode;
  /** With `pageMenu`, that menu's "옮기기", which Cmd/Ctrl+Shift+P opens under the "⋯" (PageMoveKey). */
  pageMove?: (anchor: MovePopoverAnchor | null, close: () => void) => ReactNode;
}) {
  const { t } = useTranslation(["rowMenu", "databaseView"]);
  const { notify } = useProductToast();
  const product = useProductPages();
  // Its reads last as long as the person and the row: their sign-in handed over or renewed reads on with the new one.
  const signIn = useHeldSignIn(session), readScope = useRef(`${session.user.id}/${rowId}`), mounted = useRef(true);
  readScope.current = `${session.user.id}/${rowId}`;
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const isCurrent = useCallback(() => mounted.current && readScope.current === `${session.user.id}/${rowId}`, [rowId, session.user.id]);
  // Its whole page left for another takes the notices of dates moved on it with it; its window closing leaves them their time.
  useEffect(() => () => dependencyShiftNoticesLeave(rowId, !!peek), [peek, rowId]);
  // A row opened whole from its peek draws at once from it (rowPageHandoff.ts), one read here just now from that read (keptRowPage.ts).
  const [snapshot, setSnapshot] = useState<DatabaseRowPageSnapshot | null>(() => rowPageHandedOver(rowId) ?? rowPageReadLately(session, rowId));
  useRowBodyEdits((rowId) => setSnapshot((current) => current?.row.id === rowId
    ? { ...current, row: { ...current.row, updatedAt: new Date().toISOString(), lastEditedBy: session.user.id } } : current));
  const [missing, setMissing] = useState(false), closed = useClosedWhileCopiesStand(session, rowId);
  // The server not there to read it, or known lost while its read stalls (answeredUnlessAway), is no missing
  // page: it says so, as a page does, and is read again once the server may answer (unansweredRead.ts).
  const [unanswered, setUnanswered] = useState(false);
  const discussions = useOpenedDiscussions();
  const [actions, setActions] = useState<{
    anchor: { x: number; y: number }; extras: RowPageMenuExtras; lock?: DatabaseRowPageLockControl;
  } | null>(null);
  // The row page read is a visit, as a page's is, and a view its analytics count, as one opened from its view is (not a template's, its editor's own).
  usePageVisitRecorder(session, snapshot?.row.id === rowId ? rowId : null);
  usePageAnalyticsObservation(snapshot?.row.id === rowId && !snapshot.template && (peek || !rowPageDatabaseOpenedAlone(rowId)) ? { kind: "member", workspaceId: snapshot.workspaceId,
    pageId: snapshot.row.containerPageId, rowId, inTrash: Boolean(snapshot.row.trashedAt) } : null);
  // A value shows as soon as it is set and its write follows the ones before it in the outbox's turn;
  // the row is read again once none is on its way, so a read between two writes doesn't put an older
  // value back under the next edit, nor does one begun before a write (`made`, how many were). One read while a value is typed shows it with that.
  const writes = useRef({ pending: 0, made: 0 });
  const latestSnapshot = useRef(snapshot);
  latestSnapshot.current = snapshot;
  // Held for now, what shows of it stays, and it is read again once it is let go (lib/itemHeld.ts).
  const heldRead = useRef({ stop: () => {}, read: () => {} });
  const readOnceLetGo = useCallback(() => {
    heldRead.current.stop();
    heldRead.current.stop = whenItemLetGo(signIn(), rowId, () => heldRead.current.read());
  }, [rowId, signIn]);
  useEffect(() => () => heldRead.current.stop(), [rowId]);
  const load = useCallback((signal?: AbortSignal, begun = writes.current.made): Promise<boolean> => answeredUnlessAway(
    readRowPageWithKept(signIn(), rowId, { signal, underMove: !latestSnapshot.current }))
    .then((read) => {
      if (signal?.aborted || !isCurrent()) return false;
      if (itemHeldForNow(read)) readOnceLetGo();
      if (latestSnapshot.current && writes.current.made !== begun) return true;
      const next = { ...read, row: { ...read.row, values: withTypedRowValues(rowId, read.row.values) } };
      setSnapshot((current) => withRowLockPressed(readOverMadeHere(current, next)));
      // Read at last — a row asked for and approved while its card was up — it shows in the card's place.
      setMissing(false);
      setUnanswered(false);
      if (!itemHeldForNow(read)) keepRowPage(signIn(), read);
      return true;
    })
    .catch(async (error: unknown) => {
      if (signal?.aborted || !isCurrent()) return false;
      if (itemHeldForNow(null, error)) { readOnceLetGo(); return false; }
      // Without the server it shows as kept here, if it was (keptRowPage.ts), over the read of a moment ago it opened with, which lacks what was changed here since.
      const kept = await rowPageInPlaceWithKept(signIn(), rowId, error);
      if (signal?.aborted || !isCurrent()) return false;
      if (isServerUnreachable(error)) {
        setUnanswered(true);
        if (kept) setSnapshot((current) => current && current !== rowPageReadLately(signIn(), rowId) ? current : kept);
      } else setMissing(true);
      return false;
    }), [isCurrent, readOnceLetGo, rowId, signIn]);
  heldRead.current.read = () => void load();
  useReadAgainWhenAnswered(unanswered, () => void load());
  useRowPageAsListed(rowId, snapshot, setSnapshot, () => load()); // A wiki's page's archive and lock show as the page list shows them at a menu's press.
  useEffect(() => {
    const controller = new AbortController();
    setMissing(false);
    setUnanswered(false);
    // A row made here the server doesn't have yet opens as made here at once;
    // its read goes once the server has it (rowMadeHere.ts). One its peek
    // handed over is read a moment later, once what the peek wrote as it
    // closed — a title typed — has gone: read at once, the server's title
    // from before showed for a moment (rowPageHandoff.ts). One read here just now draws as read, read again at once.
    const handed = rowPageHandedOver(rowId, true);
    const madeHere = rowPageWhileNotYetMade(rowId);
    setSnapshot(madeHere ?? handed ?? rowPageReadLately(signIn(), rowId));
    if (!handed) {
      // Its body is read beside it, not once it came (graphReadAhead.ts).
      if (!madeHere) readGraphAhead(signIn(), rowId);
      void load(controller.signal);
      return () => controller.abort();
    }
    const wait = window.setTimeout(() => void load(controller.signal), HANDED_PAGE_READ_AFTER_MS);
    return () => { window.clearTimeout(wait); controller.abort(); };
  }, [load, rowId, signIn]);
  // A template's page in a peek opens over its database, as its window does (useTemplateAddress); at its own address, whole (below).
  useEffect(() => {
    if (snapshot?.template && peek) replaceRoute(pageHref(snapshot.row.containerPageId, new URLSearchParams({ [TEMPLATE_PAGE_PARAM]: snapshot.row.id })));
  }, [peek, snapshot]);
  // Each value saved is a step of the page's ⌘Z, as from its database's table.
  const recordValueStep = useRowPageValueSteps({
    session, rowId, workspaceId: snapshot?.workspaceId, shown: () => isCurrent() ? latestSnapshot.current : null,
    changedSince: () => notify(t("databaseView:status.undoChanged")),
  });
  // Whoever may change its database's properties does so here as from its view, every change by this one way.
  const saveFailed = useCallback((error?: unknown) => notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error"), [notify, t]);
  const propertyWrites = useStandalonePropertyWrites({
    session, rowId, shown: () => latestSnapshot.current, show: setSnapshot, writes,
    related: () => relatedProperties(), reload: () => load(), isCurrent, failed: saveFailed,
  });
  const writeRowTitleAsRead = useRef<((property: { id: string; type: string }, value: string, spans: TextSpan[] | undefined, read: TitleValue | null) => Promise<unknown>) | null>(null);
  // Its values or what the person may do there changed elsewhere: the row is read again (useRowPageReadAgain).
  useRowPageReadAgain(rowId, () => void load(), () => writes.current.pending > 0);
  const buttonRuns = useRef(new Map<string, string>());
  // A comment's address opens its discussion once the row's page is there.
  useCommentLinkOpen(snapshot ? databaseRowCommentServiceFor(session, api) : null, rowId);

  const properties = useMemo(() => snapshot ? standaloneRowProperties(snapshot) : [], [snapshot]);
  const valueRow = useMemo(() => {
    if (!snapshot) return null;
    const titleProperty = properties.find((property) => property.type === "title");
    return galleryPresentationPage({ row: standaloneRow(snapshot), titleProperty, workspaceId: snapshot.workspaceId, position: 0 });
  }, [properties, snapshot]);
  const shownTo = useRef(onShown);
  shownTo.current = onShown;
  // One of its body's databases opened alone shows alone (RowPageDatabaseAlone); a template's page in a peek is on its way to its database's page.
  const aloneBlockId = peek ? null : rowPageDatabaseOpenedAlone(rowId);
  // At its own address the row names the window, as a page does; its database opened alone names it itself.
  const rowFavicon = usePageFaviconHref(valueRow ? { icon: valueRow.icon ?? "", iconType: valueRow.iconType, workspaceId: snapshot?.workspaceId } : null);
  useEffect(() => {
    if (peek || !snapshot || snapshot.template || !valueRow) return;
    // Its mentions as a plain title says them, in the window's title and the screen's name (closedMentions.ts).
    const title = titleWithClosedMentions(valueRow.title, valueRow.titleSpans) || rowPageUntitledName(snapshot);
    if (!aloneBlockId) setDocumentChrome({ title, iconHref: rowFavicon, pageId: rowId });
    shownTo.current?.({ workspaceId: snapshot.workspaceId, title, inTrash: Boolean(snapshot.row.trashedAt), parentId: snapshot.row.containerPageId });
  }, [aloneBlockId, peek, rowFavicon, rowId, snapshot, valueRow]);
  const relationRows = useStandaloneRelationRows(session, snapshot?.row.containerPageId, snapshot?.workspaceId, rowId);
  const schemaReadOwner = useStandaloneSchemaReadOwner(properties, relationRows);
  // The other databases a formula being written here reads, and those one just saved began to (lib/databasesComing.ts): the row
  // read since names the nearest, and its database's page, read after it, those past them too.
  const relatedProperties = () => latestSnapshot.current ? standaloneRelatedProperties(latestSnapshot.current, relationRows.propertiesByDataSourceId) : {};
  const readRelatedDatabase = useRelatedDatabaseRead(session, relationRows.findSources, snapshot?.row.containerPageId ?? "", snapshot?.workspaceId ?? "");
  const relatedReads = useRef(0);
  useLayoutEffect(() => {
    if (!snapshot || writes.current.pending || !databasesAskedOn(rowId).length) return;
    databasesAsked(rowId, databasesMissing(properties, { ...relatedProperties(), [snapshot.row.dataSourceId]: properties.map(galleryPresentationProperty) }));
    const turn = relatedReads.current += 1;
    // A read a later one took the place of brings nothing.
    void relationRows.readAgain().then(() => { if (relatedReads.current === turn) databasesCame(rowId); });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once for each read of the row, not for what comes after it
  }, [rowId, snapshot]);
  useEffect(() => () => databasesCame(rowId), [rowId]);
  // One read of the row's values for its page and for what shows it elsewhere
  // (the page layout builder's preview): its related databases' pages and
  // properties with it, so a rollup reads the same in both.
  const propertyValueContext = useMemo<PropertyValueReadContext | null>(() => snapshot ? {
    bounds: nativeBoardQueryBounds.formula,
    contextIdentity: `standalone-row:${snapshot.row.id}`,
    // Away from its database a row's relations are named by its own read, with its database's (standaloneRowPages.ts).
    hydratedRelationTargetIds: standaloneHydratedIds(snapshot, properties, relationRows.hydratedIds),
    // The rows its read names, each in its database as a view holds it, and the row itself (standaloneRowPages.ts).
    pagesById: standaloneRowPages(snapshot, valueRow, relationRows.pagesById),
    propsByDatabaseId: { ...standaloneRelatedProperties(snapshot, relationRows.propertiesByDataSourceId), [snapshot.row.dataSourceId]: properties.map(galleryPresentationProperty) },
    schemaReadOwner,
    snapshotIdentity: snapshot.snapshotIdentity,
    userId: session.user.id,
  } : null, [properties, relationRows.hydratedIds, relationRows.pagesById, relationRows.propertiesByDataSourceId, schemaReadOwner, session.user.id, snapshot, valueRow]);

  // The page's other properties save as their cells do, through the row
  // page's values; a person picks from the organization's people. An option
  // made in a select cell goes with the value that picks it.
  const propertyCellEnvironment = useMemo<PropertyCellEnvironment | undefined>(() => {
    if (!snapshot || !propertyValueContext) return undefined;
    const newOptions = new Map<string, DatabaseRowPageNewOption[]>();
    // A value is written as set, or as a step of ⌘Z takes it back or makes it again; given the value it was typed on, over that, merged with
    // another saved since; it waits in the outbox behind the row's making and the page's other changes, read again once it went (rowValuesKept.ts).
    // A refused write takes its step out, a lock's said as such; one typed (`typedOn`, what its field says it was typed on) goes as
    // rowValuesTyped.ts says; a date's is its command, a step as it shows (rowDatesShown), and a link's dates' its own step's (RowLinkDates).
    const send = (propertyId: string, written: DatabaseRowPageValue, options?: DatabaseRowPageNewOption[], read?: DatabaseRowPageValue, step?: RowValueStep,
      typed = false, typedOn?: TitleValue | null): Promise<boolean> => {
      setSnapshot((current) => current?.row.id === snapshot.row.id ? { ...current, row: { ...current.row, values: { ...current.row.values, [propertyId]: written } } } : current);
      // A number too, shown at each digit, is sent once its typing pauses or ends.
      if (typed && written.type === "number") return heldNumbers.hold(`${snapshot.row.id}/${propertyId}`, () => put(propertyId, written))
        .then((saved) => { if (!saved) step?.withdraw(); return saved; });
      if (typed) return holdTypedRowValue({ rowId: snapshot.row.id, propertyId, value: written, hostPageId: snapshot.row.containerPageId, before: latestSnapshot.current?.row.values[propertyId], typedOn },
        (value, base, said) => put(propertyId, value, options, base ?? undefined, undefined, !said)).then((saved) => { if (!saved) step?.withdraw(); return saved; });
      return put(propertyId, written, options, read, step);
    };
    const put = (propertyId: string, written: DatabaseRowPageValue, options?: DatabaseRowPageNewOption[], read?: DatabaseRowPageValue, step?: RowValueStep,
      overShown = false): Promise<boolean> => {
      const queue = writes.current, ahead = written.type === "date" ? rowDatesShown({ session, snapshot, product, isCurrent }) : step?.dates;
      queue.pending += 1;
      queue.made += 1;
      const sent = sendRowValues(session, snapshot.row.id, {
        values: { [propertyId]: written },
        ...(options ? { options: { [propertyId]: options } } : {}),
        ...(read ? { expected: { [propertyId]: read }, overShown } : {}),
      }, snapshot.row.containerPageId).then((response) => {
        if (!response) { ahead?.fail(); return true; }
        recordRowDateCommand({ session, snapshot, response, product, isCurrent, reload: load, ahead,
          failed: () => notify(t("databaseView:toast.couldntSaveChanges"), "error") });
        // The server moved dependent tasks' dates with this one, or with a
        // link it drew, said so with a step back as a table's cell does — this page's, while it is shown
        // (sayDependencyShift) — and left those this person may not change, which the notice adds.
        const command = response.dependencyShifts ? response.dateCommand : undefined;
        if (response.dependencyShifts ||
          response.dependencyShiftsDenied) sayDependencyShift({ notify, pageId: snapshot.row.id,
            count: response.dependencyShifts ?? 0, tasks: response.dependencyShiftTasks, denied: response.dependencyShiftsDenied,
          step: command ? { key: ahead?.key ?? `${response.containerPageId}/${command}`, shown: isCurrent,
            back: () => writeDatabaseRowPageValues(session, snapshot.row.id,
              { mutationId: newId(), values: {}, restoreDateCommand: command })
            .then(() => undefined, (error: unknown) => notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error")).finally(() => load()) } : undefined });
        return true;
      }).catch((error) => {
        step?.withdraw(); ahead?.fail();
        if (read && isRowValueChanged(error)) throw error;
        notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error");
        return false;
      });
      return sent.finally(() => {
        queue.pending -= 1;
        if (queue.pending === 0) void load();
      });
    };
    // A value set is a step of the page's ⌘Z as it shows (standaloneRowValueSteps.ts).
    const save = (propertyId: string, type: string, value: unknown, spans?: unknown[], read?: DatabaseRowPageValue, typed = false, typedOn?: TitleValue | null) => {
      const options = newOptions.get(propertyId);
      newOptions.delete(propertyId);
      const written: DatabaseRowPageValue = {
        type, value: type === "files" ? graphFilePropertyValue(value) : value,
        ...(spans?.length ? { spans: spans as Array<{ text: string } & Record<string, unknown>> } : {}),
      };
      const shown = latestSnapshot.current?.row.id === snapshot.row.id ? latestSnapshot.current : snapshot;
      const step = recordValueStep({
        propertyId, type, before: typedOn ? rowValueOf(type, typedOn) : shown.row.values[propertyId], after: written,
        write: (given) => send(propertyId, given).then(Boolean),
      });
      return send(propertyId, written, options, read, step, typed, typedOn).then(() => undefined);
    };
    const buttonAt = (propertyId: string) => ({ pageId: snapshot.row.containerPageId, dataSourceId: snapshot.row.dataSourceId, rowId: snapshot.row.id, propertyId });
    writeRowTitleAsRead.current = (property, value, spans,
      read) => save(property.id, property.type, value, spans,
        read ? rowValueOf(property.type, read) : undefined);
    return {
      snapshot: {
        fileDropBounds: FILE_DROP_BOUNDS,
        formulaBounds: nativeBoardQueryBounds.formula,
        userId: session.user.id,
        organization: organizationId ? { id: organizationId, name: "" } : null,
        organizationProfiles: [],
        pagesById: propertyValueContext.pagesById,
        propertiesByDataSourceId: { ...standaloneRelatedProperties(snapshot, relationRows.propertiesByDataSourceId), [snapshot.row.dataSourceId]: properties.map(galleryPresentationProperty) },
        hydratedRelationTargetIds: propertyValueContext.hydratedRelationTargetIds,
        loadedDataSourceIds: new Set([snapshot.row.dataSourceId, ...relationRows.dataSourceIds]),
        relationPagesByDataSourceId: {},
      },
      context: {
        workspaceId: snapshot.workspaceId,
        pageId: snapshot.row.id,
        dataSourceId: snapshot.row.dataSourceId,
        sessionIdentity: `standalone-row:${snapshot.row.id}`,
        generation: 0,
        currentGeneration: () => 0,
      },
      operations: {
        setValue: (_rowId, property, value) => save(property.id, property.type, value, undefined, undefined, property.type === "number"),
        setTextValue: (_rowId, property, value, _context, spans, typedOn) => save(property.id, property.type, value, spans, undefined, true, typedOn),
        keepMadeValue: (_rowId, { id: propertyId, type }, value, _context, spans, typedOn) => keepMadeRowValue({ rowId: snapshot.row.id, propertyId, typedOn,
          value: { type, value, ...(spans?.length ? { spans } : {}) } as DatabaseRowPageValue, hostPageId: snapshot.row.containerPageId, before: latestSnapshot.current?.row.values[propertyId] }),
        // Whoever may change its database renames, recolors, removes and orders a select's options here as from its view;
        // someone else only makes new ones, and no one while its database's own lock holds it, for whoever reads it
        // (databaseStructureLocked, which the cells read below as inside its view; 423 then).
        addOptionsOnly: !snapshot.databaseWritable,
        relationShownFixed: !snapshot.databaseWritable,
        updateProperty: (propertyId, patch) => {
          // What a relation's picker shows is kept with the relation, as from its view.
          const shown = (patch.config as { relationShownProperties?: string[] } | undefined)?.relationShownProperties;
          const relation = properties.find((property) => property.id === propertyId);
          if (shown && relation?.type === "relation" && snapshot.databaseWritable) {
            void propertyWrites.commit([{ kind: "upsertProperty", property: { ...relation, config: { ...relation.config, relationShownProperties: shown } } }]);
            return;
          }
          const current = properties.find((property) => property.id === propertyId);
          const added = selectOptionsAdded(current?.config, patch.config);
          if (added.length > 0) {
            newOptions.set(propertyId, added);
            return;
          }
          // Its options changed otherwise change the property, shown at once.
          if (!current || !patch.config || !snapshot.databaseWritable) return;
          void propertyWrites.commit([{ kind: "upsertProperty", property: { ...current, config: patch.config as Record<string, unknown> } }]);
        },
        // Its workspace's people, as from its database's cells.
        searchPeople: (input, options) => api.searchOrganizationPeople(session, { ...input, workspaceId: snapshot.workspaceId, invitees: true }, options),
        // A place is found by its name through the provider the server's administrator set, as from its database's cells.
        searchPlaces: (query, signal) => api.searchPlaces(session, snapshot.row.containerPageId, query, signal),
        // A file goes up to the row's workspace, as from its database's cells.
        uploadFile: async (file, _row, property, onProgress, options) => {
          const uploaded = await uploadDatabaseRowFile(file, {
            workspaceId: snapshot.workspaceId, containerPageId: snapshot.row.containerPageId, rowId: snapshot.row.id,
            databaseId: snapshot.row.dataSourceId, propertyId: property.id,
          }, { onProgress, signal: options.signal });
          return {
            id: uploaded.fileId, fileId: uploaded.fileId, name: uploaded.name, url: uploaded.url,
            type: uploaded.type, contentType: uploaded.type, size: uploaded.size, sha256: uploaded.sha256,
          };
        },
        buttonPlace: () => ({ session, pageId: snapshot.row.containerPageId, rowId: snapshot.row.id }),
        // A button's run keeps its id while its question waits; done, the row is read again.
        runButton: async (_rowId, propertyId, confirmationToken, options) => {
          const executionId = buttonRuns.current.get(propertyId) ?? newId();
          buttonRuns.current.set(propertyId, executionId);
          try {
          const response = await runSayingShut(session, snapshot.row.containerPageId, () => api.executeDatabaseButton(session, buttonAt(propertyId),
            { executionId, ...(confirmationToken ? { confirmationToken } : {}), ...(options.cancel ? { cancel: true } : {}) }, options.signal));
          if (!response.confirmation) buttonRuns.current.delete(propertyId);
          void load();
          return databaseButtonResultFromWire(response, executionId);
          } catch (error) {
            if (buttonExecutionCanRestart(error)) buttonRuns.current.delete(propertyId);
            throw error;
          }
        },
        turnButton: async (_rowId, propertyId, executionId, input) => {
          const { effects } = await api.executeDatabaseButton(session, buttonAt(propertyId), { executionId, ...input });
          void load(); return effects?.left;
        },
        discardButton: (_rowId, propertyId) => { buttonRuns.current.delete(propertyId); },
        // Away from its database a rollup has only this read to go by: without it it stays "…". A
        // relation shown asks for its database alone, which a page section's "새 페이지 추가하기" makes into.
        loadRelation: (_dataSourceId, options) => { if (options.rows || options.values) relationRows.load(); else relationRows.loadSources(); },
        setRelation: (_rowId, property, relatedRowIds) => save(property.id, property.type, relatedRowIds),
        createRelatedRow: (dataSourceId, { fromDefault }) => relationRows.createRow(dataSourceId, fromDefault).catch((error: unknown) => {
          notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error");
          return null;
        }),
        renameRelatedRow: (rowId, title) => relationRows.renameRow(rowId, title).catch((error: unknown) => notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error")),
        discardRelatedRow: (rowId) => relationRows.discardRow(rowId).catch((error: unknown) => notify(heldRefusalReason(error) || t("databaseView:toast.couldntSaveChanges"), "error")),
        notify: (message, kind) => notify(message, kind === "info" ? "default" : kind),
        getCurrentFiles: (_rowId, propertyId) => normalizeFileAttachments(snapshot.row.values[propertyId]?.value),
      },
    };
  }, [isCurrent, load, notify, organizationId, product, properties, propertyValueContext, propertyWrites, recordValueStep, relationRows, session, snapshot, t]);

  // Who may change the database's properties does so here as from its view (useStandalonePropertyWrites).
  const pathDatabase = useRowPathDatabase(session, snapshot?.row.containerPageId ?? "", snapshot?.row.dataSourceId ?? "", inlineDatabasePlaceholderTitle());
  const database = snapshot ? product?.pages.find((page) => page.id === snapshot.row.containerPageId) : undefined;
  // Its database is named as its path names it, or as its read names the
  // source once read, as a view's row page names it.
  const relatedPages: Record<string, Page | undefined> = relationRows.pagesById;
  const sourceName = (snapshot && relatedPages[snapshot.row.dataSourceId]?.title) || titleWithClosedMentions(rowPathSourceTitle(pathDatabase) || database?.title || "");
  const propertyEditing = useMemo<DatabasePropertyEditing | undefined>(() => {
    if (!snapshot?.databaseWritable || snapshot.row.trashedAt) return undefined;
    // Who reads its properties is changed here as from its database, by whom may (propertyAccessManager).
    const source = { id: snapshot.row.dataSourceId, title: sourceName, pageId: snapshot.row.containerPageId, manageAccess: Boolean(snapshot.manageAccess) };
    const contextIdentity = `standalone-row:${snapshot.row.id}`;
    return {
      contextIdentity, dataSource: source, dataSources: [source],
      properties, snapshotIdentity: snapshot.snapshotIdentity, writable: true,
      // The databases its relations reach, read as a property's menu opens, name them there.
      pagesById: relationRows.pagesById as Record<string, Page>, readRelated: relationRows.load,
      propertiesByDataSourceId: relationRows.propertiesByDataSourceId,
      onCommitProperties: (next) => propertyWrites.commit(next.map((property) => ({
        kind: "upsertProperty", property: withButtonLabelSettled(property, properties.find(({ id }) => id === property.id)),
      }))).then(() => undefined),
      onDeleteProperty: (propertyId) => void propertyWrites.commit([{ kind: "deleteProperty", propertyDeletion: propertyDeletion(propertyId) }]),
      // A relation's database is picked from those found by name.
      relationCreation: {
        snapshot: { databases: [], snapshotIdentity: snapshot.snapshotIdentity },
        context: {
          bounds: RELATION_CREATION_BOUNDS, identity: contextIdentity, notifyFailure: saveFailed,
          searchDatabases: createRelationDatabaseSearch(session, snapshot.workspaceId),
          commit: (command) => commitRelationProperty(command, properties, {
            change: (property) => propertyWrites.write([{ kind: "upsertProperty", property }]),
            make: async () => {
              const property = {
                ...newRowPageProperty("relation", snapshot.row.dataSourceId, properties),
                name: command.name, config: command.propertyConfig,
              };
              await propertyWrites.write([{ kind: "upsertProperty", property }]);
              return property;
            },
          }),
        },
      },
    };
  }, [properties, propertyWrites, relationRows.load, relationRows.pagesById, relationRows.propertiesByDataSourceId, saveFailed, session, snapshot, sourceName]);

  const notifications = useMemo<DatabaseRowNotifications>(() => ({
    read: (signal) => api.readDatabaseRowNotificationPreference(session, rowId, signal),
    save: async (level) => (await api.saveDatabaseRowNotificationPreference(session, rowId, level)).level,
  }), [rowId, session]);

  // Its icon, cover and style, the style shown at the press; its own head, menu and a wiki's page menu save here (rowPageStyleSave.ts).
  const changePresentation = rowPagePresentationSaver({ session, rowId, shown: () => latestSnapshot.current, show: setSnapshot, load: () => load() });
  const rowMenu = useStandaloneRowMenu({
    session, rowId, snapshot, rowTitle: valueRow?.title ?? "", readOnly: !(snapshot?.accessRole === "edit" || snapshot?.accessRole === "full_access") || Boolean(snapshot?.row.trashedAt),
    notifications, publish: setSnapshot, onFavorite: changeFavorite,
    // From a peek it closes over the page open under it, which stays where the row's own is closed to its reader.
    onLeave: () => {
      if (!snapshot || peek && pageHoldingRowsClosed(session.user.id, snapshot.row.containerPageId)) onClose();
      else pushRoute(peek ? pageHref(snapshot.row.containerPageId) : rowPageLeavesTo(snapshot.row, pathDatabase, session.user.id));
    }, docked: !peek,
  });
  const sidePanel = useRowPageDockedPanel({ rowId, whole: !peek && !snapshot?.template, read: Boolean(snapshot), keep: true,
    updates: { open: rowMenu.analyticsShown, show: () => rowMenu.openRowUpdates?.(rowId), close: rowMenu.closeAnalytics },
    all: { open: Boolean(discussions.all), show: () => discussions.open({ pageId: rowId, all: true }), close: discussions.closeAll } }),
    analyticsDocked = sidePanel.docked;

  async function copyLink() {
    setActions(null);
    if (await copyText(serverUrl(pageHref(rowId)))) notify(t("toast.copiedLink"), "success");
    else notify(t("toast.couldntCopyLink"), "error");
  }

  // The lock shows at the press, for everyone or oneself, the page read again (rowPageLockShownFirst.ts, lockForMeShownFirst.ts); only a failure says so.
  async function changeLock(change: () => Promise<unknown>, failed: string, readsAgain = false) {
    let done = false;
    try { done = Boolean(await change()); } catch (error) { notify(heldRefusalReason(error) || failed, "error"); }
    if (!done || !readsAgain) await load();
    return done;
  }

  async function changeFavorite(favorite: boolean) {
    if (!snapshot) return;
    try {
      await setDatabaseRowPageFavorite(session, rowId, { favorite, expectedAuthorityRevision: snapshot.row.authorityRevision });
    } catch (error) {
      notify(heldRefusalReason(error) || t("toast.couldntUpdateFavorites"), "error");
    }
    await load();
  }

  // Opened on its own, the page lays out its database's pages itself; under its database's view, which opens it, the view does.
  const underItsView = useRowLeftToItsView(peek?.openPageId, snapshot?.row), ownLayout = !missing && !underItsView;
  // The builder is named as the page's path names its database.
  const layoutBuilder = useDatabasePageLayoutBuilder(ownLayout && snapshot && valueRow && propertyValueContext && propertyEditing ? {
    session, pageId: snapshot.row.containerPageId, dataSourceId: snapshot.row.dataSourceId, title: rowPathSourceTitle(pathDatabase) ?? database?.title ?? "",
    resolveTitle: !pathDatabase && database?.kind === "database"
      ? () => severalSourcesRowSourceTitle(session, snapshot.row.containerPageId, snapshot.row.dataSourceId) : undefined,
    properties, propertyValueContext, editing: propertyEditing,
    // Its database's pages, read as the builder opens; this page alone until then.
    previewRows: rowPreviewPages(valueRow, relationRows.pagesById as Readonly<Record<string, Page | undefined>>, snapshot.row.dataSourceId),
    onOpen: relationRows.load,
  } : null);
  // Its layout's tabs read their sources from its database's page, as a view of it there shows them.
  const containerPageId = snapshot?.row.containerPageId, snapshotWorkspaceId = snapshot?.workspaceId;
  const tabHolder = useMemo(() => containerPageId && snapshotWorkspaceId ? { session, pageId: containerPageId, workspaceId: snapshotWorkspaceId } : null,
    [containerPageId, session, snapshotWorkspaceId]);
  if (missing || closed || underItsView) return <>{fallback}</>;
  if (unanswered && !snapshot) return <RowPageUnavailable mode={peek?.mode ?? "full"} onClose={onClose} title={product?.pages.find((page) => page.id === rowId)?.title} />;
  if (!snapshot || (snapshot.template && peek) || !valueRow || !propertyValueContext) return !snapshot && !peek ? <RowPageReading rowId={rowId} /> : <div aria-busy="true" data-standalone-row-loading />;
  const canWrite = snapshot.accessRole === "edit" || snapshot.accessRole === "full_access", editable = canWrite && !snapshot.row.trashedAt;
  // Its database's templates, as the database's toolbar keeps them, where no view of it shows; a locked page holding it keeps them, its own lock lists them to choose.
  const free = !snapshot.holderLocked, templatesWritable = editable && free && snapshot.databaseWritable !== false, templatesListed = templatesWritable || editable && free && snapshot.databaseLocked;
  // The page's lock, as its … menu (open across presses, so at the page's latest revision) and its bar's "Locked" change it.
  const lock = editable ? {
    locked: snapshot.row.locked, unlockedForMe: snapshot.row.unlockedForMe,
    onLock: rowLockAsStep({ id: rowId, workspaceId: snapshot.workspaceId }, session, (locked) => changeLock(() => rowLockShownFirstIn(setSnapshot,
      latestSnapshot.current ?? snapshot, locked, session.user.id, () => sendRowLock(session, rowId, locked, snapshot.row.containerPageId), load),
      t("toast.couldntChangePageLock"), true)),
    onLockForMe: (unlocked: boolean) => void changeLock(() => lockForMeShownFirstIn(setSnapshot, rowId, unlocked, (input) => setDatabaseRowPageLockForMe(session, rowId, input)), t("toast.couldntChangeLockForMe")),
  } : undefined;
  // The database its template band names, not the page holding an inline one.
  const band = templateBandDatabase(database, pathDatabase ?? undefined, snapshot.row.containerPageId, snapshot.workspaceId),
    templateProps = { session, pageId: snapshot.row.containerPageId, dataSourceId: snapshot.row.dataSourceId,
    ...band, properties, propertyCells: { environment: propertyCellEnvironment, valueContext: propertyValueContext },
    workspaceId: snapshot.workspaceId, onCommitProperties: propertyEditing?.onCommitProperties };
  // A template at its own address opens whole as its database's templates open it (StandaloneRowTemplates), its layout builder over it, leaving for its database once gone.
  if (snapshot.template && !aloneBlockId) return <>
      <StandaloneRowTemplates key={rowId} {...templateProps} whole={rowId}
        writable={canWrite && snapshot.databaseWritable !== false && !snapshot.holderLocked}
    pathDatabase={pathDatabase ?? undefined} onLeave={() => pushRoute(pathDatabase?.href ?? pageHref(snapshot.row.containerPageId))} />{layoutBuilder}</>;
  const templates = templatesListed ? <StandaloneRowTemplates {...templateProps} writable={templatesWritable} /> : null;
  if (aloneBlockId) {
    return <RowPageDatabaseAlone key={aloneBlockId} blockId={aloneBlockId} session={session} snapshot={snapshot} readOnly={!editable}
      rowTitle={titleWithClosedMentions(valueRow.title, valueRow.titleSpans) || rowPageUntitledName(snapshot)}
      pathDatabase={pathDatabase ?? undefined} onReturn={onClose} onRestore={rowMenu.restore} onDeleteForever={rowMenu.deleteForever}
      template={snapshot.template ? { ...band, viewing: !canWrite } : undefined}>
      {templates}
    </RowPageDatabaseAlone>;
  }
  // Its values' words take discussions as the table's and a peek's do.
  return (
    <CellCommentsProvider session={session} containerPageId={snapshot.row.containerPageId} workspaceId={snapshot.workspaceId}
      canEditPage={canWrite} canComment={snapshot.accessRole !== "view" && !snapshot.row.trashedAt} rowId={snapshot.row.id}>
    <RelatedDatabaseReadContext.Provider value={readRelatedDatabase}><DatabaseTaskRowsContext.Provider value={snapshot.taskDatabase === true}>
    <PageLayoutTabHolderContext.Provider value={tabHolder}><DatabaseStructureLockContext.Provider value={snapshot.databaseStructureLocked === true}>
    <ReadButtonCells.Provider value={snapshot.row.trashedAt ? null : propertyCellEnvironment ?? null}>
    <div data-standalone-row={snapshot.row.id}>
      <DatabaseRowPage mode={peek?.mode ?? "full"} properties={properties} snapshot={snapshot} pathDatabase={pathDatabase}
        sidePanelShown={analyticsDocked}
        propertyValueContext={propertyValueContext}
        valueRow={valueRow} editableRow={editable ? valueRow : undefined}
        // A text value typed in saves as the page's other values do, one write
        // after another and read again once they are all through: written each
        // at once and read back after each, a write landing late put back what
        // was typed before it.
        onRichTextChange={editable && propertyCellEnvironment ? (property, value, spans, read) => {
          const cellProperty = propertyCellEnvironment.snapshot.propertiesByDataSourceId[snapshot.row.dataSourceId]
            ?.find((candidate) => candidate.id === property.id);
          // A title goes over the one it was typed on, as it is typed (rowValuesKept.ts).
          if (cellProperty?.type === "title") return writeRowTitleAsRead.current?.(cellProperty, value, spans, read ?? null);
          if (cellProperty) void propertyCellEnvironment.operations.setTextValue?.(snapshot.row.id, cellProperty, value, propertyCellEnvironment.context, spans, read);
        } : undefined}
        propertyCellEnvironment={editable ? propertyCellEnvironment : undefined}
        propertyEditing={propertyEditing}
        onAddProperty={propertyEditing ? (type: PropertyType, name?: string, icon?: string) => {
          return writeNewRowPageProperty(newRowPageProperty(type, snapshot.row.dataSourceId, properties, name, icon, snapshot.wiki ? WIKI_NEW_PROPERTY_SETTINGS : undefined),
            propertyEditing.onCommitProperties);
        } : undefined}
        onPresentationChange={editable ? changePresentation : undefined}
        onClose={onClose} onOpenMode={(mode) => peek?.onOpenMode(mode)}
        onOpenComments={(detail) => discussions.open(detail)}
        onHistoryRestored={() => void load()}
        onUnarchive={snapshot.row.archivedAt ? rowMenu.unarchive : undefined} onRestore={snapshot.row.trashedAt ? rowMenu.restore : undefined}
        onDeleteForever={snapshot.row.trashedAt ? rowMenu.deleteForever : undefined}
        onOpenActions={(trigger, extras) => {
          if (pageMenu) setActions({ anchor: rowPageActionsAnchor(trigger), extras, lock });
          else rowMenu.openRowPageActions(snapshot.row.id, trigger, extras, lock);
        }}
        currentUserId={session.user.id} session={session} workspaceId={snapshot.workspaceId}
        bodyReadOnly={!editable}
        moveByKey={!pageMenu ? undefined : pageMove ? <PageMoveKey move={pageMove} locked={snapshot.row.locked && !snapshot.row.unlockedForMe} /> : null}
        onCreateTemplate={templatesWritable ? () => void requestDatabaseTemplate(snapshot.row.dataSourceId) : undefined}
        topBar={{
          onCopyLink: () => void copyLink(), onFavorite: (favorite) => void changeFavorite(favorite), lock,
          ...rowMenu.topBarUpdates(snapshot.row.id, analyticsDocked), onClosePanel: sidePanel.onClosePanel,
          discussionsDocked: sidePanel.discussionsDocked,
          ...(peek ? { onChangeMode: peek.onOpenMode } : {}),
        }} />
      <RowPageCommentsPanels discussions={discussions} pageId={snapshot.row.containerPageId} rowId={snapshot.row.id}
        docked={sidePanel.discussionsDocked} workspaceId={snapshot.workspaceId} organizationId={organizationId ?? undefined} session={session}
        canEditPage={snapshot.accessRole === "edit" || snapshot.accessRole === "full_access"}
        canComment={snapshot.accessRole !== "view" && !snapshot.row.trashedAt} onStatus={(message) => notify(message, "error")} />
      {actions && pageMenu ? pageMenu(actions.anchor, () => setActions(null), { canEdit: editable, suggesting: actions.extras.suggesting,
        openUpdates: rowMenu.topBarUpdates(snapshot.row.id, analyticsDocked).onOpenUpdates,
        style: editable ? { value: rowPageStyle(snapshot.row), onChange: (change) => void changePresentation(change) } :
          undefined }) :
        null}
      {rowMenu.rowPageActionsMenu}{rowMenu.rowContextMenu}{rowMenu.rowUpdatesPanel}
      {layoutBuilder}{templates}
    </div>
    </ReadButtonCells.Provider></DatabaseStructureLockContext.Provider></PageLayoutTabHolderContext.Provider>
    </DatabaseTaskRowsContext.Provider></RelatedDatabaseReadContext.Provider>
    </CellCommentsProvider>
  );
}
