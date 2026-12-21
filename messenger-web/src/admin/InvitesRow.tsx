// Who may invite, the line of Slack's permissions: whether a member's
// invitations wait for an administrator, and then where their requests go —
// to every administrator in their messages, or to one channel, whose choosing the
// button waits for.
import { useMemo } from "react";

import { ReadFailed } from "../FailedLine";
import { channelsByName } from "../nameOrder";
import { SelectField, type Choice } from "../SelectField";
import { useEvery } from "./adminCalls";
import type { Words } from "../words";
import { SettingRow, Tick } from "./SettingRow";

type Channel = { id: string; name: string; is_private?: boolean; is_ext_shared?: boolean };
type Asked = { on: boolean; to: "admins" | "channel"; channel: string };

export function InvitesRow(props: { t: Words; place: string; asked: boolean; channel: string; loaded: boolean; save: (asked: boolean, channel: string) => Promise<boolean> }) {
  const { t } = props;
  // With none chosen yet a channel is what it opens on, as Slack's.
  const now: Asked = { on: props.asked, to: props.asked && !props.channel ? "admins" : "channel", channel: props.channel };
  return (
    <SettingRow t={t} title={t("permInvites")} help={t("permInvitesHelp")} value={props.loaded ? now : null}
      ready={(given) => !given.on || given.to === "admins" || Boolean(given.channel)}
      save={(given) => props.save(given.on, given.on && given.to === "channel" ? given.channel : "")}>
      {(given, put) => (
        <>
          <Tick label={t("permInvitesTick")} value={given.on} set={(on) => put({ ...given, on })} />
          {given.on && <Where t={t} place={props.place} given={given} put={put} />}
        </>
      )}
    </SettingRow>
  );
}

// The workspace's channels, but those other organizations are in: the
// requests name whom one means to invite.
function Where({ t, place, given, put }: { t: Words; place: string; given: Asked; put: (next: Asked) => void }) {
  const read = useEvery<Channel>("conversations.list", "channels", { team_id: place, types: "public_channel,private_channel", exclude_archived: "true" });
  const choices = useMemo(() => {
    const part = (closed: boolean, name: string): Choice[] => channelsByName(read.items).filter((one) => Boolean(one.is_private) === closed && !one.is_ext_shared)
      .map((one) => ({ value: one.id, label: `${closed ? "" : "#"}${one.name}`, part: name }));
    return [...part(false, t("channelsWord")), ...part(true, t("privateChannel"))];
  }, [read.items, t]);
  return (
    <>
      <h4>{t("permInvitesWhere")}</h4>
      <div className="m-setting-choices" role="radiogroup" aria-label={t("permInvitesWhere")}>
        {(["admins", "channel"] as const).map((to) => (
          <label key={to}>
            <input type="radio" name="invite_requests_to" checked={given.to === to} onChange={() => put({ ...given, to })} />
            <span>{t(to === "admins" ? "permInvitesAdmins" : "permInvitesChannel")}</span>
          </label>
        ))}
      </div>
      {given.to === "channel" && (
        <div className="m-setting-under">
          {read.why && <ReadFailed t={t} why={read.why} words={t("channelsFailed")} onRetry={read.again} />}
          <SelectField label={t("permInvitesChannel")} value={given.channel} options={choices} placeholder={t("wfPickChannel")} search
            onChange={(channel) => put({ ...given, channel })} />
        </div>
      )}
    </>
  );
}
