import { useEffect, useState } from "react";
import { api } from "@/api";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { organizationAdminRoles, type Organization } from "@/organizationWire.generated";
import type { Session } from "@/types";

/**
 * Whether the person administers an organization: its owner, or one who holds
 * an admin role in it — who see its workspaces and the apps it uses in its
 * settings, as the server allows the same (permissionOrganizationAdmin).
 */
export function administersOrganization(organizations: readonly Pick<Organization, "id" | "role" | "adminRoles">[], organizationId: string): boolean {
  const organization = organizations.find((candidate) => candidate.id === organizationId);
  return Boolean(organization && (organization.role === "owner" || organization.adminRoles.length > 0));
}

/**
 * Whether the person turns apps on and off in an organization: its owner, or
 * an IT admin. Its other admins see in its settings what is on, and change
 * nothing there, as the server allows the same (permissionOrganizationIntegrationsAdmin).
 */
export function managesOrganizationApps(organizations: readonly Pick<Organization, "id" | "role" | "adminRoles">[], organizationId: string): boolean {
  const organization = organizations.find((candidate) => candidate.id === organizationId);
  return Boolean(organization && (organization.role === "owner" || organization.adminRoles.includes(organizationAdminRoles.it)));
}

// The person's organizations as last read, shared a little while by the places that ask.
const KEPT_MS = 60_000;
let kept: { userId: string; at: number; read: Promise<readonly Organization[]> } | null = null;

function personOrganizations(session: Session): Promise<readonly Organization[]> {
  if (kept && kept.userId === session.user.id && Date.now() - kept.at < KEPT_MS) return kept.read;
  const read = api.listOrganizations(session).then((list) => list.organizations);
  kept = { userId: session.user.id, at: Date.now(), read };
  read.catch(() => { if (kept?.read === read) kept = null; });
  return read;
}

/**
 * Whether the person administers the organization, read ahead so a press
 * that leads to its settings goes at once; null while that is read, false
 * outside any organization. A read that failed is no answer (2026-12-12: an
 * organization's admin was told to ask an administrator, and sent to the
 * server's app catalog, by one failed read): "unread", read again once the
 * server may answer; those asking choose neither way meanwhile.
 */
export function useOrganizationAdministered(session: Session | null | undefined, organizationId: string | null | undefined): boolean | null | "unread" {
  return useOrganizationStanding(session, organizationId, administersOrganization);
}

/** Whether the person turns apps on and off in the organization, read ahead and answered as useOrganizationAdministered is. */
export function useOrganizationAppsManaged(session: Session | null | undefined, organizationId: string | null | undefined): boolean | null | "unread" {
  return useOrganizationStanding(session, organizationId, managesOrganizationApps);
}

function useOrganizationStanding(session: Session | null | undefined, organizationId: string | null | undefined,
  standing: typeof administersOrganization): boolean | null | "unread" {
  const [answer, setAnswer] = useState<{ key: string; stands: boolean | "unread" } | null>(null);
  const [reads, setReads] = useState(0);
  const key = `${session?.user.id ?? ""}\u0000${organizationId ?? ""}`;
  useEffect(() => {
    if (!session || !organizationId) return undefined;
    let current = true;
    personOrganizations(session).then((organizations) => {
      if (current) setAnswer({ key, stands: standing(organizations, organizationId) });
    }, () => { if (current) setAnswer({ key, stands: "unread" }); });
    return () => { current = false; };
  }, [key, organizationId, session, reads, standing]);
  const unread = answer?.key === key && answer.stands === "unread";
  useEffect(() => unread ? retryWhenServerMayAnswer(() => setReads((count) => count + 1)) : undefined, [unread]);
  if (!session || !organizationId) return false;
  return answer?.key === key ? answer.stands : null;
}

/**
 * Whether the person administers the organization, read now (or as read a
 * moment ago) for a press made while the read ahead isn't answered; throws
 * when it can't be read.
 */
export async function organizationAdministeredNow(session: Session, organizationId: string | null | undefined): Promise<boolean> {
  if (!organizationId) return false;
  return administersOrganization(await personOrganizations(session), organizationId);
}
