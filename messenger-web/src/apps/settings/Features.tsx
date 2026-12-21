// What an app does in the messenger, as Slack's pages of it: its home and how
// its bot is shown, its slash commands and the steps it gives workflows —
// each kept in its manifest.
import { useState } from "react";

import * as I from "../../icons";
import type { Manifest } from "../model";
import { Part, Switch, useManifestSave, type PageProps } from "./parts";

type Command = NonNullable<NonNullable<Manifest["features"]>["slash_commands"]>[number];

export function AppHome(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const home = app.manifest.features?.app_home ?? {};
  const bot = app.manifest.features?.bot_user;
  const [name, setName] = useState(bot?.display_name ?? "");
  const setHome = (change: Partial<typeof home>) => void save((manifest) => {
    manifest.features = { ...manifest.features, app_home: { ...manifest.features?.app_home, ...change } };
  });
  return (
    <div className="m-app-parts">
      <Part title={t("appPresence")} help={t("appPresenceHelp")}>
        {bot ? (
          <>
            <label className="m-app-field"><span>{t("appBotName")}</span><input value={name} maxLength={80} onChange={(event) => setName(event.target.value)} /></label>
            <p className="m-dim">{t("appDefaultName", { name: app.bot_default_name ?? "" })}</p>
            <div className="m-app-buttons">
              <button type="button" className="m-green" disabled={going || !name.trim() || name === bot.display_name} onClick={() => void save((manifest) => {
                manifest.features = { ...manifest.features, bot_user: { ...manifest.features?.bot_user, display_name: name.trim() } };
              })}>{t("appSaveChanges")}</button>
            </div>
            <label className="m-org-ready"><input type="checkbox" checked={Boolean(bot.always_online)} disabled={going} onChange={(event) => void save((manifest) => {
              manifest.features = { ...manifest.features, bot_user: { ...manifest.features?.bot_user, always_online: event.target.checked } };
            })} /> {t("appAlwaysOnline")}</label>
          </>
        ) : <p className="m-dim">{t("appNoBot")}</p>}
      </Part>
      <Part title={t("appShowTabs")} help={t("appShowTabsHelp")} />
      <Part title={t("appHomeTab")} help={t("appHomeTabHelp")}
        aside={<Switch label={t("appHomeTab")} on={Boolean(home.home_tab_enabled)} off={going} onChange={(next) => setHome({ home_tab_enabled: next })} />} />
      <Part title={t("appMessagesTab")} help={t("appMessagesTabHelp")}
        aside={<Switch label={t("appMessagesTab")} on={Boolean(home.messages_tab_enabled)} off={going} onChange={(next) => setHome({ messages_tab_enabled: next })} />}>
        {home.messages_tab_enabled && (
          <label className="m-org-ready"><input type="checkbox" checked={!home.messages_tab_read_only_enabled} disabled={going}
            onChange={(event) => setHome({ messages_tab_read_only_enabled: !event.target.checked })} /> {t("appMessagesTabWrite")}</label>
        )}
      </Part>
      <Part title={t("appAboutTab")} help={t("appAboutTabHelp")} />
    </div>
  );
}

export function Commands(props: PageProps) {
  const { t, app } = props;
  const { save, going } = useManifestSave(props);
  const commands = app.manifest.features?.slash_commands ?? [];
  const [making, setMaking] = useState(false);
  const [draft, setDraft] = useState<Command>({ command: "/", description: "", usage_hint: "", url: "" });
  const setCommands = (change: (now: Command[]) => Command[]) => save((manifest) => {
    manifest.features = { ...manifest.features, slash_commands: change(manifest.features?.slash_commands ?? []) };
  });
  return (
    <div className="m-app-parts">
      <Part title={t("appCommands")} help={t("appCommandsHelp")}
        aside={<button type="button" className="m-plain" onClick={() => setMaking(true)}>{t("appCommandNew")}</button>}>
        {commands.length > 0 ? (
          <table className="m-app-table">
            <thead><tr><th>{t("appCommandName")}</th><th>{t("appCommandAbout")}</th><th /></tr></thead>
            <tbody>
              {commands.map((one) => (
                <tr key={one.command}>
                  <td><code>{one.command}</code>{one.usage_hint && <small className="m-dim"> {one.usage_hint}</small>}</td><td>{one.description}</td>
                  <td><button type="button" className="m-icon-button" aria-label={t("delete")} disabled={going}
                    onClick={() => void setCommands((now) => now.filter((other) => other.command !== one.command))}><I.Trash size={16} /></button></td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : <p className="m-dim">{t("appNoCommands")}</p>}
        {making && (
          <div className="m-app-parts">
            <label className="m-app-field"><span>{t("appCommandName")}</span><input value={draft.command} onChange={(event) => setDraft({ ...draft, command: event.target.value })} /></label>
            {!app.manifest.settings?.socket_mode_enabled && (
              <label className="m-app-field">
                <span>{t("appRequestUrl")}</span>
                <input type="url" value={draft.url ?? ""} placeholder="https://" onChange={(event) => setDraft({ ...draft, url: event.target.value })} />
              </label>
            )}
            <label className="m-app-field"><span>{t("appCommandAbout")}</span><input value={draft.description} onChange={(event) => setDraft({ ...draft, description: event.target.value })} /></label>
            <label className="m-app-field"><span>{t("appCommandHint")}</span><input value={draft.usage_hint ?? ""} onChange={(event) => setDraft({ ...draft, usage_hint: event.target.value })} /></label>
            <div className="m-app-buttons">
              <button type="button" className="m-plain" onClick={() => setMaking(false)}>{t("cancel")}</button>
              <button type="button" className="m-green" disabled={going || draft.command.trim().length < 2 || !draft.description.trim()} onClick={() => void setCommands((now) => [...now,
                { command: draft.command.trim(), description: draft.description.trim(), ...(draft.usage_hint ? { usage_hint: draft.usage_hint } : {}), ...(draft.url ? { url: draft.url } : {}) }])
                .then((went) => went && (setMaking(false), setDraft({ command: "/", description: "", usage_hint: "", url: "" })))}>{t("appSaveChanges")}</button>
            </div>
          </div>
        )}
      </Part>
    </div>
  );
}

export function Steps(props: PageProps) {
  const { t, app } = props;
  const steps = Object.entries(app.manifest.functions ?? {});
  return (
    <div className="m-app-parts">
      <Part title={t("appSteps")} help={t("appStepsHelp")}>
        {steps.length > 0 ? (
          <table className="m-app-table">
            <thead><tr><th>{t("appCallbackId")}</th><th>{t("appShortcutName")}</th></tr></thead>
            <tbody>{steps.map(([id, one]) => <tr key={id}><td><code>{id}</code></td><td>{one.title ?? id}</td></tr>)}</tbody>
          </table>
        ) : <p className="m-dim">{t("appNoSteps")}</p>}
      </Part>
    </div>
  );
}
