// The rules to start from, as the original's templates: what each looks for,
// blocking sharing outside until the administrator says otherwise.
import { t, type MessageKey } from "../../i18n";
import type { Rule } from "./protectionApi";

const templates: { title: MessageKey; body: MessageKey; types: string[] }[] = [
  { title: "dlp.template.finance", body: "dlp.template.financeBody", types: ["CREDIT_CARD_NUMBER", "IBAN_CODE"] },
  { title: "dlp.template.korea", body: "dlp.template.koreaBody", types: ["KOREA_RRN", "KOREA_PASSPORT", "KOREA_DRIVERS_LICENSE_NUMBER"] },
  { title: "dlp.template.us", body: "dlp.template.usBody", types: ["US_SOCIAL_SECURITY_NUMBER", "US_INDIVIDUAL_TAXPAYER_IDENTIFICATION_NUMBER", "US_PASSPORT"] },
  { title: "dlp.template.secrets", body: "dlp.template.secretsBody", types: ["AWS_CREDENTIALS", "GCP_API_KEY", "AUTH_TOKEN", "JSON_WEB_TOKEN", "ENCRYPTION_KEY"] },
];

export const freshRule = (): Rule => ({
  id: "", displayName: "", description: "", state: "ACTIVE", scope: { everyone: true, orgUnitIds: [], groupIds: [], exceptOrgUnitIds: [], exceptGroupIds: [] }, conditionTree: { op: "and", of: [] },
  action: { type: "blockAccess" }, severity: "LOW", alerts: { alertCenter: false, everyAdministrator: false, userIds: [] }, updateTime: "", matchedFiles: 0, scanning: false,
});

export const ruleTemplates = () => templates.map(({ title, body, types }) => ({
  title: t(title), body: t(body),
  rule: {
    ...freshRule(), displayName: t(title), description: t(body),
    conditionTree: { op: "or" as const, of: types.map((type) => ({ test: { source: "all_content", function: "matches_dlp_detector", values: [type], likelihood: "LIKELY", minimumMatchCount: 1, minimumUniqueMatchCount: 1 } })) },
  },
}));
