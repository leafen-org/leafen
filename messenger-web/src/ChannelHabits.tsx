// Two lines of a channel's settings: who adds, takes off and
// moves its tabs — everyone in it, or those who manage it —, kept as it is
// chosen; and whether the reader is told of someone they mentioned who isn't
// in the channel, to add them (OutsideNote.tsx), which is their own choice.
import { act } from "./act";
import type { ChannelRules } from "./channelRules";
import { setListed, useMyPref } from "./myPrefs";
import { SelectField } from "./SelectField";
import type { Words } from "./words";

export function TabsRow(o: { t: Words; channel: string; rules: ChannelRules; manages: boolean }) {
  const { t } = o;
  const everyone = o.rules.prefs.can_change_tabs?.enabled !== false;
  const keep = (value: string) => void act("admin.conversations.setConversationPrefs", { channel_id: o.channel, prefs: JSON.stringify({ can_change_tabs: { enabled: value === "everyone" } }) });
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("tabsWho")}</strong>
        <div className="m-card-select">
          <SelectField label={t("tabsWho")} value={everyone ? "everyone" : "managers"} disabled={!o.manages} onChange={keep}
            options={[{ value: "everyone", label: t("tabsWhoEveryone") }, { value: "managers", label: t("channelManager") }]} />
        </div>
      </div>
    </div>
  );
}

export function SuggestRow({ t, channel }: { t: Words; channel: string }) {
  const told = !useMyPref("unsuggested_channels").split(",").includes(channel);
  return (
    <div className="m-card-row">
      <div>
        <strong>{t("outsideSuggest")}</strong>
        <label className="m-card-check">
          <input type="checkbox" checked={told} onChange={(event) => void setListed("unsuggested_channels", channel, !event.target.checked)} />
          <span>{t("outsideSuggestHelp")}</span>
        </label>
      </div>
    </div>
  );
}
