import { LeafenApiError, request } from "../apiTransport";
import type { Session } from "../types";
import {
  publicMutationErrorCodes,
  publicMutationPaths,
  type PublicMutationAgentGrantScopeInput,
  type PublicMutationAppConnectionInput,
  type PublicMutationAppConnections,
  type PublicMutationInheritedPeople,
  type PublicMutationInheritedPerson,
  type PublicMutationInput,
  type PublicMutationPageRuleInput,
  type PublicMutationPageRules,
  type PublicMutationOperationResponse,
  type PublicMutationResponse,
  type PublicMutationShareInheritanceInput,
  type PublicMutationState,
  type PublicMutationStateResponse,
} from "../publicMutationWire.generated";
import { pageReadAlone } from "./pageReadAlone";

type StateWindowListener = (state: PublicMutationState) => void;

// What this tab last heard of each page's sharing, for each person: every
// read and change of it here leaves its answer, and a share window opens with
// it — who has the page and how it is open — in its first frame while the
// server's answer follows, as Notion's does (2026-11-16: on a NAS-class
// network each opening drew neither until the server answered, and grew some
// 90px as they came in). The invite directory is not kept: a summary leaves it
// out, and the window's own read brings it. An answer to a request asked
// before the one kept doesn't replace it (a summary out since the page opened,
// answered after a change made in the window).
const KNOWN_PAGES = 100;
const lastKnown = new Map<string, { state: PublicMutationState; asked: number }>();
let asks = 0;

function knownKey(session: Session, pageId: string) {
  return `${session.user.id}\u0000${pageId}`;
}

function heard(session: Session, pageId: string, asked: number, state: PublicMutationState) {
  const key = knownKey(session, pageId);
  if ((lastKnown.get(key)?.asked ?? 0) > asked) return state;
  lastKnown.delete(key);
  lastKnown.set(key, { state: { ...state, principalOptions: [], principalOptionsNextCursor: null }, asked });
  if (lastKnown.size > KNOWN_PAGES) lastKnown.delete(lastKnown.keys().next().value!);
  return state;
}

// A database in a page has a share window of its own (database_share_window.go): its subject is the page's ID with
// the database's, which the page's share routes take as `?database=`.
const DATABASE_SUBJECT = "\u0000database\u0000";

/** The subject of a database's own share window, which every call here takes in place of its page's ID. */
export function databaseShareSubject(pageId: string, databaseId: string) {
  return `${pageId}${DATABASE_SUBJECT}${databaseId}`;
}

function subjectOf(subject: string) {
  const [pageId, database = ""] = subject.split(DATABASE_SUBJECT);
  return { pageId, database };
}

function mutationPath(subject: string, params = new URLSearchParams()): string {
  const { pageId, database } = subjectOf(subject);
  if (database) params.set("database", database);
  const query = params.size > 0 ? `?${params.toString()}` : "";
  return `${publicMutationPaths.state.path.replace("{pageId}", encodeURIComponent(pageId))}${query}`;
}

function operationPath(pageId: string, operationId: string, continuation = false): string {
  const route = continuation
    ? publicMutationPaths.continueOperation.path
    : publicMutationPaths.operation.path;
  return route
    .replace("{pageId}", encodeURIComponent(pageId))
    .replace("{operationId}", encodeURIComponent(operationId));
}

function throwIfAborted(signal: AbortSignal): void {
  if (signal.aborted) throw new DOMException("Public mutation request aborted.", "AbortError");
}

async function stateWindow(
  session: Session,
  pageId: string,
  permissionCursor: string | null,
  principalCursor: string | null,
  signal: AbortSignal,
): Promise<PublicMutationStateResponse> {
  const params = new URLSearchParams();
  if (permissionCursor) params.set("permissionCursor", permissionCursor);
  if (principalCursor) params.set("principalCursor", principalCursor);
  return request<PublicMutationStateResponse>(
    mutationPath(pageId, params),
    { method: publicMutationPaths.state.method, signal },
    session,
  );
}

function assertContinuation(pageId: string, expectedRevision: number, next: PublicMutationState) {
  if (next.revision !== expectedRevision || next.pageId !== subjectOf(pageId).pageId) {
    throw new LeafenApiError(
      publicMutationErrorCodes.revisionConflict,
      409,
      "public-mutation-state-changed",
      "Public mutation state changed during continuation.",
    );
  }
}

async function drainPermissionWindows(
  session: Session,
  pageId: string,
  initial: PublicMutationState,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
): Promise<PublicMutationState> {
  let merged = { ...initial, permissions: [...initial.permissions] };
  onWindow?.(merged);
  let permissionCursor = initial.permissionsNextCursor;
  while (permissionCursor) {
    throwIfAborted(signal);
    const next = await stateWindow(session, pageId, permissionCursor, null, signal);
    assertContinuation(pageId, merged.revision, next.state);
    merged = {
      ...merged,
      permissions: [...merged.permissions, ...next.state.permissions],
      permissionsNextCursor: next.state.permissionsNextCursor,
    };
    permissionCursor = next.state.permissionsNextCursor;
    onWindow?.(merged);
  }
  return { ...merged, permissionsNextCursor: null };
}

async function readState(
  session: Session,
  pageId: string,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
): Promise<PublicMutationStateResponse> {
  for (let attempt = 0; attempt < 2; attempt += 1) {
    throwIfAborted(signal);
    try {
      const asked = ++asks;
      const initial = await stateWindow(session, pageId, null, null, signal);
      return {
        state: heard(session, pageId, asked, await drainPermissionWindows(session, pageId, initial.state, signal, onWindow)),
      };
    } catch (error) {
      if (!(error instanceof LeafenApiError) ||
          error.code !== publicMutationErrorCodes.revisionConflict || attempt === 1) throw error;
    }
  }
  throw new Error("Public mutation state continuation exhausted.");
}

async function mutate(
  session: Session,
  pageId: string,
  input: PublicMutationInput,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
): Promise<PublicMutationResponse> {
  throwIfAborted(signal);
  const expectedRevision = input.expectedRevision, asked = ++asks;
  const response = await request<PublicMutationResponse>(
    mutationPath(pageId),
    {
      method: publicMutationPaths.mutate.method,
      body: JSON.stringify({ ...input, expectedRevision }),
      signal,
    },
    session,
  );
  try {
    return {
      ...response,
      state: heard(session, pageId, asked, await drainPermissionWindows(session, pageId, response.state, signal, onWindow)),
    };
  } catch (error) {
    if (!(error instanceof LeafenApiError) || error.code !== publicMutationErrorCodes.revisionConflict) {
      throw error;
    }
    return { ...response, state: (await readState(session, pageId, signal, onWindow)).state };
  }
}

/** Unlinks a page's sharing from its parent's with one change, or links it again. */
async function shareInheritance(
  session: Session,
  pageId: string,
  input: PublicMutationShareInheritanceInput,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
): Promise<PublicMutationStateResponse> {
  throwIfAborted(signal);
  const asked = ++asks;
  const response = await request<PublicMutationStateResponse>(
    publicMutationPaths.shareInheritance.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: publicMutationPaths.shareInheritance.method, body: JSON.stringify(input), signal },
    session,
  );
  return { state: heard(session, pageId, asked, await drainPermissionWindows(session, pageId, response.state, signal, onWindow)) };
}

/** Who may connect agents to a page: everyone with access, or full access only. */
async function agentGrantScope(
  session: Session,
  pageId: string,
  input: PublicMutationAgentGrantScopeInput,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
): Promise<PublicMutationStateResponse> {
  throwIfAborted(signal);
  const asked = ++asks;
  const response = await request<PublicMutationStateResponse>(
    publicMutationPaths.agentGrantScope.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: publicMutationPaths.agentGrantScope.method, body: JSON.stringify(input), signal },
    session,
  );
  return { state: heard(session, pageId, asked, await drainPermissionWindows(session, pageId, response.state, signal, onWindow)) };
}

/** The apps connected to a page, for those who may edit it, and whether they may change them. */
function appConnections(session: Session, pageId: string, signal: AbortSignal) {
  return request<PublicMutationAppConnections>(
    publicMutationPaths.appConnections.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: publicMutationPaths.appConnections.method, signal },
    session,
  );
}

/** Whether a page's connections are already as the change asks: connected, or taken off. */
function appConnectionAsAsked(state: PublicMutationAppConnections, input: PublicMutationAppConnectionInput) {
  const connect = input.action === "connect";
  if (input.grantId) {
    const reach = state.notionConnections.find((connection) => connection.grantId === input.grantId)?.reach ?? "none";
    return connect ? reach !== "none" : reach === "none";
  }
  if (connect) return state.connections.some((connection) => connection.principalId === input.principalId);
  return !state.connections.some((connection) => connection.shareId === input.shareId);
}

/**
 * Connects an app or a Notion-compatible connection to a page, or takes it
 * off, against the sharing's revision last read. Where the page's sharing
 * changed meanwhile — another person connected the same one, or shared the
 * page — the connections are read again: one already as asked answers as
 * done, with the list as it is now, and else the change is made once more on
 * it (Notion's "연결" has no revision to refuse; a connection another person
 * added at the same moment had said only that it couldn't change it).
 */
async function changeAppConnection(session: Session, pageId: string, input: PublicMutationAppConnectionInput, signal?: AbortSignal) {
  const send = (expectedRevision: number) => request<PublicMutationAppConnections>(
    publicMutationPaths.changeAppConnection.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: publicMutationPaths.changeAppConnection.method, body: JSON.stringify({ ...input, expectedRevision }), signal },
    session,
  );
  try {
    return await send(input.expectedRevision);
  } catch (error) {
    if (!(error instanceof LeafenApiError) || error.code !== publicMutationErrorCodes.revisionConflict) throw error;
    const now = await appConnections(session, pageId, signal ?? new AbortController().signal);
    return appConnectionAsAsked(now, input) ? now : send(now.revision);
  }
}

/** Everyone one page above gives a page, every window of them. */
async function inheritedPeople(session: Session, pageId: string, fromPageId: string, signal?: AbortSignal) {
  const people: PublicMutationInheritedPerson[] = [];
  let cursor = "";
  do {
    const search = new URLSearchParams({ from: fromPageId, ...(cursor ? { cursor } : {}) });
    const read = await request<PublicMutationInheritedPeople>(
      `${publicMutationPaths.inheritedPeople.path.replace("{pageId}", encodeURIComponent(pageId))}?${search}`,
      { method: publicMutationPaths.inheritedPeople.method, signal },
      session,
    );
    people.push(...read.people);
    cursor = read.nextCursor ?? "";
  } while (cursor);
  return people;
}

/** The page's rules read narrowed to one of its databases, opened on its own (database_page_rules_scope.go). */
const ofDatabase = (databaseId: string) => databaseId ? `?${new URLSearchParams({ database: databaseId })}` : "";

/** A database page's page-level rules and the properties one may name; with a database, that one's alone. */
function pageRules(session: Session, pageId: string, signal: AbortSignal, databaseId = "") {
  return request<PublicMutationPageRules>(
    publicMutationPaths.pageRules.path.replace("{pageId}", encodeURIComponent(pageId)) + ofDatabase(databaseId),
    { method: publicMutationPaths.pageRules.method, signal },
    session,
  );
}

function changePageRule(session: Session, pageId: string, input: PublicMutationPageRuleInput, databaseId = "") {
  return request<PublicMutationPageRules>(
    publicMutationPaths.changePageRule.path.replace("{pageId}", encodeURIComponent(pageId)) + ofDatabase(databaseId),
    { method: publicMutationPaths.changePageRule.method, body: JSON.stringify(input) },
    session,
  );
}

export const publicMutationService = {
  shareInheritance,
  inheritedPeople,
  pageRules,
  changePageRule,
  agentGrantScope,
  appConnections,
  changeAppConnection,
  state: readState,
  /** What was last heard of a page's sharing here, as the share window opens with it (`heard`). */
  lastKnown: (session: Session, pageId: string) => lastKnown.get(knownKey(session, pageId))?.state ?? null,
  // A page's top bar and its database each read the summary as they open;
  // they share the one read out (lib/sameTaskReads.ts). The share button's
  // asks for the people too (`people`), the ones its window opens with.
  // A page read for its databases alone is asked at its database (pageReadAlone.ts).
  summary: async (session: Session, pageId: string, signal: AbortSignal, people = false) => {
    const asked = ++asks, alone = subjectOf(pageId).database ? undefined : pageReadAlone(pageId)?.[0];
    const response = await request<PublicMutationStateResponse>(
      mutationPath(alone ? databaseShareSubject(pageId, alone) : pageId, new URLSearchParams(people ? { summary: "1", people: "1" } : { summary: "1" })),
      { method: publicMutationPaths.state.method, signal },
      session,
      { shareWhileOut: true },
    );
    if (people) heard(session, pageId, asked, response.state);
    return response;
  },
  mutate,
  principalWindow: async (
    session: Session,
    pageId: string,
    principalCursor: string,
    expectedRevision: number,
    signal: AbortSignal,
  ) => {
    const next = await stateWindow(session, pageId, null, principalCursor, signal);
    assertContinuation(pageId, expectedRevision, next.state);
    return next;
  },
  operation: (
    session: Session,
    pageId: string,
    operationId: string,
    signal: AbortSignal,
  ) => request<PublicMutationOperationResponse>(
    operationPath(pageId, operationId),
    { method: publicMutationPaths.operation.method, signal },
    session,
  ),
  continueOperation: (
    session: Session,
    pageId: string,
    operationId: string,
    signal: AbortSignal,
  ) => request<PublicMutationOperationResponse>(
    operationPath(pageId, operationId, true),
    { method: publicMutationPaths.continueOperation.method, signal },
    session,
  ),
};
