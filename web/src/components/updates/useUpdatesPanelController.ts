import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/api";
import {
  commentBounds,
  type NotificationInboxRecord,
  type NotificationInboxResponse,
  type NotificationReadInput,
  type NotificationReadSettlement,
} from "@/commentWire.generated";
import { newId } from "@/lib/ids";
import { announceNoticeArrival, announceOwnUnreadChange, onNoticeArrival, onUnreadCountChange } from "@/lib/noticeArrivals";
import { holdOwnWrite, readAfterOwnWrites } from "@/lib/ownWritesInFlight";
import { useListHoldUnderPointer } from "@/lib/listHoldUnderPointer";
import { isServerUnreachable } from "@/lib/serverReach";
import { useReadAgainWhenAnswered } from "@/lib/unansweredRead";
import { followAccess } from "@/lib/workspaceChangeCheck";
import type { Session } from "@/types";
import type { InboxState } from "./updatesPanelModel";

type NotificationReadClient = Pick<
  typeof api,
  "mutateNotificationRead" | "continueNotificationSettlement"
>;

const EMPTY_SNAPSHOT: NotificationInboxResponse = {
  workspaceId: "",
  items: [],
  actorProfiles: [],
  complete: true,
  unreadCount: 0,
  total: 0,
};

export async function drainNotificationReadSettlement({
  client,
  input,
  session,
  signal,
  workspaceId,
}: {
  client: NotificationReadClient;
  input: NotificationReadInput;
  session: Session;
  signal: AbortSignal;
  workspaceId: string;
}) {
  signal.throwIfAborted();
  let response = await client.mutateNotificationRead(
    session,
    workspaceId,
    input,
    signal,
  );
  let settlement = response.settlement;
  // However many notifications marking everything read reaches, it goes on
  // to the end (2026-10-13: it stopped past the newest 2,000).
  while (settlement.status === "pending") {
    signal.throwIfAborted();
    response = await client.continueNotificationSettlement(
      session,
      workspaceId,
      settlement.id,
      signal,
    );
    settlement = response.settlement;
  }
  return settlement as NotificationReadSettlement;
}

/** Personal notification states. Workspace activity has its own journal reader. */
function readInbox(session: Session, workspaceId: string, state: InboxState, signal?: AbortSignal, cursor?: string) {
  return state === "workspace"
    ? Promise.resolve({ ...EMPTY_SNAPSHOT, workspaceId })
    : api.listNotifications(session, workspaceId, commentBounds.notificationInboxMax, signal, "personal", state, cursor);
}

/**
 * A read again of an open inbox, keeping where they stood the lines it shows
 * whose page the reader can't open now (notification_inbox_closed.go): the
 * read names them (withoutAccess) and the row draws them closed. An inbox
 * read anew has none of them.
 */
export function keepClosedLines(shown: NotificationInboxResponse, read: NotificationInboxResponse): NotificationInboxResponse {
  const closed = new Set(read.withoutAccess ?? []);
  const listed = new Set(read.items.map((item) => item.id));
  const kept = shown.items.filter((item) => closed.has(item.id) && !listed.has(item.id));
  if (kept.length === 0) return read;
  const newestFirst = (a: NotificationInboxRecord, b: NotificationInboxRecord) =>
    Date.parse(b.occurredAt) - Date.parse(a.occurredAt) || (a.id < b.id ? 1 : a.id > b.id ? -1 : 0);
  // Who sent them is still named, as the read names only those of the lines it lists.
  const named = new Set(read.actorProfiles.map((profile) => profile.userId));
  const senders = new Set(kept.map((item) => item.actorId));
  const actorProfiles = [...read.actorProfiles,
    ...shown.actorProfiles.filter((profile) => senders.has(profile.userId) && !named.has(profile.userId))];
  return { ...read, items: [...read.items, ...kept].sort(newestFirst), actorProfiles };
}

/**
 * A read again of an open inbox reads its first page only: the lines further
 * down that "더 보기" brought in, or that newer lines pushed past the first
 * page, stay under it, and the list goes on reading from where it ended, so
 * it keeps its lines and its place (2026-12-10: a new notice or the window
 * coming back dropped them, the list jumping back to its first page). A first
 * page that holds the whole tab now leaves nothing under it.
 */
export function keepLinesUnder(shown: NotificationInboxResponse, read: NotificationInboxResponse): NotificationInboxResponse {
  const last = read.items.at(-1);
  if (!read.hasMore || !last) return read;
  const listed = new Set(read.items.map((item) => item.id));
  const lastAt = Date.parse(last.occurredAt);
  const under = shown.items.filter((item) => !listed.has(item.id)
    && (Date.parse(item.occurredAt) < lastAt || (Date.parse(item.occurredAt) === lastAt && item.id < last.id)));
  if (under.length === 0) return read;
  const named = new Set(read.actorProfiles.map((profile) => profile.userId));
  const senders = new Set(under.map((item) => item.actorId));
  return {
    ...read, items: [...read.items, ...under], hasMore: shown.hasMore, nextCursor: shown.nextCursor,
    actorProfiles: [...read.actorProfiles, ...shown.actorProfiles.filter((profile) => senders.has(profile.userId) && !named.has(profile.userId))],
  };
}

export function useUpdatesPanelController({
  session,
  state,
  workspaceId,
}: {
  session: Session;
  state: InboxState;
  workspaceId: string;
}) {
  const [snapshot, setSnapshot] = useState<NotificationInboxResponse>(() => ({
    ...EMPTY_SNAPSHOT,
    workspaceId,
  }));
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  // The tab's read the server wasn't there for: it says so, not that nothing
  // came, and is read again once the server may answer (unansweredRead.ts).
  const [unanswered, setUnanswered] = useState(false);
  const [readTurn, setReadTurn] = useState(0);
  useReadAgainWhenAnswered(unanswered, () => setReadTurn((turn) => turn + 1));
  const unansweredRef = useRef(unanswered);
  unansweredRef.current = unanswered;
  const generationRef = useRef(0);
  const snapshotRef = useRef(snapshot);
  const mutationQueueRef = useRef<Promise<void>>(Promise.resolve());
  snapshotRef.current = snapshot;

  // The inbox lists what is meant for the person (notification_person_inbox.go): someone
  // else's edit of a page they don't follow is the workspace's activity, which its own
  // journal reader lists, never a line of the inbox — so opening the inbox sends no page edits to keep.
  useEffect(() => {
    const generation = generationRef.current + 1;
    generationRef.current = generation;
    const controller = new AbortController();
    // A read again after one the server wasn't there for keeps its words until it answers.
    if (!unansweredRef.current) setLoading(true);

    if (state === "workspace") {
      snapshotRef.current = { ...EMPTY_SNAPSHOT, workspaceId };
      setSnapshot(snapshotRef.current);
      setLoading(false);
      setUnanswered(false);
      return () => { generationRef.current += 1; controller.abort(); };
    }

    void (async () => {
      try {
        const result = await readInbox(session, workspaceId, state, controller.signal);
        if (generationRef.current !== generation || controller.signal.aborted) return;
        snapshotRef.current = result;
        setSnapshot(result);
        setUnanswered(false);
      } catch (error) {
        // Another tab's list isn't this one's: a tab not read shows nothing of the one before.
        if (generationRef.current === generation && !controller.signal.aborted && isServerUnreachable(error)) {
          snapshotRef.current = { ...EMPTY_SNAPSHOT, workspaceId };
          setSnapshot(snapshotRef.current);
          setUnanswered(true);
        }
        throw error;
      } finally {
        if (generationRef.current === generation && !controller.signal.aborted) {
          setLoading(false);
        }
      }
    })().catch(() => {
      if (generationRef.current === generation && !controller.signal.aborted) {
        setLoading(false);
      }
    });

    return () => {
      generationRef.current += 1;
      controller.abort();
    };
  }, [readTurn, session, state, workspaceId]);

  // A read asked for from outside (`again`, which asks it once more) waits
  // while a pointer rests on the list, so a row aimed at stays under it
  // (lib/listHoldUnderPointer.ts); one after this tab's own change shows at once.
  const hold = useListHoldUnderPointer();
  const { settle } = hold;
  const reconcile = useCallback(async (generation: number, again?: () => void) => {
    try {
      const result = await readInbox(session, workspaceId, state);
      if (generationRef.current !== generation) return;
      const show = () => {
        const next = keepLinesUnder(snapshotRef.current, keepClosedLines(snapshotRef.current, result));
        snapshotRef.current = next;
        setSnapshot(next);
      };
      if (again) settle(show, again);
      else show();
    } catch {
      // Keep the last coherent snapshot; the next arrival or badge change reads again.
    }
  }, [session, settle, state, workspaceId]);
  // An open inbox shows a notice as it comes, and whatever the badge learned
  // while the app was away or on the open page — more, or fewer (noticeArrivals.ts),
  // and reads itself again when the reader's access may have changed, a
  // line whose page closed to them staying where it was (keepClosedLines).
  // Its own read or archive moves the badge too, whose change would read the
  // list back before the server has it: the read waits for this tab's
  // changes on their way (lib/ownWritesInFlight.ts).
  useEffect(() => {
    const readOnce: () => void = readAfterOwnWrites(() => reconcile(generationRef.current, readOnce));
    const readAgain = (cameIn: string) => {
      if (cameIn === workspaceId) readOnce();
    };
    const stopArrivals = onNoticeArrival(readAgain);
    const stopChanges = onUnreadCountChange(readAgain);
    const stopAccess = followAccess(readOnce);
    return () => {
      stopArrivals();
      stopChanges();
      stopAccess();
    };
  }, [reconcile, workspaceId]);

  const enqueueRead = useCallback((input: NotificationReadInput) => {
    const generation = generationRef.current;
    const controller = new AbortController();
    const release = holdOwnWrite();
    const run = async () => {
      try {
        await drainNotificationReadSettlement({
          client: {
            mutateNotificationRead: api.mutateNotificationRead,
            continueNotificationSettlement: api.continueNotificationSettlement,
          },
          input,
          session,
          signal: controller.signal,
          workspaceId,
        });
      } catch {
        if (generationRef.current === generation) await reconcile(generation);
      } finally {
        release();
      }
    };
    const queued = mutationQueueRef.current.then(run, run);
    mutationQueueRef.current = queued.catch(() => {});
    return queued;
  }, [reconcile, session, workspaceId]);

  // An archived notification isn't in the inbox's count, read or not.
  const counted = state === "archived" ? 0 : 1;
  const markRead = useCallback((notificationId: string) => {
    const current = snapshotRef.current;
    if (current.items.find((item) => item.id === notificationId)?.readAt) return Promise.resolve();
    const readAt = new Date().toISOString();
    const next = {
      ...current,
      unreadCount: Math.max(0, current.unreadCount - counted),
      items: current.items.map((item) => item.id === notificationId ? { ...item, readAt } : item),
    };
    snapshotRef.current = next;
    setSnapshot(next);
    const queued = enqueueRead({ requestId: newId(), mode: "selected", notificationIds: [notificationId] });
    announceOwnUnreadChange({ workspaceId, by: -counted });
    return queued;
  }, [counted, enqueueRead, workspaceId]);

  const markAllRead = useCallback(() => {
    const current = snapshotRef.current;
    if (current.unreadCount === 0 || !current.through) return Promise.resolve();
    const readAt = new Date().toISOString();
    const next = {
      ...current,
      unreadCount: 0,
      items: current.items.map((item) => item.readAt ? item : { ...item, readAt }),
    };
    snapshotRef.current = next;
    setSnapshot(next);
    const queued = enqueueRead({ requestId: newId(), mode: "all", through: current.through });
    announceOwnUnreadChange({ workspaceId, by: "none" });
    return queued;
  }, [enqueueRead, workspaceId]);

  // Runs one change after the ones before it; when it fails, the list is
  // read again so it shows what the server kept. The badge hears of each
  // change (announceOwnUnreadChange) after it is queued here: it reads its
  // count again once what is held as on its way has landed.
  const enqueueChange = useCallback((change: (signal: AbortSignal) => Promise<unknown>) => {
    const generation = generationRef.current;
    const controller = new AbortController();
    const release = holdOwnWrite();
    const run = async () => {
      try {
        await change(controller.signal);
      } catch {
        if (generationRef.current === generation) await reconcile(generation);
      } finally {
        release();
      }
    };
    const queued = mutationQueueRef.current.then(run, run);
    mutationQueueRef.current = queued.catch(() => {});
    return queued;
  }, [reconcile]);

  // Takes notifications off the list now, and answers how many of them were
  // unread, null where none was listed: the inbox's unread count drops by
  // those as they leave the inbox, and rises by them as they come back to it.
  const takeOff = useCallback((ids: ReadonlySet<string>, leavingInbox: boolean) => {
    const current = snapshotRef.current;
    const taken = current.items.filter((item) => ids.has(item.id));
    if (taken.length === 0) return null;
    const unread = taken.filter((item) => !item.readAt).length;
    const next = {
      ...current,
      items: current.items.filter((item) => !ids.has(item.id)),
      total: Math.max(0, current.total - taken.length),
      unreadCount: Math.max(0, current.unreadCount + (leavingInbox ? -unread : unread)),
    };
    snapshotRef.current = next;
    setSnapshot(next);
    return unread;
  }, []);

  const archiveNotifications = useCallback((notificationIds: string[]) => {
    const ids = new Set(notificationIds.slice(0, commentBounds.notificationArchiveSelected));
    const unread = takeOff(ids, true);
    if (unread === null) return Promise.resolve();
    const queued = enqueueChange((signal) => api.archiveNotifications(
      session, workspaceId, { requestId: newId(), notificationIds: [...ids] }, signal,
    ));
    announceOwnUnreadChange({ workspaceId, by: -unread });
    return queued;
  }, [enqueueChange, session, takeOff, workspaceId]);

  const archiveNotification = useCallback(
    (notificationId: string) => archiveNotifications([notificationId]),
    [archiveNotifications],
  );

  const archiveAll = useCallback(
    () => archiveNotifications(snapshotRef.current.items.map((item) => item.id)),
    [archiveNotifications],
  );

  // Every read line of the inbox, those past the ones listed too; the unread
  // ones stay, and with them the count.
  const canArchiveRead = state !== "archived" && snapshot.items.some((item) => item.readAt);
  const archiveRead = useCallback(() => {
    // The list as it is now, or, closed meanwhile, the one opened since.
    const readAgain = (generation: number) => {
      if (generationRef.current === generation) return reconcile(generation);
      announceNoticeArrival(workspaceId);
    };
    let archived = "", landed = true;
    const archive = (): Promise<boolean> => {
      const generation = generationRef.current, requestId = newId();
      takeOff(new Set(snapshotRef.current.items.filter((item) => item.readAt).map((item) => item.id)), true);
      archived = requestId;
      landed = false;
      return enqueueChange((signal) => api.archiveNotifications(session, workspaceId, { requestId, mode: "read" }, signal).then(() => { landed = true; }))
        // The next page's cursor may be past lines that went: the list is read on from what is left.
        .then(() => (snapshotRef.current.hasMore ? readAgain(generation) : undefined)).then(() => landed);
    };
    // What that request archived comes back, and nothing archived before or since.
    const undo = (): Promise<boolean> => {
      const generation = generationRef.current;
      let back = false;
      return enqueueChange((signal) => api.archiveNotifications(session, workspaceId, { requestId: newId(), mode: "undo", undoes: archived }, signal)
        .then(() => { back = true; })).then(() => readAgain(generation)).then(() => back);
    };
    return { saving: archive(), step: (forward: boolean) => (forward ? archive() : undo()) };
  }, [enqueueChange, reconcile, session, takeOff, workspaceId]);

  const unarchiveNotification = useCallback((notificationId: string) => {
    const unread = takeOff(new Set([notificationId]), false);
    if (unread === null) return Promise.resolve();
    const queued = enqueueChange((signal) => api.changeNotificationState(
      session, workspaceId, { notificationIds: [notificationId], change: "unarchive" }, signal,
    ));
    announceOwnUnreadChange({ workspaceId, by: unread });
    return queued;
  }, [enqueueChange, session, takeOff, workspaceId]);

  const markUnread = useCallback((notificationId: string) => {
    const current = snapshotRef.current;
    const item = current.items.find((entry) => entry.id === notificationId);
    if (!item?.readAt) return Promise.resolve();
    const next = {
      ...current,
      unreadCount: current.unreadCount + counted,
      items: current.items.map((entry) => entry.id === notificationId ? { ...entry, readAt: "" } : entry),
    };
    snapshotRef.current = next;
    setSnapshot(next);
    const queued = enqueueChange((signal) => api.changeNotificationState(
      session, workspaceId, { notificationIds: [notificationId], change: "unread" }, signal,
    ));
    announceOwnUnreadChange({ workspaceId, by: counted });
    return queued;
  }, [counted, enqueueChange, session, workspaceId]);

  // The next page of the tab, read on from where the list ends.
  const loadMore = useCallback(async () => {
    const current = snapshotRef.current;
    if (!current.hasMore || !current.nextCursor || loadingMore) return;
    const generation = generationRef.current;
    setLoadingMore(true);
    try {
      const next = await readInbox(session, workspaceId, state, undefined, current.nextCursor);
      if (generationRef.current !== generation || snapshotRef.current.nextCursor !== current.nextCursor) return;
      const seen = new Set(snapshotRef.current.items.map((item) => item.id));
      const profiles = new Map(snapshotRef.current.actorProfiles.map((profile) => [profile.userId, profile]));
      for (const profile of next.actorProfiles) profiles.set(profile.userId, profile);
      const merged = {
        ...next,
        items: [...snapshotRef.current.items, ...next.items.filter((item) => !seen.has(item.id))],
        actorProfiles: [...profiles.values()],
        // The lines above it shown closed stay so.
        withoutAccess: snapshotRef.current.withoutAccess,
      };
      snapshotRef.current = merged;
      setSnapshot(merged);
    } catch {
      // The button stays to try again.
    } finally {
      if (generationRef.current === generation) setLoadingMore(false);
    }
  }, [loadingMore, session, state, workspaceId]);

  return {
    archiveAll, archiveNotification, archiveRead, canArchiveRead, loading, loadingMore, loadMore, markAllRead, markRead, markUnread, snapshot, unarchiveNotification,
    unanswered,
    /** For the list's element: what comes from outside waits while a pointer rests on it. */
    listHold: hold.bind,
  };
}
