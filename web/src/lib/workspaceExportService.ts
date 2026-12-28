import { api } from "@/api";
import { viewsOnScreen } from "@/components/database/viewsOnScreen";
import type { Session } from "@/types";
import type {
  WorkspaceExportCurrentJobResult,
  WorkspaceExportFormat,
  WorkspaceExportJob,
  WorkspaceExportJobResult,
  WorkspaceExportScope,
  WorkspaceExportViews,
} from "@/workspaceExportWire.generated";
import { newId } from "@/lib/ids";
import { startRefused } from "./startRefused";
import {
  clearRememberedWorkspaceExportStartIntent,
  readRememberedWorkspaceExportStartIntent,
  rememberWorkspaceExportJob,
  rememberWorkspaceExportStartIntent,
  type RememberedWorkspaceExportStartIntent,
} from "./workspaceExportJobMemory";
import {
  waitForWorkspaceTransferJob,
  workspaceTransferJobFromResponse,
} from "./workspaceTransferPolling";

export type WorkspaceExportTransport = Pick<typeof api,
  | "startWorkspaceExport"
  | "currentWorkspaceExport"
  | "workspaceExport"
  | "retryWorkspaceExport"
  | "cancelWorkspaceExport"
  | "downloadWorkspaceExport"
  | "downloadWorkspaceExportRange"
>;

export type StartWorkspaceExportInput = {
  workspaceId: string;
  format: WorkspaceExportFormat;
  scope: WorkspaceExportScope;
  options: Record<string, boolean>;
};

function sameScope(left: WorkspaceExportScope, right: WorkspaceExportScope) {
  return left.kind === right.kind && left.targetId === right.targetId;
}

const workspaceScope = (): WorkspaceExportScope => ({ kind: "workspace", targetId: "" });

function normalizedScope(scope?: WorkspaceExportScope) {
  return scope ?? workspaceScope();
}

function sameOptions(
  left: Record<string, boolean>,
  right: Record<string, boolean>,
) {
  const leftKeys = Object.keys(left).sort();
  const rightKeys = Object.keys(right).sort();
  return (
    leftKeys.length === rightKeys.length
    && leftKeys.every((key, index) => (
      key === rightKeys[index] && left[key] === right[key]
    ))
  );
}

/** What tells one export's views from another's in the little the browser keeps of a start (FNV-1a, twice over). */
function workspaceExportViewsMark(views: WorkspaceExportViews | undefined) {
  if (!views) return undefined;
  const text = JSON.stringify(views);
  let first = 0x811c9dc5, second = 0x01000193;
  for (let index = 0; index < text.length; index += 1) {
    first = Math.imul(first ^ text.charCodeAt(index), 0x01000193);
    second = Math.imul(second ^ text.charCodeAt(index), 0x5bd1e995);
  }
  return `${text.length.toString(36)}-${(first >>> 0).toString(36)}-${(second >>> 0).toString(36)}`;
}

function sameStartIntent(
  remembered: RememberedWorkspaceExportStartIntent,
  input: StartWorkspaceExportInput & { viewsMark?: string },
) {
  return (
    remembered.format === input.format
    && remembered.viewsMark === input.viewsMark
    && sameScope(remembered.scope, input.scope)
    && sameOptions(remembered.options, input.options)
  );
}

function workspaceExportStartIntent(
  actorId: string,
  input: StartWorkspaceExportInput,
  viewsMark: string | undefined,
) {
  const scope = normalizedScope(input.scope);
  const remembered = readRememberedWorkspaceExportStartIntent(
    actorId,
    input.workspaceId,
  );
  if (remembered && sameStartIntent(remembered, { ...input, scope, viewsMark })) return remembered;
  const intent = {
    requestId: newId(),
    format: input.format,
    scope: { ...scope },
    options: { ...input.options },
    ...(viewsMark ? { viewsMark } : {}),
  };
  rememberWorkspaceExportStartIntent(actorId, input.workspaceId, intent);
  return intent;
}

function exactJobResult(
  response: WorkspaceExportJobResult,
  workspaceId: string,
  label: "start" | "status",
  expectedJobId?: string,
) {
  const job = workspaceTransferJobFromResponse(
    response,
    workspaceId,
    label,
    expectedJobId,
    "Workspace export",
  ) as WorkspaceExportJob;
  return { ...response, job };
}

export function createWorkspaceExportService(transport: WorkspaceExportTransport = api) {
  const rememberStartedJob = (
    actorId: string,
    workspaceId: string,
    result: ReturnType<typeof exactJobResult>,
  ) => {
    const scope = normalizedScope(result.job.scope);
    rememberWorkspaceExportJob(actorId, workspaceId, {
      jobId: result.job.id,
      format: result.job.format,
      scope: { ...scope },
      options: result.job.options,
    });
    clearRememberedWorkspaceExportStartIntent(
      actorId,
      workspaceId,
      result.job.requestId,
    );
    return result.job.scope ? result : { ...result, job: { ...result.job, scope } };
  };

  const reconcileCurrentJob = (
    actorId: string,
    workspaceId: string,
    result: ReturnType<typeof exactJobResult>,
  ) => {
    const intent = readRememberedWorkspaceExportStartIntent(actorId, workspaceId);
    return intent?.requestId === result.job.requestId
      ? rememberStartedJob(actorId, workspaceId, result)
      : result;
  };

  const exact = async (session: Session, workspaceId: string, jobId: string) =>
    exactJobResult(
      await transport.workspaceExport(session, workspaceId, jobId),
      workspaceId,
      "status",
      jobId,
    );

  return {
    async start(session: Session, input: StartWorkspaceExportInput) {
      // An export that says whether databases go out by their first view shows
      // the current ones as this person's screen does.
      const views = input.options.defaultDatabaseViews === false ? viewsOnScreen(session.user.id) : undefined;
      const intent = workspaceExportStartIntent(session.user.id, input, workspaceExportViewsMark(views));
      // Refused by the server, the export began nothing and its intent goes (startRefused.ts).
      const started = await transport.startWorkspaceExport(session, input.workspaceId, {
        requestId: intent.requestId,
        format: input.format,
        scope: input.scope,
        options: input.options,
        ...(views ? { views } : {}),
      }).catch((error: unknown) => {
        if (startRefused(error)) clearRememberedWorkspaceExportStartIntent(session.user.id, input.workspaceId, intent.requestId);
        throw error;
      });
      return rememberStartedJob(session.user.id, input.workspaceId, exactJobResult(started, input.workspaceId, "start"));
    },

    async current(session: Session, workspaceId: string): Promise<WorkspaceExportCurrentJobResult> {
      const result = await transport.currentWorkspaceExport(session, workspaceId);
      if (!result.job) return result;
      const exactResult = {
        replayed: false,
        cancelled: false,
        job: workspaceTransferJobFromResponse(
          result,
          workspaceId,
          "status",
          undefined,
          "Workspace export",
        ) as WorkspaceExportJob,
      };
      return { job: reconcileCurrentJob(session.user.id, workspaceId, exactResult).job, finished: result.finished ?? [] };
    },

    exact,

    wait(
      session: Session,
      workspaceId: string,
      initial: WorkspaceExportJob,
      options: {
        onProgress?: (job: WorkspaceExportJob) => void;
        onReach?: (reached: boolean) => void;
        signal?: AbortSignal;
      } = {},
    ) {
      return waitForWorkspaceTransferJob(
        initial,
        () => exact(session, workspaceId, initial.id),
        workspaceId,
        {
          operation: "Workspace export",
          onProgress: options.onProgress
            ? (job) => options.onProgress?.(job as WorkspaceExportJob)
            : undefined,
          onReach: options.onReach,
          signal: options.signal,
        },
      ) as Promise<WorkspaceExportJob>;
    },

    async retry(session: Session, workspaceId: string, jobId: string) {
      return exactJobResult(
        await transport.retryWorkspaceExport(session, workspaceId, jobId),
        workspaceId,
        "start",
        jobId,
      );
    },

    async cancel(session: Session, workspaceId: string, jobId: string) {
      return exactJobResult(
        await transport.cancelWorkspaceExport(session, workspaceId, jobId),
        workspaceId,
        "status",
        jobId,
      );
    },

    download(
      session: Session,
      workspaceId: string,
      jobId: string,
      options: { rangeStart?: number; signal?: AbortSignal } = {},
    ) {
      if (options.rangeStart !== undefined || options.signal !== undefined) {
        return transport.downloadWorkspaceExportRange(session, workspaceId, jobId, options);
      }
      return transport.downloadWorkspaceExport(session, workspaceId, jobId);
    },
  };
}

export const workspaceExportService = createWorkspaceExportService();
