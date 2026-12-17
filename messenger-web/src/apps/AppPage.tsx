// An app as whoever looks after it sets it up: installing it and its
// tokens, its secrets, where it posts and who looks after it — and its
// manifest, which says all the rest it is and does.
import { useCallback, useEffect, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";

import { copyText } from "@leafen/shared-web/copyText";
import { callMethod } from "../api";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import * as I from "../icons";
import { useLive } from "../liveBus";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import { Avatar } from "../ui";
import type { Words } from "../words";
import { AskForApp } from "./AskForApp";
import type { OwnApp, Problem } from "./model";
import { Problems } from "./NewApp";

type Shared = { t: Words; language: string; people: Choice[]; channels: Choice[]; say: (text: string) => void };

export function AppPage(props: Shared & { id: string; onClose: () => void }) {
  const { t, id } = props;
  const [app, setApp] = useState<OwnApp | null>(null);
  const [why, setWhy] = useState("");
  const [tab, setTab] = useState<"basics" | "manifest">("basics");
  // The tokens and addresses made here, shown this once: kept with the page,
  // whatever is read or drawn again, until it is left.
  const [made, setMade] = useState<Record<string, string>>({});
  const load = useCallback(async () => {
    const answer = await callMethod("apps.info", { app_id: id });
    if (answer.ok) {
      setApp(answer.app as OwnApp);
      setWhy("");
    } else setWhy(answer.error);
  }, [id]);
  useEffect(() => {
    setApp(null);
    setWhy("");
    setMade({});
    void load();
  }, [load]);
  useLive((event) => {
    if (event.type === "apps_changed" || event.type === "hello") void load();
  });
  // A read that failed with nothing read yet says why in the page's place;
  // one that failed after leaves what was read, with why and a way to read
  // again.
  if (why && !app) return <div className="m-page m-wf-page"><p role="alert">{whyWords(t, why)}</p><button type="button" className="m-outline" onClick={() => void load()}>{t("tryAgain")}</button></div>;
  if (!app) return <div className="m-page m-wf-page" aria-busy="true" />;
  return (
    <div className="m-page m-wf-page">
      <div className="m-page-head">
        <button type="button" className="m-icon-button" aria-label={t("kitBack")} onClick={props.onClose}><I.ArrowLeft size={18} /></button>
        <h1>{app.name}</h1>
      </div>
      {app.manifest ? (
        <>
          <div className="m-tabs" role="tablist">
            <button type="button" role="tab" aria-selected={tab === "basics"} onClick={() => setTab("basics")}>{t("appBasics")}</button>
            <button type="button" role="tab" aria-selected={tab === "manifest"} onClick={() => setTab("manifest")}>{t("appManifest")}</button>
          </div>
          {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)} <button type="button" className="m-plain m-small" onClick={() => void load()}>{t("tryAgain")}</button></p>}
          {tab === "manifest" ? <ManifestField {...props} app={app} onSaved={load} /> : <Basics {...props} app={app} reload={load} made={made} setMade={setMade} />}
        </>
      ) : (
        <p>{app.description || t("appSaysNothing")}</p>
      )}
    </div>
  );
}

function Part({ title, help, children }: { title: string; help?: string; children: ReactNode }) {
  return <section className="m-app-part"><h2>{title}</h2>{help && <p className="m-dim">{help}</p>}{children}</section>;
}

/** A secret, hidden until it is asked to be seen, with copying it. */
function Secret({ t, label, value, onRenew }: { t: Words; label: string; value: string; onRenew?: () => void }) {
  const [seen, setSeen] = useState(false);
  const [copied, setCopied] = useState(false);
  return (
    <div className="m-app-secret">
      <span>{label}</span>
      <code>{seen ? value : "•".repeat(24)}</code>
      <button type="button" className="m-icon-button" aria-label={t(seen ? "appHide" : "appShow")} title={t(seen ? "appHide" : "appShow")} aria-pressed={seen} onClick={() => setSeen(!seen)}><I.Eye size={16} /></button>
      <button type="button" className="m-icon-button" aria-label={t("copy")} title={t("copy")} onClick={() => void copyText(value).then(setCopied)}>{copied ? <I.Check size={16} /> : <I.Copy size={16} />}</button>
      {onRenew && <button type="button" className="m-plain m-small" onClick={onRenew}>{t("appRenew")}</button>}
    </div>
  );
}

function Basics(props: Shared & { app: OwnApp; reload: () => Promise<void>; onClose: () => void; made: Record<string, string>; setMade: Dispatch<SetStateAction<Record<string, string>>> }) {
  const { t, app, reload, say, made, setMade } = props;
  const [asking, setAsking] = useState<"renew" | "remove" | "delete" | null>(null);
  const [going, setGoing] = useState(false);
  const at = app.installation;
  const scopes = app.manifest.oauth_config?.scopes ?? {};
  const wants = [...(scopes.bot ?? []), ...(scopes.user ?? [])];
  const run = async (method: string, args: Record<string, string> = {}) => {
    setGoing(true);
    const answer = await callMethod(method, { app_id: app.id, ...args });
    setGoing(false);
    if (!answer.ok) say(whyWords(t, answer.error));
    else void reload();
    return answer.ok ? (answer as Record<string, unknown>) : null;
  };
  const keep = (answer: Record<string, unknown> | null, names: string[]) => {
    if (answer) setMade((now) => ({ ...now, ...Object.fromEntries(names.flatMap((name) => (answer[name] ? [[name, String(answer[name])]] : []))) }));
  };
  const once = (name: string, label: string) => made[name] && <><Secret t={t} label={label} value={made[name]!} /><p className="m-app-once"><I.Info size={14} /> {t("appShownOnce")}</p></>;
  const socket = app.manifest.settings?.socket_mode_enabled;
  return (
    <div className="m-app-parts">
      <Part title={t("appInstallTitle")} help={at ? undefined : t("appInstallHelp")}>
        <ul className="m-app-scopes">{wants.map((scope) => <li key={scope}><code>{scope}</code></li>)}</ul>
        {at?.is_behind && <p className="m-app-once"><I.Info size={14} /> {t("appBehind")}</p>}
        {once("bot_token", t("appBotToken"))}
        {once("user_token", t("appUserToken"))}
        {app.may_not_install === "app_approval_required" && <AskForApp t={t} id={app.id} requested={app.is_requested} onAsked={() => void reload()} />}
        {app.may_not_install && app.may_not_install !== "app_approval_required" && <p role="alert">{whyWords(t, app.may_not_install)}</p>}
        <div className="m-app-buttons">
          <button type="button" className={at && !at.is_behind ? "m-plain" : "m-green"} disabled={going || wants.length === 0 || Boolean(app.may_not_install)}
            onClick={() => void run("apps.install").then((answer) => keep(answer, ["bot_token", "user_token"]))}>{t(at ? "appInstallAgain" : "appInstall")}</button>
          {at?.bot_user && <button type="button" className="m-plain" disabled={going} onClick={() => setAsking("renew")}>{t("appRenewBot")}</button>}
          {at && <button type="button" className="m-plain m-danger" disabled={going} onClick={() => setAsking("remove")}>{t("appRemove")}</button>}
        </div>
      </Part>
      <Part title={t("appSecrets")} help={t("appSecretsHelp")}>
        <Secret t={t} label="Client ID" value={app.credentials.client_id} />
        <Secret t={t} label="Client Secret" value={app.credentials.client_secret} onRenew={() => void run("apps.secrets.renew", { kind: "client_secret" })} />
        <Secret t={t} label="Signing Secret" value={app.credentials.signing_secret} onRenew={() => void run("apps.secrets.renew", { kind: "signing_secret" })} />
      </Part>
      <Part title={t("appHears")} help={t(socket ? "appSocketOn" : "appSocketOff")}>
        {socket ? (
          <>
            {once("app_token", t("appAppToken"))}
            <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going} onClick={() => void run("apps.tokens.create").then((answer) => keep(answer, ["app_token"]))}>{t("appMakeToken")}</button></div>
          </>
        ) : (
          app.manifest.settings?.event_subscriptions?.request_url && (
            <div className="m-app-secret">
              <span>{app.manifest.settings.event_subscriptions.request_url}</span>
              {app.is_verified ? <span className="m-app-good"><I.Check size={14} /> {t("appVerified")}</span> : <button type="button" className="m-plain m-small" disabled={going} onClick={() => void run("apps.events.verify")}>{t("appVerify")}</button>}
            </div>
          )
        )}
      </Part>
      {at && scopes.bot?.includes("incoming-webhook") && <Hooks {...props} run={run} hooks={at.webhooks} made={made.webhook ?? ""} onMade={(address) => setMade((now) => ({ ...now, webhook: address }))} />}
      <Part title={t("appLookedAfter")} help={t("appLookedAfterHelp")}>
        <PeoplePicker t={t} label={t("appLookedAfter")} placeholder={t("wfPickPeople")} choices={props.people} picked={app.collaborators} onPick={(users) => users.length > 0 && void run("apps.collaborators.set", { users: users.join(",") })} />
      </Part>
      <Part title={t("appDelete")} help={t("appDeleteHelp")}>
        <div className="m-app-buttons"><button type="button" className="m-plain m-danger" disabled={going} onClick={() => setAsking("delete")}>{t("appDelete")}</button></div>
      </Part>
      {asking && (
        <Confirm
          t={t}
          danger
          title={t(asking === "renew" ? "appRenewBot" : asking === "remove" ? "appRemove" : "appDelete")}
          help={t(asking === "renew" ? "appRenewAsk" : asking === "remove" ? "appRemoveAsk" : "appDeleteAsk", { name: app.name })}
          yes={t(asking === "renew" ? "appRenew" : asking === "remove" ? "appRemove" : "appDelete")}
          onClose={() => setAsking(null)}
          onYes={() => {
            const what = asking;
            setAsking(null);
            if (what === "renew") void run("apps.secrets.renew", { kind: "bot" }).then((answer) => keep(answer, ["bot_token"]));
            else if (what === "remove") void run("apps.remove").then(() => setMade({}));
            else void callMethod("apps.manifest.delete", { app_id: app.id }).then((answer) => (answer.ok ? props.onClose() : say(whyWords(t, answer.error))));
          }}
        />
      )}
    </div>
  );
}

function Hooks(props: Shared & { app: OwnApp; hooks: { id: string; channel?: string; channel_name?: string }[]; run: (method: string, args?: Record<string, string>) => Promise<Record<string,
  unknown> | null>; made: string; onMade: (address: string) => void }) {
  const { t, run, made } = props;
  return (
    <Part title={t("appHooks")} help={t("appHooksHelp")}>
      {props.hooks.map((hook) => (
        <div key={hook.id} className="m-app-secret">
          <span># {hook.channel_name ?? hook.channel ?? ""}</span>
          <button type="button" className="m-plain m-small m-danger" onClick={() => void run("apps.webhooks.delete", { webhook_id: hook.id })}>{t("delete")}</button>
        </div>
      ))}
      {made && <><Secret t={t} label={t("appHookAddress")} value={made} /><p className="m-app-once"><I.Info size={14} /> {t("appShownOnce")}</p></>}
      <PeoplePicker t={t} label={t("appHookAdd")} placeholder={t("appHookAdd")} choices={props.channels} picked={[]} onPick={([channel]) => channel && void run("apps.webhooks.create",
        { channel }).then((answer) => answer && props.onMade(`${window.location.origin}${String((answer.webhook as { url?: string })?.url ?? "")}`))} />
    </Part>
  );
}

function ManifestField(props: Shared & { app: OwnApp; onSaved: () => Promise<void> }) {
  const { t, app, say } = props;
  const now = JSON.stringify(app.manifest, null, 2);
  const [words, setWords] = useState(now);
  const [problems, setProblems] = useState<Problem[]>([]);
  const [going, setGoing] = useState(false);
  const save = async () => {
    setGoing(true);
    setProblems([]);
    const answer = await callMethod("apps.manifest.update", { app_id: app.id, manifest: words });
    setGoing(false);
    if (answer.ok) {
      say(t(answer.permissions_updated ? "appSavedBehind" : "appSaved"));
      return void props.onSaved();
    }
    const found = ((answer as Record<string, unknown>).errors as Problem[]) ?? [];
    setProblems(found);
    if (found.length === 0) say(whyWords(t, answer.error));
  };
  return (
    <div className="m-app-parts">
      <label className="m-app-field"><span className="m-dim">{t("appManifestEditHelp")}</span><textarea className="m-app-manifest" spellCheck={false} rows={26} value={words} onChange={(event) => setWords(event.target.value)} /></label>
      <Problems problems={problems} />
      <div className="m-app-buttons">
        <button type="button" className="m-plain" disabled={words === now} onClick={() => setWords(now)}>{t("appUndoEdits")}</button>
        <button type="button" className="m-green" disabled={going || words === now} onClick={() => void save()}>{t("save")}</button>
      </div>
    </div>
  );
}

/** An app's picture beside its name, its first letter where it has none. */
export function AppMark({ app, size }: { app: { id: string; name: string; image?: string }; size: number }) {
  return app.image ? <img className="m-avatar" src={app.image} alt="" width={size} height={size} /> : <Avatar name={app.name} size={size} />;
}
