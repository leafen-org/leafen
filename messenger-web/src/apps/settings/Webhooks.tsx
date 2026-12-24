// The Incoming Webhooks page: the addresses that post to channels, turned on,
// added, each shown once as it is made, and taken away.
import { linkOrigin } from "@leafen/shared-web/serverOrigin";

import type { WebhookCreateAnswer } from "../../appsWire.generated";
import { AT, channelChoice, ChannelWordsOf } from "../../channelMark";
import { PeoplePicker } from "../../PeoplePicker";
import { Part, ShownOnce, Switch, useAppCall, useManifestSave, type PageProps } from "./parts";

/** The channels an app's webhooks post in, with who added each and when, and a way to take it away. */
export function WebhookTable(props: PageProps) {
  const { t } = props;
  const { run, going } = useAppCall(props);
  const hooks = props.app.installation?.webhooks ?? [];
  if (hooks.length === 0) return <p className="m-dim">{t("appNoHooks")}</p>;
  const day = new Intl.DateTimeFormat(props.language, { dateStyle: "medium" });
  return (
    <table className="m-app-table">
      <thead><tr><th>{t("appHookAddress")}</th><th>{t("appHookChannel")}</th><th>{t("appHookAddedBy")}</th><th>{t("appHookAddedOn")}</th><th /></tr></thead>
      <tbody>
        {hooks.map((hook) => (
          <tr key={hook.id}>
            <td className="m-dim">{t("appHookHidden")}</td><td><ChannelWordsOf id={hook.channel ?? ""} said={`# ${AT}`} name={hook.channel_name ?? hook.channel ?? ""} /></td>
            <td>{props.people.find((one) => one.id === hook.created_by)?.name ?? ""}</td>
            <td>{day.format(new Date(hook.created * 1000))}</td>
            <td><button type="button" className="m-plain m-small m-danger" disabled={going} onClick={() => void run("apps.webhooks.delete", { webhook_id: hook.id })}>{t("delete")}</button></td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function Hooks(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const { run } = useAppCall(props);
  const bot = app.manifest.oauth_config?.scopes?.bot ?? [];
  const on = bot.includes("incoming-webhook");
  const at = app.installation;
  const made = props.made.webhook_url;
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
              <WebhookTable {...props} />
              <ShownOnce t={t} made={props.made} name="webhook_url" label={t("appHookAddress")} />
              <PeoplePicker t={t} label={t("appHookAdd")} placeholder={t("appHookAdd")} choices={props.channels.map(channelChoice)} picked={[]} onPick={([channel]) => channel && void run("apps.webhooks.create",
                { channel }).then((answer) => answer && props.keep({ webhook_url: linkOrigin() + String((answer as Partial<WebhookCreateAnswer>).webhook?.url ?? "") }, ["webhook_url"]))} />
            </>
          )}
        </Part>
      )}
    </div>
  );
}
