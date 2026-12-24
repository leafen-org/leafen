// Channels as a list to find one in: the directory's and a search's alike —
// which of them to keep to (those one is in or not, their kind, the workspace,
// the organization), in what order, and a row each: its mark, name, whether one
// is in it, how many are and what it is for, and, as the pointer comes, opening
// it, joining and leaving.
import { sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { useEffect, useMemo, useState, type ReactNode } from "react";

import { callMethod } from "./api";
import type { ConversationObject } from "./conversationsWire.generated";
import { readEvery } from "./every";
import { FindPick } from "./FindPick";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import * as I from "./icons";
import { JoinSplit } from "./JoinFor";
import { askLeave } from "./LeaveAsk";
import { Pick } from "./Pick";
import { inPlace, placesOf, type Place } from "./sidebar";
import type { Word, Words } from "./words";
import { listed } from "./namesSaid";

// A channel as conversations.list and .info answer it.
export type Listed = ConversationObject;

type Which = "all" | "mine" | "other";
type Kind = "all" | "public" | "private" | "archived";
export type ChannelSort = "recommended" | "az" | "za" | "newest" | "oldest" | "most" | "fewest";

export const SORTS: readonly (readonly [ChannelSort, Word])[] = [
  ["recommended", "sortRecommended"],
  ["az", "sortAZ"],
  ["za", "sortZA"],
  ["newest", "sortNewest"],
  ["oldest", "sortOldest"],
  ["most", "sortMost"],
  ["fewest", "sortFewest"],
];

/** The channels a person may find, read to the last, each shared one with
 * the organizations it is shared with as the list says them; joining and
 * leaving them. On: read while they are wanted. */
export function useListedChannels(on: boolean, onChanged: () => void) {
  const [channels, setListed] = useState<Listed[]>([]);
  const [known, setKnown] = useState(false);
  // A read that fails leaves the list as it was, saying so with trying again.
  const [readWhy, setReadWhy] = useState("");
  // Why joining or leaving was refused.
  const [why, setWhy] = useState("");
  async function load() {
    const answer = await readEvery<Listed>("conversations.list", "channels", { types: "public_channel,private_channel" });
    if (!answer.ok) {
      setReadWhy(answer.error);
      return;
    }
    setReadWhy("");
    setListed(answer.items);
    setKnown(true);
  }
  useEffect(() => {
    if (on) void load();
  }, [on]);
  async function joinOrLeave(channel: Listed, join: boolean, until?: number) {
    if (!join && !(await askLeave(channel.id))) return;
    setWhy("");
    const answer = await callMethod(join ? "conversations.join" : "conversations.leave", { channel: channel.id, ...(until ? { until: String(until) } : {}) });
    if (!answer.ok) setWhy(answer.error);
    await load();
    onChanged();
  }
  return { channels, known, readWhy, why, load, joinOrLeave };
}

/** Which channels are shown, by their filters, and in what order. holds says
 * whether what is typed finds one. */
export function useChannelFilters(o: { t: Words; language: string; channels: Listed[]; org?: string; places?: Place[]; archived: boolean; holds: (channel: Listed) => boolean; typed: string }) {
  const { t, language, channels, places } = o;
  const [which, setWhich] = useState<Which>("all");
  const [kind, setKind] = useState<Kind>("all");
  const [sort, setSort] = useState<ChannelSort>("recommended");
  const several = (places?.length ?? 0) > 1;
  const [place, setPlace] = useState("");
  // The other organizations the channels are shared with, by name (the "조직" filter).
  const [org, setOrg] = useState("");
  const [orgNames, setOrgNames] = useState<Record<string, string>>({});
  const connected = [...new Set(channels.flatMap((channel) => channel.connected_team_ids ?? []))];
  useEffect(() => {
    if (connected.length === 0) return;
    void callMethod("team.externalTeams.list").then((answer) => {
      // quiet: the organizations go by their IDs until their names are read.
      if (!answer.ok) return;
      const known = answer.organizations ?? [];
      setOrgNames(Object.fromEntries(known.map((one) => [one.team_id, one.team_name])));
    });
  }, [connected.join()]);
  const shown = useMemo(() => {
    const latest = (channel: Listed) => Number(channel.latest_ts ?? 0);
    const kept = channels.filter(
      (channel) =>
        channel.name &&
        !channel.is_im &&
        !channel.is_mpim &&
        o.holds(channel) &&
        (which === "all" || (which === "mine") === Boolean(channel.is_member)) &&
        (kind === "archived" ? channel.is_archived : o.archived && kind === "all" ? true : !channel.is_archived) &&
        (kind !== "public" || !channel.is_private) &&
        (kind !== "private" || channel.is_private) &&
        (!place || inPlace(channel, place)) &&
        (!org || Boolean(channel.connected_team_ids?.includes(org))),
    );
    const byName = (a: Listed, b: Listed) => (a.name ?? "").localeCompare(b.name ?? "", language);
    const order: Record<ChannelSort, (a: Listed, b: Listed) => number> = {
      // "Most recommended" is, in this list, the newest talk first, archived
      // ones after the rest.
      recommended: (a, b) => Number(Boolean(a.is_archived)) - Number(Boolean(b.is_archived)) || latest(b) - latest(a) || byName(a, b),
      az: byName,
      za: (a, b) => byName(b, a),
      newest: (a, b) => (b.created ?? 0) - (a.created ?? 0),
      oldest: (a, b) => (a.created ?? 0) - (b.created ?? 0),
      most: (a, b) => (b.num_members ?? 0) - (a.num_members ?? 0) || byName(a, b),
      fewest: (a, b) => (a.num_members ?? 0) - (b.num_members ?? 0) || byName(a, b),
    };
    return kept.sort(order[sort]);
  }, [channels, o.typed, which, kind, sort, language, place, org]);
  const filters = (
    <>
      <Pick<Which> value={which} onPick={setWhich} items={[["all", t("allChannels")], ["mine", t("joinedChannels")], ["other", t("otherChannels")]]} />
      <Pick<Kind>
        value={kind}
        onPick={setKind}
        items={[["all", t("allTypes")], ["public", t("typePublic")], ["private", t("typePrivate")], ["archived", t("typeArchived")]]}
      />
      {/* With one workspace: "모든 워크스페이스"; in an organization of several: the organization's
          (its default) and each one's. */}
      <FindPick
        t={t}
        label={t("workspacesFilter")}
        value={several ? place || "org" : ""}
        onPick={(value) => setPlace(value === "org" ? "" : value)}
        choices={
          several
            ? [
                { value: "org", label: t("inPlace", { place: o.org ?? "" }) },
                ...(places ?? []).map((one) => ({ value: one.id, label: one.name, group: t("yourWorkspaces") })),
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
    </>
  );
  return { shown, filters, sort, setSort };
}

/** One channel. name and purpose draw its words (a search lights what was
 * searched); onHome opens it at home where a press shows it beside. */
export function ChannelRow(props: {
  t: Words;
  channel: Listed;
  places?: Place[];
  name?: (text: string) => ReactNode;
  purpose?: (text: string) => ReactNode;
  // Open beside the list now.
  open?: boolean;
  onOpen: () => void;
  onHome?: () => void;
  onJoin: (join: boolean, until?: number) => void;
}) {
  const { t, channel } = props;
  const guest = useGuest();
  const frontline = useFrontline();
  const draw = props.name ?? ((text: string) => text);
  const about = props.purpose ?? ((text: string) => text);
  const several = (props.places?.length ?? 0) > 1;
  const placeName = listed(placesOf(channel)
    .map((id) => props.places?.find((one) => one.id === id)?.name)
    .filter(Boolean));
  return (
    <div role="listitem" className={`m-channel-item${channel.is_archived ? " m-archived" : ""}`} aria-current={props.open || undefined} onClick={props.onOpen}>
      <div className="m-channel-item-text">
        <div className="m-channel-item-name">
          {channel.is_archived ? <I.Archive size={14} /> : channel.is_private ? <I.Lock size={14} /> : <I.Hash size={14} />}
          <strong>{channel.is_archived ? sentencePlaces({ channel: draw(channel.name ?? "") }, (at) => t("archivedName", at)) : draw(channel.name ?? "")}</strong>
          {!channel.is_archived && <span className="m-channel-item-view">{t("viewChannel")}</span>}
        </div>
        <div className="m-channel-item-facts">
          {/* An archived one says nothing of who is in it but how many. */}
          {channel.is_member && !channel.is_archived && (
            <span className="m-joined">
              <I.Check size={12} />
              {t("joinedMark")}
            </span>
          )}
          {several && !channel.is_archived && placesOf(channel).length === 1 && placeName && <span>{placeName}</span>}
          <span>{t("memberCount", { count: channel.num_members ?? 0 })}</span>
          {channel.purpose?.value && <span>{about(channel.purpose.value)}</span>}
          {channel.is_archived && <span className="m-said-aloud">{t("typeArchived")}</span>}
        </div>
      </div>
      {!channel.is_archived && props.onHome && (
        <button type="button" className="m-outline m-join-button" onClick={(event) => (event.stopPropagation(), props.onHome?.())}>{t("openInHome")}</button>
      )}
      {!channel.is_archived && !channel.is_member && !frontline && <JoinSplit t={t} label={t("join")} onJoin={(until) => props.onJoin(true, until)} />}
      {!channel.is_archived && channel.is_member && !channel.is_general && mayAddAndLeave(guest, channel, frontline) && (
        <button
          type="button"
          className="m-outline m-join-button m-joined-button"
          onClick={(event) => {
            event.stopPropagation();
            props.onJoin(false);
          }}
        >
          <span className="m-when-rest">{t("joinedMark")}</span>
          <span className="m-when-hover">{t("leave")}</span>
        </button>
      )}
    </div>
  );
}
