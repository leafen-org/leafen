// The data protection rules, the organization's own detectors and the alert
// center's list, as the admin console asks the drive for them
// (internal/drive/v3/protection_admin.go).
import { call } from "../adminApi";
import type {
  Alert, AlertChange, AlertList, DetectorTest, DetectorTestResult, ProtectionAction, ProtectionCondition, ProtectionDetector, ProtectionDetectorList, ProtectionLabel,
  ProtectionRule, ProtectionRuleList, ProtectionScope, ProtectionSharing, ProtectionTest,
} from "../../protectionWire.generated";

const root = "/drive/admin/leafen/v1/protection";

/** A condition as its parts: one test, or some joined or denied. */
export type Expression = ProtectionCondition;
export type Test = ProtectionTest;
export type Scope = ProtectionScope;
export type Sharing = ProtectionSharing;
/** A label by an option of one of its lists. */
export type LabelSet = Required<ProtectionLabel>;
export type ActionType = ProtectionAction["type"];
export type Severity = ProtectionRule["severity"];
/**
 * A rule as the console reads and sends it: its condition by its tree, which
 * the server writes the expression from, and when it was made the server's.
 */
export type Rule = Omit<ProtectionRule, "contentCondition" | "createTime" | "conditionTree" | "action"> & Partial<Pick<ProtectionRule, "contentCondition" | "createTime">> & {
  conditionTree: Expression; action: Omit<ProtectionAction, "labels"> & { labels?: LabelSet[] };
};
/** The organization's own detector: a regular expression, or a list of words. */
export type Detector = Omit<ProtectionDetector, "createTime" | "updateTime"> & Partial<Pick<ProtectionDetector, "createTime" | "updateTime">>;
export type AlertStatus = Alert["status"];
export type { Alert };

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });

export const protectionApi = {
  rules: () => call<Omit<ProtectionRuleList, "rules"> & { rules: Rule[] }>(`${root}/rules`),
  save: (rule: Rule) => call<Rule>(`${root}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  remove: (id: string) => call(`${root}/rules/${encodeURIComponent(id)}`, send("DELETE")),
  detectors: () => call<ProtectionDetectorList>(`${root}/detectors`).then((answer): Detector[] => answer.detectors),
  saveDetector: (detector: Detector) => call<Detector>(`${root}/detectors${detector.id && `/${encodeURIComponent(detector.id)}`}`, send(detector.id ? "PUT" : "POST", detector)),
  removeDetector: (id: string) => call(`${root}/detectors/${encodeURIComponent(id)}`, send("DELETE")),
  /** Tries an expression on a text: how often it is met, and by what. */
  test: (regularExpression: string, text: string) => call<DetectorTestResult>(`${root}/detectors:test`, send("POST", { regularExpression, text } satisfies DetectorTest)),
  /** The alerts of a status, or the ones deleted lately. */
  alerts: (shown: string, pageToken: string) => call<AlertList>(
    `${root}/alerts?${new URLSearchParams({ ...(shown === "DELETED" ? { deleted: "true" } : { status: shown }), pageToken })}`),
  setAlert: (id: string, status: AlertStatus) => call(`${root}/alerts/${encodeURIComponent(id)}`, send("PATCH", { status } satisfies AlertChange)),
  removeAlert: (id: string) => call(`${root}/alerts/${encodeURIComponent(id)}`, send("DELETE")),
  recoverAlert: (id: string) => call<Alert>(`${root}/alerts/${encodeURIComponent(id)}:undelete`, send("POST")),
};
