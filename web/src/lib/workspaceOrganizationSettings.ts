import i18next from "i18next";
import { LeafenTransportError } from "@/apiTransport";
import { appendEarlierGroups, earlierSettingsPage, earlierSettingsWhole } from "@/lib/earlierOrganizationSettings";
import { serverReadsNoField } from "@/lib/earlierServer";
import { newId } from "@/lib/ids";
import {
  readOrganizationSettingsSnapshot,
  writeOrganizationSettingsMutation,
} from "@/organizationSettingsApi";
import type {
  OrganizationSettingsAction,
  OrganizationSettingsDomain,
  OrganizationSettingsGroup,
  OrganizationSettingsMember,
  OrganizationSettingsMutationInput,
  OrganizationSettingsMutationResponse,
  OrganizationSettingsSnapshot,
} from "@/organizationWire.generated";
import type { Session } from "@/types";

export type OrganizationSettingsReadContext = {
  sessionIdentity: string;
  organizationId: string;
  workspaceId: string;
  requestGeneration: number;
  signal: AbortSignal;
  current: () => {
    sessionIdentity: string;
    organizationId: string;
    workspaceId: string;
    requestGeneration: number;
  };
  /**
   * Shows the first page as soon as it is read; the rest are shown once, when
   * the last is read. The first page carries the members' first window and
   * those holding admin roles; the members table reads on by itself
   * (useOrganizationMembers).
   */
  publish?: (snapshot: OrganizationSettingsSnapshot) => void;
};

export type OrganizationSettingsMutation = {
  action: OrganizationSettingsAction;
  targetId?: string;
  secondaryTargetId?: string;
  /** Several organization members a group takes or loses in one change. */
  secondaryTargetIds?: string[];
  value?: string;
};

const mutationFlights = new Map<string, Promise<OrganizationSettingsMutationResponse>>();
const replayRequestIds = new Map<string, string>();

function abort(message: string): never {
  throw new DOMException(message, "AbortError");
}

function assertCurrent(context: OrganizationSettingsReadContext) {
  if (context.signal.aborted) throw context.signal.reason ?? abort("Organization settings read aborted.");
  const current = context.current();
  if (
    current.sessionIdentity !== context.sessionIdentity
    || current.organizationId !== context.organizationId
    || current.workspaceId !== context.workspaceId
    || current.requestGeneration !== context.requestGeneration
  ) abort("Organization settings read context changed.");
}

function appendUnique<T extends { id: string }>(target: T[], incoming: T[], seen: Set<string>) {
  for (const item of incoming) {
    if (!item.id || seen.has(item.id)) throw new Error("Organization settings identity repeated.");
    seen.add(item.id);
    target.push(item);
  }
}

// A page carries each of its groups once, with its first window of members;
// the rest of a group's members are read as its window scrolls
// (useOrganizationGroupMembers).
function appendGroups(target: OrganizationSettingsGroup[], incoming: OrganizationSettingsGroup[], seen: Set<string>) {
  for (const group of incoming) {
    const key = `${group.managedBy}:${group.id}`;
    if (!group.id || seen.has(key)) throw new Error("Organization settings group identity repeated.");
    seen.add(key);
    target.push({ ...group, members: [...group.members] });
  }
}

function snapshotPublication(
  snapshot: OrganizationSettingsSnapshot,
  hasMore: boolean,
  nextCursor: string | null,
): OrganizationSettingsSnapshot {
  return {
    ...snapshot,
    organization: { ...snapshot.organization },
    members: snapshot.members.map((member) => ({ ...member })),
    adminRoleMembers: snapshot.adminRoleMembers.map((member) => ({ ...member })),
    adminGroups: snapshot.adminGroups.map((group) => ({ ...group })),
    groups: snapshot.groups.map((group) => ({
      ...group,
      members: group.members.map((member) => ({ ...member })),
    })),
    domains: snapshot.domains.map((domain) => ({ ...domain })),
    hasMore,
    nextCursor,
  };
}

export async function loadOrganizationSettingsSnapshot(
  session: Session,
  context: OrganizationSettingsReadContext,
): Promise<OrganizationSettingsSnapshot> {
  assertCurrent(context);
  let cursor = "";
  let result: OrganizationSettingsSnapshot | null = null;
  const cursors = new Set<string>();
  const memberIds = new Set<string>();
  const domainIds = new Set<string>();
  const groupKeys = new Set<string>();
  for (;;) {
    if (cursors.has(cursor)) throw new Error("Organization settings cursor repeated.");
    cursors.add(cursor);
    const page = await readOrganizationSettingsSnapshot(
      session,
      context.organizationId,
      cursor,
      context.signal,
      i18next.language,
    );
    assertCurrent(context);
    if (!result) {
      result = { ...page, members: [], groups: [], domains: [] };
    } else if (
      result.snapshotIdentity !== page.snapshotIdentity
      || result.organization.revision !== page.organization.revision
    ) {
      throw new Error("Organization settings snapshot changed during continuation.");
    }
    const earlier = earlierSettingsPage(page);
    appendUnique<OrganizationSettingsMember>(result.members, page.members, memberIds);
    if (earlier) appendEarlierGroups(result.groups, page.groups);
    else appendGroups(result.groups, page.groups, groupKeys);
    appendUnique<OrganizationSettingsDomain>(result.domains, page.domains, domainIds);
    const publication = snapshotPublication(earlier ? earlierSettingsWhole(result) : result, page.hasMore, page.nextCursor);
    if (cursors.size === 1) context.publish?.(publication);
    if (!page.hasMore) {
      if (page.nextCursor !== null) throw new Error("Organization settings terminal cursor is invalid.");
      return publication;
    }
    if (!page.nextCursor || page.nextCursor === cursor) {
      throw new Error("Organization settings continuation is invalid.");
    }
    cursor = page.nextCursor;
  }
}

// A server of an earlier release changes one member at a time: each after the
// one before it, against the settings that one left.
async function changeOneByOne(
  session: Session, organizationId: string, input: OrganizationSettingsMutationInput, memberIds: readonly string[], signal: AbortSignal,
): Promise<OrganizationSettingsMutationResponse> {
  let answer: OrganizationSettingsMutationResponse | null = null;
  for (const memberId of memberIds) {
    answer = await writeOrganizationSettingsMutation(session, organizationId, {
      ...input, requestId: newId(), expectedRevision: answer?.receipt.revision ?? input.expectedRevision, secondaryTargetId: memberId,
    }, signal);
  }
  if (!answer) throw new Error("An organization settings change names no member.");
  return answer;
}

export function mutateOrganizationSettings(
  session: Session,
  organizationId: string,
  expectedRevision: number,
  mutation: OrganizationSettingsMutation,
  signal: AbortSignal,
) {
  // same-key calls share one request identity and one in-flight transport.
  const key = JSON.stringify([
    session.user.id,
    session.sessionId ?? "",
    session.token,
    organizationId,
    expectedRevision,
    mutation.action,
    mutation.targetId ?? "",
    mutation.secondaryTargetId ?? "",
    mutation.secondaryTargetIds ?? [],
    mutation.value ?? "",
  ]);
  const existing = mutationFlights.get(key);
  if (existing) return existing;
  const requestId = replayRequestIds.get(key) ?? newId();
  replayRequestIds.set(key, requestId);
  const input: OrganizationSettingsMutationInput = {
    requestId,
    expectedRevision,
    action: mutation.action,
    targetId: mutation.targetId ?? "",
    secondaryTargetId: mutation.secondaryTargetId ?? "",
    value: mutation.value ?? "",
  };
  const several = mutation.secondaryTargetIds ?? [];
  const sent = several.length
    ? writeOrganizationSettingsMutation(session, organizationId, { ...input, secondaryTargetIds: several }, signal).catch((error: unknown) => {
      if (!serverReadsNoField(error, "secondaryTargetIds")) throw error;
      return changeOneByOne(session, organizationId, input, several, signal);
    })
    : writeOrganizationSettingsMutation(session, organizationId, input, signal);
  const task = sent.then((response) => {
    replayRequestIds.delete(key);
    return response;
  }).catch((error: unknown) => {
    if (!(error instanceof LeafenTransportError)) replayRequestIds.delete(key);
    throw error;
  }).finally(() => {
    if (mutationFlights.get(key) === task) mutationFlights.delete(key);
  });
  mutationFlights.set(key, task);
  return task;
}
