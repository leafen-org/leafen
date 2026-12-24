// An app's Basic Information page: its credentials, its app-level tokens
// (AppTokens.tsx), how it is shown, and deleting it, with how many people have
// let it in — and its collaborators, on a page of their own.
import { useState } from "react";

import { sayWhy } from "../../act";
import { callMethod } from "../../api";
import { Confirm } from "../../Confirm";
import { PeoplePicker } from "../../PeoplePicker";
import { AppMark } from "../AppMark";
import { NameAlike } from "../NameAlike";
import { AppLevelTokens, levelOf } from "./AppTokens";
import { Part, Secret, Shown, useAppCall, useManifestSave, type PageProps } from "./parts";

export function Basics(props: PageProps) {
  const { t, app, language } = props;
  const { run } = useAppCall(props);
  const [deleting, setDeleting] = useState(false);
  const made = new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date((app.created ?? 0) * 1000));
  return (
    <div className="m-app-parts">
      <Part title={t("appCredentials")} help={t("appCredentialsHelp")}>
        <div className="m-app-pair">
          <Shown label={t("appIdLabel")} value={app.id} />
          <Shown label={t("appMadeOn")} value={made} />
        </div>
        <Shown label="Client ID" value={app.credentials.client_id} />
        <Secret t={t} label="Client Secret" value={app.credentials.client_secret} unread={app.credentials.unread?.includes("client_secret")} onRenew={() => void run("apps.secrets.renew", { kind: "client_secret" })} />
        <Secret t={t} label="Signing Secret" value={app.credentials.signing_secret} unread={app.credentials.unread?.includes("signing_secret")} onRenew={() => void run("apps.secrets.renew", { kind: "signing_secret" })} />
      </Part>
      <AppLevelTokens {...props} />
      <Display {...props} />
      <Part title={t("appDelete")} help={t("appDeleteHelp")}>
        <p>{t("appAuthedUsers", { n: levelOf(app).authed_users ?? 0, count: levelOf(app).authed_users ?? 0 })}</p>
        <div className="m-app-buttons"><button type="button" className="m-plain m-danger" onClick={() => setDeleting(true)}>{t("appDelete")}</button></div>
      </Part>
      {deleting && (
        <Confirm t={t} danger title={t("appDeleteTitle")} yes={t("appDelete")} onClose={() => setDeleting(false)}
          onYes={() => {
            setDeleting(false);
            void callMethod("apps.manifest.delete", { app_id: app.id }).then((answer) => (answer.ok ? (props.say(t("appDeleted")), props.onClose()) : sayWhy(answer.error)));
          }}>
          <p>{t("appDeleteAllMembers")}</p>
          <ul className="m-app-points"><li>{t("appDeleteNoOne")}</li><li>{t("appDeleteTokens")}</li></ul>
          <p>{t("appDeleteForGood")}</p>
        </Confirm>
      )}
    </div>
  );
}

/** How the app is shown: its name, its short and long descriptions and its color. */
function Display(props: PageProps) {
  const { t, app } = props;
  const shown = app.manifest.display_information ?? {};
  const [name, setName] = useState(shown.name ?? app.name);
  const [short, setShort] = useState(shown.description ?? "");
  const [color, setColor] = useState(shown.background_color ?? "");
  const [long, setLong] = useState(shown.long_description ?? "");
  const { save, going } = useManifestSave(props);
  const changed = name !== (shown.name ?? app.name) || short !== (shown.description ?? "") || color !== (shown.background_color ?? "") || long !== (shown.long_description ?? "");
  const shade = /^#[0-9a-f]{6}$/i.test(color) ? color : undefined;
  return (
    <Part title={t("appDisplay")} help={t("appDisplayHelp")}>
      <div className="m-app-pair">
        <label className="m-app-field"><span>{t("appDisplayName")}</span><input value={name} maxLength={35} onChange={(event) => setName(event.target.value)} />
          {name !== app.name && <NameAlike t={t} name={name} app={app.id} />}</label>
        <label className="m-app-field"><span>{t("appDisplayShort")}</span><input value={short} maxLength={140} placeholder={t("appDisplayShortHint")} onChange={(event) => setShort(event.target.value)} /></label>
      </div>
      <div className="m-app-display">
        <div className="m-app-field"><span>{t("appIconPreview")}</span><Preview {...props} name={name} shade={shade} /></div>
        <label className="m-app-field"><span>{t("appDisplayColor")}</span>
          <span className="m-app-color"><i style={shade ? { background: shade } : undefined} /><input value={color} placeholder="#" maxLength={7} onChange={(event) => setColor(event.target.value)} /></span></label>
      </div>
      <label className="m-app-field"><span>{t("appDisplayLong")}</span><textarea rows={5} value={long} maxLength={4000} placeholder={t("appDisplayLongHint")} onChange={(event) => setLong(event.target.value)} /></label>
      <div className="m-app-buttons">
        <button type="button" className="m-green" disabled={going || !changed || !name.trim()} onClick={() => void save((manifest) => {
          manifest.display_information = { ...manifest.display_information, name: name.trim(), description: short || undefined, background_color: color || undefined, long_description: long || undefined };
        })}>{t("appSaveChanges")}</button>
      </div>
    </Part>
  );
}

/** How the app shows in messages: its picture, replaced from a file, its name and the APP mark, on its color. */
function Preview(props: PageProps & { name: string; shade?: string }) {
  const { t, app } = props;
  const [going, setGoing] = useState(false);
  const replace = async (file: File | undefined) => {
    if (!file) return;
    const form = new FormData();
    form.append("app_id", app.id);
    form.append("file", file);
    setGoing(true);
    const answer = await callMethod("apps.icon.set", form);
    setGoing(false);
    if (answer.ok) void props.reload();
    else sayWhy(answer.error);
  };
  return (
    <div className="m-app-preview" style={props.shade ? { background: props.shade } : undefined}>
      <label className="m-app-preview-icon" title={t("appIconReplace")} aria-busy={going}>
        <AppMark app={{ id: app.id, name: props.name || app.name, image: app.image }} size={56} />
        <input type="file" accept="image/png,image/jpeg,image/gif" aria-label={t("appIconReplace")} onChange={(event) => void replace(event.target.files?.[0])} />
      </label>
      <strong>{props.name || app.name}</strong>
      <span className="m-app-badge">{t("appBadge")}</span>
    </div>
  );
}

export function Collaborators(props: PageProps) {
  const { t, app } = props;
  const { run } = useAppCall(props);
  return (
    <div className="m-app-parts">
      <Part title={t("appLookedAfter")} help={t("appLookedAfterHelp")}>
        <PeoplePicker t={t} label={t("appLookedAfter")} placeholder={t("wfPickPeople")} choices={props.people} picked={app.collaborators}
          onPick={(users) => users.length > 0 && void run("apps.collaborators.set", { users: users.join(",") })} />
      </Part>
    </div>
  );
}
