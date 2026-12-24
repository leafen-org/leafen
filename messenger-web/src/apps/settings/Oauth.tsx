// What an app is let do and told of, the OAuth & Permissions and Event
// Subscriptions pages: its tokens, the addresses it sends people back to and
// its scopes (PKCE and revoking every token in OauthMore.tsx, the addresses its
// tokens may be used from in TokenRanges.tsx); the events it hears, where, and
// whether what it missed is tried again for a day.
import { useEffect, useState } from "react";

import * as I from "../../icons";
import { EVENT_SCOPES, withEventScopes } from "../eventScopes";
import type { Manifest } from "../model";
import { Tokens } from "./Install";
import { DelayedEvents, Pkce, RevokeAll } from "./OauthMore";
import { TokenRanges } from "./TokenRanges";
import { Part, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";

/** A list of words kept in the manifest — scopes, events, addresses —, each
 * taken out by its own button, one more added by typing it; one that must
 * stay (kept) can't be taken out. */
function Words({ t, label, words, off, onChange, placeholder, kept }: {
  t: PageProps["t"]; label: string; words: string[]; off: boolean; placeholder?: string; onChange: (words: string[]) => void; kept?: (word: string) => boolean;
}) {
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
              <button type="button" className="m-icon-button" aria-label={t("orgPlaceTakeOut", { workspace: word })} disabled={off || kept?.(word)}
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
  // A scope an event it hears needs stays.
  const heard = app.manifest.settings?.event_subscriptions;
  const needed = (events: string[] | undefined) => (scope: string) => (events ?? []).some((event) => EVENT_SCOPES[event] === scope);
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
      <Redirects t={t} saved={oauth.redirect_urls ?? []} going={going} onSave={(urls) => setOauth((now) => ({ ...now, redirect_urls: urls.length ? urls : undefined }))} />
      <Part title={t("appScopes")} help={t("appScopesHelp")}>
        <h3>{t("appBotScopes")}</h3>
        <p className="m-dim">{t("appBotScopesHelp")}</p>
        <Words t={t} label={t("appScopeAdd")} words={oauth.scopes?.bot ?? []} off={going} kept={needed(heard?.bot_events)}
          onChange={(scopes) => setOauth((now) => ({ ...now, scopes: { ...now.scopes, bot: scopes } }))} />
        <h3>{t("appUserScopes")}</h3>
        <p className="m-dim">{t("appUserScopesHelp")}</p>
        <Words t={t} label={t("appScopeAdd")} words={oauth.scopes?.user ?? []} off={going} kept={needed(heard?.user_events)}
          onChange={(scopes) => setOauth((now) => ({ ...now, scopes: { ...now.scopes, user: scopes } }))} />
      </Part>
      <Connections {...props} />
      <TokenRanges {...props} />
      <RevokeAll {...props} />
    </div>
  );
}

/** The addresses an app sends people back to, changed here and kept once saved. */
function Redirects({ t, saved, going, onSave }: { t: PageProps["t"]; saved: string[]; going: boolean; onSave: (urls: string[]) => void }) {
  const [urls, setUrls] = useState(saved);
  const was = saved.join("\n"), changed = urls.join("\n") !== was;
  useEffect(() => setUrls(saved), [was]);
  return (
    <Part title={t("appRedirects")} help={t("appRedirectsHelp")}>
      <Words t={t} label={t("appRedirectAdd")} words={urls} off={going} placeholder="https://" onChange={setUrls} />
      <div className="m-app-buttons"><button type="button" className="m-green" disabled={going || !changed} onClick={() => onSave(urls)}>{t("appRedirectsSave")}</button></div>
    </Part>
  );
}

/** User Connections: people connect their accounts of the app's own service from the messenger —
 * which needs its presses (Interactivity or Socket Mode) and the two events that ask and answer for
 * it. */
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
  // An event added brings the scope it needs — its bot's, or a person's.
  const setEvents = (side: "bot" | "user", events: string[]) => void save((manifest) => {
    const scopes = { ...manifest.oauth_config?.scopes };
    scopes[side] = withEventScopes(scopes[side] ?? [], events);
    manifest.oauth_config = { ...manifest.oauth_config, scopes };
    manifest.settings = { ...manifest.settings, event_subscriptions: { ...manifest.settings?.event_subscriptions, [side === "bot" ? "bot_events" : "user_events"]: events } };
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
            <Words t={t} label={t("appEventAdd")} words={heard.bot_events ?? []} off={going} onChange={(events) => setEvents("bot", events)} />
          </Part>
          <Part title={t("appUserEvents")} help={t("appUserEventsHelp")}>
            <Words t={t} label={t("appEventAdd")} words={heard.user_events ?? []} off={going} onChange={(events) => setEvents("user", events)} />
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
