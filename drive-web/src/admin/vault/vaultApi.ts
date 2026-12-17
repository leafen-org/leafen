// The retention rules and the legal matters, as the admin console asks the
// drive for them: matters, holds, searches and exports in the words of
// Google's Vault API (internal/drive/v3/vault_matters.go).
import { call } from "../adminApi";

const retention = "/drive/admin/leafen/v1/retention";
const matters = "/drive/admin/vault/v1/matters";

export type RetentionRule = {
  id: string; scope: "DEFAULT" | "ORG_UNIT" | "ALL_SHARED_DRIVES" | "SHARED_DRIVES"; orgUnitId?: string; sharedDriveIds?: string[]; includeSharedDrives?: boolean; labelCondition?: string;
  /** How many days files are kept, none for without end. */
  retentionDays?: number; startOfPeriod?: "CREATED" | "MODIFIED" | "TRASHED" | "LABEL"; labelDateField?: string; purgeAll?: boolean; updateTime?: string;
};
export type MatterState = "OPEN" | "CLOSED" | "DELETED";
export type Matter = { matterId: string; name: string; description: string; state: MatterState; createTime: string; createdBy: string; holdCount: number };
export type Hold = {
  holdId: string; name: string; accounts?: { accountId: string; email: string; displayName?: string }[]; orgUnit?: { orgUnitId: string };
  query: { driveQuery: { includeSharedDriveFiles: boolean } }; updateTime?: string;
};
export type VaultQuery = {
  corpus: "DRIVE"; dataScope: "ALL_DATA" | "HELD_DATA"; method: "ACCOUNT" | "ORG_UNIT" | "SHARED_DRIVE";
  accountInfo?: { emails: string[] }; orgUnitInfo?: { orgUnitId: string }; sharedDriveInfo?: { sharedDriveIds: string[] };
  terms?: string; startTime?: string; endTime?: string; driveOptions?: { sharedDrivesOption?: "INCLUDED" | "NOT_INCLUDED"; versionDate?: string };
};
/** A file a search found, there or deleted for good and kept. */
export type FoundFile = {
  id: string; name: string; mimeType: string; owner: string; sharedDrive?: string; createdTime: string; modifiedTime: string; size: string;
  state: "ACTIVE" | "TRASHED" | "DELETED"; held: boolean; retainedUntil?: string;
};
export type SavedQuery = { savedQueryId: string; displayName: string; query: VaultQuery; createTime: string };
export type VaultExport = {
  id: string; name: string; query: VaultQuery; createTime: string; expireTime: string; requester: { email: string }; status: "COMPLETED" | "EXPIRED"; stats: { exportedArtifactCount: string; sizeInBytes: string };
};

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });
const matter = (id: string, more = "") => `${matters}/${encodeURIComponent(id)}${more}`;

export const vaultApi = {
  rules: () => call<{ rules: RetentionRule[]; useCollaboratorsRules: boolean }>(`${retention}/rules`),
  saveRule: (rule: RetentionRule) => call<RetentionRule>(`${retention}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  removeRule: (id: string) => call(`${retention}/rules/${encodeURIComponent(id)}`, send("DELETE")),
  useCollaborators: (useCollaboratorsRules: boolean) => call(`${retention}/settings`, send("PATCH", { useCollaboratorsRules })),
  matters: (state: string) => call<{ matters: Matter[] }>(`${matters}?${new URLSearchParams({ state })}`).then((answer) => answer.matters),
  matter: (id: string) => call<Matter>(matter(id)),
  saveMatter: (id: string, name: string, description: string) => call<Matter>(id ? matter(id) : matters, send(id ? "PUT" : "POST", { name, description })),
  turnMatter: (id: string, method: "close" | "reopen" | "undelete") => call<Matter>(matter(id, `:${method}`), send("POST", {})),
  deleteMatter: (id: string) => call<Matter>(matter(id), send("DELETE")),
  holds: (id: string) => call<{ holds: Hold[] }>(matter(id, "/holds")).then((answer) => answer.holds),
  saveHold: (id: string, hold: Hold) => call<Hold>(matter(id, `/holds${hold.holdId && `/${encodeURIComponent(hold.holdId)}`}`), send(hold.holdId ? "PUT" : "POST", hold)),
  removeHold: (id: string, hold: string) => call(matter(id, `/holds/${encodeURIComponent(hold)}`), send("DELETE")),
  search: (id: string, query: VaultQuery, pageToken: string) => call<{ files: FoundFile[]; count?: string; nextPageToken?: string }>(matter(id, "/search"), send("POST", { query, pageToken })),
  queries: (id: string) => call<{ savedQueries: SavedQuery[] }>(matter(id, "/savedQueries")).then((answer) => answer.savedQueries),
  saveQuery: (id: string, displayName: string, query: VaultQuery) => call<SavedQuery>(matter(id, "/savedQueries"), send("POST", { displayName, query })),
  removeQuery: (id: string, query: string) => call(matter(id, `/savedQueries/${encodeURIComponent(query)}`), send("DELETE")),
  exports: (id: string) => call<{ exports: VaultExport[] }>(matter(id, "/exports")).then((answer) => answer.exports),
  export: (id: string, name: string, query: VaultQuery) => call<VaultExport>(matter(id, "/exports"), send("POST", { name, query })),
  removeExport: (id: string, made: string) => call(matter(id, `/exports/${encodeURIComponent(made)}`), send("DELETE")),
  downloadExport: (id: string, made: string) => call<{ downloadUrl: string }>(matter(id, `/exports/${encodeURIComponent(made)}/download`), send("POST", {})).then((answer) => answer.downloadUrl),
  /** Where a file a search found is read. */
  fileAt: (id: string, file: string) => matter(id, `/files/${encodeURIComponent(file)}`),
  /** A found file's download address: the browser takes it to the disk, with no copy in the page. */
  fileLink: (id: string, file: string) =>
    call<{ downloadUrl: string }>(matter(id, `/files/${encodeURIComponent(file)}/link`), send("POST", {})).then((answer) => answer.downloadUrl),
};
