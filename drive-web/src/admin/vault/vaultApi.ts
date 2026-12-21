// The retention rules and the legal matters, as the admin console asks the
// drive for them: matters, holds, searches and exports in the words of
// Google's Vault API (internal/drive/v3/vault_matters.go).
import { call } from "../adminApi";
import type { RetentionRule as RetentionRuleWire, RetentionRuleList, RetentionSettingsChange } from "../../retentionWire.generated";
import type {
  DownloadLink, Export, ExportList, FoundFile, Hold as HoldWire, HoldList, Matter, MatterChange, MatterList, MatterSearch, MatterSearchResult, NamedQuery, SavedQuery, SavedQueryList, VaultQuery,
} from "../../vaultWire.generated";

const retention = "/drive/admin/leafen/v1/retention";
const matters = "/drive/admin/vault/v1/matters";

/** A retention rule as the console reads and sends it: when it was made and changed the server's. */
export type RetentionRule = Omit<RetentionRuleWire, "createTime" | "updateTime"> & Partial<Pick<RetentionRuleWire, "createTime" | "updateTime">>;
export type MatterState = Matter["state"];
/** A hold as the console reads and sends it: what it is of and when it was changed the server's. */
export type Hold = Omit<HoldWire, "corpus" | "updateTime"> & Partial<Pick<HoldWire, "corpus" | "updateTime">>;
export type { DownloadLink, Export as VaultExport, FoundFile, Matter, SavedQuery, VaultQuery };

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });
const matter = (id: string, more = "") => `${matters}/${encodeURIComponent(id)}${more}`;

export const vaultApi = {
  rules: () => call<RetentionRuleList>(`${retention}/rules`),
  saveRule: (rule: RetentionRule) => call<RetentionRule>(`${retention}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  removeRule: (id: string) => call(`${retention}/rules/${encodeURIComponent(id)}`, send("DELETE")),
  useCollaborators: (useCollaboratorsRules: boolean) => call(`${retention}/settings`, send("PATCH", { useCollaboratorsRules } satisfies RetentionSettingsChange)),
  matters: (state: string) => call<MatterList>(`${matters}?${new URLSearchParams({ state })}`).then((answer) => answer.matters),
  matter: (id: string) => call<Matter>(matter(id)),
  saveMatter: (id: string, name: string, description: string) => call<Matter>(id ? matter(id) : matters, send(id ? "PUT" : "POST", { name, description } satisfies MatterChange)),
  turnMatter: (id: string, method: "close" | "reopen" | "undelete") => call<Matter>(matter(id, `:${method}`), send("POST", {})),
  deleteMatter: (id: string) => call<Matter>(matter(id), send("DELETE")),
  holds: (id: string) => call<HoldList>(matter(id, "/holds")).then((answer): Hold[] => answer.holds),
  saveHold: (id: string, hold: Hold) => call<Hold>(matter(id, `/holds${hold.holdId && `/${encodeURIComponent(hold.holdId)}`}`), send(hold.holdId ? "PUT" : "POST", hold)),
  removeHold: (id: string, hold: string) => call(matter(id, `/holds/${encodeURIComponent(hold)}`), send("DELETE")),
  search: (id: string, query: VaultQuery, pageToken: string) => call<MatterSearchResult>(matter(id, "/search"), send("POST", { query, pageToken } satisfies MatterSearch)),
  queries: (id: string) => call<SavedQueryList>(matter(id, "/savedQueries")).then((answer) => answer.savedQueries),
  saveQuery: (id: string, displayName: string, query: VaultQuery) => call<SavedQuery>(matter(id, "/savedQueries"), send("POST", { displayName, query } satisfies NamedQuery)),
  removeQuery: (id: string, query: string) => call(matter(id, `/savedQueries/${encodeURIComponent(query)}`), send("DELETE")),
  exports: (id: string) => call<ExportList>(matter(id, "/exports")).then((answer) => answer.exports),
  export: (id: string, name: string, query: VaultQuery) => call<Export>(matter(id, "/exports"), send("POST", { name, query } satisfies NamedQuery)),
  removeExport: (id: string, made: string) => call(matter(id, `/exports/${encodeURIComponent(made)}`), send("DELETE")),
  downloadExport: (id: string, made: string) => call<DownloadLink>(matter(id, `/exports/${encodeURIComponent(made)}/download`), send("POST", {})).then((answer) => answer.downloadUrl),
  /** Where a file a search found is read. */
  fileAt: (id: string, file: string) => matter(id, `/files/${encodeURIComponent(file)}`),
  /** A found file's download address: the browser takes it to the disk, with no copy in the page. */
  fileLink: (id: string, file: string) =>
    call<DownloadLink>(matter(id, `/files/${encodeURIComponent(file)}/link`), send("POST", {})).then((answer) => answer.downloadUrl),
};
