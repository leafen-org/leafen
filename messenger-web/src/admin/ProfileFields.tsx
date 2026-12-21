// 관리 › 프로필, as Slack's profile configuration ("프로필 구성"): the
// profile's sections, each a card with its fields — the ones everyone has
// (photo, name, title, pronouns, the name's recording and how it is said,
// the email address, the start date), the organization's standard ones
// (filled by the API or by the company's directory over SCIM) and those its
// administrators added —, each with its kind, who fills it, its edit window
// and a switch; a section's own switch; "+ 데이터 요소 추가" (in the people
// section "+ 사용자 추가"). What is changed waits for "변경사항 게시",
// which publishes it to everyone at once — what was changed here alone: what
// another administrator published meanwhile stays as they made it. A field
// is deleted with what everyone wrote in it, asked first.
import { useEffect, useState } from "react";

import { act } from "./adminCalls";
import { callMethod } from "./adminCalls";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import type { Word, Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { AddField, EditField, fieldName, kindWord, SECTIONS, sectionID, type Field, type Section } from "./ProfileFieldWindows";

export type { Field } from "../profileLayout";

// The fields everyone's profile has, by section: their word, kind and the
// setting that turns them off ("" for those always on).
const BUILT_IN: Record<string, [Word, Word, string][]> = {
  header: [["profilePhoto", "kindImage", ""], ["profileNameField", "kindText", ""], ["jobTitle", "kindText", ""], ["profilePronouns", "kindText", "pronouns"],
    ["profileNameRecording", "kindAudioClip", "name_recording"], ["namePronunciation", "kindText", "name_pronunciation"]],
  contact: [["emailAddress", "kindText", "email"]],
  about: [["startDate", "fieldDate", "start_date"]],
};

type Layout = { fields: Field[]; hidden: string[]; pronouns: boolean };

type ProfileSet = { profile_hidden?: string[]; allow_display_pronouns?: boolean };

function Switch({ t, on, disabled, label, onChange }: { t: Words; on: boolean; disabled?: boolean; label: string; onChange?: () => void }) {
  return (
    <label className="m-big-switch" title={disabled ? t("profileAlwaysOn") : undefined}>
      <input type="checkbox" role="switch" aria-label={label} checked={on} disabled={disabled} onChange={onChange} />
    </label>
  );
}

/** What was switched here of what profiles show, put on what they show now. */
async function publishShown(kept: Layout, now: Layout): Promise<boolean> {
  const switched = [...new Set([...kept.hidden, ...now.hidden])].filter((one) => kept.hidden.includes(one) !== now.hidden.includes(one));
  const settings: ProfileSet = now.pronouns === kept.pronouns ? {} : { allow_display_pronouns: now.pronouns };
  if (switched.length > 0) {
    const answer = await callMethod("admin.settings.get");
    const hidden = answer.ok ? ((answer.settings as ProfileSet).profile_hidden ?? []) : kept.hidden;
    settings.profile_hidden = [...hidden.filter((one) => !switched.includes(one)), ...switched.filter((one) => now.hidden.includes(one))];
  }
  return Object.keys(settings).length === 0 || Boolean(await act("admin.settings.set", { settings: JSON.stringify(settings) }));
}

export default function ProfileFields({ t, say }: AdminShared) {
  const [kept, setKept] = useState<Layout | null>(null);
  const [now, setNow] = useState<Layout | null>(null);
  const [why, setWhy] = useState("");
  const [adding, setAdding] = useState<Section | null>(null);
  const [editing, setEditing] = useState<number | null>(null);
  const [deleting, setDeleting] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const read = async () => {
    const [profile, settings] = await Promise.all([callMethod("team.profile.get"), callMethod("admin.settings.get")]);
    if (!profile.ok || !settings.ok) return setWhy(String(profile.ok ? settings.error : profile.error));
    const set = settings.settings as ProfileSet;
    const layout = { fields: (profile.profile as { fields: Field[] }).fields, hidden: set.profile_hidden ?? [], pronouns: Boolean(set.allow_display_pronouns) };
    setWhy("");
    setKept(layout);
    setNow(layout);
  };
  useEffect(() => void read(), []);
  const changed = JSON.stringify(kept) !== JSON.stringify(now);
  useLive((event) => {
    // Another administrator's publishing: shown at once where nothing is
    // changed here, and else once this is published, theirs kept.
    if (event.type === "team_profile_change" && !changed && !busy) void read();
  });
  const toggle = (name: string) => now && setNow({ ...now, hidden: now.hidden.includes(name) ? now.hidden.filter((one) => one !== name) : [...now.hidden, name] });
  const putField = (at: number, field: Field | null) =>
    now && setNow({ ...now, fields: field ? now.fields.map((one, index) => (index === at ? field : one)) : now.fields.filter((_, index) => index !== at) });
  const publish = async () => {
    if (!now || !kept) return;
    setBusy(true);
    const fields = await callMethod("team.profile.set", { fields: JSON.stringify(now.fields), seen: JSON.stringify(kept.fields) });
    const settings = fields.ok && (await publishShown(kept, now));
    if (!fields.ok) return (setBusy(false), setWhy(fields.error === "invalid_fields" ? "invalid_arguments" : fields.error));
    if (settings) say(t(fields.changed_by_others === true ? "profilePublishedWithOthers" : "profilePublished"));
    await read();
    setBusy(false);
  };
  return (
    <div className="m-pconf">
      <AdminHead title={t("profileConfigure")}>
        <button type="button" className="m-green" disabled={!changed || busy} onClick={() => void publish()}>{t("profilePublish")}</button>
      </AdminHead>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      {now && SECTIONS.map(([section, word]) => {
        const fixed = section === "header" || section === "contact";
        const on = fixed || !now.hidden.includes(section);
        const fields = now.fields.map((field, at) => [field, at] as const).filter(([field]) => (field.section_id || "XsABOUTME") === sectionID(section));
        return (
          <section key={section} className="m-pconf-card">
            <div className="m-pconf-card-head">
              <h2>{t(word)}</h2>
              <Switch t={t} on={on} disabled={fixed} label={t(word)} onChange={() => toggle(section)} />
            </div>
            {(BUILT_IN[section] ?? []).map(([name, kind, setting]) => {
              const shown = setting === "pronouns" ? now.pronouns : !setting || !now.hidden.includes(setting);
              return (
                <div key={name} className="m-pconf-card-row">
                  <span><strong>{t(name)}</strong><small>{t(kind)}</small></span>
                  <span>{name !== "profilePhoto" && t("sourceUser")}</span>
                  <span />
                  <Switch t={t} on={shown} disabled={!setting} label={t(name)}
                    onChange={() => (setting === "pronouns" ? setNow({ ...now, pronouns: !now.pronouns }) : toggle(setting))} />
                </div>
              );
            })}
            {fields.map(([field, at]) => (
              <div key={field.id || `new-${at}`} className={`m-pconf-card-row${field.standard ? "" : " m-pconf-card-own"}`}>
                <span><strong>{fieldName(t, field)}</strong><small>{t(kindWord(field))}</small></span>
                <span>
                  {t(field.source === "scim" ? "sourceScim" : field.source === "api" ? "sourceApi" : field.type === "options_list" ? "sourceOptions" : "sourceUser")}
                  {field.source === "scim" && <small>{t("scimAttribute", { attribute: field.scim_attribute ?? "" })}</small>}
                  {field.source === "api" && field.id && <small>{t("fieldID", { id: field.id })}</small>}
                </span>
                <button type="button" className="m-link-button" onClick={() => setEditing(at)}>{t("edit")}</button>
                {!field.standard && <button type="button" className="m-link-button m-danger-link" onClick={() => setDeleting(at)}>{t("delete")}</button>}
                <Switch t={t} on={!field.is_hidden} label={fieldName(t, field)} onChange={() => putField(at, { ...field, is_hidden: !field.is_hidden })} />
              </div>
            ))}
            {section !== "header" && section !== "contact" && now.fields.length < 50 && (
              <button type="button" className="m-link-button m-pconf-card-add" onClick={() => setAdding(section)}>
                <I.Plus size={14} /> {t(section === "people" ? "profileAddPerson" : "profileAddElement")}
              </button>
            )}
          </section>
        );
      })}
      {adding && now && (
        <AddField t={t} section={adding} onClose={() => setAdding(null)}
          onAdd={(field) => (setNow({ ...now, fields: [...now.fields, { ...field, section_id: sectionID(adding) }] }), setAdding(null))} />
      )}
      {editing !== null && now?.fields[editing] && (
        <EditField t={t} field={now.fields[editing]} onClose={() => setEditing(null)}
          onSave={(field) => (putField(editing, field), setEditing(null))} />
      )}
      {deleting !== null && now?.fields[deleting] && (
        <Confirm t={t} danger title={t("profileDeleteAsk")} help={t("profileDeleteHelp")} yes={t("profileDelete")} onClose={() => setDeleting(null)}
          onYes={() => (putField(deleting, null), setDeleting(null))} />
      )}
    </div>
  );
}
