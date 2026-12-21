// The windows that edit one's own profile, as Slack's: "내 프로필 편집" —
// the names and title beside the photo, then how the name is said and the
// time zone, picked from Slack's list in the reader's language —, contact
// information and "내 소개" (users.profile.set, the tz preference); the
// photo's "사진 업로드" and, with one, "사진 제거" open the photo's windows. A
// full name left empty is said at its field, as Slack's.
import { useContext, useEffect, useRef, useState } from "react";

import { act } from "./act";
import { callMethod } from "./api";
import { ReadFailed } from "./FailedLine";
import * as I from "./icons";
import { NameRecordingField, saveNameRecording, type NameSound } from "./NameRecording";
import { OwnFieldInputs, shownSection, useOwnFields, type Values } from "./OwnFields";
import { OutsidePhotoField } from "./OutsidePhoto";
import { useNameRules } from "./quick";
import { SelectField } from "./SelectField";
import { Avatar } from "./ui";
import { PeopleContext, type User } from "./usePeople";
import type { Words } from "./words";
import { zoneChoices } from "./zoneList";

const nameOf = (user: User) => user.profile?.display_name || user.profile?.real_name || user.real_name || user.name || user.id;

export function EditProfile(o: {
  t: Words;
  language: string;
  workspace: string;
  what: "profile" | "contact" | "about";
  user: User;
  onClose: () => void;
  onSaved: () => void;
  onPhoto: (outside?: boolean) => void;
  onRemovePhoto: (outside?: boolean) => void;
}) {
  const { t, user } = o;
  const hasPhoto = Boolean(useContext(PeopleContext).photos[user.id]);
  const profile = user.profile ?? {};
  const [real, setReal] = useState(profile.real_name ?? user.real_name ?? "");
  const [display, setDisplay] = useState(profile.display_name ?? "");
  const [title, setTitle] = useState(profile.title ?? "");
  const [said, setSaid] = useState(profile.name_pronunciation ?? "");
  const [sound, setSound] = useState<NameSound | null>(profile.name_recording ?? null);
  const [outside, setOutside] = useState(Boolean(profile.outside_image_512));
  const [pronouns, setPronouns] = useState(profile.pronouns ?? "");
  const rules = useNameRules();
  // The parts the workspace turned off (admin › 프로필).
  const off = rules.profileHidden.split(",");
  const [zone, setZone] = useState(user.tz ?? Intl.DateTimeFormat().resolvedOptions().timeZone);
  const [start, setStart] = useState(profile.start_date ?? "");
  const own = useOwnFields(user.id);
  const [values, setValues] = useState<Values | null>(null);
  const [refusal, setRefusal] = useState("");
  // The full name left empty, said at its field.
  const [unnamed, setUnnamed] = useState(false);
  const [busy, setBusy] = useState(false);
  const first = useRef<HTMLInputElement>(null);
  useEffect(() => void first.current?.focus(), []);
  const save = async () => {
    if (o.what === "profile" && !real.trim()) {
      setUnnamed(true);
      return first.current?.focus();
    }
    setBusy(true);
    const named = { real_name: real, display_name: display, title, name_pronunciation: said, ...(rules.pronouns ? { pronouns } : {}) };
    const fields = o.what === "profile" ? named : o.what === "about" ? { start_date: start, ...(values ? { fields: values } : {}) } : {};
    const answer: { ok: boolean; error?: string } = Object.keys(fields).length ? await callMethod("users.profile.set", { profile: JSON.stringify(fields) }) : { ok: true };
    const zoned = o.what === "profile" && zone !== user.tz ? await callMethod("users.prefs.set", { name: "tz", value: zone }) : { ok: true };
    const recorded = o.what !== "profile" || (await saveNameRecording(sound, !!profile.name_recording));
    // Other organizations are shown the one photo again.
    const one = o.what !== "profile" || outside || !profile.outside_image_512 || (await act("users.deletePhoto", { outside: "true" }));
    // A zone picked other than this device's stops it being set by itself.
    if (zoned.ok && o.what === "profile" && zone !== user.tz) {
      await act("users.prefs.set", { name: "tz_auto", value: zone === Intl.DateTimeFormat().resolvedOptions().timeZone ? "" : "false" });
    }
    setBusy(false);
    if (answer.error === "invalid_name_required") return setUnnamed(true);
    if (!answer.ok || !zoned.ok || !recorded || !one) return setRefusal(t("couldNotSave"));
    o.onSaved();
    o.onClose();
  };
  const field = (label: string, value: string, set: (value: string) => void, more: { help?: string; hint?: string; first?: boolean; wrong?: boolean } = {}) => (
    <label className={`m-profile-field${more.wrong ? " m-wrong" : ""}`}>
      <span className="m-field-label">{label}</span>
      <input ref={more.first ? first : undefined} value={value} placeholder={more.hint ?? label} aria-invalid={more.wrong || undefined} onChange={(event) => set(event.target.value)} />
      {more.wrong && <span className="m-field-wrong" role="alert"><I.Warning size={16} /> {t("fieldCantBeEmpty")}</span>}
      {more.help && <span className="m-field-help">{more.help}</span>}
    </label>
  );
  const heading = t(o.what === "profile" ? "editProfile" : o.what === "contact" ? "editContact" : "editAbout");
  return (
    <div className="m-modal-back" role="presentation" onClick={o.onClose}>
      <div className={`m-modal m-profile-edit${o.what === "profile" ? " m-wide" : ""}`} role="dialog" aria-label={heading} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{heading}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={o.onClose}><I.Close size={18} /></button>
        </div>
        {o.what === "profile" && (
          <div className="m-profile-edit-body">
            <div className="m-profile-edit-top">
              <div className="m-profile-edit-fields">
                {field(t("fullName"), real, (value) => (setReal(value), setUnnamed(false)), { first: true, wrong: unnamed })}
                {field(t("displayName"), display, setDisplay, { help: rules.guidelines || t("displayNameHelp") })}
                {field(t("jobTitle"), title, setTitle, { help: t("jobTitleHelp", { workspace: o.workspace }) })}
                {rules.pronouns && field(t("pronouns"), pronouns, setPronouns)}
              </div>
              <div className="m-profile-edit-photo">
                <span className="m-field-label">{t("profilePhoto")}</span>
                <Avatar name={nameOf(user)} size={192} id={user.id} />
                <button type="button" className="m-outline" onClick={() => o.onPhoto()}>{t("uploadPhoto")}</button>
                {hasPhoto && <button type="button" className="m-link-button m-profile-remove-photo" onClick={() => o.onRemovePhoto()}>{t("removePhoto")}</button>}
              </div>
            </div>
            <OutsidePhotoField t={t} photo={profile.outside_image_512} on={outside} onChange={setOutside} onPhoto={() => o.onPhoto(true)} />
            {!off.includes("name_recording") && <NameRecordingField t={t} value={sound} onChange={setSound} onFailed={setRefusal} />}
            {!off.includes("name_pronunciation") && field(t("namePronunciation"), said, setSaid, { hint: t("namePronunciationHint"), help: t("namePronunciationHelp") })}
            <div className="m-profile-field">
              <label className="m-field-label" htmlFor="m-profile-zone">{t("timeZone")}</label>
              <SelectField id="m-profile-zone" label={t("timeZone")} value={zone} options={zoneChoices(zone, o.language)} onChange={setZone} search />
              <span className="m-field-help">{t("timeZoneHelp")}</span>
            </div>
          </div>
        )}
        {o.what === "contact" && (
          <label className="m-profile-field">
            <span className="m-field-label"><I.Lock size={12} /> {t("emailAddress")}</span>
            <input value={profile.email ?? ""} readOnly disabled />
          </label>
        )}
        {o.what === "about" && !off.includes("start_date") && (
          <label className="m-profile-field">
            <span className="m-field-label">{t("startDate")}</span>
            <input ref={first} type="date" value={start} onChange={(event) => setStart(event.target.value)} />
          </label>
        )}
        {o.what === "about" && own.why && <ReadFailed t={t} why={own.why} words={t("ownFieldsFailed")} onRetry={own.again} />}
        {o.what === "about" && <OwnFieldInputs fields={own.fields.filter((one) => (one.source ?? "user") === "user" && shownSection(one, off))} values={values ?? own.values} onChange={setValues} />}
        {refusal && <p className="m-field-error">{refusal}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={o.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={busy} onClick={() => void save()}>{t("saveChanges")}</button>
        </div>
      </div>
    </div>
  );
}
