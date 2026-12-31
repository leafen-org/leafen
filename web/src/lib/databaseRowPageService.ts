import { newId } from "@/lib/ids";
import {
  deleteDatabaseRowPagePermanently,
  duplicateDatabaseRowPage,
  moveDatabaseRowPage,
  readDatabaseRowPage,
  restoreDatabaseRowPage,
  setDatabaseRowPageLockForMe,
  setDatabaseRowPageFavorite,
  trashDatabaseRowPage,
} from "@/databaseRowPageApi";
import {
  type DatabaseRowPageActionInput,
  type DatabaseRowPageActionResponse,
  type DatabaseRowPagePresentationInput,
  type DatabaseRowPageSnapshot,
} from "@/databaseRowPageWire.generated";
import type { Session } from "@/types";
import { lastRead } from "./contentGraphCollection";
import { readGraphAhead } from "./graphReadAhead";
import { keepRowPage } from "./keptRowPage";
import { keptSentFor } from "./keptSentFor";
import { itemHeldForNow, whenItemLetGo } from "./itemHeld";
import { lockForMeShownFirst, withUnlockedForMe } from "./lockForMeShownFirst";
import { rowLockShownFirst, withRowLockPressed } from "./rowPageLockShownFirst";
import { sendTypedPageTitles } from "./pageKindChange";
import { rowRevisionAfterKeptWrites, sentOnRowAsRead } from "./rowActionAsRead";
import { sendUntilAnswered } from "./nativeTrashLifecycle";
import { rowMoveUndoes, sendRowMove, type RowMoveSending } from "./rowMoveKept";
import { rowPageInPlaceWithKept, rowPageWithKept, sendRowLock, sendRowPresentation } from "./rowValuesKept";

export type DatabaseRowPageOpenMode = "side" | "center" | "full";

export type DatabaseRowPageService = ReturnType<typeof createDatabaseRowPageService>;

function sessionIdentity(session: Session) {
  return session.sessionId ?? `${session.user.id}:${session.token}`;
}

function actionRequestId(action: string, rowId: string) {
  return `${action}:${rowId}:${newId()}`;
}

/**
 * Where a database page moves: another database, or out as a sub-page; a
 * page without an ID is the top of `teamspaceId`'s teamspace, or of the
 * mover's private pages when it is "" — with neither, of the place its
 * database is in.
 */
/** Where a row's move takes it; `position`, in a database, is its place among the rows, after the last without one. */
export type DatabaseRowMoveDestination = { kind: "database" | "page"; id: string; teamspaceId?: string; position?: string };

function actionKey(action: string, rowId: string, target?: DatabaseRowMoveDestination, accepted: string[] = []) {
  const destination = target ? `${target.kind}:${target.id}:${target.teamspaceId ?? "\u0000"}` : "";
  return `${action}\u0000${rowId}\u0000${destination}\u0000${[...accepted].sort().join("\u0000")}`;
}

// A page target without an ID is the top of the place it names. A page chosen
// in the Move to menu takes the row out of its database.
function moveTargetInput(target: DatabaseRowMoveDestination) {
  if (target.kind === "page") {
    if (target.id) return { targetPageId: target.id, leaveDatabase: true };
    return { targetTopLevel: true, leaveDatabase: true, ...(target.teamspaceId === undefined ? {} : { targetTeamspaceId: target.teamspaceId }) };
  }
  return { targetDataSourceId: target.id, ...(target.position ? { position: target.position } : {}) };
}

function isUncertainActionFailure(error: unknown) {
  return error instanceof Error
    && (error.name === "LeafenTransportError" || error.name === "AbortError");
}

/**
 * A row page's next window with what was read of it before. A change to the
 * row, its body or its database while it is read doesn't start the read over,
 * as a page's graph's doesn't (contentGraphCollection.ts): the window after it
 * reads the page as it is then, a block met twice (moved past the cursor)
 * counts as last read, the row and what may be done with it are as last read,
 * and the read keeps its first window's revisions, behind the change
 * (2026-11-14: a row page of 161 blocks opened while another person renamed a
 * row of its database every 60 ms failed six reads in a row and closed).
 */
function appendSnapshot(
  first: DatabaseRowPageSnapshot,
  next: DatabaseRowPageSnapshot,
) {
  if (next.row.id !== first.row.id) {
    throw new Error("Database row page continuation read another row.");
  }
  return {
    ...next,
    snapshotIdentity: first.snapshotIdentity,
    containerSnapshotRevision: Math.min(first.containerSnapshotRevision, next.containerSnapshotRevision),
    bodySnapshotRevision: Math.min(first.bodySnapshotRevision, next.bodySnapshotRevision),
    body: lastRead([...first.body, ...next.body], (block) => block.id),
  };
}

export function createDatabaseRowPageService(
  session: Session,
  publish: (snapshot: DatabaseRowPageSnapshot) => void,
) {
  const ownerSessionIdentity = sessionIdentity(session);
  // Every read is numbered; a row's newest read is the one that counts for it.
  let requestGeneration = 0;
  let disposed = false;
  const actionControllers = new Set<AbortController>();
  const actionInflight = new Map<string, Promise<DatabaseRowPageActionResponse | null>>();
  const pendingActionInputs = new Map<string, DatabaseRowPageActionInput>();
  // Reads by row: a row's read leaves another row's alone, as a newer read of
  // the same row supersedes an older one. A row's menu, a comment on it and
  // what its menu does read that row beside the opened row's read, which goes
  // on (2026-11-22: a right-click on another row, and its menu's favorite,
  // aborted the open peek's read and took its place, the peek drawn as being
  // read again). The view draws its opened row from that row's own read
  // (useRowPageReads).
  const reads = new Map<string, { controller: AbortController; promise: Promise<DatabaseRowPageSnapshot | null> }>();
  const newestRead = new Map<string, number>();
  const newestOf = (rowId: string) => newestRead.get(rowId) ?? 0;
  const alive = () => !disposed && ownerSessionIdentity === sessionIdentity(session);
  // A row action refused as the row changed since its read goes again on it read again (rowActionAsRead.ts).
  const readAgain = (rowId: string, signal?: AbortSignal) => () => rowRevisionAfterKeptWrites(session, rowId, signal);
  let currentSnapshot: DatabaseRowPageSnapshot | null = null;
  // The person's own unlock and the lock for everyone as last pressed, drawn
  // over every read of its page until the server has them, and the page as last drawn here.
  let held: { rowId: string; unlocked: boolean; press: object } | null = null;
  let lastShown: DatabaseRowPageSnapshot | null = null;
  const show = (snapshot: DatabaseRowPageSnapshot) => {
    lastShown = snapshot;
    publish(withRowLockPressed(held?.rowId === snapshot.row.id ? withUnlockedForMe(snapshot, held.unlocked) : snapshot));
  };

  const currentGeneration = () => requestGeneration;

  async function readCompleteSnapshot(
    rowId: string,
    signal: AbortSignal,
    isCurrent: () => boolean,
  ) {
    // A row page's body is read window by window to its end, however long
    // (2026-10-13: past 1 MiB together it failed to open). One not drawn yet
    // opens as it stands while its database's page has blocks on their way.
    const underMove = lastShown?.row.id !== rowId;
    let snapshot = await readDatabaseRowPage(session, rowId, { signal, underMove });
    if (!isCurrent()) return null;
    while (snapshot.hasMore) {
      if (!snapshot.nextCursor) throw new Error("Database row page continuation is missing.");
      const next = await readDatabaseRowPage(session, rowId, {
        cursor: snapshot.nextCursor,
        signal, underMove,
      });
      if (!isCurrent()) return null;
      snapshot = appendSnapshot(snapshot, next);
    }
    return snapshot;
  }

  function refresh(rowId: string) {
    const inflight = reads.get(rowId);
    if (inflight) return inflight.promise;
    requestGeneration += 1;
    const generation = requestGeneration;
    newestRead.set(rowId, generation);
    const controller = new AbortController();
    const isCurrent = () => !controller.signal.aborted && alive() && newestOf(rowId) === generation;
    const promise = readCompleteSnapshot(rowId, controller.signal, isCurrent)
      .then(async (read) => {
        if (!read || !isCurrent()) return null;
        // Shown with what this device keeps of the row for the server on top
        // (rowValuesKept.ts), and kept here as the server read it.
        const snapshot = await rowPageWithKept(session, read);
        if (!isCurrent()) return null;
        currentSnapshot = snapshot;
        show(snapshot);
        if (!itemHeldForNow(read)) keepRowPage(session, read);
        return snapshot;
      }, async (error: unknown) => {
        // Without the server the page shows as kept here, and the read still
        // fails, so it is read again once the server answers (useRowPageRead).
        const kept = await rowPageInPlaceWithKept(session, rowId, error);
        if (kept && isCurrent()) show(kept);
        throw error;
      })
      .finally(() => {
        if (reads.get(rowId)?.promise === promise) reads.delete(rowId);
      });
    reads.set(rowId, { controller, promise });
    return promise;
  }

  async function setFavorite(rowId: string, favorite: boolean) {
    const snapshot = await refresh(rowId);
    if (!snapshot || !alive()) return null;
    const generation = newestOf(rowId);
    const controller = new AbortController();
    actionControllers.add(controller);
    try {
      await sentOnRowAsRead((sent) => setDatabaseRowPageFavorite(session, rowId, sent, controller.signal), {
        favorite,
        expectedAuthorityRevision: snapshot.row.authorityRevision,
      }, readAgain(rowId, controller.signal), { signal: controller.signal });
    } finally {
      actionControllers.delete(controller);
    }
    if (newestOf(rowId) !== generation || !alive()) return null;
    currentSnapshot = { ...snapshot, row: { ...snapshot.row, favorite } };
    show(currentSnapshot);
    return currentSnapshot;
  }

  // An icon or cover shows on the open page at the press and is kept in the
  // outbox behind the row's other changes, its making among them, on the page
  // holding its database (rowValuesKept.ts); the page is read again once it went.
  async function setPresentation(rowId: string, change: Omit<DatabaseRowPagePresentationInput, "expectedAuthorityRevision">, pageId?: string | null) {
    const drawn = lastShown?.row.id === rowId ? lastShown : null;
    if (drawn) show({ ...drawn, row: { ...drawn.row, ...change } as DatabaseRowPageSnapshot["row"] });
    const controller = new AbortController();
    actionControllers.add(controller);
    try {
      await sendRowPresentation(session, rowId, change, pageId ?? drawn?.row.containerPageId, controller.signal);
    } finally {
      actionControllers.delete(controller);
    }
    if (!alive()) return null;
    currentSnapshot = null;
    return refresh(rowId);
  }

  // Locking the page for everyone, or unlocking it, shows at the press over
  // `shown`, the page as the view draws it (rowPageLockShownFirst.ts), and is
  // kept in the outbox in the order pressed (rowValuesKept.ts sendRowLock); the
  // page is read again once the server has it, after any read begun before.
  async function setLock(rowId: string, locked: boolean, shown?: DatabaseRowPageSnapshot | null) {
    if (shown?.row.id === rowId) lastShown = shown;
    const drawn = lastShown?.row.id === rowId && lastShown.row.authorityRevision > 0 ? lastShown : await refresh(rowId);
    if (!drawn || !alive()) return null;
    const after: { read: DatabaseRowPageSnapshot | null } = { read: null };
    const done = await rowLockShownFirst(drawn.row, locked, session.user.id, {
      show: () => { if (lastShown?.row.id === rowId) show(lastShown); },
      write: () => sendRowLock(session, rowId, locked, drawn.row.containerPageId),
      readAgain: async () => {
        if (!alive()) return;
        await reads.get(rowId)?.promise.catch(() => null);
        currentSnapshot = null;
        after.read = await refresh(rowId);
      },
    });
    // Read again or not, the lock is the server's: the views read theirs (useDatabaseRowActions.ts).
    return done && alive() ? after.read ?? drawn : null;
  }

  // Unlocking the page for oneself, or locking it again, shows at the press
  // over `shown`, the page as the view draws it (lockForMeShownFirst.ts); the
  // page is read again once the server has it, after any read begun before.
  async function setLockForMe(rowId: string, unlocked: boolean, shown?: DatabaseRowPageSnapshot | null) {
    const press = {};
    if (shown?.row.id === rowId) lastShown = shown;
    try {
      const done = await lockForMeShownFirst(rowId, unlocked, {
        show: (value) => {
          held = { rowId, unlocked: value, press };
          if (lastShown?.row.id === rowId) show(lastShown);
        },
        write: (ending) => setDatabaseRowPageLockForMe(session, rowId, { unlocked, ...ending }),
      });
      if (!done || !alive()) return null;
      const going = reads.get(rowId);
      if (going) await going.promise.catch(() => null);
      currentSnapshot = null;
      return await refresh(rowId);
    } finally {
      if (held?.press === press) held = null;
    }
  }

  // The values the target cannot hold, asked only where a move was refused for one that would go for good
  // (rowPagesMove.ts): the mover accepts dropping them by naming their properties in the move itself.
  async function previewMove(rowId: string, target: DatabaseRowMoveDestination) {
    const snapshot = await refresh(rowId);
    if (!snapshot || !alive()) throw new Error("Database row move preview was superseded.");
    const controller = new AbortController();
    actionControllers.add(controller);
    try {
      const result = await sentOnRowAsRead((sent) => moveDatabaseRowPage(session, rowId, sent, controller.signal), {
        requestId: actionRequestId("move-preview", rowId),
        expectedAuthorityRevision: snapshot.row.authorityRevision,
        ...moveTargetInput(target),
        preview: true,
      }, readAgain(rowId, controller.signal), { signal: controller.signal });
      return result.droppedProperties ?? [];
    } finally {
      actionControllers.delete(controller);
    }
  }

  // A row's page moved is kept in the outbox and sent in turn by the row's
  // move route (rowMoveKept.ts), behind a title typed before it, sent now:
  // moved out as a page, or into another database, a wiki's page goes after
  // it (pageKindChange.ts). The outbox sends the two in the order handed in.
  // As a step of a page's history (`step`), what the move it takes back made goes with it. What another database can't hold
  // waits for the row's return, asked about by no one; a server a release older, which keeps none, refuses it unless named.
  async function move(rowId: string, target: DatabaseRowMoveDestination, acceptDroppedPropertyIds: string[], sending: RowMoveSending = {}) {
    if (!alive()) return null;
    sendTypedPageTitles();
    const pageId = sending.pageId ?? (currentSnapshot?.row.id === rowId ? currentSnapshot.row.containerPageId : null);
    return sendRowMove(session, rowId, { ...moveTargetInput(target), ...rowMoveUndoes(rowId, sending.step),
      ...(target.kind === "database" ? { acceptDroppedComingBack: true } : {}),
      ...(acceptDroppedPropertyIds.length ? { acceptDroppedPropertyIds } : {}) }, { ...sending, pageId });
  }

  function runAction(
    rowId: string,
    action: "duplicate" | "trash" | "restore" | "deletePermanently",
    target?: DatabaseRowMoveDestination,
    acceptDroppedPropertyIds: string[] = [],
  ) {
    const key = actionKey(action, rowId, target, acceptDroppedPropertyIds);
    const inflight = actionInflight.get(key);
    if (inflight) return inflight;
    const request = (async () => {
      let snapshot = await refresh(rowId);
      // A copy is of the row as the server holds it, once what this device wrote of it went (keptSentFor).
      if (snapshot && action === "duplicate" && await keptSentFor(session, snapshot.row.containerPageId)) snapshot = await refresh(rowId);
      if (!snapshot || !alive()) return null;
      const generation = newestOf(rowId);
      const controller = new AbortController();
      actionControllers.add(controller);
      const input = pendingActionInputs.get(key) ?? {
        requestId: actionRequestId(action, rowId),
        expectedAuthorityRevision: snapshot.row.authorityRevision,
        ...(target ? moveTargetInput(target) : {}),
        ...(acceptDroppedPropertyIds.length > 0 ? { acceptDroppedPropertyIds } : {}),
      };
      pendingActionInputs.set(key, input);
      const operation = {
        duplicate: duplicateDatabaseRowPage,
        trash: trashDatabaseRowPage,
        restore: restoreDatabaseRowPage,
        deletePermanently: deleteDatabaseRowPagePermanently,
      }[action];
      const send = (sent: DatabaseRowPageActionInput) => operation(session, rowId, sent, controller.signal);
      try {
        // The input kept for a send whose answer was lost is the one sent last; a permanent deletion, which the
        // server decides first, isn't sent again on the row read again: it waits for the server, found gone
        // then having gone with the first (sendUntilAnswered).
        const result = action === "deletePermanently" ? await sendUntilAnswered(() => send(input), controller.signal) ?? null : await sentOnRowAsRead(send, input,
          readAgain(rowId, controller.signal), { signal: controller.signal, resent: (sent) => pendingActionInputs.set(key, sent) });
        pendingActionInputs.delete(key);
        return newestOf(rowId) === generation && alive() ? result : null;
      } catch (error) {
        if (!isUncertainActionFailure(error)) pendingActionInputs.delete(key);
        throw error;
      } finally {
        actionControllers.delete(controller);
      }
    })();
    actionInflight.set(key, request);
    const clear = () => {
      if (actionInflight.get(key) === request) actionInflight.delete(key);
    };
    request.then(clear, clear);
    return request;
  }

  return Object.freeze({
    identity: ownerSessionIdentity,
    currentGeneration,
    refresh,
    /** Calls back once nothing holds the row's page (itemHeld.ts). */
    whenLetGo: (rowId: string, letGo: () => void) => whenItemLetGo(session, rowId, letGo),
    /** Starts reading the row page's body as its page is read (graphReadAhead.ts). */
    readBodyAhead: (rowId: string) => readGraphAhead(session, rowId),
    setFavorite,
    setPresentation,
    setLock,
    setLockForMe,
    duplicate: (rowId: string) => runAction(rowId, "duplicate"),
    previewMove,
    move: (rowId: string, target: DatabaseRowMoveDestination, acceptDroppedPropertyIds: string[] = [], sending?: RowMoveSending) =>
      move(rowId, target, acceptDroppedPropertyIds, sending),
    // Trash state changes the row page's revision, so it is read again.
    trash: async (rowId: string) => {
      const result = await runAction(rowId, "trash");
      if (currentSnapshot?.row.id === rowId) currentSnapshot = null;
      return result;
    },
    restore: async (rowId: string) => {
      const result = await runAction(rowId, "restore");
      if (currentSnapshot?.row.id === rowId) currentSnapshot = null;
      if (newestRead.has(rowId)) await refresh(rowId);
      return result;
    },
    deletePermanently: (rowId: string) => runAction(rowId, "deletePermanently"),
    dispose() {
      disposed = true;
      requestGeneration += 1;
      for (const { controller } of reads.values()) controller.abort();
      reads.clear();
      newestRead.clear();
      for (const controller of actionControllers) controller.abort();
      actionControllers.clear();
      actionInflight.clear();
      pendingActionInputs.clear();
      currentSnapshot = null;
      held = null;
      lastShown = null;
    },
  });
}
