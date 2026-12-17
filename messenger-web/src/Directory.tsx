// The directory, as Slack's: the workspace's people, and its channels to
// find, sort, join and leave (Slack's channel browser). It reads and
// changes the channels itself and tells the App what to open.
import { useContext, useEffect, useMemo, useState } from "react";

import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { JoinSplit } from "./JoinFor";
import { ReadFailed, whyWords } from "./FailedLine";
import * as I from "./icons";
import { DirectoryGroups } from "./DirectoryGroups";
import { DirectoryInvites } from "./DirectoryInvites";
import { DirectoryOutside, OutsideGear } from "./DirectoryOutside";
import { DirectoryPeople } from "./DirectoryPeople";
import { broadcast } from "./liveBus";
import { Pick } from "./Pick";
import { FindPick } from "./FindPick";
import { inPlace, placesOf, type Place } from "./sidebar";
import type { Words } from "./words";
import { keep, useKept } from "./kept";
import { PeopleContext } from "./usePeople";
import { mayAddAndLeave, useChannelMaking, useGuest } from "./guest";

export type DirectoryTab = "people" | "channels" | "groups" | "outside" | "invites";

// A channel as conversations.list and .info answer it.
type Listed = ConversationObject;

type Which = "all" | "mine" | "other";
type Kind = "all" | "public" | "private" | "archived";
type Sort = "recommended" | "az" | "za" | "newest" | "oldest" | "most" | "fewest";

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
  const [channels, setChannels] = useState<Listed[]>([]);
  const [query, setQuery] = useState("");
  const [which, setWhich] = useState<Which>("all");
  const [kind, setKind] = useState<Kind>("all");
  const [sort, setSort] = useState<Sort>("recommended");
  const several = (props.places?.length ?? 0) > 1;
  const [place, setPlace] = useState("");
  // The other organizations the channels are shared with, by name (Slack's "조직" filter).
  const [org, setOrg] = useState("");
  const [orgNames, setOrgNames] = useState<Record<string, string>>({});
  const connected = [...new Set(channels.flatMap((channel) => channel.connected_team_ids ?? []))];
  useEffect(() => {
    if (connected.length === 0) return;
    void callMethod("team.externalTeams.list").then((answer) => {
      if (!answer.ok) return;
      const known = (answer.organizations as { team_id: string; team_name: string }[] | undefined) ?? [];
      setOrgNames(Object.fromEntries(known.map((one) => [one.team_id, one.team_name])));
    });
  }, [connected.join()]);
  const placeName = (channel: Listed) =>
    placesOf(channel)
      .map((id) => props.places?.find((one) => one.id === id)?.name)
      .filter(Boolean)
      .join(", ");
  const band = useKept(BAND) !== "closed";
  const groupBand = useKept(GROUP_BAND) !== "closed";
  const peopleBand = useKept(PEOPLE_BAND) !== "closed";

  // A read that fails leaves the list as it was, saying so with trying again.
  const [readWhy, setReadWhy] = useState("");
  async function load() {
    const answer = await callMethod("conversations.list", { types: "public_channel,private_channel" });
    if (!answer.ok) {
      setReadWhy(answer.error);
      return;
    }
    setReadWhy("");
    const listed = answer.channels;
    setChannels(listed);
    // The organizations a shared one is shared with, for the "조직" filter.
    const shared = await Promise.all(listed.filter((one) => one.is_ext_shared).map((one) => callMethod("conversations.info", { channel: one.id })));
    const teams = new Map(shared.flatMap((info) => (info.ok ? [[info.channel.id, info.channel.connected_team_ids ?? []] as const] : [])));
    if (teams.size > 0) setChannels(listed.map((one) => (teams.has(one.id) ? { ...one, connected_team_ids: teams.get(one.id) } : one)));
  }
  useEffect(() => {
    void load();
  }, []);

  // Why joining or leaving was refused.
  const [why, setWhy] = useState("");
  async function joinOrLeave(channel: Listed, join: boolean, until?: number) {
    setWhy("");
    const answer = await callMethod(join ? "conversations.join" : "conversations.leave", { channel: channel.id, ...(until ? { until: String(until) } : {}) });
    if (!answer.ok) setWhy(answer.error);
    await load();
    props.onChanged();
  }

  const shown = useMemo(() => {
    const wanted = query.trim().toLowerCase();
    const latest = (channel: Listed) => Number(channel.latest?.ts ?? 0);
    const kept = channels.filter(
      (channel) =>
        channel.name &&
        !channel.is_im &&
        !channel.is_mpim &&
        (!wanted || channel.name.toLowerCase().includes(wanted)) &&
        (which === "all" || (which === "mine") === Boolean(channel.is_member)) &&
        (kind === "archived" ? channel.is_archived : !channel.is_archived) &&
        (kind !== "public" || !channel.is_private) &&
        (kind !== "private" || channel.is_private) &&
        (!place || inPlace(channel, place)) &&
        (!org || Boolean(channel.connected_team_ids?.includes(org))),
    );
    const byName = (a: Listed, b: Listed) => (a.name ?? "").localeCompare(b.name ?? "", language);
    const order: Record<Sort, (a: Listed, b: Listed) => number> = {
      // Slack's "most recommended" order is its own; the newest talk first
      // is what this directory reads as it.
      recommended: (a, b) => latest(b) - latest(a) || byName(a, b),
      az: byName,
      za: (a, b) => byName(b, a),
      newest: (a, b) => (b.created ?? 0) - (a.created ?? 0),
      oldest: (a, b) => (a.created ?? 0) - (b.created ?? 0),
      most: (a, b) => (b.num_members ?? 0) - (a.num_members ?? 0) || byName(a, b),
      fewest: (a, b) => (a.num_members ?? 0) - (b.num_members ?? 0) || byName(a, b),
    };
    return kept.sort(order[sort]);
  }, [channels, query, which, kind, sort, language, place, org]);

  return (
    <div className="m-directory">
      <div className="m-directory-head">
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
      {readWhy && <ReadFailed t={t} why={readWhy} words={t("listFailed")} onRetry={() => void load()} />}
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
              <Pick<Which> value={which} onPick={setWhich} items={[["all", t("allChannels")], ["mine", t("joinedChannels")], ["other", t("otherChannels")]]} />
              <Pick<Kind>
                value={kind}
                onPick={setKind}
                items={[["all", t("allTypes")], ["public", t("typePublic")], ["private", t("typePrivate")], ["archived", t("typeArchived")]]}
              />
              {/* With one workspace, Slack's: "모든 워크스페이스"; in an organization of
                  several, Grid's: the organization's (its default) and each one's. */}
              <FindPick
                t={t}
                label={t("workspacesFilter")}
                value={several ? place || "org" : ""}
                onPick={(value) => setPlace(value === "org" ? "" : value)}
                choices={
                  several
                    ? [
                        { value: "org", label: t("inPlace", { place: props.org ?? "" }) },
                        ...(props.places ?? []).map((one) => ({ value: one.id, label: one.name, group: t("yourWorkspaces") })),
                      ]
                    : [{ value: "", label: t("allWorkspacesPlain") }]
                }
              />
              <FindPick
                t={t}
                label={t("orgsFilter")}
                value={org}
                onPick={(value) => setOrg(value === org ? "" : value)}
                choices={connected.map((id) => ({ value: id, label: orgNames[id] ?? id }))}
              />
              <span className="m-filters-end">
                <Pick<Sort>
                  right
                  value={sort}
                  onPick={setSort}
                  items={[
                    ["recommended", t("sortRecommended")],
                    ["az", t("sortAZ")],
                    ["za", t("sortZA")],
                    ["newest", t("sortNewest")],
                    ["oldest", t("sortOldest")],
                    ["most", t("sortMost")],
                    ["fewest", t("sortFewest")],
                  ]}
                />
              </span>
            </div>
            <div className="m-channel-list" role="list">
              {shown.map((channel) => (
                <div
                  key={channel.id}
                  role="listitem"
                  className="m-channel-item"
                  onClick={() =>
                    props.onOpenChannel({ id: channel.id, name: channel.name ?? "", members: channel.num_members ?? 0, member: Boolean(channel.is_member) })
                  }
                >
                  <div className="m-channel-item-text">
                    <div className="m-channel-item-name">
                      {channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />}
                      <strong>{channel.name}</strong>
                      <span className="m-channel-item-view">{t("viewChannel")}</span>
                    </div>
                    <div className="m-channel-item-facts">
                      {channel.is_member && (
                        <span className="m-joined">
                          <I.Check size={12} />
                          {t("joinedMark")}
                        </span>
                      )}
                      {several && placesOf(channel).length === 1 && placeName(channel) && <span>{placeName(channel)}</span>}
                      <span>{t("memberCount", { count: channel.num_members ?? 0 })}</span>
                      {channel.purpose?.value && <span>{channel.purpose.value}</span>}
                    </div>
                  </div>
                  {!channel.is_archived && !channel.is_member && (
                    <JoinSplit t={t} label={t("join")} onJoin={(until) => void joinOrLeave(channel, true, until)} />
                  )}
                  {!channel.is_archived && channel.is_member && !channel.is_general && mayAddAndLeave(guest, channel) && (
                    <button
                      type="button"
                      className="m-outline m-join-button m-joined-button"
                      onClick={(event) => {
                        event.stopPropagation();
                        void joinOrLeave(channel, false);
                      }}
                    >
                      <span className="m-when-rest">{t("joinedMark")}</span>
                      <span className="m-when-hover">{t("leave")}</span>
                    </button>
                  )}
                </div>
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
