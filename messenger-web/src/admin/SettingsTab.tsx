// The Settings tab of the settings and permissions, line by line: the channels
// new members come into, a display name's guidelines, how names, email
// addresses and pronouns show, the default do-not-disturb hours, join and leave
// lines, how long messages and files are kept, and the workspace's icon, name
// and address.
import { useEffect, useMemo, useState } from "react";

import { LANGUAGE_OPTIONS } from "@leafen/shared-web/languages";
import { typedValues } from "@leafen/shared-web/typedValues";

import { callMethod } from "./adminCalls";
import type { ConversationObject } from "../conversationsWire.generated";
import type { Word, Words } from "../words";
import type { AdminShared } from "./AdminPage";
import { HistoryRow, RetentionRow, type Override, type Retention } from "./RetentionRow";
import { Choices, SettingLink, SettingRow, Tick } from "./SettingRow";
import { clockShape } from "../myPrefs";
import { channelsByName } from "../nameOrder";
import { ReadFailed } from "../FailedLine";
import { useEvery } from "./adminCalls";
import { OWN_LANGUAGE_NAMES } from "../ownLanguageNames";
import { DEFAULT_THEME, themeOf } from "../palette";
import { ThemeCards, themeWord } from "../Themes";

export type Settings = {
  display_real_names: boolean;
  display_real_names_in_mentions: boolean;
  display_email_addresses: string;
  slack_connect_profile: "" | "standard";
  allow_display_pronouns: boolean;
  custom_username_policy: string;
  dnd_enabled: boolean;
  dnd_start_hour: string;
  dnd_end_hour: string;
  show_join_leave: boolean;
  workflow_export_enabled: boolean;
  canvas_history_enabled: boolean;
  canvas_printing_enabled: boolean;
  canvas_restricted_sharing: boolean;
  canvas_update_messages_disabled: boolean;
  lists_enabled: boolean;
  list_restricted_sharing: boolean;
  start_channel: string;
  blocked_previews: string[];
  locale: string;
  // The theme of those who chose none of their own, "" none chosen (gray, DEFAULT_THEME).
  theme: string;
  alt_text_reminder: string;
  retention: Retention | null;
  files_keep_deleted: boolean;
  canvas_retention_days: number;
  canvas_keep_deleted: boolean;
  retention_override: Override;
  signup_by_domain: boolean;
  signup_domains: string[];
};

export type Keeping = { keep_messages: number; keep_files: number };
export type Team = { name: string; domain: string; url: string; default_channels: string[] };

// Every half hour of a day, for the do-not-disturb hours.
const HALF_HOURS = Array.from({ length: 48 }, (_, at) => `${String(Math.floor(at / 2)).padStart(2, "0")}:${at % 2 ? "30" : "00"}`);

export function SettingsTab(o: AdminShared & {
  settings: Settings | null;
  keeping: Keeping | null;
  team: Team | null;
  saveSettings: (change: Partial<Settings>) => Promise<boolean>;
  keep: (change: Partial<Keeping>) => Promise<boolean>;
  askFirst: (help: string) => Promise<boolean>;
  saveDefaults: (channels: string[]) => Promise<boolean>;
}) {
  const { t, settings: set, team } = o;
  const clock = new Intl.DateTimeFormat(o.language, clockShape());
  const clockOf = (hour: string) => clock.format(new Date(2000, 0, 1, Number(hour.slice(0, 2)), Number(hour.slice(3))));
  const all = useEvery<Channel>("conversations.list", "channels", { team_id: o.place, types: "public_channel", exclude_archived: "true" });
  const channels = useMemo(() => channelsByName(all.items), [all.items]);
  // Its primary owner alone deletes the workspace.
  const [owned, setOwned] = useState(false);
  useEffect(() => {
    void callMethod("admin.workspace.deletion").then((answer) => setOwned(answer.ok && Boolean(answer.can_delete)));
  }, []);
  const general = channels.find((one) => one.is_general)?.name ?? "…";
  // A line of one box to tick.
  const tick = (name: keyof Settings, title: Word, help: Word, label: Word) => (
    <SettingRow t={t} title={t(title)} help={t(help)} value={set ? Boolean(set[name]) : null} save={(on) => o.saveSettings({ [name]: on })}>
      {(on, put) => <Tick label={t(label)} value={on} set={put} />}
    </SettingRow>
  );
  return (
    <>
      <SettingRow t={t} title={t("setDomains")} help={t("setDomainsHelp")} value={set && { on: set.signup_by_domain, domains: set.signup_domains.join(", ") }}
        save={(given) => o.saveSettings({ signup_by_domain: given.on, signup_domains: typedValues(given.domains) })}>
        {(given, put) => (
          <>
            <Tick label={t("setDomainsTick")} value={given.on} set={(on) => put({ ...given, on })} />
            <textarea aria-label={t("setDomainsTick")} value={given.domains} disabled={!given.on} onChange={(event) => put({ ...given, domains: event.target.value })} />
            <p className="m-dim m-setting-note">{t("setDomainsNote")}</p>
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setLanguage")}
        help={t("setLanguageHelp", { language: LANGUAGE_OPTIONS.find((one) => one.value === set?.locale)?.label ?? set?.locale ?? "" })}
        value={set ? set.locale : null} save={(locale) => o.saveSettings({ locale })}>
        {(locale, put) => (
          <select aria-label={t("setLanguage")} value={locale} onChange={(event) => put(event.target.value)}>
            {OWN_LANGUAGE_NAMES.map((one) => <option key={one.value} value={one.value} lang={one.value}>{one.label}</option>)}
          </select>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setTheme")} help={t("setThemeHelp", { theme: t(themeWord(set?.theme)) })}
        value={set ? themeOf(set.theme) ?? DEFAULT_THEME : null} save={(theme) => o.saveSettings({ theme })}>
        {(theme, put) => <ThemeCards t={t} theme={theme} pick={put} />}
      </SettingRow>
      <SettingRow t={t} title={t("setDefaultChannels")} help={t("setDefaultChannelsHelp", { channel: general })}
        value={team && set ? { chosen: team.default_channels, start: set.start_channel } : null}
        save={async (given) => (await o.saveDefaults(given.chosen)) && o.saveSettings({ start_channel: given.chosen.includes(given.start) ? given.start : "" })}>
        {(given, put) => (
          <>
            {all.why && <ReadFailed t={t} why={all.why} words={t("channelsFailed")} onRetry={all.again} />}
            <DefaultChannels t={t} channels={channels.filter((one) => !one.is_general)} chosen={given.chosen} choose={(chosen) => put({ ...given, chosen })} />
            <label className="m-setting-line">
              <span>{t("setStartChannel")}</span>
              <select aria-label={t("setStartChannel")} value={given.chosen.includes(given.start) ? given.start : ""} onChange={(event) => put({ ...given, start: event.target.value })}>
                <option value="">#{general}</option>
                {given.chosen.map((id) => <option key={id} value={id}>#{channels.find((one) => one.id === id)?.name ?? id}</option>)}
              </select>
            </label>
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setGuidelines")} help={t("setGuidelinesHelp")} value={set ? set.custom_username_policy : null}
        save={(words) => o.saveSettings({ custom_username_policy: words })}>
        {(words, put) => (
          <>
            <Choices name="guidelines" value={words === "" ? "own" : "custom"} set={(which) => put(which === "own" ? "" : words || " ")}
              choices={[["own", t("setGuidelinesOwn"), t("displayNameHelp")], ["custom", t("setGuidelinesCustom")]]} />
            {words !== "" && <textarea aria-label={t("setGuidelinesCustom")} maxLength={500} value={words.trim() === "" ? "" : words} onChange={(event) => put(event.target.value || " ")} />}
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setNames")} help={t("setNamesHelp")} value={set && { authors: set.display_real_names, mentions: set.display_real_names_in_mentions }}
        save={(names) => o.saveSettings({ display_real_names: names.authors, display_real_names_in_mentions: names.mentions })}>
        {(names, put) => (
          <>
            <h4>{t("setNamesAuthor")}</h4>
            <Choices name="authors" value={names.authors} set={(authors) => put({ ...names, authors })} choices={[[true, t("fullName")], [false, t("displayName")]]} />
            <h4>{t("setNamesMention")}</h4>
            <Choices name="mentions" value={names.mentions} set={(mentions) => put({ ...names, mentions })} choices={[[true, t("fullName")], [false, t("displayName")]]} />
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setEmails")} help={t("setEmailsHelp")} value={set ? set.display_email_addresses : null} save={(emails) => o.saveSettings({ display_email_addresses: emails })}>
        {(emails, put) => (
          <>
            <p className="m-setting-warn" role="note">{t("setEmailsApi")}</p>
            <h4>{t("setEmailsWho", { workspace: o.workspace })}</h4>
            <Choices name="emails" value={emails} set={put} choices={[
              ["none", t("setEmailsNone")],
              ["members", t("setEmailsMembers", { workspace: o.workspace })],
              ["everyone", t("setEmailsEveryone", { workspace: o.workspace })],
            ]} />
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setConnectProfile")} help={t("setConnectProfileHelp")} value={set ? set.slack_connect_profile ?? "" : null}
        save={(shown) => o.saveSettings({ slack_connect_profile: shown })}>
        {(shown, put) => (
          <>
            <h4>{t("setConnectProfileWho", { workspace: o.workspace })}</h4>
            <Choices name="connect_profile" value={shown} set={put} choices={[
              ["", t("setConnectProfileBasic"), t("setConnectProfileBasicMore")],
              ["standard", t("setConnectProfileStandard"), t("setConnectProfileStandardMore")],
            ]} />
            <p className="m-dim">{t("setConnectProfileEmails")}</p>
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setPronouns")} help={t("setPronounsHelp")} value={set ? set.allow_display_pronouns : null} save={(on) => o.saveSettings({ allow_display_pronouns: on })}>
        {(on, put) => <Tick label={t("setPronounsTick")} value={on} set={put} />}
      </SettingRow>
      <SettingRow t={t} title={t("setAlt")} help={t("setAltHelp")} value={set ? set.alt_text_reminder : null} save={(reminder) => o.saveSettings({ alt_text_reminder: reminder })}>
        {(reminder, put) => <Choices name="alt" value={reminder} set={put} choices={[["always", t("setAltAlways")], ["user", t("setAltUser")]]} />}
      </SettingRow>
      <SettingRow t={t} title={t("setDnd")} help={t("setDndHelp")} value={set && { on: set.dnd_enabled, start: set.dnd_start_hour, end: set.dnd_end_hour }}
        save={(dnd) => o.saveSettings({ dnd_enabled: dnd.on, dnd_start_hour: dnd.start, dnd_end_hour: dnd.end })}>
        {(dnd, put) => (
          <div className="m-setting-dnd">
            <Tick label={t("setDndTick")} value={dnd.on} set={(on) => put({ ...dnd, on })} />
            <select aria-label={t("setDndStart")} value={dnd.start} disabled={!dnd.on} onChange={(event) => put({ ...dnd, start: event.target.value })}>
              {HALF_HOURS.map((hour) => <option key={hour} value={hour}>{clockOf(hour)}</option>)}
            </select>
            <span>{t("setDndFrom")}</span>
            <select aria-label={t("setDndEnd")} value={dnd.end} disabled={!dnd.on} onChange={(event) => put({ ...dnd, end: event.target.value })}>
              {HALF_HOURS.map((hour) => <option key={hour} value={hour}>{clockOf(hour)}</option>)}
            </select>
          </div>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("setJoinLeave")} help={t("setJoinLeaveHelp")} value={set ? set.show_join_leave : null} save={(on) => o.saveSettings({ show_join_leave: on })}>
        {(on, put) => <Tick label={t("setJoinLeaveTick")} value={on} set={put} note={t("setJoinLeaveNote")} />}
      </SettingRow>
      <SettingRow t={t} title={t("setWorkflowExport")} help={t("setWorkflowExportHelp")} value={set ? set.workflow_export_enabled : null}
        save={(on) => o.saveSettings({ workflow_export_enabled: on })}>
        {(on, put) => <Tick label={t("setWorkflowExportTick")} value={on} set={put} />}
      </SettingRow>
      {tick("canvas_history_enabled", "setCanvas", "setCanvasHelp", "setCanvasTick")}
      {tick("canvas_printing_enabled", "setCanvasPrint", "setCanvasPrintHelp", "setCanvasPrintTick")}
      {tick("canvas_restricted_sharing", "setCanvasShare", "setCanvasShareHelp", "setCanvasShareTick")}
      {tick("canvas_update_messages_disabled", "setCanvasUpdates", "setCanvasUpdatesHelp", "setCanvasUpdatesTick")}
      {/* How long all of it is kept is its owners' to set. */}
      {o.owner && (
        <>
          <RetentionRow t={t} retention={set ? set.retention ?? {} : null} keepMessages={o.keeping ? o.keeping.keep_messages : null}
            override={set?.retention_override ?? "none"} save={(retention, override) => o.saveSettings({ retention, retention_override: override })} askFirst={o.askFirst} />
          <HistoryRow t={t} kind="files" value={o.keeping && set ? { days: o.keeping.keep_files, deleted: set.files_keep_deleted } : null} askFirst={o.askFirst}
            save={async (given) => (await o.keep({ keep_files: given.days })) && o.saveSettings({ files_keep_deleted: given.deleted })} />
          <HistoryRow t={t} kind="canvases" value={set ? { days: set.canvas_retention_days, deleted: set.canvas_keep_deleted } : null} askFirst={o.askFirst}
            save={(given) => o.saveSettings({ canvas_retention_days: given.days, canvas_keep_deleted: given.deleted })} />
        </>
      )}
      <SettingLink title={t("setIcon")} help={t("setIconHelp")} link={t("setIconLink")} onClick={() => o.onPart("about")} />
      <SettingLink title={t("setNameUrl")} help={team ? t("setNameUrlHelp", { name: team.name, url: team.url }) : ""} link={t("setNameUrlLink")} onClick={() => o.onPart("about")} />
      {owned && <SettingLink title={t("wsDelete")} help={t("wsDeleteHelp")} link={t("wsDeleteLink")} onClick={() => o.onPart("deleteWorkspace")} />}
      <SettingRow t={t} title={t("setLists")} help={t("setListsHelp")} value={set ? set.lists_enabled : null} save={(on) => o.saveSettings({ lists_enabled: on })}>
        {(on, put) => <Choices name="lists" value={on} set={put} choices={[[true, t("setListsOn"), t("setListsOnHelp")], [false, t("setListsOff"), t("setListsOffHelp")]]} />}
      </SettingRow>
      {tick("list_restricted_sharing", "setListShare", "setListShareHelp", "setListShareTick")}
    </>
  );
}

// A public channel as conversations.list answers it, its name always there.
type Channel = Pick<ConversationObject, "id" | "is_general"> & { name: string };

// The public channels but the general one, to choose those new members come
// into.
function DefaultChannels({ t, channels, chosen, choose }: { t: Words; channels: Channel[]; chosen: string[]; choose: (ids: string[]) => void }) {
  const word: Word = "setDefaultChannelsAdd";
  return (
    <div className="m-setting-chips">
      {chosen.map((id) => (
        <span key={id} className="m-setting-chip">
          #{channels.find((one) => one.id === id)?.name ?? id}
          <button type="button" className="m-plain" aria-label={t("remove")} onClick={() => choose(chosen.filter((one) => one !== id))}>×</button>
        </span>
      ))}
      <select aria-label={t(word)} value="" onChange={(event) => event.target.value && choose([...chosen, event.target.value])}>
        <option value="">{t(word)}</option>
        {channels.filter((one) => !chosen.includes(one.id)).map((one) => <option key={one.id} value={one.id}>#{one.name}</option>)}
      </select>
    </div>
  );
}
