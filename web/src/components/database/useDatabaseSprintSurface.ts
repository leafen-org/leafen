import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { readDatabaseSprints, runDatabaseSprintAction } from "@/databaseToolbarConfigApi";
import type { DatabaseSprintChanges, DatabaseSprintState } from "@/databaseToolbarConfigWire.generated";
import { newId } from "@/lib/ids";
import { pagePermanentDeleteErrorCodes } from "@/pagePermanentDeleteWire.generated";
import type { Session } from "@/types";
import { keepRelativeSprints, markSprintBoardPage, markSprintsComing, nameCurrentSprintView, type DatabaseSprintOutcome, type DatabaseSprintRequest, type DatabaseSprintSurface } from "./databaseSprintContext";
import { useSettingsReadUnanswered, useSettingsWriteUnanswered } from "./useSettingsWriteUnanswered";
import { errorField } from "@/lib/errorField";

function browserTimeZone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

// useDatabaseSprintSurface reads a task database's sprints and runs sprint
// actions against the revision it last saw; `onChanged` rereads the page the
// server just changed. Sprints are toolbar settings written straight to the
// server: an action without the server's answer is said as not known and
// read again once it answers, a refused one reads what the server keeps, and
// a read without an answer goes again when it may answer
// (useSettingsWriteUnanswered). A task database whose properties already
// name its sprints' database reads them at once, beside its settings, and
// its filters on them let no row through until they come.
export function useDatabaseSprintSurface({
  session,
  pageId,
  dataSourceId,
  properties,
  taskDatabase,
  onChanged,
}: {
  session: Session | null;
  pageId: string;
  dataSourceId: string;
  properties?: readonly { sprintManaged?: string; config?: Record<string, unknown> }[];
  taskDatabase: boolean;
  onChanged?(): void;
}): DatabaseSprintSurface | null {
  const [state, setState] = useState<DatabaseSprintState | null>(null);
  const stateRef = useRef<DatabaseSprintState | null>(null);
  stateRef.current = state;
  const changedRef = useRef(onChanged);
  changedRef.current = onChanged;

  // Read again, the sprints show what they showed until the answer.
  const [readTurn, setReadTurn] = useState(0);
  const readAgain = useCallback(() => setReadTurn((turn) => turn + 1), []);
  const readUnanswered = useSettingsReadUnanswered(readAgain);
  const unanswered = useSettingsWriteUnanswered(() => { readAgain(); changedRef.current?.(); });
  const sprintsSource = properties?.find(({ sprintManaged }) => sprintManaged === "taskSprint")?.config?.relationDatabaseId;
  const sprintsNamed = typeof sprintsSource === "string" ? sprintsSource : undefined;
  const reading = taskDatabase || sprintsNamed !== undefined;
  // The first read's sprints on their way, until they are kept or the read ends without them.
  const coming = useRef<(() => void) | null>(null);
  const comeOrNot = useCallback(() => { coming.current?.(); coming.current = null; }, []);
  useEffect(() => setState(null), [dataSourceId, pageId, session, reading]);
  // Before the rows first show, so none shows by sprints not known yet.
  useLayoutEffect(() => {
    if (!session || !sprintsNamed || stateRef.current) return undefined;
    coming.current = markSprintsComing(sprintsNamed);
    return comeOrNot;
  }, [comeOrNot, session, sprintsNamed]);
  useEffect(() => {
    if (!session || !reading) return;
    const controller = new AbortController();
    readDatabaseSprints(session, pageId, dataSourceId, controller.signal)
      .then((next) => { if (controller.signal.aborted) return; setState(next); if (!next.enabled || !next.sprintsDataSourceId) comeOrNot(); })
      .catch((error) => { if (controller.signal.aborted) return; if (!readUnanswered(error)) setState(null); comeOrNot(); });
    return () => controller.abort();
  }, [comeOrNot, dataSourceId, pageId, readTurn, readUnanswered, reading, session, sprintsNamed]);
  useEffect(() => {
    const current = state?.enabled ? state.sprints.find(({ status }) => status === "current") : undefined;
    if (!state || !current?.title) return undefined;
    const title = current.title;
    const named = [state.currentViewId, ...state.managedViewIds ?? []].filter(Boolean).map((viewId) => nameCurrentSprintView(viewId, title));
    return () => named.forEach((unname) => unname());
  }, [state]);
  const boardPageId = state?.enabled ? state.boardPageId : undefined;
  useEffect(() => boardPageId ? markSprintBoardPage(boardPageId) : undefined, [boardPageId]);
  useEffect(() => {
    if (!state?.enabled || !state.sprintsDataSourceId) return undefined;
    const forget = keepRelativeSprints(state.sprintsDataSourceId, state.sprints);
    comeOrNot();
    return forget;
  }, [comeOrNot, state]);

  const runWithChanges = useCallback(async (request: DatabaseSprintRequest): Promise<{ outcome: DatabaseSprintOutcome; changes?: DatabaseSprintChanges }> => {
    if (!session) return { outcome: "failed" };
    try {
      const response = await runDatabaseSprintAction(session, pageId, dataSourceId, {
        ...request, requestId: newId(), expectedRevision: stateRef.current?.revision ?? 0,
      });
      setState(response.state);
      changedRef.current?.();
      return { outcome: "done", changes: response.changes };
    } catch (error) {
      if (unanswered(error)) return { outcome: "unanswered" };
      readAgain();
      const code = errorField(error, "code");
      return { outcome: code === pagePermanentDeleteErrorCodes.legalHold ? "legal-hold" : "failed" };
    }
  }, [dataSourceId, pageId, readAgain, session, unanswered]);
  const run = useCallback(async (request: DatabaseSprintRequest) => (await runWithChanges(request)).outcome, [runWithChanges]);

  return useMemo(
    () => session && taskDatabase ? { state, timeZone: browserTimeZone(), run, runWithChanges, pageId } : null,
    [pageId, run, runWithChanges, session, state, taskDatabase],
  );
}
