// The directory, as Slack's: the workspace's people, and its channels to
// find, sort, join and leave (Slack's channel browser). It reads and
// changes the channels itself and tells the App what to open.
import { useContext, useState } from "react";

import { ChannelRow, SORTS, useChannelFilters, useListedChannels, type ChannelSort } from "./ChannelRows";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import { DirectoryGroups } from "./DirectoryGroups";
import { DirectoryInvites } from "./DirectoryInvites";
import { DirectoryOutside, OutsideGear } from "./DirectoryOutside";
import { DirectoryPeople } from "./DirectoryPeople";
import { broadcast } from "./liveBus";
import { Pick } from "./Pick";
import type { Place } from "./sidebar";
import type { Words } from "./words";
import { keep, useKept } from "./kept";
import { PeopleContext } from "./usePeople";
import { useChannelMaking, useGuest } from "./guest";

export type DirectoryTab = "people" | "channels" | "groups" | "outside" | "invites";

const BAND = "directory-band";
const GROUP_BAND = "usergroup-band";
const PEOPLE_BAND = "people-band";

export function Directory(props: {
  t: Words;
  language: string;
  tab: DirectoryTab;
  // The organization and the reader's workspaces of it: with more than one,
  // the channels say their workspace and can be kept to one (Slack's Grid).
  org?: string;
  places?: Place[];
  me: string;
  // The people the reader last wrote with, the latest first.
  recent: string[];
  onTab: (tab: DirectoryTab) => void;
  onOpenChannel: (channel: { id: string; name: string; members: number; member: boolean }) => void;
  onNewChannel: () => void;
  onChanged: () => void;
  // The workspace's name, and opening a new message (the "외부" tab's).
  workspace?: string;
  onCompose?: () => void;
}) {
  const { t, language, tab } = props;
  const admin = Boolean(useContext(PeopleContext).users[props.me]?.is_admin);
  // A guest makes no group and invites nobody, and makes a private channel at
  // most (guest.ts).
  const guest = useGuest();
  const making = useChannelMaking();
  const [query, setQuery] = useState("");
  const band = useKept(BAND) !== "closed";
  const groupBand = useKept(GROUP_BAND) !== "closed";
  const peopleBand = useKept(PEOPLE_BAND) !== "closed";

  const listed = useListedChannels(true, props.onChanged);
  const { why, readWhy } = listed;
  const wanted = query.trim().toLowerCase();
  const { shown, filters, sort, setSort } = useChannelFilters({
    t, language, channels: listed.channels, org: props.org, places: props.places, archived: false, typed: wanted,
    holds: (channel) => !wanted || Boolean(channel.name?.toLowerCase().includes(wanted)),
  });

  return (
    <div className="m-directory" data-view-page="">
      <div className="m-directory-head" data-view-head="">
        <h1>{t("directories")}</h1>
        <div className="m-tabs" role="tablist">
          <button type="button" role="tab" aria-selected={tab === "people"} className="m-tab" onClick={() => props.onTab("people")}>
            <I.Person size={14} />
            {t("dirPeople")}
          </button>
          <button type="button" role="tab" aria-selected={tab === "channels"} className="m-tab" onClick={() => props.onTab("channels")}>
            <I.Hash size={14} />
            {t("dirChannels")}
          </button>
          <button type="button" role="tab" aria-selected={tab === "groups"} className="m-tab" onClick={() => props.onTab("groups")}>
            <I.People size={14} />
            {t("dirGroups")}
          </button>
          {!guest && (
            <>
              <button type="button" role="tab" aria-selected={tab === "outside"} className="m-tab" onClick={() => props.onTab("outside")}>
                <I.External size={14} />
                {t("dirOutside")}
              </button>
              <button type="button" role="tab" aria-selected={tab === "invites"} className="m-tab" onClick={() => props.onTab("invites")}>
                <I.Envelope size={14} />
                {t("dirInvites")}
              </button>
            </>
          )}
        </div>
      </div>
      {why && <p className="m-start-error" role="alert">{whyWords(t, why)}</p>}
      {readWhy && <ReadFailed t={t} why={readWhy} words={t("listFailed")} onRetry={() => void listed.load()} />}
      {tab !== "invites" && (
      <div className="m-directory-search">
        <label className="m-directory-field">
          <I.Search size={18} />
          <input
            autoFocus
            value={query}
            placeholder={t(tab === "channels" ? "searchChannels" : tab === "groups" ? "searchGroups" : tab === "outside" ? "searchOutside" : "searchPeople")}
            onChange={(event) => setQuery(event.target.value)}
          />
        </label>
        {tab === "channels" && making && (
          <button type="button" className="m-outline" onClick={props.onNewChannel}>
            {t("createChannelShort")}
          </button>
        )}
        {tab === "groups" && !guest && (
          <button type="button" className="m-outline" onClick={() => broadcast({ type: "create_usergroup" })}>{t("newUsergroup")}</button>
        )}
        {tab === "people" && !guest && <button type="button" className="m-outline" onClick={() => broadcast({ type: "open_invite" })}>{t("invitePeople")}</button>}
        {tab === "outside" && (
          <>
            {admin && <OutsideGear t={t} />}
            {making && <button type="button" className="m-outline" onClick={props.onNewChannel}>{t("outsideNewChannel")}</button>}
            <button type="button" className="m-outline" onClick={props.onCompose}>{t("outsideStartDm")}</button>
          </>
        )}
      </div>
      )}
      <div className="m-directory-body">
        {tab === "people" && peopleBand && !guest && <Band t={t} title={t("inviteBandTitle")} text={t("inviteBandText")} action={t("invitePeople")} onAction={() => broadcast({ type: "open_invite" })} onClose={() => keep(PEOPLE_BAND, "closed")} />}
        {tab === "groups" && groupBand && !guest && <Band t={t} title={t("groupBandTitle")} text={t("groupBandText")} action={t("createUsergroup")} onAction={() => broadcast({ type: "create_usergroup" })} onClose={() => keep(GROUP_BAND, "closed")} />}
        {tab === "channels" && band && making && <Band t={t} title={t("bandTitle")} text={t("bandText")} action={t("createChannel")} onAction={props.onNewChannel} onClose={() => keep(BAND, "closed")} />}
        {tab === "channels" ? (
          <>
            <div className="m-filters">
              {filters}
              <span className="m-filters-end">
                <Pick<ChannelSort> right value={sort} onPick={setSort} items={SORTS.map(([value, word]) => [value, t(word)])} />
              </span>
            </div>
            <div className="m-channel-list" role="list">
              {shown.map((channel) => (
                <ChannelRow
                  key={channel.id}
                  t={t}
                  channel={channel}
                  places={props.places}
                  onOpen={() => props.onOpenChannel({ id: channel.id, name: channel.name ?? "", members: channel.num_members ?? 0, member: Boolean(channel.is_member) })}
                  onJoin={(join, until) => void listed.joinOrLeave(channel, join, until)}
                />
              ))}
            </div>
          </>
        ) : tab === "groups" ? (
          <DirectoryGroups t={t} language={language} query={query} />
        ) : tab === "outside" ? (
          <DirectoryOutside
            t={t}
            language={language}
            me={props.me}
            query={query}
            recent={props.recent}
            workspace={props.workspace ?? ""}
            admin={admin}
            onNewChannel={props.onNewChannel}
            onCompose={() => props.onCompose?.()}
          />
        ) : tab === "invites" ? (
          <DirectoryInvites t={t} language={language} />
        ) : (
          <DirectoryPeople t={t} language={language} me={props.me} query={query} recent={props.recent} />
        )}
      </div>
    </div>
  );
}

/** The band at a tab's top that says what it is for, until it is closed. */
function Band(props: { t: Words; title: string; text: string; action: string; onAction: () => void; onClose: () => void }) {
  return (
    <div className="m-band">
      <button type="button" className="m-icon-button m-band-close" aria-label={props.t("close")} onClick={props.onClose}><I.Close size={18} /></button>
      <h2>{props.title}</h2>
      <p>{props.text}</p>
      <button type="button" className="m-outline" onClick={props.onAction}>{props.action}</button>
    </div>
  );
}
