import { useCallback, useEffect, useRef, useState } from "react";
import { readMyTaskSources, readMyTasksToTheEnd } from "@/databaseToolbarConfigApi";
import type { DatabaseMyTask, DatabaseMyTaskSource, DatabaseMyTaskSources } from "@/databaseToolbarConfigWire.generated";
import { keptSentFor } from "@/lib/keptSentFor";
import { afterPageMade } from "@/lib/pagesNotYetMade";
import { followRowContent } from "@/lib/rowBodyEdits";
import { isServerUnreachable, retryWhenServerMayAnswer, triesInRow } from "@/lib/serverReach";
import type { Session } from "@/types";
import { tasksWithKept } from "./myTasksKept";
import { readMyTaskViewsAhead } from "./myTaskViewsKept";
import { useTaskChangesHeard, type TasksReadEnd } from "./useTaskChangesHeard";

/**
 * The sources "내 작업" reads its tasks from, wherever it shows — its page,
 * Home's widget, the window to pick them: those the person picked, none until
 * they pick, as the server reads their tasks (scope "sources" with nothing
 * stored): with no source none of the person's tasks show, and its window
 * opens with none picked.
 */
export const pickedMyTaskSources = (sources: DatabaseMyTaskSources | null): readonly DatabaseMyTaskSource[] => sources?.sources ?? [];

type Read = { sources: DatabaseMyTaskSources; tasks: DatabaseMyTask[] };

// The sources and tasks last read in each workspace this visit, for a screen
// that keeps them while the server doesn't answer (`keepOffline`).
const lastRead = new Map<string, Read>();

/**
 * "내 작업"'s sources and every one of its tasks, read a window at a time
 * (readMyTasksToTheEnd): the first read shows its first window with the
 * sources and the whole list when it is in; a read again keeps the list in
 * view until the whole list replaces it, rather than shrinking to a window
 * and growing back. A task made here stays though a read misses it, until a
 * read that began once the server had made it (2026-11-25: a board's
 * "+ 새 작업" card left empty with Escape went from view while the server kept
 * the task — the board reads the list again as it makes a task, and that read
 * came back before the server had it). A server out of reach leaves the tasks
 * in view, and they are read again when it may answer; with none in view the
 * page says they couldn't be read, and with `keepOffline` (Home) those last
 * read in this visit show, or that they aren't available offline. What
 * changes in its databases elsewhere is read too (useTaskChangesHeard), the
 * list in view staying where that read is refused.
 */
export function useMyTasksRead(session: Session | undefined, workspaceId: string | undefined, { keepOffline = false } = {}) {
  const key = session && workspaceId ? `${session.user.id}\u0000${workspaceId}` : "";
  const kept = keepOffline ? lastRead.get(key) : undefined;
  const [sources, setSources] = useState<DatabaseMyTaskSources | null>(kept?.sources ?? null);
  const [tasks, setTasks] = useState<DatabaseMyTask[] | null>(kept?.tasks ?? null);
  const [failed, setFailed] = useState(false);
  const [offline, setOffline] = useState(false);
  const [attempt, setAttempt] = useState(0), [tries] = useState(triesInRow);
  const [readEnd, setReadEnd] = useState<TasksReadEnd | null>(null);
  // The attempt a change heard from elsewhere asked for, no one here waiting on it.
  const heardAttempt = useRef(-1);
  const reading = useRef<AbortController | null>(null);
  const tasksInView = useRef(false);
  tasksInView.current = tasks !== null;
  // Each task made here or brought back, whether the server has it yet (taskMade).
  const madeHere = useRef(new Map<string, { made: boolean }>());
  useEffect(() => {
    if (!session || !workspaceId) return undefined;
    const controller = new AbortController(), began = performance.now();
    const ended = () => setReadEnd({ attempt, at: performance.now(), took: performance.now() - began });
    reading.current = controller;
    let stopRetry: (() => void) | undefined;
    // This read tells of the tasks the server had made as it began; those made here since stay if it misses them.
    const before = new Map([...madeHere.current].map(([rowId, task]) => [rowId, { ...task }]));
    setFailed(false);
    // The views that show them are read with them, so the person's own draws as they come (myTaskViewsKept.ts).
    if (!tasksInView.current) readMyTaskViewsAhead(session, workspaceId);
    const sourcesRead = readMyTaskSources(session, workspaceId, controller.signal);
    // Each read shows what this device keeps for its tasks on top (myTasksKept.ts); its first window too, unless the whole list came first.
    let whole = false;
    const tasksRead = readMyTasksToTheEnd(session, workspaceId, { signal: controller.signal,
      onFirst: tasksInView.current ? undefined : (first) => void sourcesRead.then(async (nextSources) => {
        const shown = await tasksWithKept(session, first, nextSources.sources);
        if (controller.signal.aborted || whole) return;
        setSources(nextSources);
        setTasks(shown);
      }, () => undefined) });
    Promise.all([sourcesRead, tasksRead]).then(async ([nextSources, read]) =>
      [nextSources, await tasksWithKept(session, read, nextSources.sources)] as const).then(([nextSources, all]) => {
      if (controller.signal.aborted) return;
      whole = true;
      setSources(nextSources);
      setOffline(false);
      ended();
      // What this device keeps for a source's page went after the read began — a task's values kept across a reload
      // (rowValuesKept.ts) among them: the tasks are read again once it went (keptSentFor).
      for (const pageId of new Set(nextSources.sources.map((source) => source.pageId))) {
        void keptSentFor(session, pageId).then((waited) => { if (waited && !controller.signal.aborted) setAttempt((value) => value + 1); });
      }
      for (const [rowId, task] of before) if (task.made) madeHere.current.delete(rowId);
      setTasks((current) => {
        const read = new Set(all.map((task) => task.rowId));
        const here = new Map((current ?? []).filter((task) => madeHere.current.has(task.rowId)).map((task) => [task.rowId, task]));
        const missed = [...here.values()].filter((task) => !before.get(task.rowId)?.made && !read.has(task.rowId));
        const next = [...missed, ...all];
        if (keepOffline) lastRead.set(`${session.user.id}\u0000${workspaceId}`, { sources: nextSources, tasks: next });
        return next;
      });
    }, (error: unknown) => {
      if (controller.signal.aborted) return;
      const away = isServerUnreachable(error);
      // The tasks in view stay while the server is out of reach: a change made here then reads them again, and the list,
      // with its ⌘Z, gave way to "couldn't be read" at that change.
      if (!away) ended();
      if (away ? !keepOffline && !tasksInView.current : !tasksInView.current || heardAttempt.current !== attempt) setFailed(true);
      if (!away) return;
      setOffline(true);
      stopRetry = retryWhenServerMayAnswer(() => setAttempt((value) => value + 1), tries);
    });
    return () => {
      controller.abort();
      stopRetry?.();
    };
  }, [attempt, keepOffline, session, tries, workspaceId]);
  // Asked here, as after a change made here: a read under way may have begun before it, and shows no more.
  const reload = useCallback(() => {
    reading.current?.abort();
    setAttempt((value) => value + 1);
  }, []);
  useTaskChangesHeard(sources, readEnd, attempt, useCallback(() => setAttempt((value) => heardAttempt.current = value + 1), []));
  // A task written in beside the list has its lined document at once, and its empty one again once emptied.
  useEffect(() => followRowContent((rowId, hasContent) => setTasks((current) =>
    current?.some((task) => task.rowId === rowId && task.hasContent !== hasContent)
      ? current.map((task) => task.rowId === rowId ? { ...task, hasContent } : task) : current)), []);
  /**
   * A task made here, or brought back from the trash, joins the list at once:
   * first with `first`, else last. It stays though a read misses it until one
   * that began once the server had it (`has`: its making's answer, else what is given).
   */
  const taskMade = useCallback((task: DatabaseMyTask, first = false, has: Promise<unknown> = afterPageMade(task.rowId)) => {
    const made = { made: false };
    madeHere.current.set(task.rowId, made);
    void has.then(() => { made.made = true; });
    setTasks((current) => {
      const others = (current ?? []).filter(({ rowId }) => rowId !== task.rowId);
      return first ? [task, ...others] : [...others, task];
    });
  }, []);
  return { sources, setSources, tasks, failed, offline, reload, taskMade };
}

export type MyTasksRead = ReturnType<typeof useMyTasksRead>;
