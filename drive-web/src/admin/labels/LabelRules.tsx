// What puts a label on files by itself, or goes by it, in the label
// manager's "Rules and policies": the units and groups whose new files get
// it, with the options it starts with there, the data protection rules that
// put it on or ask for it, and the retention rules that keep files by it.
import { useEffect, useState, type ReactNode } from "react";
import { t, type MessageKey } from "../../i18n";
import { ConsoleLink } from "../parts";
import { protectionApi, type Rule } from "../protection/protectionApi";
import { actionName } from "../protection/protectionWords";
import { bareId, failed, unitName, type AdminData, type Notify } from "../useAdmin";
import { periodSaid, scopeSaid } from "../vault/Retention";
import { vaultApi, type RetentionRule } from "../vault/vaultApi";
import { defaultsOf, optionNames } from "./DefaultLabels";
import type { AdminLabel } from "./labelAdminApi";

type Line = { id: string; name: ReactNode; value: string };

/** One kind of rule: those that use the label, none while they are read, and the way to them all. */
function Uses({ title, heads, lines, path, open }: { title: MessageKey; heads: [MessageKey, MessageKey]; lines: Line[] | null; path: string; open: MessageKey }) {
  return (
    <>
      <h3>{t(title)}</h3>
      {lines === null ? <p className="muted">{t("app.loading")}</p> : lines.length === 0 ? <p className="muted">{t("admin.labels.rulesNone")}</p> : (
        <table className="ac-table">
          <thead><tr>{heads.map((head) => <th key={head}>{t(head)}</th>)}</tr></thead>
          <tbody>{lines.map((line) => <tr key={line.id}><td>{line.name}</td><td>{line.value}</td></tr>)}</tbody>
        </table>
      )}
      <p><ConsoleLink path={path}>{t(open)}</ConsoleLink></p>
    </>
  );
}

export function LabelRules({ label, data, notify }: { label: AdminLabel; data: AdminData; notify: Notify }) {
  const [protections, setProtections] = useState<Rule[] | null>(null);
  const [retentions, setRetentions] = useState<RetentionRule[] | null>(null);
  useEffect(() => {
    let live = true;
    const wrong = (error: unknown) => live && failed(notify)(error);
    protectionApi.rules().then(({ rules }) => live && setProtections(rules), wrong);
    vaultApi.rules().then(({ rules }) => live && setRetentions(rules), wrong);
    return () => {
      live = false;
    };
  }, [label.id]);
  // A condition names a label by its ID within it, whichever test asks.
  const names = (part: unknown) => JSON.stringify(part ?? "").includes(label.id);
  const defaults = data.policies.filter((policy) => policy.setting.type === "settings/drive_and_docs.default_classification").flatMap((policy): Line[] => {
    const values = defaultsOf(policy.setting.value.labels).find((each) => each.label === label.id)?.values;
    if (!values) return [];
    const group = data.groups.find((each) => policy.policyQuery.group === `groups/${each.id}`);
    const unit = data.units.find((each) => policy.policyQuery.orgUnit === `orgUnits/${bareId(each)}`) ?? data.root;
    const name = group ? t("admin.classification.group", { name: group.name }) : t("admin.classification.unit", { name: unitName(data, unit) });
    return [{ id: policy.name, name, value: optionNames(label, values) || t("admin.classification.noValue") }];
  });
  const protecting = protections?.filter((rule) => rule.action.labels?.some((each) => each.labelId === label.id) || names(rule.conditionTree))
    .map((rule): Line => ({ id: rule.id, name: <ConsoleLink path={`dataprotection/rules/${rule.id}`}>{rule.displayName}</ConsoleLink>, value: actionName(rule) })) ?? null;
  const keeping = retentions?.filter((rule) => names(rule.labelCondition) || names(rule.labelDateField))
    .map((rule): Line => ({ id: rule.id, name: scopeSaid(data, rule), value: periodSaid(rule) })) ?? null;
  return (
    <div className="label-editor-main">
      <h1>{t("admin.labels.rules")}</h1>
      <p>{t("admin.labels.rulesWhat")}</p>
      <Uses title="admin.classification.title" heads={["admin.classification.for", "admin.classification.value"]} lines={defaults} path="dc/classification" open="admin.classification.open" />
      <Uses title="dlp.title" heads={["admin.labels.ruleName", "admin.labels.ruleDoes"]} lines={protecting} path="dataprotection" open="admin.labels.openProtection" />
      <Uses title="vault.retention" heads={["admin.classification.for", "admin.labels.ruleKeeps"]} lines={keeping} path="retention" open="admin.labels.openRetention" />
    </div>
  );
}
