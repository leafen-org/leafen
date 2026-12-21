// What an app is let do and told of, as Slack's OAuth & Permissions, Event
// Subscriptions and Incoming Webhooks pages: its tokens, the addresses it
// sends people back to and its scopes (PKCE and revoking every token in
// OauthMore.tsx); the events it hears, where, and whether what it missed is
// tried again for a day; the addresses that post to channels.
import { useState } from "react";

import * as I from "../../icons";
import { PeoplePicker } from "../../PeoplePicker";
import type { Manifest } from "../model";
import { Tokens } from "./Install";
import { DelayedEvents, Pkce, RevokeAll } from "./OauthMore";
import { Part, Secret, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";

/** A list of words kept in the manifest — scopes, events, addresses —, each
 * taken out by its own button, one more added by typing it. */
function Words({ t, label, words, off, onChange, placeholder }: { t: PageProps["t"]; label: string; words: string[]; off: boolean; placeholder?: string; onChange: (words: string[]) => void }) {
  const [typed, setTyped] = useState("");
  const add = () => {
    const word = typed.trim();
    if (word && !words.includes(word)) onChange([...words, word]);
    setTyped("");
  };
  return (
    <div className="m-app-words">
      {words.length > 0 ? (
        <ul className="m-app-word-list">
          {words.map((word) => (
            <li key={word}>
              <code>{word}</code>
              <button type="button" className="m-icon-button" aria-label={t("orgPlaceTakeOut", { workspace: word })} disabled={off}
                onClick={() => onChange(words.filter((one) => one !== word))}><I.Trash size={14} /></button>
            </li>
          ))}
        </ul>
      ) : <p className="m-dim">{t("appListEmpty")}</p>}
      <div className="m-app-row">
        <input aria-label={label} value={typed} placeholder={placeholder} onChange={(event) => setTyped(event.target.value)} onKeyDown={(event) => event.key === "Enter" && (event.preventDefault(), add())} />
        <button type="button" className="m-plain" disabled={off || !typed.trim()} onClick={add}>{label}</button>
      </div>
    </div>
  );
}

export function Permissions(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const oauth = app.manifest.oauth_config ?? {};
  const setOauth = (change: (now: NonNullable<Manifest["oauth_config"]>) => NonNullable<Manifest["oauth_config"]>) => void save((manifest) => {
    manifest.oauth_config = change({ ...manifest.oauth_config });
  });
  const rotating = Boolean(app.manifest.settings?.token_rotation_enabled);
  return (
    <div className="m-app-parts">
      <Part title={t("appRotation")} help={t("appRotationHelp")}>
        {rotating ? <span className="m-app-good"><I.Check size={14} /> {t("appRotationOn")}</span> : (
          <>
            {!oauth.redirect_urls?.length && <p className="m-dim">{t("appRotationNeedsRedirect")}</p>}
            <div className="m-app-buttons"><button type="button" className="m-plain" disabled={going || !oauth.redirect_urls?.length} onClick={() => void save((manifest) => {
              manifest.settings = { ...manifest.settings, token_rotation_enabled: true };
            })}>{t("appOptIn")}</button></div>
          </>
        )}
      </Part>
      <Pkce {...props} />
      <Tokens {...props} />
      <Part title={t("appRedirects")} help={t("appRedirectsHelp")}>
        <Words t={t} label={t("appRedirectAdd")} words={oauth.redirect_urls ?? []} off={going} placeholder="https://"
          onChange={(urls) => setOauth((now) => ({ ...now, redirect_urls: urls.length ? urls : undefined }))} />
      </Part>
      <Part title={t("appScopes")} help={t("appScopesHelp")}>
        <h3>{t("appBotScopes")}</h3>
        <p className="m-dim">{t("appBotScopesHelp")}</p>
        <Words t={t} label={t("appScopeAdd")} words={oauth.scopes?.bot ?? []} off={going}
          onChange={(scopes) => setOauth((now) => ({ ...now, scopes: { ...now.scopes, bot: scopes } }))} />
        <h3>{t("appUserScopes")}</h3>
        <p className="m-dim">{t("appUserScopesHelp")}</p>
        <Words t={t} label={t("appScopeAdd")} words={oauth.scopes?.user ?? []} off={going}
          onChange={(scopes) => setOauth((now) => ({ ...now, scopes: { ...now.scopes, user: scopes } }))} />
      </Part>
      <Connections {...props} />
      <RevokeAll {...props} />
    </div>
  );
}

/** User Connections, as Slack's: people connect their accounts of the app's
 * own service from the messenger — which needs its presses (Interactivity or
 * Socket Mode) and the two events that ask and answer for it. */
function Connections(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const on = Boolean(app.manifest.features?.user_connections?.is_enabled);
  const reachable = Boolean(app.manifest.settings?.interactivity?.is_enabled || app.manifest.settings?.socket_mode_enabled);
  const asked = ["user_connection", "user_connection_status_requested"];
  return (
    <Part title={t("appConnections")} help={t("appConnectionsHelp")}
      aside={<Switch label={t("appConnections")} on={on} off={going || (!on && !reachable)} onChange={(next) => void save((manifest) => {
        manifest.features = { ...manifest.features, user_connections: { ...manifest.features?.user_connections, is_enabled: next } };
        if (next) {
          const heard = manifest.settings?.event_subscriptions ?? {};
          const bot = [...(heard.bot_events ?? []), ...asked.filter((one) => !(heard.bot_events ?? []).includes(one))];
          manifest.settings = { ...manifest.settings, event_subscriptions: { ...heard, bot_events: bot } };
        }
      })} />}>
      {!reachable && !on && <p className="m-app-once"><I.Info size={14} /> {t("appConnectionsNeeds")}</p>}
    </Part>
  );
}

export function Events(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const { run, going: verifying } = useAppCall(props);
  const heard = app.manifest.settings?.event_subscriptions;
  const socket = Boolean(app.manifest.settings?.socket_mode_enabled);
  const [address, setAddress] = useState(heard?.request_url ?? "");
  const setHeard = (change: Partial<NonNullable<typeof heard>> | null) => void save((manifest) => {
    const settings = { ...manifest.settings };
    if (change === null) delete settings.event_subscriptions;
    else settings.event_subscriptions = { ...settings.event_subscriptions, ...change };
    manifest.settings = settings;
  });
  return (
    <div className="m-app-parts">
      <Part title={t("appEvents")} help={t("appEventsHelp")}
        aside={<Switch label={t("appEvents")} on={Boolean(heard)} off={going} onChange={(next) => setHeard(next ? {} : null)} />}>
        {heard && (socket ? <p className="m-dim">{t("appSocketNoUrl")}</p> : (
          <>
            <div className="m-app-row">
              <label className="m-app-field"><span>{t("appRequestUrl")}</span><input type="url" value={address} placeholder="https://" onChange={(event) => setAddress(event.target.value)} /></label>
              <button type="button" className="m-green" disabled={going || address === (heard.request_url ?? "")} onClick={() => setHeard({ request_url: address.trim() || undefined })}>{t("appSaveChanges")}</button>
            </div>
            {heard.request_url && (app.is_verified ? <span className="m-app-good"><I.Check size={14} /> {t("appVerified")}</span>
              : <div className="m-app-buttons"><button type="button" className="m-plain m-small" disabled={verifying} onClick={() => void run("apps.events.verify")}>{t("appVerify")}</button></div>)}
          </>
        ))}
      </Part>
      {heard && (
        <>
          <DelayedEvents {...props} />
          <Part title={t("appBotEvents")} help={t("appBotEventsHelp")}>
            <Words t={t} label={t("appEventAdd")} words={heard.bot_events ?? []} off={going} onChange={(events) => setHeard({ bot_events: events })} />
          </Part>
          <Part title={t("appUserEvents")} help={t("appUserEventsHelp")}>
            <Words t={t} label={t("appEventAdd")} words={heard.user_events ?? []} off={going} onChange={(events) => setHeard({ user_events: events })} />
          </Part>
          <Part title={t("appUnfurlDomains")} help={t("appUnfurlDomainsHelp")}>
            <Words t={t} label={t("appUnfurlAdd")} words={app.manifest.features?.unfurl_domains ?? []} off={going} placeholder="example.com"
              onChange={(domains) => void save((manifest) => {
                manifest.features = { ...manifest.features, unfurl_domains: domains.length ? domains : undefined };
              })} />
          </Part>
        </>
      )}
    </div>
  );
}

export function Hooks(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const { run, going: changing } = useAppCall(props);
  const bot = app.manifest.oauth_config?.scopes?.bot ?? [];
  const on = bot.includes("incoming-webhook");
  const at = app.installation;
  const [made, setMade] = useState("");
  return (
    <div className="m-app-parts">
      <Part title={t("appHooksActivate")} help={t("appHooksActivateHelp")}
        aside={<Switch label={t("appHooksActivate")} on={on} off={going} onChange={(next) => void save((manifest) => {
          const now = manifest.oauth_config?.scopes?.bot ?? [];
          manifest.oauth_config = { ...manifest.oauth_config, scopes: { ...manifest.oauth_config?.scopes, bot: next ? [...now, "incoming-webhook"] : now.filter((scope) => scope !== "incoming-webhook") } };
        })} />} />
      {on && (
        <Part title={t("appHooksHere")} help={t("appHooksHelp")}>
          {!at ? <p className="m-dim">{t("appHooksInstallFirst")}</p> : (
            <>
              <p className="m-dim">{t("appHookSample")}</p>
              <pre className="m-app-sample"><code>{`curl -X POST -H 'Content-type: application/json' --data '{"text":"Hello, World!"}' ${made || t("appHookYours")}`}</code></pre>
              <table className="m-app-table">
                <thead><tr><th>{t("appHookAddress")}</th><th>{t("appHookChannel")}</th><th>{t("appHookAddedBy")}</th><th /></tr></thead>
                <tbody>
                  {at.webhooks.map((hook) => (
                    <tr key={hook.id}>
                      <td className="m-dim">{t("appHookHidden")}</td><td># {hook.channel_name ?? hook.channel ?? ""}</td>
                      <td>{props.people.find((one) => one.id === hook.created_by)?.name ?? ""}</td>
                      <td><button type="button" className="m-plain m-small m-danger" disabled={changing} onClick={() => void run("apps.webhooks.delete", { webhook_id: hook.id })}>{t("delete")}</button></td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {at.webhooks.length === 0 && <p className="m-dim">{t("appNoHooks")}</p>}
              {made && <><Secret t={t} label={t("appHookAddress")} value={made} /><p className="m-app-once"><I.Info size={14} /> {t("appShownOnce")}</p></>}
              <PeoplePicker t={t} label={t("appHookAdd")} placeholder={t("appHookAdd")} choices={props.channels} picked={[]} onPick={([channel]) => channel && void run("apps.webhooks.create",
                { channel }).then((answer) => answer && setMade(`${window.location.origin}${String((answer.webhook as { url?: string })?.url ?? "")}`))} />
            </>
          )}
        </Part>
      )}
    </div>
  );
}
