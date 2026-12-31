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
  /** The old server is finishing what goes on in the workspace, and sends it then. */
  comes?: boolean;
  /** It goes on there because less arrived here than it sent. */
  short?: boolean;
  /** Once a moved workspace is in: who wasn't paired, to invite, and what was public there, to turn on again. */
  moved?: WorkspaceMovedSummary;
}

export interface WorkspaceMovedSummary {
  people: { name: string; email: string }[];
  links: { pageId: string; title: string }[];
  sites: { pageId: string; title: string }[];
  /** The forms open to the web there that aren't here, each at its database's view. */
  forms: { pageId: string; viewId: string; title: string }[];
}

/** What a workspace has open to the web on the old server, which arrives closed: pages with a web link, sites, forms. */
export interface WorkspaceMovePublic {
  links: number;
  sites: number;
  forms: number;
}

export interface WorkspaceMoveCounts {
  pages: number;
  /** The database items among the pages; a server of an earlier version doesn't count them. */
  rows?: number;
  files: number;
  comments: number;
  /** Told only where fewer arrived: the blocks, and the pages with text. */
  bodies?: { blocks: number; pages: number };
}

/** Work in the workspace that a move waits for: how many of a kind, and how far they are where they count. */
export interface WorkspaceMoveWait {
  kind: "import" | "copy" | "move" | "upload" | "automation" | "change";
  count: number;
  done?: number;
  total?: number;
}

export interface WorkspaceMoveReport {
  here: WorkspaceMoveCounts;
  there: WorkspaceMoveCounts;
  /** Both servers counted what went: only then do the counts say whether everything is there. */
  compared?: boolean;
  /** Private pages of people not matched, which stay here. */
  stays?: number;
  /** Files the pages name that couldn't go: still being uploaded, or gone. */
  filesOut?: number;
  /** Places the new server couldn't bring in as they were, which it names there. */
  leftOut?: number;
}

export interface WorkspaceMoveOut {
  state: "none" | "sending" | "moved" | "failed";
  step?: string;
  movedTo?: string;
  errorCode?: string;
  /** This server's release, which the new one must be no older than. */
  release?: string;
  /**
   * At the step "wait", what goes on in the workspace that the move waits for,
   * the workspace taking changes until it begins; or what one that stopped had waited for.
   */
  waits?: WorkspaceMoveWait[];
  /** Once it moved, or stopped because less arrived. */
  report?: WorkspaceMoveReport;
  /** When the new server last answered, while it doesn't. */
  unheardSince?: string;
  /** A workspace that took changes on both servers: what changed on each since. */
  apart?: { since: string; here: WorkspaceMoveChanged; there: WorkspaceMoveChanged };
  /** Once it moved, for its owner: what it still has open to the web here. */
  public?: WorkspaceMovePublic;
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
  /** Whoever checks the code, who moves the workspace. */
  self?: boolean;
}

export interface WorkspaceMoveAccount {
  id: string;
  name: string;
  email: string;
  /** Who made the code: a mover not matched has their private pages there become this account's. */
  maker?: boolean;
}

export interface WorkspaceMoveCheck {
  to: string;
  release: string;
  people: WorkspaceMovePerson[];
  accounts: WorkspaceMoveAccount[];
  pagesHere: number;
  /** Whose private pages the owner doesn't open, and how many each: a matched person's go with them, the rest stay here. */
  stays?: WorkspaceMoveKeptPages[];
  /** The private pages of whoever checks the code. */
  ownPages?: number;
  /** What goes on in the workspace, which the move waits for first. */
  waits?: WorkspaceMoveWait[];
  /** What it has open to the web, which arrives closed. */
  public?: WorkspaceMovePublic;
}

/** Whether a move is being sent, its workspace taking no changes: not while it still waits. */
export const workspaceMoveIsSending = (move?: WorkspaceMoveOut | null) => move?.state === "sending" && move.step !== "wait";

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
  /** Less arrived on the new server than the move carried; its report says how much of what. */
  incomplete: "LEAFEN_WORKSPACE_MOVE_INCOMPLETE",
  /** It waited a day for what went on in the workspace; `waits` says what. */
  waited: "LEAFEN_WORKSPACE_MOVE_WAITED",
  /** The code was made on this server, where the workspace already is. */
  sameServer: "LEAFEN_WORKSPACE_MOVE_SAME_SERVER",
  /** The new server is an older version, which can't take this one's data. */
  versionOlder: "LEAFEN_WORKSPACE_MOVE_VERSION_OLDER",
  /** The new server doesn't answer at a public address, where alone someone from outside the organization, or who signed up on their own, moves a workspace. */
  notPublic: "LEAFEN_WORKSPACE_MOVE_NOT_PUBLIC",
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
    /** Ends a move that still waits for what goes on in the workspace. */
    cancelWorkspaceMoveOut: (session: Session, workspaceId: string) =>
      request<WorkspaceMoveOut>(path(workspaceId, "move-out"), { method: "DELETE" }, session),
    /** The owner's word for where the workspace is, when the new server doesn't answer or both have it. */
    sayWorkspaceMoveWhere: (session: Session, workspaceId: string, there: boolean) =>
      request<WorkspaceMoveOut>(`${path(workspaceId, "move-out")}/where`, { method: "POST", body: JSON.stringify({ there }) }, session),
  };
}
