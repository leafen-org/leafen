import { useEffect, useState } from "react";
import { api } from "@/api";
import type { Organization } from "@/organizationWire.generated";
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
 * outside any organization or when it can't be read.
 */
export function useOrganizationAdministered(session: Session | null | undefined, organizationId: string | null | undefined): boolean | null {
  const [answer, setAnswer] = useState<{ key: string; administers: boolean } | null>(null);
  const key = `${session?.user.id ?? ""}\u0000${organizationId ?? ""}`;
  useEffect(() => {
    if (!session || !organizationId) return undefined;
    let current = true;
    personOrganizations(session).then((organizations) => {
      if (current) setAnswer({ key, administers: administersOrganization(organizations, organizationId) });
    }, () => { if (current) setAnswer({ key, administers: false }); });
    return () => { current = false; };
  }, [key, organizationId, session]);
  if (!session || !organizationId) return false;
  return answer?.key === key ? answer.administers : null;
}
