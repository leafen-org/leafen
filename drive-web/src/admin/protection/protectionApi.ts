// The data protection rules, the organization's own detectors and the alert
// center's list, as the admin console asks the drive for them
// (internal/drive/v3/protection_admin.go).
import { call } from "../adminApi";

const root = "/drive/admin/leafen/v1/protection";

/** A condition as its parts: one test, or some joined or denied. */
export type Expression = { op?: "and" | "or" | "not"; of?: Expression[]; test?: Test };
export type Test = {
  source: string; function: string; values: string[]; likelihood?: string; minimumMatchCount?: number; minimumUniqueMatchCount?: number;
  proximityDetector?: string; maximumCharactersBefore?: number; maximumCharactersAfter?: number;
};
export type Scope = { everyone: boolean; orgUnitIds: string[]; groupIds: string[]; exceptOrgUnitIds: string[]; exceptGroupIds: string[] };
export type Sharing = { mode: "ALLOW" | "DENY"; orgUnitIds: string[]; groupIds: string[]; domains: string[] };
/** A label by an option of one of its lists. */
export type LabelSet = { labelId: string; fieldId: string; choiceId: string };
export type ActionType = "auditOnly" | "blockAccess" | "warnUser" | "restrictCopyPrintDownload" | "applyLabels";
export type Severity = "LOW" | "MEDIUM" | "HIGH";
export type Rule = {
  id: string; displayName: string; description: string; state: "ACTIVE" | "INACTIVE"; scope: Scope; conditionTree: Expression;
  action: { type: ActionType; scope?: "VIEWERS_AND_COMMENTERS" | "ALL_COLLABORATORS"; sharing?: Sharing; labels?: LabelSet[]; allowUserOverride?: boolean };
  severity: Severity; alerts: { alertCenter: boolean; everyAdministrator: boolean; userIds: string[] };
  updateTime: string; matchedFiles: number; scanning: boolean;
};
/** The organization's own detector: a regular expression, or a list of words. */
export type Detector = { id: string; displayName: string; description: string; regularExpression?: string; words?: string[]; updateTime?: string };
export type AlertStatus = "NOT_STARTED" | "IN_PROGRESS" | "CLOSED";
export type Alert = {
  alertId: string; createTime: string; ruleId: string; ruleName: string; severity: Severity; event: string; fileId: string; title: string; owner: string; actor: string; status: AlertStatus;
};

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });

export const protectionApi = {
  rules: () => call<{ rules: Rule[]; dataTypes: string[] }>(`${root}/rules`),
  save: (rule: Rule) => call<Rule>(`${root}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  remove: (id: string) => call(`${root}/rules/${encodeURIComponent(id)}`, send("DELETE")),
  detectors: () => call<{ detectors: Detector[] }>(`${root}/detectors`).then((answer) => answer.detectors),
  saveDetector: (detector: Detector) => call<Detector>(`${root}/detectors${detector.id && `/${encodeURIComponent(detector.id)}`}`, send(detector.id ? "PUT" : "POST", detector)),
  removeDetector: (id: string) => call(`${root}/detectors/${encodeURIComponent(id)}`, send("DELETE")),
  /** Tries an expression on a text: how often it is met, and by what. */
  test: (regularExpression: string, text: string) => call<{ count: number; found: string[] }>(`${root}/detectors:test`, send("POST", { regularExpression, text })),
  alerts: (status: string, pageToken: string) => call<{ alerts: Alert[]; nextPageToken?: string }>(`${root}/alerts?${new URLSearchParams({ status, pageToken })}`),
  setAlert: (id: string, status: AlertStatus) => call(`${root}/alerts/${encodeURIComponent(id)}`, send("PATCH", { status })),
  removeAlert: (id: string) => call(`${root}/alerts/${encodeURIComponent(id)}`, send("DELETE")),
};
