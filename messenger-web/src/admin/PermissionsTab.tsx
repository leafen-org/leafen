// The Permissions tab of Slack's settings and permissions, in the original's
// order: who may call everyone, invitations waiting for an administrator,
// who makes user groups, how long and whether messages may be changed and
// deleted, who adds profile fields, who sees the analytics, automated
// messages, custom emoji, links for anyone, the gateways Slack no longer
// has, who publishes workflows and what they may do, and the apps.

import { sayWhy } from "./adminCalls";
import * as I from "../icons";
import { callMethod } from "./adminCalls";
import { PeoplePicker, type Choice } from "../PeoplePicker";
import type { Word } from "../words";
import type { AdminShared } from "./AdminPage";
import { InvitesRow } from "./InvitesRow";
import { Choices, SettingLink, SettingRow, Tick } from "./SettingRow";
import { useFrontline } from "./useFrontline";
import { isOutsider } from "../outsiders";
import { ReadFailed } from "../FailedLine";
import { useEvery } from "./adminCalls";
import { SelectField } from "../SelectField";
import { ConnectWorkflowsRow, type WorkflowUsage } from "./ConnectWorkflowsRow";

export type Permits = WorkflowUsage & {
  slackbot_responses_enabled: boolean;
  invite_requests_channel: string;
  slack_connect_approval_required: boolean;
  slack_connect_invite_requests: boolean;
  slack_connect_canvases: boolean;
  slack_connect_lists: boolean;
  slack_connect_file_upload: boolean;
  slack_connect_dms: boolean;
  slack_connect_dms_who: "" | "admins" | "admins_and" | "owners";
  slack_connect_dms_chosen?: string[] | null;
  slack_connect_discoverable: boolean;
  slack_connect_auto_accept: boolean;
  slack_connect_enabled: boolean;
  slack_connect_auto_accept_private: boolean;
  slack_connect_mpim_to_private: "" | "on" | "off";
  stats_only_admins: boolean;
  member_analytics: boolean;
  change_team_profile: string;
  workflow_publish: string;
  workflow_publishers: string[];
  workflows_webhook_trigger_enabled: boolean;
  workflows_export_csv_enabled: boolean;
  workflow_messages_edit: string;
  workflow_messages_delete: string;
  subteams_auto_create_admin: boolean;
  subteams_auto_create_owner: boolean;
  guests_create_private_channels: boolean;
};

export type Rules = {
  invites: string;
  emoji: string;
  auto_replies: string;
  apps: string;
  groups: string;
  deletes: string;
  everyone: string;
  edits: number;
  public_file_sharing: boolean;
  keep_messages: number;
  keep_files: number;
};

// Slack's choices for how long a message may be changed.
const EDITS: [number, Word, Record<string, number>?][] = [[-1, "ruleAnyTime"], [0, "ruleNever"], [1, "ruleMinutes", { count: 1 }], [5, "ruleMinutes", { count: 5 }],
  [30, "ruleMinutes", { count: 30 }], [60, "ruleHours", { count: 1 }], [1440, "ruleHours", { count: 24 }], [10080, "ruleDays", { count: 7 }]];

export function PermissionsTab(o: AdminShared & {
  rules: Rules | null;
  permits: Permits | null;
  save: (change: Partial<Rules>) => Promise<boolean>;
  saveAsking: (change: Partial<Rules>) => Promise<boolean>;
  savePermits: (change: Partial<Permits>) => Promise<boolean>;
}) {
  const { t, rules, permits } = o;
  // Who may: every full member, or the administrators.
  const who = (name: keyof Rules, title: Word, help: Word) => (
    <SettingRow key={name} t={t} title={t(title)} help={t(help)} value={rules ? String(rules[name]) : null} save={(value) => o.save({ [name]: value })}>
      {(value, put) => (
        <select aria-label={t(title)} value={value} onChange={(event) => put(event.target.value)}>
          <option value="all">{t("ruleAll")}</option>
          <option value="admins">{t("ruleAdmins")}</option>
        </select>
      )}
    </SettingRow>
  );
  const tick = (name: keyof Permits, title: Word, help: Word, label: Word) => (
    <SettingRow t={t} title={t(title)} help={t(help)} value={permits ? Boolean(permits[name]) : null} save={(on) => o.savePermits({ [name]: on })}>
      {(on, put) => <Tick label={t(label)} value={on} set={put} />}
    </SettingRow>
  );
  const { choices: groups, ...read } = useGroupChoices();
  // The workspace's own, picked for what they may do: none of another organization's.
  const members = o.people.filter((one) => !isOutsider(one.id));
  // The organization's own, for its administrators alone.
  const [frontline, setFrontline, frontlineRead] = useFrontline();
  return (
    <>
      {read.why && <ReadFailed t={t} why={read.why} words={t("groupsFailed")} onRetry={read.again} />}
      {who("everyone", "ruleEveryone", "ruleEveryoneHelp")}
      <PrivateChannelsRow {...o} />
      <InvitesRow t={t} place={o.place} loaded={Boolean(rules && permits)} asked={rules?.invites === "admins"} channel={permits?.invite_requests_channel ?? ""}
        save={async (asked, channel) => (await o.savePermits({ invite_requests_channel: channel })) && o.save({ invites: asked ? "admins" : "all" })} />
      <SettingRow t={t} title={t("permGroups")} help={t("permGroupsHelp")}
        value={rules && permits && { who: rules.groups, admins: permits.subteams_auto_create_admin, owners: permits.subteams_auto_create_owner }}
        save={async (given) => (await o.save({ groups: given.who })) && o.savePermits({ subteams_auto_create_admin: given.admins, subteams_auto_create_owner: given.owners })}>
        {(given, put) => (
          <>
            <label className="m-setting-line">
              <span>{t("ruleGroups")}</span>
              <select aria-label={t("ruleGroups")} value={given.who} onChange={(event) => put({ ...given, who: event.target.value })}>
                <option value="all">{t("ruleAll")}</option>
                <option value="admins">{t("ruleAdmins")}</option>
              </select>
            </label>
            <Tick label={t("permGroupsAdmins")} value={given.admins} set={(admins) => put({ ...given, admins })} />
            <Tick label={t("permGroupsOwners")} value={given.owners} set={(owners) => put({ ...given, owners })} />
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("ruleEdits")} help={t("ruleEditsHelp")} value={rules ? rules.edits : null} save={(edits) => o.save({ edits })}>
        {(edits, put) => (
          <label className="m-setting-line">
            <span>{t("ruleEditsAllow")}</span>
            <select aria-label={t("ruleEdits")} value={edits} onChange={(event) => put(Number(event.target.value))}>
              {!EDITS.some(([minutes]) => minutes === edits) && <option value={edits}>{t("ruleMinutes", { count: edits })}</option>}
              {EDITS.map(([minutes, word, given]) => <option key={minutes} value={minutes}>{minutes > 0 ? t("ruleEditsUpTo", { time: t(word, given) }) : t(word, given)}</option>)}
            </select>
          </label>
        )}
      </SettingRow>
      {who("deletes", "ruleDeletes", "ruleDeletesHelp")}
      <SettingRow t={t} title={t("permProfile")} help={t("permProfileHelp")} value={permits ? permits.change_team_profile : null} save={(value) => o.savePermits({ change_team_profile: value })}>
        {(value, put) => (
          <label className="m-setting-line">
            <span>{t("permProfileWho")}</span>
            <select aria-label={t("permProfileWho")} value={value} onChange={(event) => put(event.target.value)}>
              <option value="admins">{t("permProfileAdmins")}</option>
              <option value="owners">{t("permProfileOwners")}</option>
            </select>
          </label>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("permAnalytics")} help={t("permAnalyticsHelp")} value={permits && { admins: permits.stats_only_admins, members: permits.member_analytics }}
        save={(seen) => o.savePermits({ stats_only_admins: seen.admins, member_analytics: seen.members })}>
        {(seen, put) => (
          <>
            <label className="m-setting-line">
              <span>{t("permAnalyticsWho")}</span>
              <select aria-label={t("permAnalyticsWho")} value={seen.admins ? "admins" : "all"} onChange={(event) => put({ ...seen, admins: event.target.value === "admins" })}>
                <option value="all">{t("permAnalyticsAll")}</option>
                <option value="admins">{t("permAnalyticsAdmins")}</option>
              </select>
            </label>
            <Tick label={t("permAnalyticsMembers")} value={seen.members} set={(members) => put({ ...seen, members })} />
          </>
        )}
      </SettingRow>
      {tick("slackbot_responses_enabled", "permAutomated", "permAutomatedHelp", "permAutomatedTick")}
      {frontlineRead.why && <ReadFailed t={t} why={frontlineRead.why} words={t("frontlineFailed")} onRetry={frontlineRead.again} />}
      {frontline.may && (
        <SettingRow
          t={t}
          title={t("permFrontline")}
          help={t("permFrontlineHelp")}
          value={frontline.on}
          save={async (on) => {
            const answer = await callMethod("admin.frontline.set", { enabled: String(on) });
            if (answer.ok) setFrontline({ ...frontline, on });
            else sayWhy(answer.error);
            return answer.ok;
          }}
        >
          {(on, put) => <Tick label={t("permFrontlineTick")} value={on} set={put} />}
        </SettingRow>
      )}
      {tick("slack_connect_enabled", "permConnectOn", "permConnectOnHelp", "permConnectOnTick")}
      {tick("slack_connect_approval_required", "permConnect", "permConnectHelp", "permConnectTick")}
      {tick("slack_connect_invite_requests", "permConnectRequests", "permConnectRequestsHelp", "permConnectRequestsTick")}
      <SettingRow t={t} title={t("permConnectFindable")} help={t("permConnectFindableHelp")} value={permits ? permits.slack_connect_discoverable : null}
        save={(on) => o.savePermits({ slack_connect_discoverable: on })}>
        {(on, put) => (
          <>
            {([true, false] as const).map((value) => (
              <label key={String(value)} className="m-preferences-choice">
                <input type="radio" name="slack_connect_discoverable" checked={on === value} onChange={() => put(value)} />
                <span>{t(value ? "permConnectFindableEmail" : "permConnectFindableNobody")}</span>
              </label>
            ))}
          </>
        )}
      </SettingRow>
      {tick("slack_connect_canvases", "permConnectCanvases", "permConnectCanvasesHelp", "permConnectCanvasesTick")}
      {tick("slack_connect_lists", "permConnectLists", "permConnectListsHelp", "permConnectListsTick")}
      <SettingRow t={t} title={t("permConnectAuto")} help={t("permConnectAutoHelp")}
        value={permits && { on: permits.slack_connect_auto_accept, private: permits.slack_connect_auto_accept_private }}
        save={(auto) => o.savePermits({ slack_connect_auto_accept: auto.on, slack_connect_auto_accept_private: auto.private })}>
        {(auto, put) => (
          <>
            <Tick label={t("permConnectAutoTick")} value={auto.on} set={(on) => put({ ...auto, on })} />
            <p className="m-dim">{t("permConnectAutoOnly")}</p>
            <h4>{t("permConnectAutoPrivacy")}</h4>
            <p className="m-dim">{t("permConnectAutoPrivacyHelp")}</p>
            <Choices name="connect_auto_private" value={auto.private} set={(value) => put({ ...auto, private: value })} choices={[
              [false, t("permConnectAutoPublic", { workspace: o.workspace })],
              [true, t("permConnectAutoPrivate")],
            ]} />
          </>
        )}
      </SettingRow>
      {tick("slack_connect_file_upload", "permConnectFiles", "permConnectFilesHelp", "permConnectFilesTick")}
      <SettingRow t={t} title={t("permConnectDMs")} help={t("permConnectDMsHelp")}
        value={permits && { on: permits.slack_connect_dms, who: permits.slack_connect_dms_who ?? "", chosen: permits.slack_connect_dms_chosen ?? [] }}
        save={(dms) => o.savePermits({ slack_connect_dms: dms.on, slack_connect_dms_who: dms.who, slack_connect_dms_chosen: dms.who === "admins_and" ? dms.chosen : [] })}>
        {(dms, put) => (
          <>
            <Tick label={t("permConnectDMsTick")} value={dms.on} set={(on) => put({ ...dms, on })} />
            {dms.on && (
              <>
                {/* Slack's word, once fewer than everyone may: those in a shared channel still write to each other. */}
                {dms.who !== "" && <p className="m-setting-note m-setting-info"><I.Info size={16} /> {t("permConnectDMsStill")}</p>}
                <h4>{t("permConnectDMsWho")}</h4>
                <Choices name="connect_dms_who" value={dms.who} set={(who) => put({ ...dms, who })} choices={[
                  ["", t("permConnectDMsAll")], ["admins", t("permConnectDMsAdmins")], ["admins_and", t("permConnectDMsAdminsAnd")],
                ]} />
                {/* The people and groups besides, under the choice that asks for them, as Slack's. */}
                {dms.who === "admins_and" && (
                  <div className="m-setting-select">
                    <PeoplePicker t={t} label={t("permConnectDMsAdminsAnd")} placeholder={t("permConnectDMsPick")} choices={[...groups, ...members]} picked={dms.chosen}
                      onPick={(chosen) => put({ ...dms, chosen })} />
                  </div>
                )}
                <Choices name="connect_dms_who" value={dms.who} set={(who) => put({ ...dms, who })} choices={[["owners", t("permConnectDMsOwners")]]} />
              </>
            )}
          </>
        )}
      </SettingRow>
      <SettingRow t={t} title={t("permConnectGroups")} help={t("permConnectGroupsHelp")} value={permits ? permits.slack_connect_mpim_to_private ?? "" : null}
        save={(value) => o.savePermits({ slack_connect_mpim_to_private: value })}>
        {(value, put) => (
          <>
            <p className="m-setting-note">{t("permConnectGroupsWhen")}</p>
            <div className="m-setting-select">
              <SelectField label={t("permConnectGroupsWhen")} value={value} onChange={(chosen) => put(chosen as "" | "on" | "off")} options={[
                { value: "on", label: t("permConnectGroupsOn") },
                { value: "", label: t("permConnectGroupsUnapproved") },
                { value: "off", label: t("permConnectGroupsOff") },
              ]} />
            </div>
          </>
        )}
      </SettingRow>
      <ConnectWorkflowsRow t={t} permits={permits} save={(usage) => o.savePermits(usage)} />
      {who("auto_replies", "ruleAutoReplies", "ruleAutoRepliesHelp")}
      {who("emoji", "ruleEmoji", "ruleEmojiHelp")}
      <SettingRow t={t} title={t("rulePublicFiles")} help={t("rulePublicFilesHelp")} value={rules ? rules.public_file_sharing : null}
        save={(on) => o.saveAsking({ public_file_sharing: on })}>
        {(on, put) => <Tick label={t("rulePublicFilesTick")} value={on} set={put} />}
      </SettingRow>
      <section className="m-setting" id="workflows">
        <h3>{t("permGateways")}</h3>
        <p className="m-dim">{t("permGatewaysHelp")}</p>
      </section>
      <SettingRow t={t} title={t("permPublish")} help={t("permPublishHelp")} value={permits && { who: permits.workflow_publish, chosen: permits.workflow_publishers }}
        save={(given) => o.savePermits({ workflow_publish: given.who, workflow_publishers: given.who === "chosen" ? given.chosen : [] })}>
        {(given, put) => (
          <>
            <Choices name="publish" value={given.who} set={(value) => put({ ...given, who: value })}
              choices={[["all", t("permPublishAll")], ["admins", t("permPublishAdmins")], ["chosen", t("permPublishChosen")]]} />
            {given.who === "chosen" && (
              <PeoplePicker t={t} label={t("permPublishChosen")} placeholder={t("wfPickPeople")} choices={[...members, ...groups]} picked={given.chosen}
                onPick={(chosen) => put({ ...given, chosen })} />
            )}
          </>
        )}
      </SettingRow>
      {tick("workflows_webhook_trigger_enabled", "permWebhooks", "permWebhooksHelp", "permWebhooksTick")}
      {tick("workflows_export_csv_enabled", "permAnswers", "permAnswersHelp", "permAnswersTick")}
      <SettingRow t={t} title={t("permWfMessages")} help={t("permWfMessagesHelp")} value={permits && { edit: permits.workflow_messages_edit, remove: permits.workflow_messages_delete }}
        save={(given) => o.savePermits({ workflow_messages_edit: given.edit, workflow_messages_delete: given.remove })}>
        {(given, put) => (
          <>
            <h4>{t("permWfMessagesEdit")}</h4>
            <Choices name="wf-edit" value={given.edit} set={(edit) => put({ ...given, edit })} choices={[["managers", t("permWfManagers")], ["nobody", t("setEmailsNone")]]} />
            <h4>{t("permWfMessagesDelete")}</h4>
            <Choices name="wf-delete" value={given.remove} set={(remove) => put({ ...given, remove })} choices={[["managers", t("permWfManagers")], ["nobody", t("setEmailsNone")]]} />
          </>
        )}
      </SettingRow>
      {who("apps", "ruleApps", "ruleAppsHelp")}
      <SettingLink title={t("permApps")} help="" link={t("permAppsLink")} onClick={() => o.onPart("apps")} />
    </>
  );
}

// The workspace's user groups, to choose beside people.
function useGroupChoices() {
  const groups = useEvery<{ id: string; handle: string; name: string }>("usergroups.list", "usergroups");
  return { ...groups, choices: groups.items.map((one): Choice => ({ id: one.id, name: `@${one.handle} (${one.name})` })) };
}

/** Who makes private channels, as the line of Slack's account types: its
 * guests of many channels where its owners let them; members and the
 * administrators always here. */
function PrivateChannelsRow(o: { t: AdminShared["t"]; permits: Permits | null; savePermits: (change: Partial<Permits>) => Promise<boolean> }) {
  const { t } = o;
  return (
    <SettingRow t={t} title={t("permPrivateChannels")} help={t("permPrivateChannelsHelp")} value={o.permits ? o.permits.guests_create_private_channels : null}
      save={(on) => o.savePermits({ guests_create_private_channels: on })}>
      {(on, put) => (
        <>
          <Tick label={t("roleMultiGuest")} value={on} set={put} />
          {(["roleMember", "roleAdmin", "roleOwner", "rolePrimaryOwner"] as const).map((word) => (
            <label key={word} className="m-setting-tick">
              <input type="checkbox" checked disabled />
              <span>{t(word)}</span>
            </label>
          ))}
        </>
      )}
    </SettingRow>
  );
}
