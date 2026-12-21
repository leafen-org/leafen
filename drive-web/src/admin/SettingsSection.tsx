// A settings section, as the original's: on the left whom the settings are
// for, on the right the section's settings, each a row of what it says now
// and where that comes from. One row at a time opens as a card to change it,
// saved or cancelled there; a section of one setting stands open. A unit
// takes its settings from the units above it until it overrides them; a
// group's win over its people's units', in the order the groups are put in.
import { useEffect, useState, type ReactNode } from "react";
import { t } from "../i18n";
import { Icon } from "../icons";
import { adminApi, type Effective, type Policy } from "./adminApi";
import { FieldEditors, said, worded } from "./FieldEditor";
import { GroupPriorities } from "./GroupPriorities";
import { called, ConsoleLink, Crumbs, type Step } from "./parts";
import { SideCard, Targets, type Subject, type Target } from "./SideCard";
import { TemplateCategories } from "./TemplateCategories";
import { bareId, effective, failed, policiesOnGroups, policyOn, serviceOn, sourceUnit, unitName, type AdminData, type ScreenProps, type Source, type Reload } from "./useAdmin";
import { TrustNote } from "./trust/TrustRules";
import { complete, type Group, type Section, type Values } from "./schema";

/** The page a section belongs to: what it is of, where it is, and the way there. */
export type Place = { subject: Subject; path: string; steps: Step[] };

type Standing = Source & { values: Values; own?: Policy };

/** What a target goes by for a setting, the policy set on the target itself, and where what it goes by comes from. */
function standing(data: AdminData, target: Target, persons: Effective[] | null, type: string): Standing {
  const root = bareId(data.root);
  if (target.kind === "user") {
    const goes = persons?.find((each) => each.type === `settings/${type}`);
    return {
      values: goes?.value ?? {}, group: goes?.group ? data.groups.find((each) => `groups/${each.id}` === goes.group) : undefined,
      unit: goes?.orgUnit ? data.units.find((each) => `orgUnits/${bareId(each)}` === goes.orgUnit) : undefined,
    };
  }
  if (target.kind === "group") {
    const own = policiesOnGroups(data, type).find((each) => each.group.id === target.group.id)?.policy;
    // A group it isn't set on starts from what the top unit goes by.
    return own ? { values: { ...data.defaults[type], ...own.setting.value }, own, group: target.group } : { values: effective(data, root, type) };
  }
  const unit = target.kind === "unit" ? target.id : root;
  return { values: effective(data, unit, type), own: policyOn(data, unit, type), unit: sourceUnit(data, unit, type) };
}

export function SettingsSection({ section, place, head, data, reload, notify }: ScreenProps & { section: Section; place: Place; head?: ReactNode }) {
  const status = section.groups[0].onlyOn;
  const [target, setTarget] = useState<Target>(status ? { kind: "everyone" } : { kind: "unit", id: bareId(data.root) });
  // What a chosen person goes by, read for them.
  const [persons, setPersons] = useState<Effective[] | null>(null);
  const only = section.groups.length === 1 ? section.groups[0].type : null;
  const [open, setOpen] = useState<string | null>(only);
  // The open setting with its changes, none yet while it is null.
  const [draft, setDraft] = useState<Values | null>(null);
  const person = target.kind === "user" ? target.user.id : "";
  useEffect(() => {
    setPersons(null);
    if (!person) return;
    let live = true;
    adminApi.effective(person).then((each) => live && setPersons(each), (error) => live && failed(notify)(error));
    return () => {
      live = false;
    };
  }, [person, data]);
  /** Changes waiting are saved or cancelled before anything else opens. */
  const free = () => {
    if (draft) notify(t("admin.unsaved.first"));
    return !draft;
  };
  const choose = (to: Target) => {
    if (!free()) return;
    setTarget(to);
    setOpen(only);
  };
  const turn = (type: string | null) => {
    if (!free()) return;
    setOpen(type ?? only);
  };
  const run = async (change: () => Promise<unknown>, word: string) => {
    try {
      await change();
      setDraft(null);
      setOpen(only);
      notify(word);
    } catch (error) {
      failed(notify)(error);
    }
    // A storage limit shows on the drives it holds for, too.
    reload("policies", ...(section.groups.some((group) => /storage/i.test(group.type)) ? (["drives"] as const) : []));
  };
  const unit = data.units.find((each) => target.kind === "unit" && bareId(each) === target.id) ?? data.root;
  const showing = target.kind === "user" ? [t("admin.showing.user"), called(target.user)] : target.kind === "group" ? [t("admin.showing.group"), target.group.name]
    : [t("admin.showing.unit"), target.kind === "everyone" ? t("admin.showing.everyone") : unitName(data, unit)];
  return (
    <>
      {/* A page that is its one section is named once. */}
      <Crumbs steps={[...place.steps, ...(place.subject.name === t(section.title) ? [] : [{ path: place.path, name: place.subject.name }]), { name: t(section.title) }]} />
      <div className="ac-columns">
        <SideCard subject={place.subject}>
          {section.on !== "whole" && (
            <Targets data={data} target={target} choose={choose} types={section.groups.map((group) => group.type)} notify={notify} everyone={Boolean(status)}
              parts={section.on === "units" ? ["units"] : status ? ["groups", "units"] : ["users", "groups", "units"]} />
          )}
        </SideCard>
        <div className="ac-stack">
          {section.on !== "whole" && <p className="ac-box ac-showing">{showing[0]} <strong>{showing[1]}</strong></p>}
          <section className="ac-box ac-settings">
            <ConsoleLink path={place.path} className="ac-settings-head"><h2>{t(section.title)}</h2><Icon name="up" size={20} /></ConsoleLink>
            {head}
            {section.groups.some((group) => group.type === "drive_and_docs.external_sharing") && <TrustNote />}
            {(target.kind !== "user" || persons) && section.groups.map((group) => {
              const stands = standing(data, target, persons, group.type);
              const props = { group, data, target, stands, values: draft && open === group.type ? draft : stands.values, changed: Boolean(draft), setDraft, run, reload, notify, choose };
              return open === group.type && target.kind !== "user" ? <SettingCard key={group.type} {...props} close={only ? undefined : () => (setDraft(null), setOpen(null))} />
                : <SettingRow key={group.type} {...props} open={target.kind === "user" ? undefined : () => turn(group.type)} />;
            })}
            {section.also === "categories" && (
              <div className="ac-setting">
                <div className="ac-setting-name"><h3>{t("admin.templates.categories")}</h3>{t("admin.applied", { unit: unitName(data, data.root) })}</div>
                <TemplateCategories notify={notify} />
              </div>
            )}
          </section>
        </div>
      </div>
    </>
  );
}

type SettingProps = {
  group: Group; data: AdminData; target: Target; stands: Standing; values: Values; changed: boolean; setDraft: (values: Values | null) => void;
  run: (change: () => Promise<unknown>, word: string) => Promise<void>; reload: Reload; notify: ScreenProps["notify"]; choose: (target: Target) => void;
};

/** A setting's name, and where what the target goes by is set: at the target, at a unit above it, on a group, or nowhere. */
function Named({ group, data, target, stands, choose }: SettingProps) {
  const at = stands.unit ?? data.root;
  const name = unitName(data, at);
  const here = target.kind === "everyone" || (target.kind === "unit" && target.id === bareId(at));
  return (
    <div className="ac-setting-name">
      <h3>{t(group.title)}</h3>
      {stands.group ? t("admin.applied.group", { group: stands.group.name })
        : target.kind === "group" ? t("admin.unset")
          : here ? t("admin.applied", { unit: name })
            : <>{t("admin.inheritedFrom")} <button className="ac-link" onClick={(event) => (event.stopPropagation(), choose({ kind: "unit", id: bareId(at) }))}>{t("admin.quoted", { name })}</button></>}
    </div>
  );
}

function SettingRow({ open, ...props }: SettingProps & { open?: () => void }) {
  const { group, data, target, stands, values } = props;
  const unset = target.kind === "group" && !stands.own;
  return (
    <div className={`ac-setting${open ? " opens" : ""}`} onClick={open}>
      <Named {...props} />
      <div className="ac-setting-said">
        {unset ? <p>{t("admin.unsetBody")}</p> : said(data, group.fields, values).map((each, at) => <p key={at}>{each.name && <span>{each.name}</span>}{each.value}</p>)}
      </div>
      {open && <button className="icon-button small ac-setting-edit" aria-label={t("admin.editSetting", { setting: t(group.title) })} title={t("admin.editSetting", { setting: t(group.title) })}><Icon name="edit" size={18} /></button>}
    </div>
  );
}

function SettingCard({ close, ...props }: SettingProps & { close?: () => void }) {
  const { group, data, target, stands, values, changed, setDraft, run, reload, notify, choose } = props;
  const { own } = stands;
  const top = target.kind === "everyone" || (target.kind === "unit" && target.id === bareId(data.root));
  const set = () => target.kind === "group" ? adminApi.setGroupPolicy(target.group.id, group.type, values) : adminApi.setPolicy(target.kind === "unit" ? target.id : bareId(data.root), group.type, values);
  const save = () => run(() => target.kind === "everyone" ? setForEveryone(data, group.type, values) : set(), t("admin.saved"));
  // What a unit or group sets itself, over what it would go by: a button says so until it does.
  const overrides = !top && !own;
  return (
    <div className="ac-setting open">
      <Named {...props} />
      <div className="ac-setting-fields">
        {group.body && <p className="ac-choice-body">{worded(data, group.body)}</p>}
        {target.kind === "everyone" ? <EveryoneField data={data} group={group} values={changed ? values : null} change={setDraft} />
          : target.kind === "group" && group.onlyOn ? (
            <label className="ac-choice">
              <input type="checkbox" checked={Boolean(own) !== changed} onChange={() => setDraft(changed ? null : { serviceState: "ENABLED" })} />
              {t("admin.service.groupOn")}
            </label>
          ) : <FieldEditors fields={group.fields} data={data} values={values} change={(key, value) => setDraft({ ...values, [key]: value })} reload={reload} notify={notify} />}
        {target.kind !== "everyone" && <GroupPriorities data={data} group={group} run={run} choose={choose} />}
        <p className="ac-note">
          <Icon name="info" size={18} />
          <span>
            {overrides && target.kind === "unit" && <>{t("admin.overrideNote", { unit: unitName(data, stands.unit ?? data.root) })}<br /></>}
            {t("admin.applyNote")} <ConsoleLink path="reporting/audit/admin">{t("admin.seeLog")}</ConsoleLink>
          </span>
        </p>
      </div>
      <div className={`ac-setting-foot${changed ? " changed" : ""}`}>
        {own && !top && !(group.onlyOn && target.kind === "group") && (
          <button className="text-button" onClick={() => void run(() => adminApi.inherit(own.name), t(target.kind === "group" ? "admin.unsetDone" : "admin.inherited"))}>
            {t(target.kind === "group" ? "admin.unsetDo" : "admin.inherit")}
          </button>
        )}
        <span className="grow" />
        {changed && <span>{t("admin.unsaved.count", { count: 1 })}</span>}
        <button className="text-button" disabled={!changed && !close} onClick={() => (setDraft(null), close?.())}>{t("admin.cancel")}</button>
        {target.kind === "group" && group.onlyOn ? (
          <button className="text-button" disabled={!changed} onClick={() => void run(() => (own ? adminApi.inherit(own.name) : set()), t("admin.saved"))}>{t("admin.save")}</button>
        ) : (
          <button className="text-button" disabled={(!changed && !overrides) || !complete(group.fields, values)} onClick={() => void save()}>{t(overrides ? "admin.override" : "admin.save")}</button>
        )}
      </div>
    </div>
  );
}

/** A service's status for everyone: the one state all units are in, neither where they differ. */
function EveryoneField({ data, group, values, change }: { data: AdminData; group: Group; values: Values | null; change: (values: Values) => void }) {
  const on = serviceOn(data);
  const state = values?.serviceState ?? (on === "all" ? "ENABLED" : on === "none" ? "DISABLED" : "");
  const apart = data.policies.filter((policy) => policy.setting.type === `settings/${group.type}` && (policy.policyQuery.group || policy.policyQuery.orgUnit !== `orgUnits/${bareId(data.root)}`)).length;
  return (
    <fieldset className="ac-field">
      {([["ENABLED", "admin.service.onForAll"], ["DISABLED", "admin.service.offForAll"]] as const).map(([value, label]) => (
        <label key={value} className="ac-choice"><input type="radio" name="everyone" checked={state === value} onChange={() => change({ serviceState: value })} />{t(label)}</label>
      ))}
      {values && apart > 0 && <p className="ac-choice-body">{t("admin.service.clears", { count: apart })}</p>}
    </fieldset>
  );
}

/** Sets a service's status on the top unit and takes away every other unit's and group's own, so that it holds for everyone. */
async function setForEveryone(data: AdminData, type: string, values: Values) {
  await adminApi.setPolicy(bareId(data.root), type, values);
  for (const policy of data.policies) {
    if (policy.setting.type === `settings/${type}` && (policy.policyQuery.group || policy.policyQuery.orgUnit !== `orgUnits/${bareId(data.root)}`)) await adminApi.inherit(policy.name);
  }
}
