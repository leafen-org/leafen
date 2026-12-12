import { request } from "@/apiTransport";
import type { Session } from "@/types";

/**
 * An SSO connection's managed user policies, the server management page's
 * rows: whether the people on its domains change their name and photo, join
 * workspaces outside their own, and how many hours they stay signed in (1 to
 * 180 days' worth, 180 days by default).
 */
export type ManagedUserPolicies = {
  secondaryEmails: "disabled" | "verified_domains" | "any";
  profileChanges: boolean;
  externalWorkspaces: boolean;
  sessionDurationHours: number;
};

/** The range, from an hour to 180 days. */
export const SESSION_DURATION_HOURS = [1, 12, 24, 7 * 24, 14 * 24, 30 * 24, 90 * 24, 180 * 24] as const;

function policiesPath(connectionId: string) {
  return `/admin/sso/connections/${encodeURIComponent(connectionId)}/managed-user-policies`;
}

export function readManagedUserPolicies(session: Session, connectionId: string, signal?: AbortSignal) {
  return request<ManagedUserPolicies>(policiesPath(connectionId), { signal }, session);
}

export function changeManagedUserPolicies(session: Session, connectionId: string, change: Partial<ManagedUserPolicies>) {
  return request<ManagedUserPolicies>(policiesPath(connectionId), { method: "PATCH", body: JSON.stringify(change) }, session);
}

/** What the person's organizations ask of them. */
export function readAccountOrganizationPolicies(session: Session, signal?: AbortSignal) {
  return request<{ managed: boolean; profileChanges: boolean }>("/account/organization-policies", { signal }, session);
}
