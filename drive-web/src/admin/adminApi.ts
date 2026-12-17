// The admin console's API calls: the organization's units and people as
// Google's Directory API, its settings as Google's policies, its shared
// drives, moving files between people and bringing deleted ones back.
import { fetchConsole } from "./consoleOpen";
import { answer } from "../refusals";

const directory = "/drive/admin/directory/v1";
const leafen = "/drive/admin/leafen/v1";

export type OrgUnit = { name: string; description: string; orgUnitPath: string; orgUnitId: string; parentOrgUnitId?: string };
export type AdminUser = {
  id: string; primaryEmail: string; name: { fullName: string }; orgUnitPath: string; suspended: boolean; isAdmin: boolean; creationTime: string;
  emails?: { address: string; primary?: boolean; verified: boolean }[];
  thumbnailPhotoUrl?: string; includeInGlobalAddressList: boolean;
  organizations?: { title?: string; department?: string; costCenter?: string; name?: string }[];
  relations?: { type: string; value: string }[];
  externalIds?: { type: string; value: string }[];
};
/** A company group, which the server keeps; members aside, only whether people find it changes here. */
export type AdminGroup = { id: string; name: string; directMembersCount: string; includeInGlobalAddressList: boolean };
export type AdminMember = { id: string; name: string; email: string; status: "ACTIVE" | "SUSPENDED" };
export type CustomDirectory = { id: string; name: string; groupIds: string[] };
/** People and groups a file is shared with all at once; `everyone` is the whole organization's, which there always is. */
export type TargetAudience = { id: string; name: string; description: string; domain: string; everyone: boolean; directMembersCount: number };
export type AudienceMember = { type: "USER" | "GROUP"; id: string; name: string; email?: string };
/** One act of an administrator's, as Google's admin log events name it, with what it names. */
export type AdminAct = { type: string; name: string; parameters: { name: string; value: string }[] };
/** An event of the administrators' log: who did it, themselves (USER), by a key of theirs (KEY) or through an app (its ID). */
export type AdminActivity = { id: { time: string; uniqueQualifier: string }; actor: { callerType: string; email: string; profileId: string; displayName: string }; events: AdminAct[] };
export type Overview = { users: number; suspendedUsers: number; groups: number; usersByOrgUnit: Record<string, number> };
export type UserStorage = { userId: string; displayName: string; emailAddress: string; photoLink?: string; usageBytes: number; itemCount: number; limitBytes?: number };
/** A setting set on a unit, or on a group where `group` names one; of one setting's, the highest `sortOrder` that reaches a person is theirs. */
export type Policy = { name: string; policyQuery: { orgUnit: string; group?: string; sortOrder: number }; setting: { type: string; value: Record<string, unknown> } };
/** What a person goes by for a setting, and the unit or group it is set on, neither for a default. */
export type Effective = { type: string; value: Record<string, unknown>; orgUnit?: string; group?: string };
export type AdminDrive = {
  id: string; name: string; orgUnitId: string; orgUnitPath: string; status: "ACTIVE" | "DELETED";
  createdTime: string; createdBy: string; usageBytes: number; itemCount: number; limitBytes?: number; deletedTime?: string;
};

export async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetchConsole(path, {
    ...init,
    headers: init.body ? { "Content-Type": "application/json", ...(init.headers ?? {}) } : init.headers,
  });
  return answer<T>(response);
}

/** The value as a search takes it, in quotes. */
const quoted = (value: string) => `'${value.replace(/([\\'])/g, "\\$1")}'`;

export const adminApi = {
  customer: () => call<{ id: string; postalAddress: { organizationName: string } }>(`${directory}/customers/my_customer`),
  renameOrganization: (organizationName: string) =>
    call(`${directory}/customers/my_customer`, { method: "PATCH", body: JSON.stringify({ postalAddress: { organizationName } }) }),
  /** The domains the organization's people are at, its primary one first. */
  domains: () => call<{ domains?: { domainName: string }[] }>(`${directory}/customer/my_customer/domains`).then((list) => (list.domains ?? []).map((one) => one.domainName)),
  root:() => call<OrgUnit>(`${directory}/customer/my_customer/orgunits/%2F`),
  units: () => call<{ organizationUnits: OrgUnit[] }>(`${directory}/customer/my_customer/orgunits?type=all`).then((list) => list.organizationUnits),
  createUnit: (name: string, parentOrgUnitId: string, description: string) =>
    call<OrgUnit>(`${directory}/customer/my_customer/orgunits`, { method: "POST", body: JSON.stringify({ name, parentOrgUnitId, description }) }),
  updateUnit: (unitId: string, change: { name?: string; description?: string; parentOrgUnitId?: string }) =>
    call<OrgUnit>(`${directory}/customer/my_customer/orgunits/${encodeURIComponent(unitId)}`, { method: "PATCH", body: JSON.stringify(change) }),
  deleteUnit: (unitId: string) => call(`${directory}/customer/my_customer/orgunits/${encodeURIComponent(unitId)}`, { method: "DELETE" }),
  overview: () => call<Overview>(`${leafen}/overview`),
  /** A page of the people, by address: those a text is in the name or address of, whose fields hold what `fields` says, in a unit and those below it. */
  users: (wanted: { text?: string; fields?: Record<string, string>; orgUnitPath?: string; pageToken?: string; most: number }) => {
    const query = [wanted.text && quoted(wanted.text), ...Object.entries(wanted.fields ?? {}).map(([field, value]) => `${field}:${quoted(value)}`),
      wanted.orgUnitPath && `orgUnitPath=${quoted(wanted.orgUnitPath)}`].filter(Boolean).join(" ");
    return call<{ users: AdminUser[]; nextPageToken?: string }>(
      `${directory}/users?${new URLSearchParams({ customer: "my_customer", maxResults: String(wanted.most), query, pageToken: wanted.pageToken ?? "" })}`);
  },
  user: (userId: string) => call<AdminUser>(`${directory}/users/${encodeURIComponent(userId)}`),
  showUser: (userId: string, includeInGlobalAddressList: boolean) =>
    call<AdminUser>(`${directory}/users/${encodeURIComponent(userId)}`, { method: "PATCH", body: JSON.stringify({ includeInGlobalAddressList }) }),
  groups: (wanted: { text?: string; userKey?: string; pageToken?: string; most: number }) =>
    call<{ groups: AdminGroup[]; nextPageToken?: string }>(`${directory}/groups?${new URLSearchParams({
      customer: "my_customer", maxResults: String(wanted.most), query: wanted.text ? quoted(wanted.text) : "", pageToken: wanted.pageToken ?? "",
      ...(wanted.userKey ? { userKey: wanted.userKey } : {}) })}`),
  /** Every company group, in order. */
  allGroups: async () => {
    const all: AdminGroup[] = [];
    for (let pageToken = ""; ;) {
      const page = await adminApi.groups({ pageToken, most: 200 });
      all.push(...page.groups);
      if (!page.nextPageToken) return all;
      pageToken = page.nextPageToken;
    }
  },
  group: (groupId: string) => call<AdminGroup>(`${directory}/groups/${encodeURIComponent(groupId)}`),
  showGroup: (groupId: string, includeInGlobalAddressList: boolean) =>
    call<AdminGroup>(`${directory}/groups/${encodeURIComponent(groupId)}`, { method: "PATCH", body: JSON.stringify({ includeInGlobalAddressList }) }),
  members: (groupId: string, pageToken: string, most: number) =>
    call<{ members: AdminMember[]; nextPageToken?: string }>(
      `${directory}/groups/${encodeURIComponent(groupId)}/members?${new URLSearchParams({ maxResults: String(most), pageToken })}`),
  customDirectories: () => call<{ customDirectories: CustomDirectory[] }>(`${leafen}/customDirectories`).then((list) => list.customDirectories),
  putCustomDirectory: (custom: { id?: string; name: string; groupIds: string[] }) =>
    call<CustomDirectory>(`${leafen}/customDirectories${custom.id ? `/${encodeURIComponent(custom.id)}` : ""}`,
      { method: custom.id ? "PUT" : "POST", body: JSON.stringify({ name: custom.name, groupIds: custom.groupIds }) }),
  deleteCustomDirectory: (id: string) => call(`${leafen}/customDirectories/${encodeURIComponent(id)}`, { method: "DELETE" }),
  audiences: () => call<{ targetAudiences: TargetAudience[] }>(`${leafen}/targetAudiences`).then((list) => list.targetAudiences),
  audience: (id: string) => call<TargetAudience & { members: AudienceMember[] }>(`${leafen}/targetAudiences/${encodeURIComponent(id)}`),
  putAudience: (audience: { id?: string; name: string; description: string; members: AudienceMember[] }) =>
    call<TargetAudience & { members: AudienceMember[] }>(`${leafen}/targetAudiences${audience.id ? `/${encodeURIComponent(audience.id)}` : ""}`, {
      method: audience.id ? "PUT" : "POST", body: JSON.stringify({
        name: audience.name, description: audience.description, userKeys: audience.members.filter((member) => member.type === "USER").map((member) => member.id),
        groupIds: audience.members.filter((member) => member.type === "GROUP").map((member) => member.id),
      }),
    }),
  deleteAudience: (id: string) => call(`${leafen}/targetAudiences/${encodeURIComponent(id)}`, { method: "DELETE" }),
  /** A log, the newest first: the administrators' (admin), what was done with files (drive) or what the data protection rules did (rules), everyone's (userKey "all") or one person's. */
  log: (application: "admin" | "drive" | "rules", { userKey, most, ...wanted }: { userKey: string; most: number } & Record<string, string | number>) => {
    const asked = Object.entries({ ...wanted, maxResults: most }).filter(([, value]) => value).map(([name, value]) => [name, String(value)]);
    return call<{ items: AdminActivity[]; nextPageToken?: string }>(
      `/drive/admin/reports/v1/activity/users/${encodeURIComponent(userKey)}/applications/${application}?${new URLSearchParams(asked)}`);
  },
  storage: () => call<{ usageBytes: number; userBytes: number; sharedDriveBytes: number }>(`${leafen}/storage`),
  /** People by what their files take, the most first. */
  busiestUsers: (pageToken: string, most: number) =>
    call<{ users: UserStorage[]; nextPageToken?: string }>(`${leafen}/storage/users?${new URLSearchParams({ maxResults: String(most), pageToken })}`),
  storageOf: (userIds: string[]) =>
    call<{ users: UserStorage[] }>(`${leafen}/storage/users?${new URLSearchParams(userIds.map((id) => ["userId", id]))}`).then((list) => list.users),
  moveUser: (userId: string, orgUnitPath: string) =>
    call(`${directory}/users/${encodeURIComponent(userId)}`, { method: "PATCH", body: JSON.stringify({ orgUnitPath }) }),
  policies: () => call<{ policies: Policy[]; defaults: Record<string, Record<string, unknown>> }>("/drive/v1/policies"),
  setPolicy: (unitId: string, type: string, value: Record<string, unknown>) =>
    call<Policy>("/drive/v1/policies", {
      method: "POST", body: JSON.stringify({ policyQuery: { orgUnit: `orgUnits/${unitId}` }, setting: { type: `settings/${type}`, value } }),
    }),
  setGroupPolicy: (groupId: string, type: string, value: Record<string, unknown>) =>
    call<Policy>("/drive/v1/policies", {
      method: "POST", body: JSON.stringify({ policyQuery: { group: `groups/${groupId}` }, setting: { type: `settings/${type}`, value } }),
    }),
  /** Puts the groups a setting is set on in an order, the first the one that wins. */
  placeGroups: (type: string, groups: string[]) => call(`${leafen}/groupPriorities`, { method: "PUT", body: JSON.stringify({ type: `settings/${type}`, groups }) }),
  effective: (userId: string) =>
    call<{ settings: Effective[] }>(`${leafen}/effectiveSettings?userKey=${encodeURIComponent(userId)}`).then((answer) => answer.settings),
  inherit: (name: string) => call(`/drive/v1/${name}`, { method: "DELETE" }),
  allowlist: () => call<{ domains: string[] }>(`${leafen}/allowlistedDomains`).then((list) => list.domains),
  setAllowlist: (domains: string[]) => call<{ domains: string[] }>(`${leafen}/allowlistedDomains`, { method: "PUT", body: JSON.stringify({ domains }) }),
  drives: () => call<{ sharedDrives: AdminDrive[] }>(`${leafen}/sharedDrives`).then((list) => list.sharedDrives),
  /** The shared drives a person is a member of, themselves or through a group. */
  drivesOf: (userKey: string) => call<{ sharedDrives: AdminDrive[] }>(`${leafen}/sharedDrives?${new URLSearchParams({ userKey })}`).then((list) => list.sharedDrives),
  moveDrive: (driveId: string, fromUnit: string, toUnit: string) =>
    call(`/drive/v1/orgUnits/${encodeURIComponent(fromUnit)}/memberships/shared_drive;${encodeURIComponent(driveId)}:move`, {
      method: "POST", body: JSON.stringify({ customer: "customers/my_customer", destinationOrgUnit: `orgUnits/${toUnit}` }),
    }),
  deleteDrive: (driveId: string) =>
    call(`/drive/v3/drives/${encodeURIComponent(driveId)}?useDomainAdminAccess=true&allowItemDeletion=true`, { method: "DELETE" }),
  restoreDrive: (driveId: string) => call(`${leafen}/sharedDrives/${encodeURIComponent(driveId)}:restore`, { method: "POST" }),
  transfer: (oldOwnerUserId: string, newOwnerUserId: string) =>
    call<{ overallTransferStatusCode: string; leafenFilesTransferred?: number }>("/drive/admin/datatransfer/v1/transfers", {
      method: "POST", body: JSON.stringify({ oldOwnerUserId, newOwnerUserId, applicationDataTransfers: [{ applicationId: "drive" }] }),
    }),
  restoreUser: (userId: string, from: string, to: string) =>
    call<{ restored: number }>(`${leafen}/users/${encodeURIComponent(userId)}:restoreData`, { method: "POST", body: JSON.stringify({ from, to }) }),
  restoreDriveData: (driveId: string, from: string, to: string) =>
    call<{ restored: number }>(`${leafen}/sharedDrives/${encodeURIComponent(driveId)}/data:restore`, { method: "POST", body: JSON.stringify({ from, to }) }),
};

export type TemplateCategory = { id: string; name: string; builtIn: boolean };

/** The organization's template gallery's categories (internal/drive/v3/templates.go). */
export const templateCategories = {
  list: () => call<{ categories: TemplateCategory[] }>("/drive/v3/templates?fields=categories").then((answer) => answer.categories),
  create: (name: string) => call("/drive/v3/templateCategories", { method: "POST", body: JSON.stringify({ name }) }),
  rename: (id: string, name: string) => call(`/drive/v3/templateCategories/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify({ name }) }),
  remove: (id: string, moveTo: string) =>
    call(`/drive/v3/templateCategories/${encodeURIComponent(id)}${moveTo && `?moveTo=${encodeURIComponent(moveTo)}`}`, { method: "DELETE" }),
};

/** A default template (internal/drive/v3/default_templates.go): the copy people see, and the file it was made of while it is there. */
export type DefaultTemplate = { id: string; name: string; fileId: string; changedSince: boolean; source?: { id: string; name: string } };

export const defaultTemplates = {
  list: () => call<{ defaultTemplates: DefaultTemplate[] }>("/drive/v3/defaultTemplates").then((answer) => answer.defaultTemplates),
  publish: (fileId: string) => call<DefaultTemplate>("/drive/v3/defaultTemplates", { method: "POST", body: JSON.stringify({ fileId }) }),
  sync: (id: string) => call<DefaultTemplate>(`/drive/v3/defaultTemplates/${encodeURIComponent(id)}/sync`, { method: "POST" }),
};

/** An editor outside Leafen, as the console keeps it (internal/drive/v3/outside_editors.go). */
export type OutsideEditorSetting = {
  id: string; name: string; address: string; serverAddress: string; kinds: string[]; fileExtensions: string[]; reachable: boolean; problem?: string;
};

export const outsideEditors = {
  list: (check: boolean) => call<{ outsideEditors: OutsideEditorSetting[] }>(`/drive/v3/outsideEditors${check ? "?check=true" : ""}`).then((answer) => answer.outsideEditors),
  save: ({ id, name, address, serverAddress, kinds }: OutsideEditorSetting) =>
    call(`/drive/v3/outsideEditors${id && `/${encodeURIComponent(id)}`}`, { method: id ? "PATCH" : "POST", body: JSON.stringify({ name, address, serverAddress, kinds }) }),
  remove: (id: string) => call(`/drive/v3/outsideEditors/${encodeURIComponent(id)}`, { method: "DELETE" }),
};
