// The trust rules, as the admin console asks the drive for them
// (internal/drive/v3/trust_admin.go).
import { call } from "../adminApi";
import type { TrustCondition as TrustConditionWire, TrustRule as TrustRuleWire, TrustRules, TrustTurn } from "../../trustWire.generated";

const root = "/drive/admin/leafen/v1/trust";

export type TrustCondition = TrustConditionWire;
export type ConditionType = TrustCondition["type"];
export type TrustRule = TrustRuleWire;
export type TrustAction = TrustRule["action"];
export type Trust = TrustRules;

const send = (method: string, body?: object): RequestInit => ({ method, body: body && JSON.stringify(body) });

export const trustApi = {
  rules: () => call<Trust>(`${root}/rules`),
  /** Turned on, the rules made of the settings are called by `names`, each by its kind. */
  turn: (enabled: boolean, names: Record<string, string>) => call<Trust>(`${root}/state`, send("PUT", { enabled, names } satisfies TrustTurn)),
  save: (rule: TrustRule) => call<TrustRule>(`${root}/rules${rule.id && `/${encodeURIComponent(rule.id)}`}`, send(rule.id ? "PUT" : "POST", rule)),
  remove: (id: string) => call(`${root}/rules/${encodeURIComponent(id)}`, send("DELETE")),
};
