import { request } from "@/apiTransport";
import {
  organizationOperations,
  organizationSettingsMemberOrders,
  type OrganizationMemberLeftBehind,
  type OrganizationAdminRole,
  type OrganizationSettingsGroupCandidates,
  type OrganizationSettingsGroupMembers,
  type OrganizationSettingsMemberSort,
  type OrganizationSettingsMembers,
  type OrganizationSettingsMutationInput,
  type OrganizationSettingsMutationResponse,
  type OrganizationSettingsSnapshot,
} from "@/organizationWire.generated";
import type { Session } from "@/types";

function organizationPath(path: string, organizationId: string, query: Record<string, string>) {
  const search = new URLSearchParams(Object.entries(query).filter(([, value]) => value !== "")).toString();
  return `${path.replace("{organizationId}", encodeURIComponent(organizationId))}${search ? `?${search}` : ""}`;
}

/** A page of the settings; the first carries the members' first window, by name in `locale` (the reader's language). */
export function readOrganizationSettingsSnapshot(
  session: Session,
  organizationId: string,
  cursor: string,
  signal: AbortSignal,
  locale = "",
) {
  return request<OrganizationSettingsSnapshot>(
    organizationPath(organizationOperations.settingsSnapshot.path, organizationId, cursor ? { cursor } : { locale }),
    { method: organizationOperations.settingsSnapshot.method, signal },
    session,
  );
}

/**
 * A window of the organization's members as its members table lists them:
 * by name in `locale` or by role, turned around where `descending`, those
 * whose name or email holds the words, from where the last window stopped
 * — `limit` of them, a window's unless said. With `adminRole`, those that
 * role can be given to, less the accounts `exclude` names.
 */
export function readOrganizationSettingsMembers(
  session: Session,
  organizationId: string,
  { sort, descending, query = "", locale = "", cursor = "", limit, adminRole = "", exclude = [] }: {
    sort: OrganizationSettingsMemberSort; descending: boolean; query?: string; locale?: string; cursor?: string | null; limit?: number;
    adminRole?: OrganizationAdminRole | ""; exclude?: readonly string[];
  },
  signal: AbortSignal,
) {
  return request<OrganizationSettingsMembers>(
    organizationPath(organizationOperations.settingsMembers.path, organizationId, {
      sort, order: descending ? organizationSettingsMemberOrders.descending : organizationSettingsMemberOrders.ascending,
      q: query, locale, cursor: cursor ?? "", limit: limit ? String(limit) : "", adminRole, exclude: exclude.join(","),
    }),
    { method: organizationOperations.settingsMembers.method, signal },
    session,
  );
}

/** How many private pages only a member opens in the organization's workspaces, for whoever may take them out of it. */
export function readOrganizationMemberLeftBehind(session: Session, organizationId: string, membershipId: string, signal: AbortSignal) {
  return request<OrganizationMemberLeftBehind>(
    organizationPath(organizationOperations.readMemberLeftBehind.path, organizationId, {}).replace("{membershipId}", encodeURIComponent(membershipId)),
    { method: organizationOperations.readMemberLeftBehind.method, signal },
    session,
  );
}

function groupPath(path: string, organizationId: string, groupId: string, query: Record<string, string>) {
  const search = new URLSearchParams(Object.entries(query).filter(([, value]) => value !== "")).toString();
  const tail = search ? `?${search}` : "";
  return `${path.replace("{organizationId}", encodeURIComponent(organizationId)).replace("{groupId}", encodeURIComponent(groupId))}${tail}`;
}

/** A window of a group's members, or `limit` of them, from where the last one read stopped; with words, those whose name or email holds them. */
export function readOrganizationSettingsGroupMembers(
  session: Session,
  organizationId: string,
  groupId: string,
  { cursor = "", query = "", limit }: { cursor?: string | null; query?: string; limit?: number },
  signal: AbortSignal,
) {
  return request<OrganizationSettingsGroupMembers>(
    groupPath(organizationOperations.settingsGroupMembers.path, organizationId, groupId, { q: query, cursor: cursor ?? "", limit: limit ? String(limit) : "" }),
    { method: organizationOperations.settingsGroupMembers.method, signal },
    session,
  );
}

/**
 * The organization's members a group doesn't have whose name or email holds
 * the words, for its "멤버 추가", leaving out the accounts `exclude` names
 * (those picked already).
 */
export function readOrganizationSettingsGroupCandidates(
  session: Session,
  organizationId: string,
  groupId: string,
  query: string,
  limit: number,
  exclude: readonly string[],
  signal: AbortSignal,
) {
  return request<OrganizationSettingsGroupCandidates>(
    groupPath(organizationOperations.settingsGroupCandidates.path, organizationId, groupId,
      { q: query, limit: String(limit), exclude: exclude.join(",") }),
    { method: organizationOperations.settingsGroupCandidates.method, signal },
    session,
  );
}

export function writeOrganizationSettingsMutation(
  session: Session,
  organizationId: string,
  input: OrganizationSettingsMutationInput,
  signal: AbortSignal,
) {
  return request<OrganizationSettingsMutationResponse>(
    organizationOperations.mutateSettings.path.replace("{organizationId}", encodeURIComponent(organizationId)),
    {
      body: JSON.stringify(input),
      method: organizationOperations.mutateSettings.method,
      signal,
    },
    session,
  );
}
