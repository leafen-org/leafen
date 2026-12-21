// The admin console's API calls: the organization's units and people as
// Google's Directory API, its settings as Google's policies, its shared
// drives, moving files between people and bringing deleted ones back.
import { fetchConsole } from "./consoleOpen";
import { answer } from "../refusals";
import type { DefaultTemplate, DefaultTemplateList, DefaultTemplateSource } from "../defaultTemplatesWire.generated";
import type { TemplateCategory, TemplateCategoryName, TemplateList } from "../templatesWire.generated";
import type { OutsideEditor, OutsideEditorChange, OutsideEditorList } from "../outsideEditorsWire.generated";
import type { StorageUse, StorageUser, StorageUserList } from "../storageWire.generated";
import type { AdminSharedDrive, AdminSharedDriveList, MembershipMove } from "../adminDrivesWire.generated";
import type { DataTransfer, DataTransferInsert } from "../transfersWire.generated";
import type { LogActivities, LogActivity, LogEvent } from "../logWire.generated";
import type { Restored, RestoreSpan } from "../restoreWire.generated";
import type { EffectiveSetting, EffectiveSettings, GroupPriorities, Policy as PolicyWire, PolicyChange, PolicyList } from "../policiesWire.generated";
import type { Customer, CustomerChange } from "../customersWire.generated";
import type { Domains } from "../domainsWire.generated";
import type { OrgUnit as OrgUnitWire, OrgUnitChange, OrgUnits } from "../orgunitsWire.generated";
import type { User, UserChange, Users } from "../usersWire.generated";
import type { Group, GroupChange, Groups } from "../groupsWire.generated";
import type { Member, Members } from "../membersWire.generated";
import type { Overview as OverviewWire } from "../overviewWire.generated";
import type { AllowlistedDomains } from "../allowlistedDomainsWire.generated";
import type { CustomDirectory as CustomDirectoryWire, CustomDirectoryChange, CustomDirectoryList } from "../customDirectoriesWire.generated";
import type {
  AudienceMember as AudienceMemberWire, TargetAudience as TargetAudienceWire, TargetAudienceChange, TargetAudienceList,
} from "../targetAudiencesWire.generated";

const directory = "/drive/admin/directory/v1";
const leafen = "/drive/admin/leafen/v1";

export type OrgUnit = OrgUnitWire;
export type AdminUser = User;
/** A company group, which the server keeps; members aside, only whether people find it changes here. */
export type AdminGroup = Group;
export type AdminMember = Member;
export type CustomDirectory = CustomDirectoryWire;
/** People and groups a file is shared with all at once; `everyone` is the whole organization's, which there always is. */
export type TargetAudience = Omit<TargetAudienceWire, "members">;
export type AudienceMember = AudienceMemberWire;
/** One act of an administrator's, as Google's admin log events name it, with what it names. */
export type AdminAct = LogEvent;
/** An event of the administrators' log: who did it, themselves (USER), by a key of theirs (KEY) or through an app (its ID). */
export type AdminActivity = LogActivity;
export type Overview = OverviewWire;
export type UserStorage = StorageUser;
/** A setting set on a unit, or on a group where `group` names one; of one setting's, the highest `sortOrder` that reaches a person is theirs. */
export type Policy = PolicyWire;
/** What a person goes by for a setting, and the unit or group it is set on, neither for a default. */
export type Effective = EffectiveSetting;
export type AdminDrive = AdminSharedDrive;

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
  customer: () => call<Customer>(`${directory}/customers/my_customer`),
  renameOrganization: (organizationName: string) =>
    call<Customer>(`${directory}/customers/my_customer`, { method: "PATCH", body: JSON.stringify({ postalAddress: { organizationName } } satisfies CustomerChange) }),
  /** The domains the organization's people are at, its primary one first. */
  domains: () => call<Domains>(`${directory}/customer/my_customer/domains`).then((list) => (list.domains ?? []).map((one) => one.domainName)),
  root:() => call<OrgUnit>(`${directory}/customer/my_customer/orgunits/%2F`),
  units: () => call<OrgUnits>(`${directory}/customer/my_customer/orgunits?type=all`).then((list) => list.organizationUnits),
  createUnit: (name: string, parentOrgUnitId: string, description: string) =>
    call<OrgUnit>(`${directory}/customer/my_customer/orgunits`, { method: "POST", body: JSON.stringify({ name, parentOrgUnitId, description } satisfies OrgUnitChange) }),
  updateUnit: (unitId: string, change: Pick<OrgUnitChange, "name" | "description" | "parentOrgUnitId">) =>
    call<OrgUnit>(`${directory}/customer/my_customer/orgunits/${encodeURIComponent(unitId)}`, { method: "PATCH", body: JSON.stringify(change) }),
  deleteUnit: (unitId: string) => call(`${directory}/customer/my_customer/orgunits/${encodeURIComponent(unitId)}`, { method: "DELETE" }),
  overview: () => call<Overview>(`${leafen}/overview`),
  /** A page of the people, by address: those a text is in the name or address of, whose fields hold what `fields` says, in a unit and those below it. */
  users: (wanted: { text?: string; fields?: Record<string, string>; orgUnitPath?: string; pageToken?: string; most: number }) => {
    const query = [wanted.text && quoted(wanted.text), ...Object.entries(wanted.fields ?? {}).map(([field, value]) => `${field}:${quoted(value)}`),
      wanted.orgUnitPath && `orgUnitPath=${quoted(wanted.orgUnitPath)}`].filter(Boolean).join(" ");
    return call<Users>(
      `${directory}/users?${new URLSearchParams({ customer: "my_customer", maxResults: String(wanted.most), query, pageToken: wanted.pageToken ?? "" })}`);
  },
  user: (userId: string) => call<AdminUser>(`${directory}/users/${encodeURIComponent(userId)}`),
  showUser: (userId: string, includeInGlobalAddressList: boolean) =>
    call<AdminUser>(`${directory}/users/${encodeURIComponent(userId)}`, { method: "PATCH", body: JSON.stringify({ includeInGlobalAddressList } satisfies UserChange) }),
  groups: (wanted: { text?: string; userKey?: string; pageToken?: string; most: number }) =>
    call<Groups>(`${directory}/groups?${new URLSearchParams({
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
    call<AdminGroup>(`${directory}/groups/${encodeURIComponent(groupId)}`, { method: "PATCH", body: JSON.stringify({ includeInGlobalAddressList } satisfies GroupChange) }),
  members: (groupId: string, pageToken: string, most: number) =>
    call<Members>(
      `${directory}/groups/${encodeURIComponent(groupId)}/members?${new URLSearchParams({ maxResults: String(most), pageToken })}`),
  customDirectories: () => call<CustomDirectoryList>(`${leafen}/customDirectories`).then((list) => list.customDirectories),
  putCustomDirectory: (custom: { id?: string } & CustomDirectoryChange) =>
    call<CustomDirectory>(`${leafen}/customDirectories${custom.id ? `/${encodeURIComponent(custom.id)}` : ""}`,
      { method: custom.id ? "PUT" : "POST", body: JSON.stringify({ name: custom.name, groupIds: custom.groupIds } satisfies CustomDirectoryChange) }),
  deleteCustomDirectory: (id: string) => call(`${leafen}/customDirectories/${encodeURIComponent(id)}`, { method: "DELETE" }),
  audiences: () => call<TargetAudienceList>(`${leafen}/targetAudiences`).then((list) => list.targetAudiences),
  audience: (id: string) => call<TargetAudience & { members: AudienceMember[] }>(`${leafen}/targetAudiences/${encodeURIComponent(id)}`),
  putAudience: (audience: { id?: string; name: string; description: string; members: AudienceMember[] }) =>
    call<TargetAudience & { members: AudienceMember[] }>(`${leafen}/targetAudiences${audience.id ? `/${encodeURIComponent(audience.id)}` : ""}`, {
      method: audience.id ? "PUT" : "POST", body: JSON.stringify({
        name: audience.name, description: audience.description, userKeys: audience.members.filter((member) => member.type === "USER").map((member) => member.id),
        groupIds: audience.members.filter((member) => member.type === "GROUP").map((member) => member.id),
      } satisfies TargetAudienceChange),
    }),
  deleteAudience: (id: string) => call(`${leafen}/targetAudiences/${encodeURIComponent(id)}`, { method: "DELETE" }),
  /** A log, the newest first: the administrators' (admin), what was done with files (drive) or what the data protection rules did (rules), everyone's (userKey "all") or one person's. */
  log: (application: "admin" | "drive" | "rules", { userKey, most, ...wanted }: { userKey: string; most: number } & Record<string, string | number>) => {
    const asked = Object.entries({ ...wanted, maxResults: most }).filter(([, value]) => value).map(([name, value]) => [name, String(value)]);
    return call<LogActivities>(
      `/drive/admin/reports/v1/activity/users/${encodeURIComponent(userKey)}/applications/${application}?${new URLSearchParams(asked)}`);
  },
  storage: () => call<StorageUse>(`${leafen}/storage`),
  /** People by what their files take, the most first. */
  busiestUsers: (pageToken: string, most: number) =>
    call<StorageUserList>(`${leafen}/storage/users?${new URLSearchParams({ maxResults: String(most), pageToken })}`),
  storageOf: (userIds: string[]) =>
    call<StorageUserList>(`${leafen}/storage/users?${new URLSearchParams(userIds.map((id) => ["userId", id]))}`).then((list) => list.users),
  moveUser: (userId: string, orgUnitPath: string) =>
    call<AdminUser>(`${directory}/users/${encodeURIComponent(userId)}`, { method: "PATCH", body: JSON.stringify({ orgUnitPath } satisfies UserChange) }),
  policies: () => call<PolicyList>("/drive/v1/policies"),
  setPolicy: (unitId: string, type: string, value: Record<string, unknown>) =>
    call<Policy>("/drive/v1/policies", {
      method: "POST", body: JSON.stringify({ policyQuery: { orgUnit: `orgUnits/${unitId}` }, setting: { type: `settings/${type}`, value } } satisfies PolicyChange),
    }),
  setGroupPolicy: (groupId: string, type: string, value: Record<string, unknown>) =>
    call<Policy>("/drive/v1/policies", {
      method: "POST", body: JSON.stringify({ policyQuery: { group: `groups/${groupId}` }, setting: { type: `settings/${type}`, value } } satisfies PolicyChange),
    }),
  /** Puts the groups a setting is set on in an order, the first the one that wins. */
  placeGroups: (type: string, groups: string[]) => call(`${leafen}/groupPriorities`, { method: "PUT", body: JSON.stringify({ type: `settings/${type}`, groups } satisfies GroupPriorities) }),
  effective: (userId: string) =>
    call<EffectiveSettings>(`${leafen}/effectiveSettings?userKey=${encodeURIComponent(userId)}`).then((answer) => answer.settings),
  inherit: (name: string) => call(`/drive/v1/${name}`, { method: "DELETE" }),
  allowlist: () => call<AllowlistedDomains>(`${leafen}/allowlistedDomains`).then((list) => list.domains),
  setAllowlist: (domains: string[]) =>
    call<AllowlistedDomains>(`${leafen}/allowlistedDomains`, { method: "PUT", body: JSON.stringify({ domains } satisfies AllowlistedDomains) }),
  drives: () => call<AdminSharedDriveList>(`${leafen}/sharedDrives`).then((list) => list.sharedDrives),
  /** The shared drives a person is a member of, themselves or through a group. */
  drivesOf: (userKey: string) => call<AdminSharedDriveList>(`${leafen}/sharedDrives?${new URLSearchParams({ userKey })}`).then((list) => list.sharedDrives),
  moveDrive: (driveId: string, fromUnit: string, toUnit: string) =>
    call(`/drive/v1/orgUnits/${encodeURIComponent(fromUnit)}/memberships/shared_drive;${encodeURIComponent(driveId)}:move`, {
      method: "POST", body: JSON.stringify({ customer: "customers/my_customer", destinationOrgUnit: `orgUnits/${toUnit}` } satisfies MembershipMove),
    }),
  deleteDrive: (driveId: string) =>
    call(`/drive/v3/drives/${encodeURIComponent(driveId)}?useDomainAdminAccess=true&allowItemDeletion=true`, { method: "DELETE" }),
  restoreDrive: (driveId: string) => call(`${leafen}/sharedDrives/${encodeURIComponent(driveId)}:restore`, { method: "POST" }),
  transfer: (oldOwnerUserId: string, newOwnerUserId: string) =>
    call<DataTransfer>("/drive/admin/datatransfer/v1/transfers", {
      method: "POST", body: JSON.stringify({ oldOwnerUserId, newOwnerUserId, applicationDataTransfers: [{ applicationId: "drive" }] } satisfies DataTransferInsert),
    }),
  restoreUser: (userId: string, from: string, to: string) =>
    call<Restored>(`${leafen}/users/${encodeURIComponent(userId)}:restoreData`, { method: "POST", body: JSON.stringify({ from, to } satisfies RestoreSpan) }),
  restoreDriveData: (driveId: string, from: string, to: string) =>
    call<Restored>(`${leafen}/sharedDrives/${encodeURIComponent(driveId)}/data:restore`, { method: "POST", body: JSON.stringify({ from, to } satisfies RestoreSpan) }),
};

export type { TemplateCategory };

/** The organization's template gallery's categories (internal/drive/v3/templates.go). */
export const templateCategories = {
  list: () => call<Pick<TemplateList, "categories">>("/drive/v3/templates?fields=categories").then((answer) => answer.categories),
  create: (name: string) => call("/drive/v3/templateCategories", { method: "POST", body: JSON.stringify({ name } satisfies TemplateCategoryName) }),
  rename: (id: string, name: string) =>
    call(`/drive/v3/templateCategories/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify({ name } satisfies TemplateCategoryName) }),
  remove: (id: string, moveTo: string) =>
    call(`/drive/v3/templateCategories/${encodeURIComponent(id)}${moveTo && `?moveTo=${encodeURIComponent(moveTo)}`}`, { method: "DELETE" }),
};

/** A default template (internal/drive/v3/default_templates.go): the copy people see, and the file it was made of while it is there. */
export type { DefaultTemplate };

export const defaultTemplates = {
  list: () => call<DefaultTemplateList>("/drive/v3/defaultTemplates").then((answer) => answer.defaultTemplates),
  publish: (fileId: string) => call<DefaultTemplate>("/drive/v3/defaultTemplates", { method: "POST", body: JSON.stringify({ fileId } satisfies DefaultTemplateSource) }),
  sync: (id: string) => call<DefaultTemplate>(`/drive/v3/defaultTemplates/${encodeURIComponent(id)}/sync`, { method: "POST" }),
};

/** An editor outside Leafen, as the console keeps it: an administrator is answered its server too. */
export type OutsideEditorSetting = Pick<OutsideEditor, "id" | "name" | "fileExtensions" | "problem">
  & Required<Pick<OutsideEditor, "address" | "serverAddress" | "kinds" | "reachable">>;

export const outsideEditors = {
  list: (check: boolean) =>
    call<OutsideEditorList>(`/drive/v3/outsideEditors${check ? "?check=true" : ""}`).then((answer) => answer.outsideEditors as OutsideEditorSetting[]),
  save: ({ id, name, address, serverAddress, kinds }: OutsideEditorSetting) =>
    call(`/drive/v3/outsideEditors${id && `/${encodeURIComponent(id)}`}`, {
      method: id ? "PATCH" : "POST", body: JSON.stringify({ name, address, serverAddress, kinds } satisfies OutsideEditorChange),
    }),
  remove: (id: string) => call(`/drive/v3/outsideEditors/${encodeURIComponent(id)}`, { method: "DELETE" }),
};
