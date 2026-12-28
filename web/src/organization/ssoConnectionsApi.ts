import { request } from "@/apiTransport";
import {
  enterpriseSAMLOperations,
  type CompanyGroup,
  type CompanyGroupCandidates,
  type CompanyGroupList,
  type CompanyGroupMember,
  type SAMLConfigurationInput,
  type SAMLProvider,
  type ServerDomain,
  type ServerSignInState,
  type SSOConnection,
  type SSOConnectionAdministrator,
  type SSOManagementSnapshot,
} from "@/enterpriseSAMLWire.generated";
import type {
  CompanyGroupChangeList,
  SCIMConfiguration,
  SCIMConfigurationInput,
  SCIMTokenCreateInput,
  SCIMTokenCreation,
  SSOGroupsClaim,
  SSOGroupsClaimInput,
} from "@/enterpriseSCIMWire.generated";
import type {
  EnterpriseIdentityService,
  EnterpriseIdentitySnapshot,
  EnterpriseOperationContext,
} from "@/lib/enterpriseSettingsAdapter";
import type { Session } from "@/types";
import { type EmailListChange, emailListRefusal } from "./ssoEmailListRefusal";

// The server's single sign-on (internal/app/sso_connections.go): its SSO
// connections — each a SAML setting, the domains it signs in and a SCIM
// directory with its company groups —, the server's one list of verified
// domains, and what a move of an organization's sign-in decided. The
// server's administrator reads and keeps all of it; a connection's
// administrators read and keep their connections.

/**
 * Where a connection's ID goes for the server's own company groups, which
 * are under none: the server's administrator makes them of any of its
 * accounts, with no connection there too (internal/app/server_company_groups.go).
 */
export const SERVER_COMPANY_GROUPS = "server";

const connectionPath = (connectionId: string) => `/admin/sso/connections/${encodeURIComponent(connectionId)}`;
const domainPath = (domain: string) => `/admin/sso/domains/${encodeURIComponent(domain)}`;
const groupPath = (groupId: string) => `/admin/sso/company-groups/${encodeURIComponent(groupId)}`;
const json = (method: string, body: unknown, signal?: AbortSignal): RequestInit => ({ method, body: JSON.stringify(body), signal });
const listChange = ({ add, remove }: EmailListChange) => json("PUT", { add, remove });

export function readSSOSnapshot(session: Session, signal?: AbortSignal) {
  return request<SSOManagementSnapshot>(enterpriseSAMLOperations.managementSnapshot.path, { signal }, session);
}

export const ssoConnectionsApi = {
  create: (session: Session, name: string) => request<SSOConnection>("/admin/sso/connections", json("POST", { name }), session),
  rename: (session: Session, connectionId: string, name: string) =>
    request<{ id: string; name: string }>(connectionPath(connectionId), json("PATCH", { name }), session),
  remove: (session: Session, connectionId: string) => request<void>(connectionPath(connectionId), { method: "DELETE" }, session),
  // Who the save puts on the list and takes off it; whoever else another
  // administrator changed meanwhile stays as they left it.
  setAdministrators: (session: Session, connectionId: string, change: EmailListChange) =>
    request<{ administrators: SSOConnectionAdministrator[] }>(`${connectionPath(connectionId)}/administrators`, listChange(change), session)
      .catch((error: unknown) => { throw emailListRefusal(error, change, "administrators"); }),
  dismissNotice: (session: Session, noticeId: string) =>
    request<void>(`/admin/sso/notices/${encodeURIComponent(noticeId)}/dismiss`, { method: "POST" }, session),
  addDomain: (session: Session, domain: string, connectionId: string) =>
    request<ServerDomain>("/admin/sso/domains", json("POST", { domain, connectionId }), session),
  verifyDomain: (session: Session, domain: string) => request<ServerDomain>(`${domainPath(domain)}/verify`, { method: "POST" }, session),
  moveDomain: (session: Session, domain: string, connectionId: string) =>
    request<ServerDomain>(domainPath(domain), json("PATCH", { connectionId }), session),
  removeDomain: (session: Session, domain: string) => request<void>(domainPath(domain), { method: "DELETE" }, session),
  listGroups: (session: Session, connectionId: string, signal?: AbortSignal) =>
    request<CompanyGroupList>(`/admin/sso/company-groups?connection=${encodeURIComponent(connectionId)}`, { signal }, session),
  // Every one of the group's people, a window at a time to the last: the
  // members dialog shows them all and saves the lines changed in it.
  readGroupMembers: async (session: Session, groupId: string, signal?: AbortSignal) => {
    const people: CompanyGroupMember[] = [];
    let cursor = "";
    do {
      const group = await request<CompanyGroup>(`/admin/sso/company-groups?groupId=${encodeURIComponent(groupId)}`
        + (cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""), { signal }, session);
      people.push(...(group.members ?? []));
      cursor = group.hasMore && group.nextCursor ? group.nextCursor : "";
    } while (cursor);
    return people;
  },
  // Whom the group can hold, found by name or email.
  findGroupPeople: (session: Session, groupId: string, words: string, signal?: AbortSignal) =>
    request<CompanyGroupCandidates>(`${groupPath(groupId)}/candidates?query=${encodeURIComponent(words)}`, { signal }, session),
  // What changed a group, newest first, a window at a time.
  readGroupChanges: (session: Session, groupId: string, cursor: string, signal?: AbortSignal) =>
    request<CompanyGroupChangeList>(`${groupPath(groupId)}/changes${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`, { signal }, session),
  // How the connection takes the groups its logins say; what is left out stays.
  setGroupsClaim: (session: Session, connectionId: string, input: SSOGroupsClaimInput) =>
    request<SSOGroupsClaim>(`${connectionPath(connectionId)}/groups-claim`, json("PUT", input), session),
  createGroup: (session: Session, connectionId: string, name: string) =>
    request<CompanyGroup>(`${connectionPath(connectionId)}/company-groups`, json("POST", { name }), session),
  renameGroup: (session: Session, groupId: string, name: string) => request<CompanyGroup>(groupPath(groupId), json("PATCH", { name }), session),
  removeGroup: (session: Session, groupId: string) => request<void>(groupPath(groupId), { method: "DELETE" }, session),
  setGroupMembers: (session: Session, group: Pick<CompanyGroup, "id" | "connectionId">, change: EmailListChange) =>
    request<CompanyGroup>(`${groupPath(group.id)}/members`, listChange(change), session)
      .catch((error: unknown) => {
        throw emailListRefusal(error, change, group.connectionId === SERVER_COMPANY_GROUPS ? "serverGroup" : "group");
      }),
};

/**
 * "신원"'s reading of the server's sign-in for a workspace, and the
 * documents' own rule of where a verified domain's single sign-on newcomers
 * land (internal/app/sso_arrivals.go).
 */
export const serverSignInApi = {
  read: (session: Session, workspaceId: string, signal?: AbortSignal) =>
    request<ServerSignInState>(`/workspaces/${encodeURIComponent(workspaceId)}/server-sign-in`, { signal }, session),
  setArrival: (session: Session, workspaceId: string, domain: string, target: string) =>
    request<ServerSignInState>(`/workspaces/${encodeURIComponent(workspaceId)}/server-sign-in/arrivals/${encodeURIComponent(domain)}`,
      json("PUT", { workspaceId: target }), session),
};

/** A connection's SAML and SCIM, as ConnectionSAMLLogin and EnterpriseScimProvisioning show them. */
export function connectionIdentitySnapshot(connection: SSOConnection, domains: ServerDomain[], read: number): EnterpriseIdentitySnapshot {
  return {
    snapshotIdentity: JSON.stringify([connection.id, connection.revision, connection.provider?.revision ?? 0, connection.oidc?.revision ?? 0, connection.scim.revision, read]),
    saml: {
      provider: connection.provider,
      domains: domains.filter((domain) => domain.connectionId === connection.id)
        .map((domain) => ({ domain: domain.domain, status: domain.status, verificationRecord: domain.verificationRecord })),
    },
    scim: connection.scim,
  };
}

/**
 * A connection's SAML and SCIM settings, saved at its routes; each answers
 * with what the section shows next, read again from the server's snapshot.
 */
export function createConnectionIdentityService(session: Session): EnterpriseIdentityService {
  const reread = async (context: EnterpriseOperationContext) => {
    const snapshot = await readSSOSnapshot(session, context.signal);
    const connection = snapshot.connections.find((item) => item.id === context.organizationId);
    if (!connection) throw new Error("sso connection gone");
    return { connection, snapshot };
  };
  const saml = async (context: EnterpriseOperationContext) => {
    const { connection, snapshot } = await reread(context);
    return connectionIdentitySnapshot(connection, snapshot.domains, 0).saml;
  };
  return {
    updateSAML: async (context, input: Partial<SAMLConfigurationInput>) => {
      await request<SAMLProvider>(`${connectionPath(context.organizationId)}/saml`, json("PUT", input, context.signal), session);
      return saml(context);
    },
    setSAMLServiceReturn: async (context, added: boolean) => {
      await request<unknown>(`${connectionPath(context.organizationId)}/saml/return`, json("POST", { added }, context.signal), session);
      return saml(context);
    },
    updateSCIM: (context, input: SCIMConfigurationInput) =>
      request<SCIMConfiguration>(`${connectionPath(context.organizationId)}/scim`, json("PUT", input, context.signal), session),
    createSCIMToken: async (context, input: SCIMTokenCreateInput) => {
      const token = await request<SCIMTokenCreation>(`${connectionPath(context.organizationId)}/scim/tokens`,
        json("POST", input, context.signal), session);
      return { configuration: (await reread(context)).connection.scim, token };
    },
    revokeSCIMToken: async (context, tokenId: string) => {
      await request<void>(`${connectionPath(context.organizationId)}/scim/tokens/${encodeURIComponent(tokenId)}`,
        { method: "DELETE", signal: context.signal }, session);
      return (await reread(context)).connection.scim;
    },
  };
}
