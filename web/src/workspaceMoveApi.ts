import type { Session } from "./types";

// Moving one workspace to another Leafen server (workspace_move_in.go and
// workspace_move_out.go): the new workspace's code, the old workspace's check
// and pairs, and each side's state.

type JsonRequest = <T>(path: string, init?: RequestInit, session?: Session | null) => Promise<T>;

export interface WorkspaceMoveIn {
  state: "none" | "waiting" | "receiving" | "importing";
  code?: string;
  expiresAt?: string;
  jobId?: string;
  jobStatus?: string;
  errorCode?: string;
  pages: number;
  files: number;
  comments: number;
  /** The workspace is here, unseen, until the old server asks for it again. */
  unasked?: boolean;
  /** What a closed move brought is still being taken out; another can come once it is. */
  undoing?: boolean;
  /** Where the old server is, where it says so. */
  from?: string;
  /** The old server hasn't said it heard the workspace is here: it may take changes there too. */
  unheard?: boolean;
  /** The old server's owner goes on with the workspace there. */
  keptThere?: boolean;
  /** Once a moved workspace is in: who wasn't paired, to invite, and what was public there, to turn on again. */
  moved?: WorkspaceMovedSummary;
}

export interface WorkspaceMovedSummary {
  people: { name: string; email: string }[];
  links: { pageId: string; title: string }[];
  sites: { pageId: string; title: string }[];
}

export interface WorkspaceMoveCounts {
  pages: number;
  files: number;
  comments: number;
}

export interface WorkspaceMoveOut {
  state: "none" | "sending" | "moved" | "failed";
  step?: string;
  movedTo?: string;
  errorCode?: string;
  report?: { here: WorkspaceMoveCounts; there: WorkspaceMoveCounts };
  /** When the new server last answered, while it doesn't. */
  unheardSince?: string;
  /** A workspace that took changes on both servers: what changed on each since. */
  apart?: { since: string; here: WorkspaceMoveChanged; there: WorkspaceMoveChanged };
}

export interface WorkspaceMoveChanged {
  count: number;
  /** The last of them its owner opens. */
  pages: { id: string; title: string }[];
}

export interface WorkspaceMovePerson {
  id: string;
  name: string;
  email: string;
  role: string;
  suggestion?: string;
}

export interface WorkspaceMoveAccount {
  id: string;
  name: string;
  email: string;
}

export interface WorkspaceMoveCheck {
  to: string;
  release: string;
  people: WorkspaceMovePerson[];
  accounts: WorkspaceMoveAccount[];
  pagesHere: number;
  /** Whose private pages the owner doesn't open, and how many each: a matched person's go with them, the rest stay here. */
  stays?: WorkspaceMoveKeptPages[];
}

export interface WorkspaceMoveKeptPages {
  /** The person's, as `people` names them. */
  id: string;
  name: string;
  email: string;
  pages: number;
}

export const workspaceMoveErrorCodes = {
  codeInvalid: "LEAFEN_WORKSPACE_MOVE_CODE_INVALID",
  notEmpty: "LEAFEN_WORKSPACE_MOVE_NOT_EMPTY",
  failed: "LEAFEN_WORKSPACE_MOVE_FAILED",
  /** The new server already has the workspace's pages: it was moved or imported there before. */
  alreadyHere: "LEAFEN_WORKSPACE_MOVE_ALREADY_HERE",
  /** Less text arrived on the new server than the move carried. */
  incomplete: "LEAFEN_WORKSPACE_MOVE_INCOMPLETE",
  /** The code was made on this server, where the workspace already is. */
  sameServer: "LEAFEN_WORKSPACE_MOVE_SAME_SERVER",
  /** The new server is an older version, which can't take this one's data. */
  versionOlder: "LEAFEN_WORKSPACE_MOVE_VERSION_OLDER",
} as const;

export function createWorkspaceMoveApi(request: JsonRequest) {
  const path = (workspaceId: string, side: "move-in" | "move-out") => `/workspaces/${encodeURIComponent(workspaceId)}/${side}`;
  return {
    workspaceMoveIn: (session: Session, workspaceId: string, signal?: AbortSignal) =>
      request<WorkspaceMoveIn>(path(workspaceId, "move-in"), { method: "GET", signal }, session),
    openWorkspaceMoveIn: (session: Session, workspaceId: string) =>
      request<WorkspaceMoveIn>(path(workspaceId, "move-in"), { method: "POST", body: "{}" }, session),
    closeWorkspaceMoveIn: (session: Session, workspaceId: string) =>
      request<WorkspaceMoveIn>(path(workspaceId, "move-in"), { method: "DELETE" }, session),
    workspaceMoveOut: (session: Session, workspaceId: string, signal?: AbortSignal) =>
      request<WorkspaceMoveOut>(path(workspaceId, "move-out"), { method: "GET", signal }, session),
    checkWorkspaceMoveOut: (session: Session, workspaceId: string, code: string) =>
      request<WorkspaceMoveCheck>(`${path(workspaceId, "move-out")}/check`, { method: "POST", body: JSON.stringify({ code }) }, session),
    startWorkspaceMoveOut: (session: Session, workspaceId: string, code: string, pairs: Record<string, string>) =>
      request<WorkspaceMoveOut>(path(workspaceId, "move-out"), { method: "POST", body: JSON.stringify({ code, pairs }) }, session),
    /** The owner's word for where the workspace is, when the new server doesn't answer or both have it. */
    sayWorkspaceMoveWhere: (session: Session, workspaceId: string, there: boolean) =>
      request<WorkspaceMoveOut>(`${path(workspaceId, "move-out")}/where`, { method: "POST", body: JSON.stringify({ there }) }, session),
  };
}
