import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/api";
import { followAcrossTabs, hearTabs, tellTabs } from "@/lib/followAcrossTabs";
import { notionMigrationsTopic } from "@/lib/notionMigrationProgress";
import type { NativeNotionMigration } from "@/notionImportWire.generated";
import type { Session } from "@/types";
import { workspaceImportPhases, type WorkspaceImportJob } from "@/workspaceImportWire.generated";
import { workspaceImportIsTerminal } from "./directLeafenArchiveImportModel";

// How often the imports and moves going on are read again.
const READ_EVERY_MS = 3000;

// How many times the import screen reads a workspace's Notion moves before it
// gives up, 2, 4 and 8 seconds apart: a read that fails says nothing of a move
// going on (2026-11-23: one refused read opened the window to start a move
// over a run going again).
const MOVES_READ_TRIES = 4;

/** A workspace's Notion moves, read again a few times while the reads fail. */
export async function readNotionMoves(session: Session, workspaceId: string, signal: AbortSignal) {
  for (let tried = 0; ; tried += 1) {
    try {
      return await api.notionMigrations(session, workspaceId, { signal });
    } catch (error) {
      if (signal.aborted || tried + 1 >= MOVES_READ_TRIES) throw error;
      await new Promise<void>((waited, stopped) => {
        const timer = setTimeout(waited, 2_000 * 2 ** tried);
        signal.addEventListener("abort", () => { clearTimeout(timer); stopped(signal.reason); }, { once: true });
      });
    }
  }
}

/** Whether a move's run goes on: its first, or one again. */
export const notionMigrationRunGoing = (migration: NativeNotionMigration) => migration.runState === "running";

const workspaceImportsTopic = (userId: string, workspaceId: string) => `workspace-imports:${userId}:${workspaceId}`;

/**
 * A file import going on: one the server carries out, or a batch whose files
 * this screen is sending. A batch whose sending stopped — a reload or a
 * closed tab — waits for the same files and goes on nowhere by itself; its
 * line on "둘러보기" says so (ImportBatchUnfinished).
 */
const fileImportGoing = (job: WorkspaceImportJob, sending: ReadonlySet<string>) => !workspaceImportIsTerminal(job.status)
  && (job.phase !== workspaceImportPhases.batchUpload || sending.has(job.id));

/**
 * The import screen's records of this person's imports into the workspace,
 * file imports and moves alike: the ones going on, which "N개 진행 중" lists,
 * and the ones that ended, which "완료됨" lists. Read when the screen opens
 * and when `readAgain` changes (a window that may have started one closed),
 * followed while one goes on, and heard from the person's other tabs.
 */
export function useImportRecords({ readAgain, session, workspaceId }: {
  readAgain: unknown;
  session: Session;
  workspaceId: string;
}) {
  const [jobs, setJobs] = useState<WorkspaceImportJob[] | null>(null);
  const [migrations, setMigrations] = useState<NativeNotionMigration[] | null>(null);
  const [readFailed, setReadFailed] = useState<unknown>(null);
  const [readTurn, setReadTurn] = useState(0);
  // Batches whose files this screen sends, going on before the server runs them.
  const [sending, setSending] = useState<ReadonlySet<string>>(new Set());
  const userId = session.user.id;
  const runningJobs = (jobs ?? []).filter((job) => fileImportGoing(job, sending));
  const runningMigrations = (migrations ?? []).filter(notionMigrationRunGoing);
  // The file imports going on, by their IDs: what is read again while they go.
  const runningJobIds = runningJobs.map((job) => job.id).join(" ");
  const movesGoing = runningMigrations.length > 0;
  // The list as it stands, for a read of the ones going on to update.
  const jobsNow = useRef(jobs);
  useEffect(() => { jobsNow.current = jobs; }, [jobs]);
  useEffect(() => {
    const controller = new AbortController();
    Promise.all([
      api.workspaceImports(session, workspaceId, { signal: controller.signal }),
      readNotionMoves(session, workspaceId, controller.signal),
    ]).then(([list, moved]) => {
      setJobs(list.jobs);
      setMigrations(moved.items);
      setReadFailed(null);
    }, (caught: unknown) => {
      if (!controller.signal.aborted) setReadFailed(caught);
    });
    return () => controller.abort();
  }, [readAgain, readTurn, session, workspaceId]);
  // What another tab reads or a row writes is heard here; a run going on is
  // read again every few seconds, by one of the person's tabs in sight.
  useEffect(() => {
    const controller = new AbortController();
    const topic = notionMigrationsTopic(userId, workspaceId);
    const heard = (value: unknown) => { if (Array.isArray(value)) setMigrations(value as NativeNotionMigration[]); };
    const stop = movesGoing
      ? followAcrossTabs(topic, READ_EVERY_MS,
        () => api.notionMigrations(session, workspaceId, { signal: controller.signal }).then((list) => tellTabs(topic, list.items)), heard)
      : hearTabs(topic, heard);
    return () => {
      stop();
      controller.abort();
    };
  }, [movesGoing, session, userId, workspaceId]);
  // A file import going on is read again by itself, the ended ones left as
  // they are: they don't change, and reading the whole list every few
  // seconds counted each ended batch's failures again. One seen to end
  // reads the list once, as it then stands.
  useEffect(() => {
    const controller = new AbortController();
    const topic = workspaceImportsTopic(userId, workspaceId);
    const heard = (value: unknown) => { if (Array.isArray(value)) setJobs(value as WorkspaceImportJob[]); };
    const going = runningJobIds ? runningJobIds.split(" ") : [];
    const readGoing = async () => {
      const read = await Promise.all(going.map((id) => api.workspaceImportJob(session, workspaceId, id, { signal: controller.signal })));
      if (read.some((job) => workspaceImportIsTerminal(job.status))) {
        tellTabs(topic, (await api.workspaceImports(session, workspaceId, { signal: controller.signal })).jobs);
        return;
      }
      const byId = new Map(read.map((job) => [job.id, job]));
      tellTabs(topic, (jobsNow.current ?? []).map((job) => byId.get(job.id) ?? job));
    };
    const stop = going.length > 0 ? followAcrossTabs(topic, READ_EVERY_MS, readGoing, heard) : hearTabs(topic, heard);
    return () => {
      stop();
      controller.abort();
    };
  }, [runningJobIds, session, userId, workspaceId]);
  /** Reads the moves again, after a row retried or stopped a run. */
  const refreshMoves = useCallback(() => {
    api.notionMigrations(session, workspaceId)
      .then((list) => tellTabs(notionMigrationsTopic(userId, workspaceId), list.items))
      .catch(() => undefined);
  }, [session, userId, workspaceId]);
  /** A move as the server answered a press: its new run going on. */
  const putMigration = useCallback((migration: NativeNotionMigration) => {
    setMigrations((current) => current?.map((item) => item.id === migration.id ? migration : item) ?? current);
  }, []);
  /** A batch this screen began sending: it goes on from now, and the list is read again. */
  const sendingStarted = useCallback((jobId: string) => {
    setSending((current) => new Set(current).add(jobId));
    setReadTurn((turn) => turn + 1);
  }, []);
  const readAgainNow = useCallback(() => {
    setReadFailed(null);
    setJobs(null);
    setReadTurn((turn) => turn + 1);
  }, []);
  return {
    jobs, migrations, readFailed, runningJobs, runningMigrations,
    running: runningJobs.length + runningMigrations.length,
    readAgainNow, refreshMoves, putMigration, sendingStarted,
  };
}

export type ImportRecords = ReturnType<typeof useImportRecords>;
