// The console's trust rules: who shares files with whom, in place of the
// settings for sharing outside the organization while they are on. The two
// standard ones are only turned on and off.
import { useCallback, useEffect, useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { Menu } from "../../Menu";
import { adminApi, type AdminUser } from "../adminApi";
import { Crumbs, PersonField } from "../parts";
import { Places } from "../protection/Places";
import { placesSaid } from "../protection/placesSaid";
import { bareId, failed, unitName, unitTree, type AdminData, type Notify, type ScreenProps } from "../useAdmin";
import { trustApi, type ConditionType, type Trust, type TrustCondition, type TrustRule } from "./trustApi";
import "../protection/protection.css";
import { labelled, listed } from "../../i18n/joined";

const actions = { ALLOW: "trust.allow", WARN: "trust.warn", BLOCK: "trust.block" } as const satisfies Record<TrustRule["action"], MessageKey>;
const types = {
  ORGANIZATION: "trust.organization", ANYONE_WITH_ACCOUNT: "trust.accounts", ALLOWLIST: "trust.allowlist", DOMAIN: "trust.domain", ORG_UNIT: "trust.unit", GROUP: "trust.group", USER: "trust.user",
} as const satisfies Record<ConditionType, MessageKey>;
const outside = (type: ConditionType) => type === "ANYONE_WITH_ACCOUNT" || type === "ALLOWLIST" || type === "DOMAIN";

/** What the rules made of the settings are called. */
const madeNames = () => ({ shareOutside: t("trust.made.shareOutside"), shareListed: t("trust.made.shareListed"), receiveOutside: t("trust.made.receiveOutside"), receiveListed: t("trust.made.receiveListed") });

const nameOf = (rule: TrustRule) => (rule.standard ? t(rule.standard === "INSIDE" ? "trust.standardInside" : "trust.standardAccounts") : rule.displayName);
const triggers = (rule: TrustRule) => listed([rule.sharingFiles && t("trust.sharing"), rule.receivingFiles && t("trust.receiving")].filter((each) => each !== false));
const fresh: TrustRule = {
  id: "", displayName: "", description: "", state: "ACTIVE", scope: { everyone: true, orgUnitIds: [], groupIds: [], exceptOrgUnitIds: [], exceptGroupIds: [] }, sharingFiles: true, receivingFiles: false,
  conditions: [{ type: "ORGANIZATION" }], action: "ALLOW",
};

export function TrustRules({ data, notify }: ScreenProps) {
  const [trust, setTrust] = useState<Trust | null>(null);
  const [editing, setEditing] = useState<TrustRule | null>(null);
  const [turning, setTurning] = useState(false);
  const [menu, setMenu] = useState<{ rule: TrustRule; end: number; y: number } | null>(null);
  const load = useCallback(() => void trustApi.rules().then(setTrust, failed(notify)), []);
  useEffect(load, [load]);
  const run = (work: Promise<unknown>, said: string) => void work.then(() => (notify(said), load()), failed(notify));
  const scope = ({ scope: { everyone, orgUnitIds, groupIds, exceptOrgUnitIds, exceptGroupIds } }: TrustRule) => {
    const except = placesSaid(data, exceptOrgUnitIds ?? [], exceptGroupIds ?? []);
    return `${everyone ? t("dlp.scopeAll", { name: unitName(data, data.root) }) : placesSaid(data, orgUnitIds ?? [], groupIds ?? [])}${except && ` · ${t("dlp.except", { who: except })}`}`;
  };
  const about = (condition: TrustCondition) => {
    const unit = data.units.find((each) => bareId(each) === condition.value);
    const value = { ORG_UNIT: unit ? unitName(data, unit) : t("dlp.unitGone"), GROUP: data.groups.find((group) => group.id === condition.value)?.name ?? t("dlp.groupGone"), DOMAIN: condition.value }[condition.type as string];
    return value ? labelled(t(types[condition.type]), value) : t(types[condition.type]);
  };
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.security") }, { name: t("trust.title") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("trust.title")}</h2>
            {trust && <span>{t(trust.enabled ? "admin.on" : "admin.off")}</span>}
            {trust && <button className="ac-link" onClick={() => setTurning(true)}>{t(trust.enabled ? "trust.turnOff" : "trust.turnOn")}</button>}
            {trust?.enabled && <button className="ac-link" onClick={() => setEditing(fresh)}>{t("trust.make")}</button>}
          </header>
          <p className="ac-hint"><Icon name="info" size={18} />{t(trust?.enabled ? "trust.aboutOn" : "trust.about")}</p>
          {trust?.enabled && (
            <div className="ac-wide">
              <table className="ac-table">
                <thead><tr><th>{t("admin.thingName")}</th><th>{t("dlp.scope")}</th><th>{t("trust.triggers")}</th><th>{t("trust.conditions")}</th><th>{t("dlp.actionFor")}</th><th>{t("dlp.state")}</th><th>{t("dlp.changed")}</th><th /></tr></thead>
                <tbody>
                  {trust.rules.map((rule) => (
                    <tr key={rule.id} className={rule.state === "INACTIVE" ? "muted" : ""}>
                      <td>{rule.standard ? nameOf(rule) : <button className="ac-link" onClick={() => setEditing(rule)}>{rule.displayName}</button>}</td>
                      <td>{scope(rule)}</td><td>{triggers(rule)}</td><td>{listed(rule.conditions.map(about))}</td><td>{t(actions[rule.action])}</td>
                      <td>{t(rule.state === "ACTIVE" ? "dlp.active" : "dlp.inactive")}</td><td>{rule.updateTime && formatWhen(rule.updateTime)}</td>
                      <td className="ac-row-acts">
                        <button className="icon-button small" aria-haspopup="menu" aria-label={t("admin.moreFor", { name: nameOf(rule) })} onClick={(event) => {
                          const at = event.currentTarget.getBoundingClientRect();
                          setMenu({ rule, end: endOf(at), y: at.bottom });
                        }}><Icon name="more" size={18} /></button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
      {menu && <Menu end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("admin.moreFor", { name: nameOf(menu.rule) })} items={[
        menu.rule.state === "ACTIVE"
          ? { label: t("dlp.turnOff"), icon: "pause", onSelect: () => run(trustApi.save({ ...menu.rule, state: "INACTIVE" }), t("dlp.turnedOff")) }
          : { label: t("dlp.turnOn"), icon: "play", onSelect: () => run(trustApi.save({ ...menu.rule, state: "ACTIVE" }), t("dlp.turnedOn")) },
        ...(menu.rule.standard ? [] : [
          { label: t("dlp.edit"), icon: "edit" as const, onSelect: () => setEditing(menu.rule) },
          { label: t("admin.delete"), icon: "trash" as const, onSelect: () => run(trustApi.remove(menu.rule.id), t("dlp.removed")) },
        ]),
      ]} />}
      {turning && trust && (
        <Dialog title={t(trust.enabled ? "trust.turnOff" : "trust.turnOn")} onClose={() => setTurning(false)} actions={
          <>
            <button className="text-button" onClick={() => setTurning(false)}>{t("admin.cancel")}</button>
            <button className={`text-button ${trust.enabled ? "danger" : "primary"}`} onClick={() => (setTurning(false), run(trustApi.turn(!trust.enabled, madeNames()), t("admin.saved")))}>{t(trust.enabled ? "trust.off" : "trust.on")}</button>
          </>
        }>
          <p>{t(trust.enabled ? "trust.offBody" : "trust.onBody")}</p>
        </Dialog>
      )}
      {editing && <RuleDialog key={editing.id} data={data} rule={editing} close={() => setEditing(null)} done={() => (setEditing(null), notify(t("admin.saved")), load())} notify={notify} />}
    </>
  );
}

function RuleDialog({ data, rule: given, close, done, notify }: { data: AdminData; rule: TrustRule; close: () => void; done: () => void; notify: Notify }) {
  const [rule, setRule] = useState(given);
  const [people, setPeople] = useState<Record<string, AdminUser>>({});
  useEffect(() => {
    for (const { type, value } of given.conditions) if (type === "USER" && value) adminApi.user(value).then((person) => setPeople((now) => ({ ...now, [value]: person })), () => undefined);
  }, [given]);
  const set = (part: Partial<TrustRule>) => setRule({ ...rule, ...part });
  const scope = { ...fresh.scope, ...rule.scope };
  const put = (at: number, next?: TrustCondition) => set({ conditions: next ? rule.conditions.map((each, index) => (index === at ? next : each)) : rule.conditions.filter((_, index) => index !== at) });
  const whole = rule.displayName.trim() && (rule.sharingFiles || rule.receivingFiles) && (scope.everyone || scope.orgUnitIds.length + scope.groupIds.length > 0) && rule.conditions.length > 0
    && rule.conditions.every(({ type, value }) => !["USER", "ORG_UNIT", "GROUP", "DOMAIN"].includes(type) || value?.trim());
  return (
    <Dialog title={t(given.id ? "dlp.edit" : "trust.make")} onClose={close} actions={
      <>
        <button className="text-button" onClick={close}>{t("admin.cancel")}</button>
        <button className="text-button primary" disabled={!whole} onClick={() => void trustApi.save({ ...rule, scope }).then(done, failed(notify))}>{t(given.id ? "admin.save" : "admin.unit.make")}</button>
      </>
    }>
      <div className="ac-form trust-form">
        <label>{t("admin.thingName")}<input autoFocus value={rule.displayName} maxLength={200} onChange={(event) => set({ displayName: event.target.value })} /></label>
        <label>{t("admin.unit.description")}<input value={rule.description} maxLength={1000} onChange={(event) => set({ description: event.target.value })} /></label>
        <fieldset className="ac-field">
          <legend>{t("dlp.scope")}</legend>
          <label className="ac-choice">
            <input type="radio" name="scope" checked={scope.everyone} onChange={() => set({ scope: { ...scope, everyone: true, orgUnitIds: [], groupIds: [] } })} />{t("dlp.scopeAll", { name: unitName(data, data.root) })}
          </label>
          <label className="ac-choice"><input type="radio" name="scope" checked={!scope.everyone} onChange={() => set({ scope: { ...scope, everyone: false } })} />{t("dlp.scopeSome")}</label>
          {!scope.everyone && <Places data={data} label={t("dlp.include")} units={scope.orgUnitIds} groups={scope.groupIds} change={(orgUnitIds, groupIds) => set({ scope: { ...scope, orgUnitIds, groupIds } })} />}
          <Places data={data} label={t("dlp.exclude")} units={scope.exceptOrgUnitIds} groups={scope.exceptGroupIds}
            change={(exceptOrgUnitIds, exceptGroupIds) => set({ scope: { ...scope, exceptOrgUnitIds, exceptGroupIds } })} />
        </fieldset>
        <fieldset className="ac-field">
          <legend>{t("trust.triggers")}</legend>
          <label className="ac-choice"><input type="checkbox" checked={rule.sharingFiles} onChange={(event) => set({ sharingFiles: event.target.checked })} /><span>{t("trust.sharing")}<span className="ac-choice-body">{t("trust.sharingBody")}</span></span></label>
          <label className="ac-choice"><input type="checkbox" checked={rule.receivingFiles} onChange={(event) => set({ receivingFiles: event.target.checked })} /><span>{t("trust.receiving")}<span className="ac-choice-body">{t("trust.receivingBody")}</span></span></label>
        </fieldset>
        <fieldset className="ac-field">
          <legend>{t("trust.conditions")}</legend>
          {rule.conditions.map((condition, at) => (
            <div key={at} className="dlp-test trust-condition">
              <div className="trust-row">
                <select value={condition.type} aria-label={t("trust.conditions")} onChange={(event) => put(at, { type: event.target.value as ConditionType })}>
                  {Object.entries(types).filter(([type]) => type !== "GROUP" || data.groups.length > 0).map(([type, name]) => <option key={type} value={type}>{t(name)}</option>)}
                </select>
                <button type="button" className="icon-button small" aria-label={t("dlp.removeCondition")} disabled={rule.conditions.length === 1} onClick={() => put(at)}><Icon name="trash" size={18} /></button>
              </div>
              {condition.type === "ORG_UNIT" && (
                <select value={condition.value ?? ""} aria-label={t("trust.unit")} onChange={(event) => put(at, { ...condition, value: event.target.value })}>
                  <option value="" disabled>{t("dlp.choose")}</option>
                  {unitTree(data).map(({ unit, depth }) => <option key={unit.orgUnitId} value={bareId(unit)}>{" ".repeat(depth * 3) + unitName(data, unit)}</option>)}
                </select>
              )}
              {condition.type === "GROUP" && (
                <select value={condition.value ?? ""} aria-label={t("trust.group")} onChange={(event) => put(at, { ...condition, value: event.target.value })}>
                  <option value="" disabled>{t("dlp.choose")}</option>
                  {data.groups.map((group) => <option key={group.id} value={group.id}>{group.name}</option>)}
                </select>
              )}
              {condition.type === "DOMAIN" && <input value={condition.value ?? ""} placeholder="partner.example" aria-label={t("trust.domain")} onChange={(event) => put(at, { ...condition, value: event.target.value })} />}
              {condition.type === "USER" && (
                <PersonField value={people[condition.value ?? ""] ?? null} label={t("trust.user")} notify={notify} onChange={(person) => {
                  if (person) setPeople({ ...people, [person.id]: person });
                  put(at, { ...condition, value: person?.id });
                }} />
              )}
              {outside(condition.type) && rule.action !== "BLOCK" && (
                <label className="ac-choice"><input type="checkbox" checked={condition.includeVisitors === true} onChange={(event) => put(at, { ...condition, includeVisitors: event.target.checked })} />{t("trust.visitors")}</label>
              )}
            </div>
          ))}
          <div><button type="button" className="text-button" onClick={() => set({ conditions: [...rule.conditions, { type: "ANYONE_WITH_ACCOUNT" }] })}>{t("dlp.addCondition")}</button></div>
        </fieldset>
        <fieldset className="ac-field">
          <legend>{t("dlp.actionFor")}</legend>
          {(Object.keys(actions) as TrustRule["action"][]).map((action) => (
            <label key={action} className="ac-choice"><input type="radio" name="action" checked={rule.action === action} onChange={() => set({ action })} />{t(actions[action])}</label>
          ))}
        </fieldset>
        <p className="ac-note"><Icon name="info" size={18} />{t("trust.order")}</p>
      </div>
    </Dialog>
  );
}

/** Beside the settings for sharing outside, that the rules stand in their place while they are on. */
export function TrustNote() {
  const [on, setOn] = useState(false);
  useEffect(() => void trustApi.rules().then((trust) => setOn(trust.enabled), () => undefined), []);
  return on ? <p className="ac-hint"><Icon name="info" size={18} />{t("trust.instead")}</p> : null;
}

