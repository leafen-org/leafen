// A setting's field, to change it or only to read it: a choice with its own
// fields under each option — dimmed while another is chosen, as the
// original's —, a box, an amount of storage, a unit or a custom directory.
import { useState, type ReactNode } from "react";
import { t, type MessageKey } from "../i18n";
import { adminApi } from "./adminApi";
import { AudienceList, audienceNamed, audiencesOf } from "./AudienceList";
import { CustomDirectoryField } from "./CustomDirectoryField";
import { DefaultLabels, defaultLabelsSaid } from "./labels/DefaultLabels";
import { AppsField, appsSaid } from "./AppsField";
import { DefaultTemplateField } from "./DefaultTemplateField";
import { UnitPicker } from "./parts";
import type { Field, Option, Values } from "./schema";
import { bareId, failed, organizationOf, shownBytes, unitName, type AdminData, type Notify, type Reload } from "./useAdmin";

type EditorProps = { data: AdminData; values: Values; change: (key: string, value: unknown) => void; off?: boolean; reload: Reload; notify: Notify };

/** A field's words, which name the organization where the original's do. */
export const worded = (data: AdminData, key: MessageKey) => t(key, { org: organizationOf(data) });

/** Whether what a field rests on stands as it needs: a field that doesn't is dimmed. */
const rests = (field: Field, values: Values) => !field.needs || values[field.needs.key] === field.needs.value;

export function FieldEditors({ fields, ...props }: EditorProps & { fields: Field[] }) {
  return (
    <>
      {fields.filter((field) => !field.when || field.when(props.values))
        .map((field) => <FieldEditor key={field.key} field={field} {...props} off={props.off || !rests(field, props.values)} />)}
    </>
  );
}

/** A box or a choice with the words beside it, and what belongs to it under them. */
function Choice({ type, name, checked, off, onChange, label, body, children }: {
  type: "radio" | "checkbox"; name?: string; checked: boolean; off?: boolean; onChange: (on: boolean) => void; label: string; body?: string; children?: ReactNode;
}) {
  return (
    <div className="ac-choice-of">
      <label className="ac-choice">
        <input type={type} name={name} checked={checked} disabled={off} onChange={(event) => onChange(event.target.checked)} />
        <span>{label}{body && <span className="ac-choice-body">{body}</span>}</span>
      </label>
      {children && <div className="ac-choice-under">{children}</div>}
    </div>
  );
}

function FieldEditor({ field, ...props }: EditorProps & { field: Field }) {
  const { data, values, change, off } = props;
  const say = (key: MessageKey) => worded(data, key);
  const body = field.body && say(field.body);
  switch (field.kind) {
    case "radio":
      return (
        <fieldset className="ac-field" disabled={off}>
          {field.label && <legend>{say(field.label)}</legend>}
          {body && <p className="ac-choice-body">{body}</p>}
          {field.options.map((option) => {
            const chosen = values[field.key] === option.value;
            return (
              <Choice key={option.value} type="radio" name={field.key} checked={chosen} off={off} label={say(option.label)} body={option.body && say(option.body)}
                onChange={() => change(field.key, option.value)}>
                {(option.fields || option.allowlist) && (
                  <>
                    {option.allowlist && <Allowlist {...props} off={off || !chosen} />}
                    <FieldEditors {...props} fields={option.fields ?? []} off={off || !chosen} />
                  </>
                )}
              </Choice>
            );
          })}
        </fieldset>
      );
    case "check": {
      const on = Boolean(values[field.key]) !== Boolean(field.invert);
      return (
        <Choice type="checkbox" checked={on} off={off} label={say(field.label)} body={body} onChange={(checked) => change(field.key, field.invert ? !checked : checked)}>
          {field.fields && <FieldEditors {...props} fields={field.fields} off={off || !on} />}
        </Choice>
      );
    }
    case "onoff":
      return (
        <fieldset className="ac-field ac-onoff" disabled={off}>
          <legend>{say(field.label)}</legend>
          {body && <p className="ac-choice-body">{body}</p>}
          {([[true, "admin.on"], [false, "admin.off"]] as const).map(([value, label]) => (
            <Choice key={label} type="radio" name={field.key} checked={Boolean(values[field.key]) === value} off={off} label={t(label)} onChange={() => change(field.key, value)} />
          ))}
        </fieldset>
      );
    case "limit":
      return (
        <fieldset className="ac-field" disabled={off}>
          <Choice type="radio" name={`${field.key}-${field.off}`} checked={!values[field.key]} label={t("admin.off")} body={t(field.off)} onChange={() => change(field.key, false)} />
          <Choice type="radio" name={`${field.key}-${field.off}`} checked={Boolean(values[field.key])} label={t("admin.on")} body={t(field.on)} onChange={() => change(field.key, true)}>
            <Amount bytes={Number(values[field.amount] ?? 0)} off={off || !values[field.key]} change={(bytes) => change(field.amount, bytes)} />
          </Choice>
        </fieldset>
      );
    case "unit":
      return (
        <label className="ac-field">
          <span className="ac-choice-body">{t(field.label)}</span>
          <span><UnitPicker data={data} value={String(values[field.key] || bareId(data.root))} label={t(field.label)} off={off} onChange={(id) => change(field.key, id === bareId(data.root) ? "" : id)} /></span>
        </label>
      );
    case "audiences":
      return <AudienceList data={data} value={audiencesOf(values[field.key])} off={off} change={(ids) => change(field.key, ids)} />;
    case "labels":
      return <DefaultLabels value={values[field.key]} off={off} change={(words) => change(field.key, words)} notify={props.notify} />;
    case "template":
      return <DefaultTemplateField data={data} value={String(values[field.key] ?? "")} off={off} change={(id) => change(field.key, id)} reload={props.reload} notify={props.notify} />;
    case "custom":
      return <CustomDirectoryField data={data} value={String(values[field.key] ?? "")} off={off} change={(id) => change(field.key, id)} reload={props.reload} notify={props.notify} />;
    case "apps":
      return <AppsField values={values} off={off} change={change} notify={props.notify} />;
  }
}

const units = { MB: 1024 ** 2, GB: 1024 ** 3, TB: 1024 ** 4 };
type Unit = keyof typeof units;

/** An amount of storage in the unit it reads best in, or the one chosen. */
function Amount({ bytes, off, change }: { bytes: number; off: boolean; change: (bytes: number) => void }) {
  const [unit, setUnit] = useState<Unit>(bytes >= units.TB && bytes % units.TB === 0 ? "TB" : bytes > 0 && bytes < units.GB ? "MB" : "GB");
  return (
    <span className="ac-bytes">
      <label>{t("admin.storage.limit")}
        <input type="number" min={0} step="any" disabled={off} value={bytes ? Math.round((bytes / units[unit]) * 100) / 100 : ""}
          onChange={(event) => change(Math.max(0, Math.round(Number(event.target.value) * units[unit])))} />
      </label>
      <label>{t("admin.storage.unit")}
        <select value={unit} disabled={off} onChange={(event) => {
          const next = event.target.value as Unit;
          change(Math.round((bytes / units[unit]) * units[next]));
          setUnit(next);
        }}>
          {Object.keys(units).map((name) => <option key={name}>{name}</option>)}
        </select>
      </label>
    </span>
  );
}

/** The mail domains sharing is allowed with, one a line; they are the whole organization's and are saved here. */
function Allowlist({ data, off, reload, notify }: EditorProps) {
  const [domains, setDomains] = useState<string | null>(null);
  const save = () => adminApi.setAllowlist((domains ?? "").split(/[\s,]+/u).filter(Boolean)).then(() => (setDomains(null), reload("allowlist")), failed(notify));
  return (
    <div className="ac-allowlist">
      <span>{data.allowlist.length ? t("admin.allowlist.count", { count: data.allowlist.length }) : t("admin.allowlist.none")}</span>
      {domains === null ? (
        <button className="text-button" disabled={off} onClick={() => setDomains(data.allowlist.join("\n"))}>{t("admin.allowlist.edit")}</button>
      ) : (
        <span className="ac-allowlist-edit">
          <textarea value={domains} onChange={(event) => setDomains(event.target.value)} aria-label={worded(data, "admin.sharing.allowlisted")} placeholder="example.com" rows={4} />
          <button className="pill-button" onClick={() => setDomains(null)}>{t("admin.cancel")}</button>
          <button className="pill-button primary" onClick={() => void save()}>{t("admin.save")}</button>
        </span>
      )}
    </div>
  );
}

export type Said = { name?: string; value: string };

/**
 * What a setting's fields say now, as its row reads: each field's words over its value; of a choice's own fields those
 * of the chosen one that aren't boxes — the original's row leaves out the boxes under a choice, and says those under a box.
 */
export function said(data: AdminData, fields: Field[], values: Values): Said[] {
  const say = (key: MessageKey) => worded(data, key);
  const within = (option?: Option) => (option ? said(data, (option.fields ?? []).filter((field) => field.kind !== "check"), values) : []);
  return fields.filter((field) => !field.when || field.when(values)).flatMap((field): Said[] => {
    switch (field.kind) {
      case "radio": {
        const option = field.options.find((each) => each.value === values[field.key]);
        return [{ name: field.label && say(field.label), value: option ? say(option.label) : String(values[field.key] ?? "") }, ...within(option)];
      }
      case "check": {
        const on = Boolean(values[field.key]) !== Boolean(field.invert);
        return [{ name: say(field.label), value: t(on ? "admin.on" : "admin.off") }, ...(on ? said(data, field.fields ?? [], values) : [])];
      }
      case "onoff":
        return [{ name: say(field.label), value: t(values[field.key] ? "admin.on" : "admin.off") }];
      case "limit":
        return [{ value: values[field.key] ? shownBytes(Number(values[field.amount] ?? 0)) : t("admin.off") }];
      case "unit":
        // Under the choice it belongs to, the unit's name alone, as the original's row has it.
        return [{ value: unitName(data, data.units.find((unit) => bareId(unit) === values[field.key]) ?? data.root) }];
      case "audiences":
        return audiencesOf(values[field.key]).map((id, at) => ({
          name: at === 0 ? say("admin.audiences.choose") : undefined, value: at === 0 ? `${audienceNamed(data, id)} ${t("admin.audiences.primary")}` : audienceNamed(data, id),
        }));
      case "labels": {
        const labels = defaultLabelsSaid(values[field.key]);
        return labels.length ? labels : [{ value: t("admin.classification.none") }];
      }
      case "template":
        return [{ name: say(field.label), value: data.defaultTemplates.find((template) => template.id === values[field.key])?.name ?? t("admin.defaultTemplate.none") }];
      case "custom":
        return [{ name: say(field.label), value: data.custom.find((custom) => custom.id === values[field.key])?.name ?? t("admin.custom.missing") }];
      case "apps":
        return appsSaid(values);
    }
  });
}
