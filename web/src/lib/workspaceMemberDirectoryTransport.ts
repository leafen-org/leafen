import { api } from "@/api";
import {
  administratorMemberAddPolicies,
  type AdministratorMemberAddPolicy,
} from "@/administratorWire.generated";
import {
  workspaceMembershipBounds,
  type WorkspaceMemberDirectoryItem,
  type WorkspaceMemberDirectoryResponse,
  type WorkspaceMemberInvitation,
} from "@/workspaceMembershipWire.generated";
import { askAsServerReads } from "@/lib/earlierServer";
import type { Session } from "@/types";

/**
 * The members' read on a server of an earlier release (lib/earlierServer.ts):
 * by account alone, at most so many a page — it gives no window in order.
 */
const EARLIER_MEMBERS = "workspace-members";
const EARLIER_PAGE_SIZE = 32;

export type WorkspaceMemberDirectoryContext = {
  session: Session;
  sessionIdentity: string;
  workspaceId: string;
  requestGeneration: number;
  signal: AbortSignal;
  current: () => {
    sessionIdentity: string;
    userId: string;
    workspaceId: string;
    requestGeneration: number;
  };
};

export type WorkspaceMemberDirectorySnapshot = {
  authorityRevision: number;
  memberAddPolicy: AdministratorMemberAddPolicy;
  memberAddPolicyRevision: number;
  memberRequests?: boolean;
  currentMember: WorkspaceMemberDirectoryItem;
  members: WorkspaceMemberDirectoryItem[];
  /** The invitations waiting for their address to sign up, oldest first: the first window of them. */
  invitations: WorkspaceMemberInvitation[];
  /** Where the invitations after the window start, null when it holds them all, and how many wait in all. */
  invitationsNext: string | null;
  invitationCount: number;
  /**
   * Read as the members table's first window (readFirstWorkspaceMembers):
   * where the members after it start, null when it holds them all; absent
   * when every member was read.
   */
  membersNext?: string | null;
  /** The language the first window was ordered in. */
  locale?: string;
  /** How many people the workspace has (apps not counted), and of them its owners. */
  peopleCount?: number;
  ownerCount?: number;
};

/**
 * The members table's order and words: by name or role, either way round,
 * in the reader's language. `roles` are those that language names with the
 * words, whose people the words find too.
 */
export type WorkspaceMemberOrder = {
  sort: "user" | "role"; descending: boolean; locale: string; query: string; roles?: readonly ("owner" | "member" | "restricted")[];
};

/** A window of the members in the table's order, with the counts the table shows. */
export type WorkspaceMemberWindow = {
  members: WorkspaceMemberDirectoryItem[];
  nextCursor: string | null;
  peopleCount: number;
  ownerCount: number;
  listedCount: number;
};

function abortRead(message: string): never {
  throw new DOMException(message, "AbortError");
}

function isCurrentWorkspaceMemberDirectory(
  context: WorkspaceMemberDirectoryContext,
) {
  const current = context.current();
  return !context.signal.aborted
    && current.sessionIdentity === context.sessionIdentity
    && current.userId === context.session.user.id
    && current.workspaceId === context.workspaceId
    && current.requestGeneration === context.requestGeneration;
}

function assertCurrent(context: WorkspaceMemberDirectoryContext) {
  if (!isCurrentWorkspaceMemberDirectory(context)) {
    throw context.signal.reason ?? abortRead("Workspace member-directory context changed.");
  }
}

function validateMember(
  item: WorkspaceMemberDirectoryItem,
  workspaceId: string,
  seenIds?: Set<string>,
) {
  if (
    !item || typeof item !== "object"
    || typeof item.id !== "string" || !item.id || seenIds?.has(item.id)
    || item.workspaceId !== workspaceId
    || typeof item.userId !== "string" || !item.userId
    || typeof item.displayName !== "string" || !item.displayName
    // An account may have no email (an account starts with a name).
    || typeof item.email !== "string"
    || (item.avatar !== null && typeof item.avatar !== "string")
    || (item.role !== "owner" && item.role !== "member")
    || !Number.isSafeInteger(item.createdAt) || item.createdAt <= 0
    || !Number.isSafeInteger(item.updatedAt) || item.updatedAt <= 0
    || !validMemberships(item.teamspaceCount, item.teamspaces, (teamspace) =>
      typeof teamspace?.id === "string" && typeof teamspace.name === "string" && typeof teamspace.icon === "string"
      && (teamspace.memberCount === undefined || (Number.isSafeInteger(teamspace.memberCount) && teamspace.memberCount >= 0)))
    || !validMemberships(item.groupCount, item.groups, (group) => typeof group?.id === "string" && typeof group.name === "string"
      && (group.memberCount === undefined || (Number.isSafeInteger(group.memberCount) && group.memberCount >= 0)))
  ) throw new Error("Invalid workspace member-directory item.");
  seenIds?.add(item.id);
}

// A person's teamspaces or groups: how many, and at most the first few of them.
function validMemberships<Entry>(count: number | undefined, entries: Entry[] | undefined, valid: (entry: Entry) => boolean) {
  const total = count ?? 0;
  const listed = entries ?? [];
  return Number.isSafeInteger(total) && total >= 0 && Array.isArray(listed)
    && listed.length <= Math.min(total, workspaceMembershipBounds.memberDirectoryMembershipsPerMember) && listed.every(valid);
}

function checkedInvitations(invitations: WorkspaceMemberInvitation[], workspaceId: string, most: number) {
  if (
    !Array.isArray(invitations)
    || invitations.length > most
    || invitations.some((invitation) => (
      !invitation || typeof invitation.id !== "string" || !invitation.id
      || invitation.workspaceId !== workspaceId
      || typeof invitation.email !== "string" || !invitation.email
      || !Number.isSafeInteger(invitation.createdAt) || invitation.createdAt <= 0
    ))
  ) throw new Error("Invalid workspace member invitations.");
  return invitations;
}

function validateInvitations(response: WorkspaceMemberDirectoryResponse, workspaceId: string, first: boolean) {
  // A page without them (a later page, or an older server) has none; an older server's holds them all.
  const invitations = checkedInvitations(response.invitations ?? [], workspaceId, first ? workspaceMembershipBounds.memberInvitations : 0);
  const count = response.invitationCount ?? invitations.length, next = response.invitationsNext ?? null;
  if (!Number.isSafeInteger(count) || count < 0 || (next !== null && (typeof next !== "string" || !next))) {
    throw new Error("Invalid workspace member invitations.");
  }
  return { invitations, invitationsNext: next, invitationCount: count };
}

/** A window of the waiting invitations, on from a cursor ("" for the first). */
export async function readWorkspaceInvitationWindow(
  session: Session, workspaceId: string, cursor: string, signal?: AbortSignal, limit: number = workspaceMembershipBounds.memberInvitationWindowSize,
): Promise<{ items: WorkspaceMemberInvitation[]; next: string | null }> {
  const response = await api.listWorkspaceMemberInvitations(session, workspaceId, cursor, limit, signal);
  return { items: checkedInvitations(response?.invitations, workspaceId, limit), next: response.nextCursor || null };
}

/**
 * Every waiting invitation: one read holds as many as a workspace keeps. A
 * server of an earlier release gives them with the members' first page alone.
 */
export function listAllWorkspaceInvitations(session: Session, workspaceId: string, signal?: AbortSignal): Promise<WorkspaceMemberInvitation[]> {
  return askAsServerReads("workspace-invitations",
    async () => (await readWorkspaceInvitationWindow(session, workspaceId, "", signal, workspaceMembershipBounds.memberInvitations)).items,
    async () => checkedInvitations((await api.listWorkspaceMembers(session, workspaceId, undefined, undefined, undefined, signal)).invitations ?? [],
      workspaceId, workspaceMembershipBounds.memberInvitations));
}

/**
 * Whether an invitation a failed change named still waits, after it: in the
 * people read again when they hold them all, else in all of them; a list that
 * can't be read counts as `unknown`.
 */
export async function invitationWaits(
  context: WorkspaceMemberDirectoryContext, snapshot: WorkspaceMemberDirectorySnapshot,
  match: (invitation: WorkspaceMemberInvitation) => boolean, unknown: boolean,
) {
  if (snapshot.invitations.some(match)) return true;
  if (!snapshot.invitationsNext) return false;
  try {
    return (await listAllWorkspaceInvitations(context.session, context.workspaceId, context.signal)).some(match);
  } catch {
    return unknown;
  }
}

function validatePage(
  response: WorkspaceMemberDirectoryResponse,
  context: WorkspaceMemberDirectoryContext,
): AdministratorMemberAddPolicy {
  const memberAddPolicy = response?.memberAddPolicy;
  if (
    !response || typeof response !== "object"
    || !Number.isSafeInteger(response.authorityRevision) || response.authorityRevision < 0
    || (memberAddPolicy !== administratorMemberAddPolicies.enabled
      && memberAddPolicy !== administratorMemberAddPolicies.disabled)
    || !Number.isSafeInteger(response.memberAddPolicyRevision)
    || response.memberAddPolicyRevision < 1
    || (response.memberRequests !== undefined && typeof response.memberRequests !== "boolean")
    || !Array.isArray(response.members)
    || response.members.length > Math.max(workspaceMembershipBounds.memberDirectoryMaximumPageSize, workspaceMembershipBounds.memberDirectoryWindowSize)
    || (response.nextCursor !== null && (
      typeof response.nextCursor !== "string" || !response.nextCursor
      || response.nextCursor.length > workspaceMembershipBounds.memberDirectoryCursorBytes
    ))
  ) throw new Error("Invalid workspace member-directory page.");
  validateMember(response.currentMember, context.workspaceId);
  if (
    response.currentMember.userId !== context.session.user.id
    || (response.currentMember.role !== "owner" && response.currentMember.role !== "member")
  ) throw new Error("Invalid workspace member-directory principal.");
  return memberAddPolicy;
}

function windowCounts(response: WorkspaceMemberDirectoryResponse) {
  const counts = [response.peopleCount, response.ownerCount, response.listedCount];
  if (counts.some((count) => !Number.isSafeInteger(count) || (count as number) < 0)) {
    throw new Error("Invalid workspace member-directory window counts.");
  }
  return { peopleCount: response.peopleCount as number, ownerCount: response.ownerCount as number, listedCount: response.listedCount as number };
}

/**
 * A window of the workspace's members in the table's order, of those the
 * words find, on from a cursor (the first without one); `limit` of them
 * where one read brings a list as deep as it was scrolled.
 */
export async function readWorkspaceMemberWindow(
  session: Session, workspaceId: string, order: WorkspaceMemberOrder, cursor: string, signal: AbortSignal,
  limit: number = workspaceMembershipBounds.memberDirectoryWindowSize,
): Promise<WorkspaceMemberWindow> {
  const response = await api.listWorkspaceMembers(session, workspaceId, cursor || undefined, limit, undefined, signal, order);
  if (!response || !Array.isArray(response.members) || response.members.length > limit
    || (response.nextCursor !== null && (typeof response.nextCursor !== "string" || !response.nextCursor))) {
    throw new Error("Invalid workspace member-directory window.");
  }
  const seenIds = new Set<string>();
  for (const item of response.members) validateMember(item, workspaceId, seenIds);
  return { members: response.members, nextCursor: response.nextCursor, ...windowCounts(response) };
}

/**
 * The workspace's people as 설정 › 사람 opens them: its first window by
 * name in the reader's language, with how many people there are and where
 * the rest start, which the table reads as its end comes into view — never
 * the whole list first (a workspace of 10,000 took some thirty seconds
 * that way). A server of an earlier release has no such window and gives
 * every member, which the table orders and searches in hand.
 */
export function readFirstWorkspaceMembers(
  context: WorkspaceMemberDirectoryContext, locale: string,
): Promise<WorkspaceMemberDirectorySnapshot> {
  return askAsServerReads(EARLIER_MEMBERS, () => readFirstMemberWindow(context, locale), () => readEveryMember(context, EARLIER_PAGE_SIZE));
}

async function readFirstMemberWindow(
  context: WorkspaceMemberDirectoryContext, locale: string,
): Promise<WorkspaceMemberDirectorySnapshot> {
  assertCurrent(context);
  const response = await api.listWorkspaceMembers(context.session, context.workspaceId, undefined,
    workspaceMembershipBounds.memberDirectoryWindowSize, undefined, context.signal,
    { sort: "user", descending: false, locale, query: "" });
  assertCurrent(context);
  const memberAddPolicy = validatePage(response, context);
  const invitations = validateInvitations(response, context.workspaceId, true);
  const seenIds = new Set<string>();
  for (const item of response.members) validateMember(item, context.workspaceId, seenIds);
  const { peopleCount, ownerCount } = windowCounts(response);
  return {
    authorityRevision: response.authorityRevision,
    memberAddPolicy,
    memberAddPolicyRevision: response.memberAddPolicyRevision,
    memberRequests: response.memberRequests === true,
    currentMember: response.currentMember,
    members: response.members,
    ...invitations,
    membersNext: response.nextCursor,
    locale,
    peopleCount,
    ownerCount,
  };
}

/**
 * Every member, page after page by account: for those that need them all (a
 * group's names, a mapping's choices). A page holds thousands, so ten
 * thousand people take three reads.
 */
export function listAllWorkspaceMembers(
  context: WorkspaceMemberDirectoryContext,
): Promise<WorkspaceMemberDirectorySnapshot> {
  return askAsServerReads(EARLIER_MEMBERS, () => readEveryMember(context, workspaceMembershipBounds.memberDirectoryMaximumPageSize),
    () => readEveryMember(context, EARLIER_PAGE_SIZE));
}

async function readEveryMember(
  context: WorkspaceMemberDirectoryContext, pageSize: number,
): Promise<WorkspaceMemberDirectorySnapshot> {
  assertCurrent(context);
  const members: WorkspaceMemberDirectoryItem[] = [];
  const seenCursors = new Set<string>();
  const seenIds = new Set<string>();
  let cursor: string | undefined;
  let authorityRevision: number | null = null;
  let memberAddPolicy: AdministratorMemberAddPolicy | null = null;
  let memberAddPolicyRevision: number | null = null;
  let memberRequests = false;
  let currentMember: WorkspaceMemberDirectoryItem | null = null;
  let invitations: ReturnType<typeof validateInvitations> = { invitations: [], invitationsNext: null, invitationCount: 0 };
  for (;;) {
    const cursorIdentity = cursor ?? "";
    if (seenCursors.has(cursorIdentity)) {
      throw new Error("Workspace member-directory cursor repeated.");
    }
    seenCursors.add(cursorIdentity);
    const response = await api.listWorkspaceMembers(
      context.session,
      context.workspaceId,
      cursor,
      pageSize,
      authorityRevision ?? undefined,
      context.signal,
    );
    assertCurrent(context);
    const responseMemberAddPolicy = validatePage(response, context);
    const pageInvitations = validateInvitations(response, context.workspaceId, authorityRevision === null);
    if (authorityRevision === null) {
      memberRequests = response.memberRequests === true;
      invitations = pageInvitations;
      authorityRevision = response.authorityRevision;
      memberAddPolicy = responseMemberAddPolicy;
      memberAddPolicyRevision = response.memberAddPolicyRevision;
      currentMember = response.currentMember;
    } else if (response.authorityRevision !== authorityRevision) {
      throw new Error("Workspace member-directory authority changed during continuation.");
    } else if (
      (response.memberRequests === true) !== memberRequests
      || response.memberAddPolicy !== memberAddPolicy
      || response.memberAddPolicyRevision !== memberAddPolicyRevision
    ) {
      throw new Error("Workspace member-add policy changed during continuation.");
    } else if (
      currentMember?.id !== response.currentMember.id
      || currentMember.userId !== response.currentMember.userId
    ) {
      throw new Error("Workspace member-directory principal changed during continuation.");
    }
    for (const item of response.members) {
      validateMember(item, context.workspaceId, seenIds);
      members.push(item);
    }
    if (!response.nextCursor) {
      assertCurrent(context);
      if (
        authorityRevision === null || memberAddPolicy === null
        || memberAddPolicyRevision === null || currentMember === null
      ) {
        throw new Error("Workspace member-directory snapshot is incomplete.");
      }
      return {
        authorityRevision,
        memberAddPolicy,
        memberAddPolicyRevision,
        memberRequests,
        currentMember,
        members,
        ...invitations,
      };
    }
    cursor = response.nextCursor;
  }
}
