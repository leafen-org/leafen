// Making and changing a data protection rule, a step at a time: what it is
// called, what it does and who is told, where it holds and what it looks for,
// and a look at all of it before it is kept.
import { useEffect, useRef, useState } from "react";
import { typedValues } from "@leafen/shared-web/typedValues";
import { t, type MessageKey } from "../../i18n";
import { Icon } from "../../icons";
import { adminApi, type AdminUser } from "../adminApi";
import { called, Crumbs, PersonField } from "../parts";
import { failed, unitName, type AdminData, type ScreenProps } from "../useAdmin";
import { ConditionGroup } from "./Conditions";
import { Places } from "./Places";
import { placesSaid } from "./placesSaid";
import { labelAdminApi } from "../labels/labelAdminApi";
import { protectionApi, type ActionType, type Expression, type LabelSet, type Rule, type Severity, type Sharing } from "./protectionApi";
import { actionName, actions, conditionSaid, isWhole, labelSaid, listsOf, optionsOf, severities, type Known } from "./protectionWords";
import { freshRule, ruleTemplates } from "./templates";
import { labelled, listed } from "../../i18n/joined";

const steps: MessageKey[] = ["dlp.step.name", "dlp.step.action", "dlp.step.scope", "dlp.step.review"];
const offered: ActionType[] = ["blockAccess", "warnUser", "restrictCopyPrintDownload", "applyLabels", "auditOnly"];

/** The condition as a group to add to: one test alone is a group of one. */
const asGroup = (expression?: Expression): Expression => {
  if (expression?.op === "and" || expression?.op === "or") return { ...expression, of: expression.of ?? [] };
  return { op: "and", of: expression?.test || expression?.op ? [expression] : [] };
};

export function RuleEditor({ data, notify, open, id }: ScreenProps & { id: string }) {
  const [rule, setRule] = useState<Rule | null>(null);
  const [known, setKnown] = useState<Known | null>(null);
  const [step, setStep] = useState(0);
  const [busy, setBusy] = useState(false);
  const body = useRef<HTMLDivElement>(null);
  // Each step is read from its top.
  useEffect(() => {
    void body.current?.closest(".ac-main")?.scrollTo(0, 0);
  }, [step]);
  useEffect(() => {
    let live = true;
    Promise.all([protectionApi.rules(), protectionApi.detectors(), labelAdminApi.list()]).then(([{ rules, dataTypes }, detectors, every]) => {
      if (!live) return;
      setKnown({ types: dataTypes, detectors, labels: every.filter((label) => label.lifecycle.state === "PUBLISHED") });
      const template = /^template(\d+)$/.exec(id);
      const start = id === "new" ? freshRule() : template ? ruleTemplates()[Number(template[1])]?.rule : rules.find((each) => each.id === id);
      if (!start) return open("dataprotection");
      setRule({ ...start, conditionTree: asGroup(start.conditionTree) });
    }, (error) => live && failed(notify)(error));
    return () => {
      live = false;
    };
  }, [id]);
  const crumbs = <Crumbs steps={[{ name: t("admin.nav.security") }, { path: "dataprotection", name: t("dlp.title") }, { name: rule?.id ? rule.displayName : t("dlp.new") }]} />;
  if (!rule || !known) return crumbs;
  const set = (part: Partial<Rule>) => setRule({ ...rule, ...part });
  const scoped = rule.scope.everyone || rule.scope.orgUnitIds.length + rule.scope.groupIds.length > 0;
  const sharing = rule.action.sharing;
  const shares = !sharing || sharing.orgUnitIds.length + sharing.groupIds.length + sharing.domains.length > 0;
  const labels = rule.action.type !== "applyLabels" || Boolean(rule.action.labels?.length && rule.action.labels.every((each) => each.choiceId));
  const ready = [Boolean(rule.displayName.trim()), shares && labels, scoped && isWhole(rule.conditionTree), true];
  const save = async () => {
    setBusy(true);
    try {
      await protectionApi.save(rule);
      notify(t("admin.saved"));
      open("dataprotection");
    } catch (error) {
      failed(notify, { invalid: "dlp.invalid" })(error);
      setBusy(false);
    }
  };
  return (
    <>
      {crumbs}
      <div className="ac-columns">
        <aside className="ac-side">
          <div className="ac-side-head"><span className="ac-side-mark"><Icon name="shield" size={24} /></span><h2>{rule.id ? t("dlp.edit") : t("dlp.new")}</h2></div>
          <ol className="dlp-steps">
            {steps.map((name, at) => (
              <li key={name}>
                <button aria-current={at === step ? "step" : undefined} disabled={ready.slice(0, at).includes(false)} onClick={() => setStep(at)}><span>{at + 1}</span>{t(name)}</button>
              </li>
            ))}
          </ol>
        </aside>
        <section className="ac-box dlp-editor">
          <header className="ac-settings-head"><h2>{t(steps[step])}</h2></header>
          <div className="dlp-body" ref={body}>
            {step === 0 && (
              <div className="ac-form">
                <label>{t("admin.thingName")}<input autoFocus value={rule.displayName} maxLength={100} onChange={(event) => set({ displayName: event.target.value })} /></label>
                <label>{t("admin.unit.description")}<textarea rows={3} value={rule.description} maxLength={1000} onChange={(event) => set({ description: event.target.value })} /></label>
                <p className="ac-note"><Icon name="info" size={18} />{t("dlp.about")}</p>
              </div>
            )}
            {step === 1 && <ActionStep data={data} rule={rule} set={set} notify={notify} known={known} />}
            {step === 2 && (
              <>
                <h3>{t("dlp.scope")}</h3>
                <ScopeStep data={data} rule={rule} set={set} />
                <h3>{t("dlp.conditions")}</h3>
                <p className="ac-choice-body">{t("dlp.conditionsBody")}</p>
                <ConditionGroup group={rule.conditionTree} change={(conditionTree) => set({ conditionTree })} known={known} />
              </>
            )}
            {step === 3 && <Review data={data} rule={rule} set={set} known={known} />}
          </div>
          <footer className="dlp-foot">
            <button className="text-button" onClick={() => open("dataprotection")}>{t("admin.cancel")}</button>
            <span className="grow" />
            {step > 0 && <button className="text-button" onClick={() => setStep(step - 1)}>{t("dlp.back")}</button>}
            {step < 3 && <button className="text-button primary" disabled={!ready[step]} onClick={() => setStep(step + 1)}>{t("dlp.next")}</button>}
            {step === 3 && <button className="text-button primary" disabled={busy || ready.includes(false)} onClick={() => void save()}>{t(rule.id ? "admin.save" : "admin.unit.make")}</button>}
          </footer>
        </section>
      </div>
    </>
  );
}

type Part = { data: AdminData; rule: Rule; set: (part: Partial<Rule>) => void };

/** What the rule does once it finds something, how grave that is and who hears of it. */
function ActionStep({ data, rule, set, notify, known }: Part & Pick<ScreenProps, "notify"> & { known: Known }) {
  const [people, setPeople] = useState<Record<string, AdminUser>>({});
  useEffect(() => {
    for (const id of rule.alerts.userIds) if (!people[id]) adminApi.user(id).then((person) => setPeople((now) => ({ ...now, [id]: person })), () => undefined);
  }, [rule.alerts.userIds.join(" ")]);
  const { action, alerts } = rule;
  const sharing = action.sharing;
  const setSharing = (next?: Sharing) => set({ action: { ...action, sharing: next } });
  const tell = (part: Partial<Rule["alerts"]>) => set({ alerts: { ...alerts, ...part } });
  return (
    <div className="ac-setting-fields dlp-action">
      <fieldset className="ac-field">
        <legend>{t("dlp.actionFor")}</legend>
        {offered.map((type) => (
          <label key={type} className="ac-choice">
            <input type="radio" name="action" checked={action.type === type} onChange={() => set({ action: type === "restrictCopyPrintDownload" ? { type, scope: "VIEWERS_AND_COMMENTERS" } : { type } })} />
            <span>{t(actions[type])}<span className="ac-choice-body">{t(`dlp.action.${type}Body` as MessageKey)}</span></span>
          </label>
        ))}
      </fieldset>
      {action.type === "restrictCopyPrintDownload" && (
        <fieldset className="ac-field">
          <legend>{t("dlp.noCopyWho")}</legend>
          {(["VIEWERS_AND_COMMENTERS", "ALL_COLLABORATORS"] as const).map((scope) => (
            <label key={scope} className="ac-choice"><input type="radio" name="scope" checked={action.scope === scope} onChange={() => set({ action: { type: action.type, scope } })} />{t(scope === "ALL_COLLABORATORS" ? "dlp.noCopyAll" : "dlp.noCopyViewers")}</label>
          ))}
        </fieldset>
      )}
      {action.type === "blockAccess" && (
        <fieldset className="ac-field">
          <legend>{t("dlp.sharing")}</legend>
          <label className="ac-choice"><input type="radio" name="sharing" checked={!sharing} onChange={() => setSharing()} />{t("dlp.sharingOutside")}</label>
          {(["ALLOW", "DENY"] as const).map((mode) => (
            <label key={mode} className="ac-choice">
              <input type="radio" name="sharing" checked={sharing?.mode === mode} onChange={() => setSharing({ orgUnitIds: [], groupIds: [], domains: [], ...sharing, mode })} />{t(mode === "ALLOW" ? "dlp.sharingAllow" : "dlp.sharingDeny")}
            </label>
          ))}
          {sharing && (
            <div className="ac-choice-under">
              <Places data={data} label={t("dlp.sharingWhom")} units={sharing.orgUnitIds} groups={sharing.groupIds} change={(orgUnitIds, groupIds) => setSharing({ ...sharing, orgUnitIds, groupIds })} />
              <label className="dlp-domains">{t("dlp.domains")}
                <textarea rows={2} defaultValue={sharing.domains.join("\n")} placeholder="partner.example" onChange={(event) => setSharing({ ...sharing, domains: typedValues(event.target.value, "spaces") })} />
              </label>
            </div>
          )}
        </fieldset>
      )}
      {action.type === "applyLabels" && <LabelsPart rule={rule} set={set} known={known} />}
      <fieldset className="ac-field">
        <legend>{t("dlp.alerting")}</legend>
        <div className="dlp-severity" role="radiogroup" aria-label={t("dlp.severityName")}>
          <span className="muted">{t("dlp.severityName")}</span>
          {(Object.keys(severities) as Severity[]).map((severity) => (
            <label key={severity} className="ac-choice"><input type="radio" name="severity" checked={rule.severity === severity} onChange={() => set({ severity })} />{t(severities[severity])}</label>
          ))}
        </div>
        <label className="ac-choice">
          <input type="checkbox" checked={alerts.alertCenter} onChange={({ target: { checked } }) => tell({ alertCenter: checked, everyAdministrator: checked, userIds: [] })} />
          <span>{t("dlp.alertCenter")}<span className="ac-choice-body">{t("dlp.alertCenterBody")}</span></span>
        </label>
        {alerts.alertCenter && (
          <div className="ac-choice-under">
            <label className="ac-choice"><input type="checkbox" checked={alerts.everyAdministrator} onChange={(event) => tell({ everyAdministrator: event.target.checked })} />{t("dlp.everyAdministrator")}</label>
            <PersonField value={null} label={t("dlp.alertMore")} notify={notify} onChange={(person) => {
              if (!person || alerts.userIds.includes(person.id)) return;
              setPeople({ ...people, [person.id]: person });
              tell({ userIds: [...alerts.userIds, person.id] });
            }} />
            <div className="ac-chosen">
              {alerts.userIds.map((id) => (
                <span key={id} className="ac-filter">{people[id] ? called(people[id]) : id}
                  <button className="ac-filter-off" aria-label={t("admin.audiences.takeOff", { name: people[id] ? called(people[id]) : id })}
                    onClick={() => tell({ userIds: alerts.userIds.filter((each) => each !== id) })}><Icon name="close" size={14} /></button>
                </span>
              ))}
            </div>
          </div>
        )}
      </fieldset>
    </div>
  );
}

/** The options a rule puts on what it finds, one of a label's lists each. */
function LabelsPart({ rule, set, known }: Pick<Part, "rule" | "set"> & { known: Known }) {
  const { action } = rule;
  const chosen = action.labels ?? [];
  const lists = known.labels.flatMap((label) => listsOf(label).map((field) => ({ label, field, key: `${label.id}/${field.id}` })));
  const left = lists.filter(({ label, field }) => !chosen.some((each) => each.labelId === label.id && each.fieldId === field.id));
  const keep = (labels: LabelSet[]) => set({ action: { ...action, labels } });
  return (
    <fieldset className="ac-field">
      <legend>{t("dlp.labelsFor")}</legend>
      {!lists.length && <p className="ac-choice-body">{t("dlp.noLabelLists")}</p>}
      {chosen.map((each, at) => {
        const list = lists.find(({ label, field }) => label.id === each.labelId && field.id === each.fieldId);
        const name = list ? `${list.label.properties.title} · ${list.field.properties.displayName}` : t("dlp.labelGone");
        return (
          <div key={`${each.labelId}/${each.fieldId}`} className="dlp-label">
            <span>{name}</span>
            <select value={each.choiceId} aria-label={name} onChange={(event) => keep(chosen.map((one, index) => (index === at ? { ...one, choiceId: event.target.value } : one)))}>
              <option value="" disabled>{t("dlp.choose")}</option>
              {list && optionsOf(list.field).map((choice) => <option key={choice.id} value={choice.id}>{choice.properties.displayName}</option>)}
            </select>
            <button type="button" className="icon-button small" aria-label={t("admin.audiences.takeOff", { name })} onClick={() => keep(chosen.filter((_, index) => index !== at))}><Icon name="close" size={16} /></button>
          </div>
        );
      })}
      {left.length > 0 && (
        <select value="" aria-label={t("dlp.addLabel")} onChange={(event) => {
          const [labelId, fieldId] = event.target.value.split("/");
          keep([...chosen, { labelId, fieldId, choiceId: "" }]);
        }}>
          <option value="" disabled>{t("dlp.addLabel")}</option>
          {left.map(({ label, field, key }) => <option key={key} value={key}>{label.properties.title} · {field.properties.displayName}</option>)}
        </select>
      )}
      <label className="ac-choice"><input type="checkbox" checked={action.allowUserOverride === true} onChange={(event) => set({ action: { ...action, allowUserOverride: event.target.checked } })} />{t("dlp.labelsFree")}</label>
    </fieldset>
  );
}

function ScopeStep({ data, rule, set }: Part) {
  const { scope } = rule;
  const change = (part: Partial<Rule["scope"]>) => set({ scope: { ...scope, ...part } });
  return (
    <div className="ac-setting-fields">
      <label className="ac-choice"><input type="radio" name="scope" checked={scope.everyone} onChange={() => change({ everyone: true, orgUnitIds: [], groupIds: [] })} />{t("dlp.scopeAll", { name: unitName(data, data.root) })}</label>
      <label className="ac-choice"><input type="radio" name="scope" checked={!scope.everyone} onChange={() => change({ everyone: false })} />{t("dlp.scopeSome")}</label>
      <div className="ac-choice-under">
        {!scope.everyone && <Places data={data} label={t("dlp.include")} units={scope.orgUnitIds} groups={scope.groupIds} change={(orgUnitIds, groupIds) => change({ orgUnitIds, groupIds })} />}
        <Places data={data} label={t("dlp.exclude")} units={scope.exceptOrgUnitIds} groups={scope.exceptGroupIds} change={(exceptOrgUnitIds, exceptGroupIds) => change({ exceptOrgUnitIds, exceptGroupIds })} />
      </div>
      <p className="ac-note"><Icon name="info" size={18} />{t("dlp.scopeBody")}</p>
    </div>
  );
}

function Review({ data, rule, set, known }: Part & { known: Known }) {
  const { scope, action, alerts } = rule;
  const except = placesSaid(data, scope.exceptOrgUnitIds, scope.exceptGroupIds);
  const facts: [MessageKey, string][] = [
    ["admin.thingName", rule.displayName], ["admin.unit.description", rule.description], ["dlp.app", t("dlp.appFiles")],
    ["dlp.actionFor", `${actionName(rule)}${action.scope ? ` — ${t(action.scope === "ALL_COLLABORATORS" ? "dlp.noCopyAll" : "dlp.noCopyViewers")}` : ""}`],
    ["dlp.sharing", action.sharing ? labelled(t(action.sharing.mode === "ALLOW" ? "dlp.sharingAllow" : "dlp.sharingDeny"), placesSaid(data, action.sharing.orgUnitIds, action.sharing.groupIds, action.sharing.domains)) : ""],
    ["dlp.labelsFor", listed((action.labels ?? []).map((each) => labelSaid(known.labels, each.labelId, each.fieldId, each.choiceId)))],
    ["dlp.severityName", t(severities[rule.severity])], ["dlp.alertCenter", alerts.alertCenter ? t("admin.on") : t("admin.off")],
    ["dlp.scope", `${scope.everyone ? t("dlp.scopeAll", { name: unitName(data, data.root) }) : placesSaid(data, scope.orgUnitIds, scope.groupIds)}${except && ` · ${t("dlp.except", { who: except })}`}`],
    ["dlp.conditions", rule.conditionTree.of?.length ? conditionSaid(rule.conditionTree, known) : t("dlp.noCondition")],
  ];
  return (
    <>
      <dl className="ac-facts dlp-review">{facts.filter(([, value]) => value).map(([name, value]) => <div key={name}><dt>{t(name)}</dt><dd>{value}</dd></div>)}</dl>
      <fieldset className="ac-field">
        <legend>{t("dlp.state")}</legend>
        {(["ACTIVE", "INACTIVE"] as const).map((state) => (
          <label key={state} className="ac-choice">
            <input type="radio" name="state" checked={rule.state === state} onChange={() => set({ state })} />
            <span>{t(state === "ACTIVE" ? "dlp.active" : "dlp.inactive")}<span className="ac-choice-body">{t(state === "ACTIVE" ? "dlp.activeBody" : "dlp.inactiveBody")}</span></span>
          </label>
        ))}
      </fieldset>
    </>
  );
}
