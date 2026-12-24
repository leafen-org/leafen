// Installing an app and what it hears through, the Install App, Socket Mode and
// Org Level Apps pages: what it asks for allowed first (InstallAsk.tsx) and its
// tokens as it is installed — in the workspace, or over the organization where it
// may be —, a connection of its own in place of
// request addresses, and whether it is installed once over the whole
// organization.
import { useState } from "react";

import { Confirm } from "../../Confirm";
import { whyWords } from "../../FailedLine";
import * as I from "../../icons";
import { AskForApp } from "../AskForApp";
import { askInstall } from "../InstallAsk";
import { Generate, TokenWindow, type Made } from "./AppTokens";
import { Part, ShownOnce, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";
import { WebhookTable } from "./Webhooks";

/** The app's OAuth tokens: installing it, again, renewing its bot's token, and taking it out. */
export function Tokens(props: PageProps) {
  const { t, app } = props;
  const { run, going } = useAppCall(props);
  const [asking, setAsking] = useState<"renew" | "remove" | null>(null);
  const at = app.installation;
  const scopes = app.manifest.oauth_config?.scopes ?? {};
  const wants = [...(scopes.bot ?? []), ...(scopes.user ?? [])];
  return (
    <Part title={t("appOauthTokens")} help={at ? undefined : t("appOauthTokensHelp")}>
      {at?.is_org && <p className="m-dim">{t(at.team_ids?.length ? "orgInstalledTo" : "orgInstalledNowhere", { org: app.org_name ?? "", n: at.team_ids?.length ?? 0 })}</p>}
      {at?.is_behind && <p className="m-app-once"><I.Info size={14} /> {t("appBehind")}</p>}
      <ShownOnce t={t} made={props.made} name="bot_token" label={t("appBotToken")} />
      <ShownOnce t={t} made={props.made} name="user_token" label={t("appUserToken")} />
      <ShownOnce t={t} made={props.made} name="webhook_url" label={t("appHookAddress")} />
      {app.may_not_install === "app_approval_required" && <AskForApp t={t} id={app.id} requested={app.is_requested} onAsked={() => void props.reload()} />}
      {app.may_not_install && app.may_not_install !== "app_approval_required" && <p role="alert">{whyWords(t, app.may_not_install)}</p>}
      {wants.length === 0 && <p className="m-dim">{t("appNoScopes")}</p>}
      <div className="m-app-buttons">
        <button type="button" className={at && !at.is_behind ? "m-plain" : "m-green"} disabled={going || wants.length === 0 || Boolean(app.may_not_install)}
          onClick={() => askInstall(app.id, { org: at?.is_org })}>{t(at ? "appInstallAgain" : "appInstall")}</button>
        {app.can_install_org && !at && <button type="button" className="m-green" disabled={going || wants.length === 0} onClick={() => askInstall(app.id, { org: true })}>{t("orgInstallTo", { org: app.org_name ?? "" })}</button>}
        {at?.bot_user && <button type="button" className="m-plain" disabled={going} onClick={() => setAsking("renew")}>{t("appRenewBot")}</button>}
        {/* One over the whole organization is its administrators' to take out. */}
        {at && !(at.is_org && app.can_install_org === false) && <button type="button" className="m-plain m-danger" disabled={going} onClick={() => setAsking("remove")}>{t(at.is_org ? "orgRemove" : "appRemove")}</button>}
      </div>
      {(asking === "renew" || asking === "remove") && (
        <Confirm t={t} danger title={t(asking === "renew" ? "appRenewBot" : at?.is_org ? "orgRemove" : "appRemove")}
          help={t(asking === "renew" ? "appRenewAsk" : at?.is_org ? "orgRemoveAsk" : "appRemoveAsk", { name: app.name })}
          yes={t(asking === "renew" ? "appRenew" : at?.is_org ? "orgRemove" : "appRemove")} onClose={() => setAsking(null)}
          onYes={() => {
            const what = asking;
            setAsking(null);
            if (what === "renew") void run("apps.secrets.renew", { kind: "bot" }).then((answer) => props.keep(answer, ["bot_token"]));
            else void run("apps.remove");
          }} />
      )}
    </Part>
  );
}

export function Install(props: PageProps) {
  const { t, app } = props;
  return (
    <div className="m-app-parts">
      <Tokens {...props} />
      {app.installation && app.manifest.oauth_config?.scopes?.bot?.includes("incoming-webhook") && <Part title={t("appHooksHere")}><WebhookTable {...props} /></Part>}
    </div>
  );
}

export function SocketMode(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const [making, setMaking] = useState(false);
  const [made, setMade] = useState<Made | null>(null);
  const on = Boolean(app.manifest.settings?.socket_mode_enabled);
  return (
    <div className="m-app-parts">
      <Part title={t("appSocketTitle")} help={t("appSocketHelp")} />
      <Part title={t("appSocketConnect")} help={t("appSocketConnectHelp")} />
      <Part title={t("appSocketEnable")} help={t("appSocketEnableHelp")}
        aside={<Switch label={t("appSocketEnable")} on={on} off={going} onChange={(next) => void save((manifest) => { manifest.settings = { ...manifest.settings, socket_mode_enabled: next }; })} />}>
        {on && !app.app_tokens && !made && (
          <>
            <p className="m-app-once"><I.Info size={14} /> {t("appSocketNoToken")}</p>
            <div className="m-app-buttons"><button type="button" className="m-plain" onClick={() => setMaking(true)}>{t("appMakeToken")}</button></div>
          </>
        )}
        {making && <Generate {...props} first={["connections:write"]} onClose={() => setMaking(false)} onMade={(one) => (setMaking(false), setMade(one))} />}
        {made && <TokenWindow {...props} open={made} onClose={() => setMade(null)} />}
      </Part>
      <Part title={t("appSocketAffected")}>
        <table className="m-app-table">
          <thead><tr><th>{t("appSocketFeature")}</th><th>{t("appSocketFeatureAbout")}</th><th>{t("appSocketFeatureOn")}</th></tr></thead>
          <tbody>
            {([
              ["appInteractivityPage", "appSocketInteractivity", Boolean(app.manifest.settings?.interactivity?.is_enabled)],
              ["appCommands", "appSocketCommands", Boolean(app.manifest.features?.slash_commands?.length)],
              ["appEvents", "appSocketEvents", Boolean(app.manifest.settings?.event_subscriptions)],
            ] as const).map(([name, about, enabled]) => (
              <tr key={name}><td>{t(name)}</td><td>{t(about)}</td><td>{t(enabled ? "appYes" : "appNo")}</td></tr>
            ))}
          </tbody>
        </table>
      </Part>
    </div>
  );
}

export function OrgLevel(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const on = Boolean(app.manifest.settings?.org_deploy_enabled);
  return (
    <div className="m-app-parts">
      <Part title={t("appOrgReady")}
        aside={<Switch label={t("appOrgReady")} on={on} off={going} onChange={(next) => void save((manifest) => { manifest.settings = { ...manifest.settings, org_deploy_enabled: next }; })} />}>
        {on && <p><strong>{t("appOrgReadyOn")}</strong></p>}
        <p>{t("appOrgReadyOnce")}</p>
        <p>{t("appOrgReadyAfter")}</p>
      </Part>
    </div>
  );
}
