import { LeafenApiError, request } from "../apiTransport";
import type { Session } from "../types";
import {
  publicMutationErrorCodes,
  publicMutationPaths,
  type PublicMutationAgentGrantScopeInput,
  type PublicMutationAppConnectionInput,
  type PublicMutationAppConnections,
  type PublicMutationPageAgents,
  type PublicMutationInheritedPeople,
  type PublicMutationInheritedPerson,
  type PublicMutationInput,
  type PublicMutationPageRuleInput,
  type PublicMutationPageRules,
  type PublicMutationOperationResponse,
  type PublicMutationPermission,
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
// server's answer follows (2026-11-16: on a NAS-class
// network each opening drew neither until the server answered, and grew some
// 90px as they came in). The invite directory is not kept: a summary leaves it
// out, and the window's own read brings it. An answer to a request asked
// before the one kept doesn't replace it (a summary out since the page opened,
// answered after a change made in the window).
// Of those, the last whole list of each page's people, every window of it, is
// kept apart (wholeKnown), by the same order of asking: a summary of its first
// window alone, asked since, takes the window's first frame, and a change made
// in the window puts its person's lines in the whole one (withChangedLines).
const KNOWN_PAGES = 100;
type Known = { state: PublicMutationState; asked: number };
const lastKnown = new Map<string, Known>();
const wholeKnown = new Map<string, Known>();
let asks = 0;

function knownKey(session: Session, pageId: string) {
  return `${session.user.id}\u0000${pageId}`;
}

function keep<T>(known: Map<string, T>, key: string, value: T) {
  known.delete(key);
  known.set(key, value);
  if (known.size > KNOWN_PAGES) known.delete(known.keys().next().value!);
}

function heard(session: Session, pageId: string, asked: number, state: PublicMutationState) {
  const key = knownKey(session, pageId);
  const kept = { ...state, principalOptions: [], principalOptionsNextCursor: null };
  if (!state.permissionsNextCursor && (wholeKnown.get(key)?.asked ?? 0) <= asked) keep(wholeKnown, key, { state: kept, asked });
  if ((lastKnown.get(key)?.asked ?? 0) > asked) return state;
  keep(lastKnown, key, { state: kept, asked });
  return state;
}

// A database in a page has a share window of its own (database_share_window.go): its subject is the page's ID with
// the database's, which the page's share routes take as `?database=`.
const DATABASE_SUBJECT = "\u0000database\u0000";

/** The subject of a database's own share window, which every call here takes in place of its page's ID. */
export function databaseShareSubject(pageId: string, databaseId: string) {
  return `${pageId}${DATABASE_SUBJECT}${databaseId}`;
}

/** The page a share window's subject names, and the database in it where it is one's own window ("" for the page's). */
export function subjectOf(subject: string) {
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
  read: { permissionCursor?: string; principalQuery?: string; permissionsOf?: string; summary?: "1"; people?: "1" },
  signal: AbortSignal,
): Promise<PublicMutationStateResponse> {
  return request<PublicMutationStateResponse>(
    mutationPath(pageId, new URLSearchParams(read)),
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
    const next = await stateWindow(session, pageId, { permissionCursor }, signal);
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

type LinesOf = { type: "user" | "email"; id: string };

/** Whose lines a change of one person's or address's share makes anew: the one the input names, or the line it changes. */
function changedLinesOf(held: PublicMutationState | undefined, input: PublicMutationInput): LinesOf | null {
  if (input.action !== "grant_permission" && input.action !== "update_permission" && input.action !== "remove_permission") return null;
  const line = input.permissionId ? held?.permissions.find(permission => permission.id === input.permissionId) : undefined;
  const type = line?.principalType ?? input.principalType;
  const raw = line?.principalId ?? input.principalId ?? "";
  // An address is kept as the server lowers it (normalizePageShareEmail); one past ASCII is read again whole.
  const id = type === "email" ? raw.trim().toLowerCase() : raw;
  if ((type !== "user" && type !== "email") || !id || (type === "email" && /[^\x00-\x7f]/u.test(id))) return null;
  return { type, id };
}

/** A page's people held before, with the lines of the one person or address `of` read anew (`lines`) in place of theirs, by whichever name each has them. */
function putLinesIn(held: PublicMutationPermission[], lines: PublicMutationPermission[], of: LinesOf) {
  const fresh = new Map(lines.map(permission => [permission.id, permission]));
  const personOf = (permission: PublicMutationPermission) => (permission.principalType === "user" ? permission.principalId : permission.principalUserId ?? "");
  const person = of.type === "user" ? of.id : lines.map(personOf).find(Boolean);
  const theirs = (permission: PublicMutationPermission) => (person ? personOf(permission) === person : false)
    || (of.type === "email" && permission.principalType === "email" && permission.principalId.trim().toLowerCase() === of.id);
  const kept = held.flatMap(permission => fresh.has(permission.id)
    ? [fresh.get(permission.id)!] : theirs(permission) ? [] : [permission]);
  return [...kept, ...lines.filter(permission => !held.some(line => line.id === permission.id))];
}

/**
 * The page's people after a change of one person's or address's share, from those held before it — every window,
 * read at the revision the change was made against — with that one's lines read anew alone, instead of every window
 * again (2026-12-14: a page shared with thousands read them all for each person invited, the window busy meanwhile).
 * Null where it can't be told so: the held list isn't whole or not of that revision, the change isn't of one
 * person's share, the page changed again meanwhile, or the first window the change answered with differs from it.
 */
async function withChangedLines(
  session: Session,
  pageId: string,
  input: PublicMutationInput,
  of: LinesOf | null,
  answered: PublicMutationState,
  signal: AbortSignal,
): Promise<PublicMutationState | null> {
  const held = wholeKnown.get(knownKey(session, pageId))?.state;
  if (!of || !answered.permissionsNextCursor || subjectOf(pageId).database || !held || held.permissionsNextCursor
      || held.revision !== input.expectedRevision) return null;
  let lines: PublicMutationState;
  try {
    lines = (await stateWindow(session, pageId, { permissionsOf: `${of.type}:${of.id}` }, signal)).state;
  } catch (error) {
    // The change was made: a read of it that fails reads every window, as before.
    if (signal.aborted) throw error;
    return null;
  }
  if (lines.revision !== answered.revision) return null;
  const all = putLinesIn(held.permissions, lines.permissions, of);
  const first = answered.permissions;
  if (first.some((permission, index) => all[index]?.id !== permission.id)) return null;
  return { ...answered, permissions: [...first, ...all.slice(first.length)], permissionsNextCursor: null };
}

// This tab's last change of each page's sharing, for each person: the revision it answered with and whose share it
// changed, if one person's or address's. The workspace's notices that come within a few seconds after it — of a page's
// sharing changed, of the person's access maybe changed — are that change's own, as a rule (readAgain).
const OWN_CHANGE_ECHO_MS = 10_000;
const ownChanges = new Map<string, { revision: number; of: LinesOf | null; at: number }>();

function changedHere(session: Session, pageId: string, revision: number, of: LinesOf | null) {
  if (!subjectOf(pageId).database) keep(ownChanges, knownKey(session, pageId), { revision, of, at: Date.now() });
}

/**
 * The people of a page read from its first window (first) with the rest of them held (held, every line), when nothing
 * of the page's sharing moved since those were read: the same revision, the person managing it as then and reading its
 * people, and the window's lines those the held list starts with. Null otherwise, or where the window is all there is.
 */
function withHeldLines(held: PublicMutationState, first: PublicMutationState): PublicMutationPermission[] | null {
  const lines = first.permissions;
  if (held.permissionsNextCursor || first.revision !== held.revision || first.canManage !== held.canManage || first.ownLineOnly
      || lines.some((permission, index) => held.permissions[index]?.id !== permission.id)) return null;
  return [...lines, ...held.permissions.slice(lines.length)];
}

/** What a share window reads again at: some page's sharing changed in its workspace, or the person's access may have. */
export type ShareNotice = "sharing" | "access";

/**
 * A page's sharing read again at the workspace's notice that some page's sharing there changed, or that the person's
 * access may have (pageShareEvents.ts), by a share window holding every line of the page's people (held). A notice
 * just after this tab's own change of the page, the page still at the revision that change answered with, keeps the
 * lines held — the list doesn't drop to its first window and fill again — and reads only the lines of the one the
 * change was for (permissionsOf), which bring their invitation mail's fate as it is by now (sent, or failed
 * meanwhile), or, for a change of no one's share, the first window without the people to invite; the rest of the
 * sharing, as the person may see it now, comes with either. A notice of the person's access reads the first window,
 * the people to invite with it, and keeps the rest of the lines held when nothing of the page's sharing moved
 * (withHeldLines): one change of a page's sharing made elsewhere also moves everyone's access in its workspace, and
 * the sharing notice it gave just before has read the page whole (2026-12-15: a page shared with thousands was read
 * whole twice for it). Any other notice, the page changed meanwhile, or the person no longer managing it or reading
 * its people, reads every window, as before — some page's sharing may change what this page's lines say without
 * moving its revision (what the pages above give its people).
 */
async function readAgain(session: Session, pageId: string, held: PublicMutationState, signal: AbortSignal, notice: ShareNotice = "sharing") {
  const own = ownChanges.get(knownKey(session, pageId)), asked = ++asks;
  if (own && own.revision === held.revision && Date.now() - own.at < OWN_CHANGE_ECHO_MS && !held.permissionsNextCursor) {
    const now = (await stateWindow(session, pageId, own.of ? { permissionsOf: `${own.of.type}:${own.of.id}` }
      : { summary: "1", people: "1" }, signal)).state;
    const permissions = now.revision !== held.revision || now.canManage !== held.canManage || now.ownLineOnly ? null
      : own.of ? putLinesIn(held.permissions, now.permissions, own.of) : withHeldLines(held, now);
    if (permissions) {
      return { state: heard(session, pageId, asked, { ...now, permissions, permissionsNextCursor: null,
        principalOptions: held.principalOptions, principalOptionsNextCursor: held.principalOptionsNextCursor }) };
    }
  }
  return readState(session, pageId, signal, undefined, notice === "access" ? held : undefined);
}

/**
 * A page's sharing, every window of its people; with a list of them held (held, at a notice of the person's access),
 * the first window alone where it finds nothing of the page's sharing moved since (withHeldLines).
 */
async function readState(
  session: Session,
  pageId: string,
  signal: AbortSignal,
  onWindow?: StateWindowListener,
  held?: PublicMutationState,
): Promise<PublicMutationStateResponse> {
  for (let attempt = 0; attempt < 2; attempt += 1) {
    throwIfAborted(signal);
    try {
      const asked = ++asks;
      const initial = await stateWindow(session, pageId, {}, signal);
      const kept = held && !subjectOf(pageId).database && initial.state.permissionsNextCursor ? withHeldLines(held, initial.state) : null;
      return {
        state: heard(session, pageId, asked, kept ? { ...initial.state, permissions: kept, permissionsNextCursor: null }
          : await drainPermissionWindows(session, pageId, initial.state, signal, onWindow)),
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
  const expectedRevision = input.expectedRevision, asked = ++asks, key = knownKey(session, pageId);
  const of = changedLinesOf((wholeKnown.get(key) ?? lastKnown.get(key))?.state, input);
  const response = await request<PublicMutationResponse>(
    mutationPath(pageId),
    {
      method: publicMutationPaths.mutate.method,
      body: JSON.stringify({ ...input, expectedRevision }),
      signal,
    },
    session,
  );
  changedHere(session, pageId, response.state.revision, of);
  try {
    const changed = await withChangedLines(session, pageId, input, of, response.state, signal);
    if (changed) onWindow?.(changed);
    return {
      ...response,
      state: heard(session, pageId, asked, changed ?? await drainPermissionWindows(session, pageId, response.state, signal, onWindow)),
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
  changedHere(session, pageId, response.state.revision, null);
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
  changedHere(session, pageId, response.state.revision, null);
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

/** The agents that reach a page, for whoever opens its share window (page_agents.go). */
function pageAgents(session: Session, pageId: string, signal: AbortSignal) {
  return request<PublicMutationPageAgents>(
    publicMutationPaths.pageAgents.path.replace("{pageId}", encodeURIComponent(pageId)),
    { method: publicMutationPaths.pageAgents.method, signal },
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
 * it (a connection another person added at the same moment had said only
 * that it couldn't change it).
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

/**
 * Everyone one page above gives a page, every window of them; for a database's own share window (its subject), its
 * page's people, the row it opens with naming the first of them (database_share_window_people.go).
 */
async function inheritedPeople(session: Session, subject: string, fromPageId: string, signal?: AbortSignal) {
  const { pageId, database } = subjectOf(subject);
  const people: PublicMutationInheritedPerson[] = [];
  let cursor = "";
  do {
    const search = new URLSearchParams({ from: fromPageId, ...(database ? { database } : {}), ...(cursor ? { cursor } : {}) });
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
  pageAgents,
  changeAppConnection,
  state: readState,
  readAgain,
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
  /** The people and groups to invite whose name or address holds what is typed: those past the ones a read of the sharing gives. */
  principalsNamed: async (session: Session, pageId: string, words: string, signal: AbortSignal) => (
    await stateWindow(session, pageId, { principalQuery: words }, signal)
  ).state.principalOptions,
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
