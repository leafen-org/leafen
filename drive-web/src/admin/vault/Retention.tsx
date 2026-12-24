// The console's retention rules: the default rule, which keeps what no other is
// for, rules for a unit or for shared drives, and whose rules count for a file
// shared with others. Nothing is kept past its time, and nothing deleted before
// it, until a rule says so.
import { useCallback, useEffect, useState } from "react";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import type { Label } from "../../labels/labelsApi";
import { labelAdminApi } from "../labels/labelAdminApi";
import { Crumbs, UnitPicker } from "../parts";
import { bareId, failed, unitName, type AdminData, type Notify, type ScreenProps } from "../useAdmin";
import { vaultApi, type RetentionRule } from "./vaultApi";
import "./vault.css";
import { listed } from "../../i18n/joined";

const starts: Record<string, MessageKey> = { MODIFIED: "vault.from.modified", CREATED: "vault.from.created", TRASHED: "vault.from.trashed", LABEL: "vault.from.label" };

const daysFrom: Record<string, MessageKey> = { MODIFIED: "vault.daysFromModified", CREATED: "vault.daysFromCreated", TRASHED: "vault.daysFromTrashed", LABEL: "vault.daysFromLabel" };

/** Whom a rule is for, in a line. */
export function scopeSaid(data: AdminData, rule: RetentionRule): string {
  if (rule.scope === "DEFAULT") return t("vault.scope.default");
  if (rule.scope === "ALL_SHARED_DRIVES") return t("vault.scope.allDrives");
  if (rule.scope === "SHARED_DRIVES") return listed((rule.sharedDriveIds ?? []).map((id) => data.drives.find((drive) => drive.id === id)?.name ?? id));
  const unit = data.units.find((each) => bareId(each) === rule.orgUnitId);
  return `${unit ? unitName(data, unit) : t("dlp.unitGone")}${rule.includeSharedDrives ? ` · ${t("vault.withDrives")}` : ""}`;
}

export const periodSaid = (rule: RetentionRule) => (rule.retentionDays ? t(daysFrom[rule.startOfPeriod ?? "MODIFIED"], { days: rule.retentionDays, count: rule.retentionDays }) : t("vault.forever"));

export function Retention({ data, notify }: ScreenProps) {
  const [kept, setKept] = useState<{ rules: RetentionRule[]; useCollaboratorsRules: boolean } | null>(null);
  const [editing, setEditing] = useState<RetentionRule | null>(null);
  const [removing, setRemoving] = useState<RetentionRule | null>(null);
  const load = useCallback(() => void vaultApi.rules().then(setKept, failed(notify)), []);
  useEffect(load, [load]);
  const standard = kept?.rules.find((rule) => rule.scope === "DEFAULT");
  const own = kept?.rules.filter((rule) => rule.scope !== "DEFAULT") ?? [];
  const run = (work: Promise<unknown>, said: string) => void work.then(() => (notify(said), setRemoving(null), load()), failed(notify));
  const row = (rule: RetentionRule) => (
    <tr key={rule.id} className="ac-opens" onClick={() => setEditing(rule)}>
      <td><button className="ac-link">{scopeSaid(data, rule)}</button></td>
      <td>{periodSaid(rule)}</td>
      <td>{rule.retentionDays ? t(rule.purgeAll ? "vault.thenAll" : "vault.thenDeleted") : ""}</td>
      <td>{rule.updateTime && formatWhen(rule.updateTime)}</td>
      <td className="ac-row-acts" onClick={(event) => event.stopPropagation()}><button className="text-button" onClick={() => setRemoving(rule)}>{t("admin.delete")}</button></td>
    </tr>
  );
  const head = <thead><tr><th>{t("dlp.scope")}</th><th>{t("vault.period")}</th><th>{t("vault.then")}</th><th>{t("dlp.changed")}</th><th /></tr></thead>;
  return (
    <>
      <Crumbs steps={[{ name: t("vault.title") }, { name: t("vault.retention") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("vault.defaultRule")}</h2>
            {kept && !standard && <button className="ac-link" onClick={() => setEditing({ id: "", scope: "DEFAULT" })}>{t("vault.makeDefault")}</button>}
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t("vault.about")}</p>
          <table className="ac-table">{head}<tbody>{standard ? row(standard) : kept && <tr><td colSpan={5} className="muted">{t("vault.noDefault")}</td></tr>}</tbody></table>
        </section>
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("vault.customRules")}</h2>
            <button className="ac-link" onClick={() => setEditing({ id: "", scope: "ORG_UNIT", orgUnitId: bareId(data.root) })}>{t("admin.unit.make")}</button>
          </header>
          <table className="ac-table">{head}<tbody>{own.length ? own.map(row) : kept && <tr><td colSpan={5} className="muted">{t("vault.noCustom")}</td></tr>}</tbody></table>
        </section>
        <section className="ac-box">
          <header className="ac-settings-head"><h2>{t("vault.settings")}</h2></header>
          <div className="vault-settings">
            <fieldset className="ac-field" disabled={!kept}>
              <legend>{t("vault.collaborators")}</legend>
              {[true, false].map((on) => (
                <label key={String(on)} className="ac-choice">
                  <input type="radio" name="collaborators" checked={kept?.useCollaboratorsRules === on} onChange={() => run(vaultApi.useCollaborators(on), t("admin.saved"))} />
                  {t(on ? "vault.collaboratorsOn" : "vault.collaboratorsOff")}
                </label>
              ))}
            </fieldset>
          </div>
        </section>
      </div>
      {editing && <RuleDialog key={editing.id} data={data} rule={editing} close={() => setEditing(null)} done={() => (setEditing(null), notify(t("admin.saved")), load())} notify={notify} />}
      {removing && (
        <Dialog title={t("vault.removeRule")} onClose={() => setRemoving(null)} actions={
          <>
            <button className="text-button" onClick={() => setRemoving(null)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => run(vaultApi.removeRule(removing.id), t("vault.ruleRemoved"))}>{t("admin.delete")}</button>
          </>
        }>
          <p>{t("vault.removeRuleBody", { scope: scopeSaid(data, removing) })}</p>
        </Dialog>
      )}
    </>
  );
}

function RuleDialog({ data, rule: given, close, done, notify }: { data: AdminData; rule: RetentionRule; close: () => void; done: () => void; notify: Notify }) {
  const [rule, setRule] = useState(given);
  const [labels, setLabels] = useState<Label[]>([]);
  const [agreed, setAgreed] = useState(false);
  useEffect(() => void labelAdminApi.list().then((every) => setLabels(every.filter((label) => label.lifecycle.state === "PUBLISHED")), () => undefined), []);
  const set = (part: Partial<RetentionRule>) => {
    setRule({ ...rule, ...part });
    setAgreed(false);
  };
  const dates = labels.flatMap((label) =>
    label.fields.filter((field) => field.dateOptions).map((field) => ({ key: `${label.id}/${field.id}`, name: `${label.properties.title} · ${field.properties.displayName}` })));
  const limited = rule.retentionDays !== undefined;
  const days = rule.retentionDays ?? 1;
  const whole = days >= 1 && days <= 36500 && (rule.scope !== "SHARED_DRIVES" || Boolean(rule.sharedDriveIds?.length)) && (rule.startOfPeriod !== "LABEL" || Boolean(rule.labelDateField));
  // The label a rule asks for is one of its condition's own words: label.is('…').
  const label = /^label\.is\('([^']+)'\)$/.exec(rule.labelCondition ?? "")?.[1] ?? "";
  const live = data.drives.filter((drive) => drive.status === "ACTIVE" || rule.sharedDriveIds?.includes(drive.id));
  return (
    <Dialog title={t(given.scope === "DEFAULT" ? "vault.defaultRule" : given.id ? "dlp.edit" : "vault.newRule")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!whole || (limited && !agreed)} onClick={() => void vaultApi.saveRule(rule).then(done, failed(notify))}>{t(given.id ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form vault-form">
        {rule.scope !== "DEFAULT" && (
          <fieldset className="ac-field" disabled={Boolean(given.id)}>
            <legend>{t("dlp.scope")}</legend>
            {(["ORG_UNIT", "ALL_SHARED_DRIVES", "SHARED_DRIVES"] as const).map((scope) => (
              <label key={scope} className="ac-choice">
                <input type="radio" name="scope" checked={rule.scope === scope}
                  onChange={() => set({ scope, orgUnitId: scope === "ORG_UNIT" ? bareId(data.root) : undefined, sharedDriveIds: undefined, includeSharedDrives: undefined })} />
                {t(scope === "ORG_UNIT" ? "vault.scope.unit" : scope === "ALL_SHARED_DRIVES" ? "vault.scope.allDrives" : "vault.scope.drives")}
              </label>
            ))}
          </fieldset>
        )}
        {rule.scope === "ORG_UNIT" && (
          <>
            <UnitPicker data={data} value={rule.orgUnitId ?? ""} onChange={(orgUnitId) => set({ orgUnitId })} label={t("vault.scope.unit")} />
            <label className="ac-choice"><input type="checkbox" checked={rule.includeSharedDrives === true} onChange={(event) => set({ includeSharedDrives: event.target.checked })} />{t("vault.withDrives")}</label>
          </>
        )}
        {rule.scope === "SHARED_DRIVES" && (
          <div className="ac-checks">
            {live.map((drive) => (
              <label key={drive.id} className="ac-choice">
                <input type="checkbox" checked={rule.sharedDriveIds?.includes(drive.id) ?? false}
                  onChange={(event) => set({ sharedDriveIds: event.target.checked ? [...(rule.sharedDriveIds ?? []), drive.id] : rule.sharedDriveIds?.filter((id) => id !== drive.id) })} />{drive.name}
              </label>
            ))}
            {!live.length && <span className="muted">{t("admin.drive.none")}</span>}
          </div>
        )}
        {rule.scope !== "DEFAULT" && labels.length > 0 && (
          <label>{t("vault.labelCondition")}
            <select value={label} onChange={(event) => set({ labelCondition: event.target.value && `label.is('${event.target.value}')` })}>
              <option value="">{t("vault.anyLabel")}</option>
              {labels.map((each) => <option key={each.id} value={each.id}>{each.properties.title}</option>)}
            </select>
          </label>
        )}
        <fieldset className="ac-field">
          <legend>{t("vault.howLong")}</legend>
          <label className="ac-choice"><input type="radio" name="long" checked={!limited} onChange={() => set({ retentionDays: undefined, purgeAll: undefined, startOfPeriod: undefined })} />{t("vault.forever")}</label>
          <label className="ac-choice"><input type="radio" name="long" checked={limited} onChange={() => set({ retentionDays: 365, startOfPeriod: "MODIFIED", purgeAll: false })} />{t("vault.period")}</label>
          {limited && (
            <div className="ac-choice-under">
              <label className="vault-days">{t("vault.days")}<input type="number" min={1} max={36500} value={rule.retentionDays || ""} onChange={(event) => set({ retentionDays: Number(event.target.value) })} /></label>
              <label className="vault-days">{t("vault.start")}
                <select value={rule.startOfPeriod} onChange={(event) => set({ startOfPeriod: event.target.value as RetentionRule["startOfPeriod"], labelDateField: undefined })}>
                  {Object.entries(starts).filter(([key]) => key !== "LABEL" || dates.length > 0 || rule.startOfPeriod === "LABEL").map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
                </select>
              </label>
              {rule.startOfPeriod === "LABEL" && (
                <select value={rule.labelDateField ?? ""} aria-label={t("vault.from.label")} onChange={(event) => set({ labelDateField: event.target.value })}>
                  <option value="" disabled>{t("dlp.choose")}</option>
                  {dates.map((date) => <option key={date.key} value={date.key}>{date.name}</option>)}
                </select>
              )}
              <span className="vault-then">{t("vault.then")}</span>
              {[false, true].map((all) => (
                <label key={String(all)} className="ac-choice"><input type="radio" name="then" checked={Boolean(rule.purgeAll) === all} onChange={() => set({ purgeAll: all })} />{t(all ? "vault.thenAll" : "vault.thenDeleted")}</label>
              ))}
            </div>
          )}
        </fieldset>
        {limited && <label className="ac-choice vault-agree"><input type="checkbox" checked={agreed} onChange={(event) => setAgreed(event.target.checked)} />{t(rule.purgeAll ? "vault.agreeAll" : "vault.agree")}</label>}
      </div>
    </Dialog>
  );
}
