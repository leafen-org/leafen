// The trust rules, as the admin console asks the drive for them
// (internal/drive/v3/trust_admin.go).
import { call } from "../adminApi";
import type { Scope } from "../protection/protectionApi";

const root = "/drive/admin/leafen/v1/trust";

export type ConditionType = "USER" | "ORG_UNIT" | "GROUP" | "ORGANIZATION" | "DOMAIN" | "ALLOWLIST" | "ANYONE_WITH_ACCOUNT";
export type TrustCondition = { type: ConditionType; value?: string; includeVisitors?: boolean };
export type TrustAction = "ALLOW" | "WARN" | "BLOCK";
export type TrustRule = {
  id: string; standard?: "INSIDE" | "ACCOUNTS"; displayName: string; description: string; state: "ACTIVE" | "INACTIVE"; scope: Scope; sharingFiles: boolean; receivingFiles: boolean;
  conditions: TrustCondition[]; action: TrustAction; updateTime?: string;
};
export type Trust = { enabled: boolean; rules: TrustRule[] };

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });

export const trustApi = {
  rules: () => call<Trust>(`${root}/rules`),
  /** Turned on, the rules made of the settings are called by `names`, each by its kind. */
  turn: (enabled: boolean, names: Record<string, string>) => call<Trust>(`${root}/state`, send("PUT", { enabled, names })),
  save: (rule: TrustRule) => call<TrustRule>(`${root}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  remove: (id: string) => call(`${root}/rules/${encodeURIComponent(id)}`, send("DELETE")),
};
