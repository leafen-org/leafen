import { restoreDatabaseProperty } from "@/lib/databaseDeletedProperties";
import type { ProductStatusSink } from "@/lib/productStatus";
import { i18next } from "@/i18n";
import { useEffect, useMemo, useRef, type Dispatch, type MutableRefObject, type SetStateAction } from "react";
import { graphViewUpdates, type ContentGraph, type GraphOperation } from "@/contentGraph";
import { changingHere } from "@/lib/rowsChangedHere";
import { graphViewStepCommand, graphViewStepKey, graphViewStepOf, graphViewStepPages, typedOnViewStep, type HeldViewStep } from "@/lib/graphViewSteps";
import { TYPED_VALUE_MS, typingNow, typingRun } from "@/lib/valueSteps";
import type { GraphOperationChange } from "@/lib/nativeGraphAuthority";
import { sayGraphChangeRefusal } from "@/lib/graphChangeRefusal";
import { noteRefusedBlocks } from "@/lib/ygoRecoveryRefusedBlocks";
import type { BlockChangeWords } from "@/lib/blockChangesRefused";
import { changesReadWhole, collectAuthenticatedContentGraph as collectGraph, collectContentGraphChanges, withChangedRows, withSameItemsKept } from "@/lib/authenticatedContentGraph";
import { createNativeContentGraphWriteCoordinator } from "@/lib/nativeContentGraphWriteCoordinator";
import { showDrawnGraph } from "@/lib/blockChangeRemade";
import { advanceGraphRevision, readBehindShown, readNotBehind } from "@/lib/graphRevision";
import { keepContentGraphChange, sendContentGraphChange } from "@/lib/contentGraphSend";
import type { NativeGraphMutationOutbox } from "@/lib/nativePageMutationBrowser";
import { sayKeptChangeRefused } from "@/lib/keptChangeRefusalSaid";
import type { Session } from "@/types";
import { databasesAskedBy } from "@/components/database/computedReach";
import { rulesKeepSome } from "@/lib/computedLeftEmpty";
import { databasesAsked, databasesAskedOn, databasesCame } from "@/lib/databasesComing";
import { rowsLinkedAnew } from "@/lib/dependencyShiftShown";
import { dependencyShiftNoticesLeave, madeRowShiftStep, sayDependencyShift } from "@/lib/dependencyShiftNotice";
import { withCopiesOnTheirWay } from "@/lib/copiesOnTheirWay";
import { nothingReadAgain } from "@/lib/readDenial";
import { advanceContentGraphWriteScope, matchesContentGraphWriteScope, type ContentGraphWriteScope } from "./contentGraphWriteScope";
import { createPropertySteps, type PropertyConversionNotice, type PropertyStepPlace } from "./propertySteps";

export function useContentGraphWrites({
  conversionNotice,
  currentPageId,
  readGraph,
  graphRevision,
  mutationOutbox,
  onAccess,
  onDateCommand,
  onStep,
  onStepGone,
  isLatestStep,
  session,
  setGraph,
  setMessage,
  settleToolbarDataSources,
  onBodyEdited,
}: {
  /** A write made here, which tells whether it edits its page (usePageBodyEditing). */
  onBodyEdited?: (pageId: string, operations: readonly GraphOperation[]) => void;
  conversionNotice?: PropertyConversionNotice;
  currentPageId: string | null;
  /** The page's graph as drawn, which writes read as they are made. */
  readGraph: () => ContentGraph;
  graphRevision: MutableRefObject<number>;
  /**
   * The account's outbox, which its writes are sent through
   * (lib/contentGraphSend): they are kept in it as they are made, and a read
   * of a page waits for those it holds.
   */
  mutationOutbox?: NativeGraphMutationOutbox;
  /** Every complete reread refreshes the editor's current native authority. */
  onAccess: (canEdit: boolean, canSuggest: boolean) => void;
  /** A save's date command, with what it wrote: the key of the step it is, where dates shown ahead of it were one already. */
  onDateCommand?: (pageId: string, mutationId: string, operations: readonly GraphOperation[], landing?: boolean) => string | void;
  /** A change to properties or views, as a step of the page's ⌘Z; and one taken out again, refused by the server or taken back by a notice (`taken`). */
  onStep?: (key: string, step: (forward: boolean) => Promise<boolean>) => void;
  onStepGone?: (key: string, taken?: boolean) => void;
  /** Whether it is the history's last, nothing done or undone since: what is typed on joins it. */
  isLatestStep?: (key: string) => boolean;
  session: Session;
  setGraph: Dispatch<SetStateAction<ContentGraph>>;
  setMessage: ProductStatusSink;
  settleToolbarDataSources: (operations: readonly GraphOperation[]) => void;
}) {
  const bodyEdited = useRef(onBodyEdited);
  bodyEdited.current = onBodyEdited;
  // Each write — sent at once or gathered first (a table's cells as they are
  // typed) — may edit its page (graphWritePageEdit.ts).
  const noteBodyEdit = (pageId: string, operations: readonly GraphOperation[]) => bodyEdited.current?.(pageId, operations);
  const scopeRef = useRef<ContentGraphWriteScope>({
    generation: 0,
    pageId: null,
    principalId: "",
    sessionIdentity: "",
  });
  // Writes read the graph the user saw when they changed it.
  const readRef = useRef(readGraph);
  readRef.current = readGraph;
  const graphRef = useRef({ get current() { return readRef.current(); } }).current;
  scopeRef.current = advanceContentGraphWriteScope(scopeRef.current, {
    pageId: currentPageId,
    principalId: session.user.id,
    sessionIdentity: session.token,
  });
  // The page left for another takes the notices of dates moved on it with it.
  useEffect(() => () => dependencyShiftNoticesLeave(currentPageId), [currentPageId]);
  // And the databases it waited for.
  useEffect(() => () => { if (currentPageId) databasesCame(currentPageId); }, [currentPageId]);
  return useMemo(() => {
    const isCurrentPage = (pageId: string, generation: number) => (
      matchesContentGraphWriteScope(scopeRef.current, generation, pageId)
    );
    const isCurrentGeneration = (generation: number) => scopeRef.current.generation === generation;
    // The page whose ⌘Z takes a write's steps: the one it went to, while shown, or the page shown
    // for one sent to the source of a database it shows linked.
    const stepPageOf = (pageId: string, generation: number) => {
      const shown = scopeRef.current.pageId;
      if (isCurrentPage(pageId, generation)) return pageId;
      return shown && isCurrentPage(shown, generation) && graphRef.current.dataSources.some((source) => source.pageId === pageId) ? shown : null;
    };
    // Where a write to `pageId` stands for its steps (stepPageOf), or null where no page shown takes them.
    const placeOf = (pageId: string, generation: number): PropertyStepPlace | null => {
      const shown = stepPageOf(pageId, generation);
      return shown ? { shown, holder: pageId, isCurrent: () => isCurrentPage(shown, generation) } : null;
    };
    const coordinator = createNativeContentGraphWriteCoordinator({
      captureGeneration: () => scopeRef.current.generation,
      onFailure: async (error, failedPageId, operations, generation, wordsRode) => {
		if (!isCurrentGeneration(generation)) return;
        settleToolbarDataSources(operations);
        // A property change the server refused says why; text refused with a block change, its room (graphChangeRefusal.ts).
        sayGraphChangeRefusal(setMessage, error, operations, wordsRode, failedPageId);
        // Its new lines' words stay in the page's copy here, and are offered to copy as the app next starts.
        noteRefusedBlocks(session.user.id, { error, pageId: failedPageId, written: { operations } });
        const visiblePageId = scopeRef.current.pageId;
        // Read again once what was made after it is answered (readSettled), not before: a read that stood in for the
        // page took the lines still waiting to be sent, and what was typed in them, off the screen.
        if (visiblePageId) void rereadGraph(visiblePageId);
      },
      onKept: (pageId, operations, generation, outcome, mutationId) => {
        if (!isCurrentGeneration(generation)) return;
        settleToolbarDataSources(operations);
        setMessage(i18next.t(outcome === "kept" ? "syncStatusBadge:status.offlineChangesSaved" : "syncStatusBadge:status.contentSaved"));
        // A date edit kept locally can be undone behind it in the same outbox.
        // The server supplies the actual inverse when these writes reach it —
        // none for a row they make, whose dates are its making's: taken for a
        // date edit, it stood over the row's own step and ⌘Z did nothing.
        if (operations.some((operation) => operation.kind === "upsertRow" && operation.row.existing
          && Object.values(operation.row.values).some((value) => value.type === "date"))) onDateCommand?.(pageId, mutationId, operations);
        // So can a link kept so, whose step puts back the dates it is found to have moved (rowsLinkedAnew).
        else if (rowsLinkedAnew(operations).length) onDateCommand?.(pageId, mutationId, operations, true);
      },
      ...(mutationOutbox ? { pagesWaiting: mutationOutbox.graphPagesWaiting } : {}),
      onQueued: (_pageId, generation) => {
		if (isCurrentGeneration(generation)) setMessage(i18next.t("syncStatusBadge:status.contentSavePending"));
      },
      onSaved: (pageId, operations, receipt, generation) => {
		if (!isCurrentGeneration(generation)) return;
		if (isCurrentPage(pageId, generation)) advanceGraphRevision(graphRevision, receipt.graphRevision);
        settleToolbarDataSources(operations);
        setMessage(i18next.t("syncStatusBadge:status.contentSaved"));
        const dateStep = receipt.dateCommand ? onDateCommand?.(pageId, receipt.dateCommand, operations) : undefined;
        // Copies of a deleted synced original stayed on pages this person
        // can't change, as "Unsync all" says of its own.
        if (receipt.keptSyncedCopies) {
          conversionNotice?.notify(i18next.t("blockItem:synced.unsyncAllKept", { count: receipt.keptSyncedCopies }), "error");
        }
        // This receipt may include peer content the optimistic writer never
        // saw. Its cursor alone does not mean that local projection is current.
        if (receipt.mergedBlockContent && isCurrentPage(pageId, generation)) void reread(pageId);
        // The server moved dependent tasks' dates with this one, or with a
        // link it drew: they show at once, said so with a step back that
        // takes the link back too; what it changed at a relation's or a dependency's
        // other end shows too. Rows this person may not change stayed, which
        // the notice adds; with none moved it says only that, with no step
        // back. The step back is this page's, while it is shown
        // and its history holds the step — a row it made, that making (madeRowShiftStep).
        if (receipt.dependencyShifts && isCurrentPage(pageId, generation)) {
          void reread(pageId);
          const command = receipt.dateCommand;
          if (conversionNotice) sayDependencyShift({ notify: conversionNotice.notify, pageId, count: receipt.dependencyShifts, tasks: receipt.dependencyShiftTasks, denied: receipt.dependencyShiftsDenied,
            step: command ? { key: dateStep || `${pageId}/${command}`, shown: () => isCurrentPage(pageId, generation), back: async () => {
              if (await coordinator.commit(pageId, [{ kind: "restoreDateCommand", dateRestore: { mutationId: command, forward: false } }])) await reread(pageId);
            } } : madeRowShiftStep(operations, () => isCurrentPage(pageId, generation)) });
        } else if ((receipt.relatedChanges || receipt.counts.dependencyEdges > 0
          // A property deleted takes the other of a dependency pair with it.
          || operations.some((operation) => operation.kind === "deleteProperty"))
          && isCurrentPage(pageId, generation)) void reread(pageId);
        if (!receipt.dependencyShifts && receipt.dependencyShiftsDenied && isCurrentPage(pageId, generation) && conversionNotice) {
          sayDependencyShift({ notify: conversionNotice.notify, pageId, count: 0, tasks: receipt.dependencyShiftTasks, denied: receipt.dependencyShiftsDenied });
        }
        // A property type change converted cells on the server; reread them
        // and offer to undo the change (propertySteps.ts). A relation may target another page's
        // database, which the page graph shows only once reread, and so may a formula or rollup begin to read one (lib/databasesComing.ts),
        // or what its reader may not see, which only the server says (lib/computedLeftEmpty.ts).
        const conversions = receipt.propertyConversions ?? [];
        const reachesOut = operations.some((operation) => operation.kind === "upsertProperty" && (operation.property.type === "relation"
          || (operation.property.type === "formula" || operation.property.type === "rollup")
            && (rulesKeepSome(graphRef.current) || databasesAskedOn(placeOf(pageId, generation)?.shown ?? "").length > 0)));
        // Its cells convert on the page holding it, a linked database's source; the page shown is read again.
        const place = conversions.length || reachesOut ? placeOf(pageId, generation) : null;
        if (!place) return;
        // The complete graph, so rows do not blink out while later windows
        // load, read once the writes made meanwhile are saved (rereadGraph):
        // read at once, it was the page from before the view's column for a
        // new relation, which the view then showed, and the next column
        // added was refused as a view changed elsewhere.
        const read = rereadGraph(place.shown);
        if (conversions.length) propertySteps.converted(place, conversions, read);
      },
      keep: mutationOutbox ? (pageId, mutationId, operations, text, ahead) => (
        keepContentGraphChange(mutationOutbox, pageId, mutationId, operations, text, ahead).catch(() => undefined)
      ) : undefined,
      // A change is kept in the outbox first and goes out after every older one, waiting there for a server out of
      // reach, on screen; refused for naming what the page doesn't hold, it is made again there (blockChangeRemade.ts).
      write: (pageId, mutationId, operations, signal, text) => sendContentGraphChange(session, pageId, operations, { mutationId, signal, ...text }),
    });
    const propertySteps = createPropertySteps({
      session, graph: () => graphRef.current, setGraph: changingHere(setGraph), commit: coordinator.commit, holding: coordinator.holding,
      reread: (pageId) => rereadGraph(pageId), record: onStep, drop: onStepGone, notice: conversionNotice,
    });
    // A kept change the server refused once it could be reached is said (keptChangeRefusalSaid.ts), and the page shown
    // shows what the server holds.
    const stopDrawn = showDrawnGraph((pageId) => scopeRef.current.pageId === pageId ? graphRef.current : null);
    const stopLane = mutationOutbox?.subscribeGraphLane((event) => {
      if (event.kind === "merged" && event.pageId === scopeRef.current.pageId) {
        void reread(event.pageId);
        return;
      }
      if (event.kind !== "rejected") return;
      const shown = event.pageId === scopeRef.current.pageId;
      sayKeptChangeRefused(session, event, shown, setMessage);
      if (shown) void reread(event.pageId);
    });
    // After the server changes a page on its own, publish the page's complete graph so the editor shows what the server now holds,
    // once it holds the reader's own changes too; one a later change drawn meanwhile left behind is read again (lib/graphRevision.ts).
    // Without the server, or with the page gone, it reads nothing, as does `follow` (lib/readDenial.ts): what only starts them holds no refusal unheard.
    const rereadGraph = async (pageId: string) => {
      const generation = scopeRef.current.generation;
      let brought: readonly string[] = [];
      const refreshed = await readNotBehind(graphRevision, () => coordinator.readSettled(pageId, () => {
        brought = databasesAskedOn(pageId);
        return collectGraph(session, pageId, null, () => isCurrentPage(pageId, generation));
      }).catch(nothingReadAgain));
      if (!refreshed || !isCurrentPage(pageId, generation)) return null;
      // Copies drawn here that the server is still making stay (copiesOnTheirWay.ts).
      setGraph((current) => withSameItemsKept(current, withCopiesOnTheirWay(refreshed.graph)));
      databasesCame(pageId, brought);
      graphRevision.current = refreshed.snapshotRevision;
      onAccess(refreshed.canEdit !== false, refreshed.canSuggest === true);
      return refreshed.graph;
    };
    const reread = async (pageId: string) => (await rereadGraph(pageId)) !== null;
    // The page's changes after the position it shows, read as the room tells
    // of them: the rows they alone changed, and its databases when they
    // changed those, when they say so, else the whole graph. The position is
    // the one shown once this tab's own writes settled, kept ones too and
    // those kept before its reload ("own"); another tab's kept in the outbox
    // since come through the room once saved. One a later position drawn meanwhile left behind draws nothing (lib/graphRevision.ts).
    const follow = async (pageId: string) => {
      const generation = scopeRef.current.generation;
      const read = await coordinator.readSettled(pageId, () => collectContentGraphChanges(
        session, pageId, graphRevision.current, () => isCurrentPage(pageId, generation),
      ), "own").catch(nothingReadAgain);
      if (!read || !isCurrentPage(pageId, generation)) return false;
      if (readBehindShown(graphRevision, read.snapshotRevision)) return true;
      // Databases it shows now whose rows it doesn't hold, or a block after one it doesn't hold, come with the whole graph.
      if (read.changes && changesReadWhole(graphRef.current, read.changes)) return reread(pageId);
      if (read.changes === null) setGraph((current) => withSameItemsKept(current, withCopiesOnTheirWay(read.graph)));
      else { const { changes } = read; setGraph((current) => withChangedRows(current, changes)); }
      graphRevision.current = read.snapshotRevision;
      onAccess(read.canEdit !== false, read.canSuggest === true);
      return true;
    };
    // A write's run sent after another is read against the graph it was made on (`madeOn`, persistGraphOperationRuns),
    // not the screen, which shows the write by then: its views would go as changes from themselves.
    // Its properties deleted, made and given another type are steps of ⌘Z as it is sent (propertySteps.ts),
    // but where it is itself part of a step (`steps`).
    const send = (pageId: string, operations: GraphOperation[], madeOn?: ContentGraph, steps = true) => {
      noteBodyEdit(pageId, operations);
      const made = madeOn ?? graphRef.current;
      const shownOn = placeOf(pageId, scopeRef.current.generation)?.shown;
      if (shownOn) databasesAsked(shownOn, databasesAskedBy(made, operations));
      const written = coordinator.commit(pageId, graphViewUpdates(made, operations));
      const place = steps ? placeOf(pageId, scopeRef.current.generation) : null;
      if (place) propertySteps.sent(place, operations, made, written);
      return written;
    };
    const commit = (pageId: string, operations: GraphOperation[], madeOn?: ContentGraph) => send(pageId, operations, madeOn);
    // A person's change to a database's views — a view made, with the
    // properties made for it, or a view's settings — is one step of the
    // page's ⌘Z from its press on (lib/graphViewSteps), as a property's is,
    // and none once refused: its properties made are no
    // step of their own, and a change a program makes for them (a column
    // placed for a property just made) is sent with commit instead. One sent
    // page by page is one step (`change`), there with its first run and settled by its last; a setting typed in a field,
    // as a filter's value, is one step however often it is saved (typingRun).
    let viewStepsSent = 0, typed: { key: string; held: HeldViewStep; at: number; run: number } | null = null;
    const runsSent = new WeakMap<readonly GraphOperation[], (taken: boolean) => void>();
    const commitViewStep = (pageId: string, operations: GraphOperation[], madeOn?: ContentGraph, change?: GraphOperationChange) => {
      const generation = scopeRef.current.generation;
      const whole = change ?? { graph: madeOn ?? graphRef.current, pageId, operations };
      const run = send(pageId, operations, madeOn, false);
      let settle = change && runsSent.get(change.operations);
      const first = !settle;
      const written = change ? new Promise<boolean>((resolve) => { if (first) runsSent.set(change.operations, settle = resolve); }) : run;
      if (change) void run.then((taken) => { if (!taken || change.last) settle!(taken); });
      const step = first ? graphViewStepOf(whole.graph, whole.operations) : null;
      const pages = step && graphViewStepPages(whole.graph, whole.pageId ?? pageId, whole.operations, step);
      if (!step || !pages || !isCurrentPage(pages.views, generation)) return run;
      const typing = typingNow() ? typingRun() : null, last = typed;
      const typedOn = last && last.run === typing && Date.now() - last.at < TYPED_VALUE_MS && isLatestStep?.(last.key) ? typedOnViewStep(last.held, step) : null;
      if (typedOn) {
        last!.at = Date.now();
        void written.then((taken) => { if (!taken) typedOn(); });
        return run;
      }
      viewStepsSent += 1;
      const key = graphViewStepKey(step, viewStepsSent), held: HeldViewStep = { step };
      typed = typing === null ? null : { key, held, at: Date.now(), run: typing };
      const placed = (holder: string): PropertyStepPlace => ({ shown: pages.views, holder, isCurrent: () => isCurrentPage(pages.views, generation) });
      onStep?.(key, graphViewStepCommand(held, whole.operations, pages, {
        graph: () => graphRef.current, setGraph: changingHere(setGraph),
        // Its writes go behind the change's own in the order made; only one sent in parts, or making properties, is waited for.
        ...(change || step.madeProperties.length ? { sent: () => propertySteps.holding(placed(pages.views), () => written) } : {}),
        restoreProperty: (holder, id) => propertySteps.holding(placed(holder), () => restoreDatabaseProperty(session, holder, id, true)),
        commitViews: (writes) => coordinator.commit(pages.views, writes),
        unmakeProperties: (ids, holder) => propertySteps.unmakeProperties(placed(holder), ids),
        reread: async () => { if (isCurrentPage(pages.views, generation)) await rereadGraph(pages.views); },
      }));
      void written.then((taken) => { if (!taken) onStepGone?.(key); });
      return run;
    };
    return {
      ...coordinator,
      dispose: () => {
        stopLane?.();
        stopDrawn();
        coordinator.dispose();
      },
      commit,
      commitViewStep,
      // The writes of a step being taken back or made again, which make no step of their own (sourceLinkStep.ts).
      commitStepping: (pageId: string, operations: GraphOperation[]) => send(pageId, operations, undefined, false),
      queue: (pageId: string, operations: GraphOperation[], soon?: boolean, words?: BlockChangeWords) => {
        noteBodyEdit(pageId, operations);
        return coordinator.queue(pageId, graphViewUpdates(graphRef.current, operations), soon, false, words);
      },
      reread,
      follow,
    };
  }, [conversionNotice, graphRevision, mutationOutbox, onAccess, onDateCommand, onStep, onStepGone, session, setGraph, setMessage, settleToolbarDataSources]);
}
