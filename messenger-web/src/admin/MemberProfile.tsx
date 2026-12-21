// A member's profile as an administrator edits it from the member table, as
// Slack's "프로필 편집": their full name and display name, and the address
// they sign in with, which stays the account's.
import { useState } from "react";

import { callMethod } from "./adminCalls";
import { Over } from "../Confirm";
import { whyWords } from "../FailedLine";
import type { AdminShared } from "./AdminPage";
import type { Member } from "./Members";

export function MemberProfile(props: AdminShared & { member: Member; onClose: () => void; onSaved: () => void }) {
  const { t, member } = props;
  const [full, setFull] = useState(member.full_name ?? "");
  const [shown, setShown] = useState(member.username ?? "");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const changed = full.trim() !== (member.full_name ?? "") || shown.trim() !== (member.username ?? "");
  const save = async () => {
    setGoing(true);
    setWhy("");
    const answer = await callMethod("users.profile.set", { user: member.id, profile: JSON.stringify({ real_name: full.trim(), display_name: shown.trim() }) });
    setGoing(false);
    if (!answer.ok) return setWhy(whyWords(t, answer.error));
    props.say(t("adminSaved"));
    props.onSaved();
  };
  return (
    <Over onClose={props.onClose}>
      <form className="m-modal m-admin-profile" role="dialog" aria-label={t("adminEditProfile")} onClick={(event) => event.stopPropagation()}
        onSubmit={(event) => (event.preventDefault(), changed && full.trim() && void save())}>
        <div className="m-dialog-head">
          <h2>{t("adminEditProfile")}</h2>
        </div>
        <label className="m-app-field"><span>{t("fullName")}</span><input value={full} maxLength={80} required autoFocus onChange={(event) => setFull(event.target.value)} /></label>
        <label className="m-app-field">
          <span>{t("displayName")} <small>{t("optionalWord")}</small></span>
          <input value={shown} maxLength={80} onChange={(event) => setShown(event.target.value)} />
        </label>
        <label className="m-app-field">
          <span>{t("emailWord")}</span>
          <input value={member.email ?? ""} readOnly aria-describedby="m-admin-profile-email" />
          <small id="m-admin-profile-email" className="m-dim">{t("adminEmailElsewhere")}</small>
        </label>
        {why && <p className="m-kit-wrong" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={props.onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!changed || !full.trim() || going}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
