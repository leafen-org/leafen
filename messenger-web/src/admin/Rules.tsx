// The settings and permissions: the tabs `설정` (SettingsTab), `권한` — who may
// do what, how long one's message may be changed, whether a file's link may be
// made for anyone — and `첨부 파일`, with the access logs on the right. Each
// line opens on `열기` and keeps a change on `저장`; what would delete
// something asks first.
import { useEffect, useState } from "react";
import { aheadArrow } from "@leafen/shared-web/readingSides";

import { callMethod } from "./adminCalls";
import { Confirm } from "../Confirm";
import { whyWords } from "../FailedLine";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { PermissionsTab, type Permits, type Rules } from "./PermissionsTab";
import { SettingsTab, type Settings, type Team } from "./SettingsTab";

type Tab = "settings" | "permissions" | "attachments";

export default function RulesPage(props: AdminShared) {
  const { t } = props;
  // Opened at the workflows' permissions (…/admin/rules#workflows, the
  // workflows page's ⋮), that tab and its place.
  const [atWorkflows] = useState(() => location.hash === "#workflows");
  const [tab, setTab] = useState<Tab>(atWorkflows ? "permissions" : "settings");
  useEffect(() => {
    if (atWorkflows) document.getElementById("workflows")?.scrollIntoView({ block: "start" });
  }, [atWorkflows]);
  const [rules, setRules] = useState<Rules | null>(null);
  const [settings, setSettings] = useState<(Settings & Permits) | null>(null);
  const [team, setTeam] = useState<Team | null>(null);
  const [why, setWhy] = useState("");
  // A change that deletes something, until it is meant.
  const [asking, setAsking] = useState<{ change: Partial<Rules>; done: (kept: boolean) => void } | null>(null);
  useEffect(() => {
    void callMethod("admin.rules.get", { team_id: props.place }).then((answer) => (answer.ok ? setRules(answer.rules as Rules) : setWhy(answer.error)));
    void callMethod("admin.settings.get", { team_id: props.place }).then((answer) => (answer.ok ? setSettings(answer.settings as Settings & Permits) : setWhy(answer.error)));
    void callMethod("admin.teams.settings.info", { team_id: props.place }).then((answer) => (answer.ok ? setTeam(answer.team as Team) : setWhy(answer.error)));
  }, [props.place]);
  const answered = (answer: { ok: boolean; error?: string }) => {
    setWhy(answer.ok ? "" : answer.error ?? "");
    return answer.ok;
  };
  const save = async (change: Partial<Rules>) => {
    const answer = await callMethod("admin.rules.set", { team_id: props.place, rules: JSON.stringify(change) });
    if (answer.ok) setRules(answer.rules as Rules);
    return answered(answer);
  };
  // What deletes something asks first: a shorter keeping, links for anyone
  // taken away.
  const deleting = (change: Partial<Rules>) => {
    const [name, value] = Object.entries(change)[0] as [keyof Rules, number | boolean];
    if (name === "public_file_sharing") return value === false && rules?.public_file_sharing === true;
    const was = rules?.[name] as number;
    return typeof value === "number" && value > 0 && (was === 0 || value < was);
  };
  const saveAsking = (change: Partial<Rules>) =>
    deleting(change) ? new Promise<boolean>((done) => setAsking({ change, done })) : save(change);
  const saveSettings = async (change: Partial<Settings & Permits>) => {
    const answer = await callMethod("admin.settings.set", { team_id: props.place, settings: JSON.stringify(change) });
    if (answer.ok) setSettings(answer.settings as Settings & Permits);
    return answered(answer);
  };
  const saveDefaults = async (channels: string[]) => {
    const answer = await callMethod("admin.teams.settings.setDefaultChannels", { team_id: props.place, channel_ids: channels.join(",") });
    if (answer.ok) setTeam((now) => now && { ...now, default_channels: channels });
    return answered(answer);
  };
  const tabs: [Tab, Word][] = [["settings", "setTabSettings"], ["permissions", "setTabPermissions"], ["attachments", "setTabAttachments"]];
  const asked = asking?.change;
  // A change of the settings that deletes something, until it is meant.
  const [confirming, setConfirming] = useState<{ help: string; done: (yes: boolean) => void } | null>(null);
  const askFirst = (help: string) => new Promise<boolean>((done) => setConfirming({ help, done }));
  return (
    <>
      <AdminHead title={t("adminRules")} help={t("adminRulesHelp", { workspace: props.workspace })}>
        <button type="button" className="m-plain" onClick={() => props.onPart("export")}>{t("setImportExport")} {aheadArrow()}</button>
      </AdminHead>
      <div className="m-setting-tabs" role="tablist">
        {tabs.map(([id, word]) => (
          <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>
        ))}
        <button type="button" className="m-setting-tab-aside" onClick={() => props.onPart("accessLogs")}>{t("accessTitle")}</button>
      </div>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <div className="m-settings" role="tabpanel">
        {tab === "settings" && (
          <SettingsTab {...props} settings={settings} keeping={rules} team={team} saveSettings={saveSettings} keep={saveAsking} saveDefaults={saveDefaults} askFirst={askFirst} />
        )}
        {tab === "permissions" && (
          <PermissionsTab {...props} rules={rules} permits={settings} save={save} saveAsking={saveAsking} savePermits={saveSettings} />
        )}
        {tab === "attachments" && (
          <section className="m-setting m-setting-text">
            <p>{t("setPreviews")}</p>
            <h3>{t("setBlockedTitle")}</h3>
            <p className="m-dim">{t("setBlockedHelp")}</p>
            {settings && settings.blocked_previews.length === 0 && <p className="m-dim">{t("setBlockedNone")}</p>}
            <ul className="m-setting-blocked">
              {settings?.blocked_previews.map((site) => (
                <li key={site}>
                  <span>{site}</span>
                  <button type="button" className="m-icon-button" aria-label={t("setUnblock", { site })} title={t("setUnblock", { site })}
                    onClick={() => void saveSettings({ blocked_previews: settings.blocked_previews.filter((one) => one !== site) })}>×</button>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
      {asked && (
        <Confirm
          t={t}
          danger
          title={t(asked.public_file_sharing === false ? "rulePublicFilesOffTitle" : asked.keep_messages ? "ruleKeepMessages" : "ruleKeepFiles")}
          help={asked.public_file_sharing === false ? t("rulePublicFilesOffHelp")
            : t(asked.keep_messages ? "ruleKeepMessagesAsk" : "ruleKeepFilesAsk", { count: asked.keep_messages ?? asked.keep_files ?? 0 })}
          yes={t(asked.public_file_sharing === false ? "rulePublicFilesOffYes" : "ruleKeepYes")}
          onClose={() => (asking.done(false), setAsking(null))}
          onYes={() => (setAsking(null), void save(asked).then(asking.done))}
        />
      )}
      {confirming && (
        <Confirm t={t} danger title={t("setRetention")} help={confirming.help} yes={t("ruleKeepYes")}
          onClose={() => (confirming.done(false), setConfirming(null))} onYes={() => (confirming.done(true), setConfirming(null))} />
      )}
    </>
  );
}
