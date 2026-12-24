// The sidebar's rows from what the App has read: the channels the reader is
// in (and one looked at from outside), their group direct messages and the
// workspace's people, each with what waits unread. Someone who left keeps the
// direct message the reader had with them: it stands among the conversations
// (talks), and they are among nobody to choose (people).
import type { Counts, RawChannel } from "./raw";
import type { Channel, Conversation, Group, Person } from "./Frame";
import { inNameOrder, nameOrder } from "./nameOrder";
import { isOutsider } from "./outsiders";
import type { Gone } from "./workspace";
import { listed } from "./namesSaid";

export function sidebarOf(from: {
  channels: RawChannel[];
  names: Record<string, string>;
  // Who has left or is a bot.
  gone: Gone;
  unread: Counts;
  mentioned: Counts;
  // Those whose badge counts every new message (useNotifyPrefs).
  badged?: ReadonlySet<string>;
  me: Person | null;
  language: string;
  current: Conversation | null;
  // The conversations with a draft left in them.
  drafted: Set<string>;
  // The open one a message was marked unread in: waiting though it is open.
  marked?: string;
  // The workspaces the reader shows (of everyPlace they are in) and the one
  // their sidebar keeps to ("" for all of them).
  places?: Place[];
  everyPlace?: number;
  view?: string;
}): { channels: Channel[]; people: Person[]; talks: Person[]; groups: Group[]; picks: Channel[] } {
  const { channels, names, unread, mentioned, me, language, current } = from;
  const order = nameOrder(language);
  const looked = current?.kind === "channel" && current.member === false ? current.id : "";
  const kept = channels
    // An archived channel leaves the sidebar, but for while it is open.
    .filter((channel) => channel.name && (channel.is_member || channel.id === looked) && !channel.is_im && !channel.is_mpim)
    .filter((channel) => !channel.is_archived || channel.id === current?.id)
    // A workspace the reader chose not to show keeps its channels out.
    .filter((channel) => (from.everyPlace ?? 0) < 2 || placesOf(channel).length === 0 || from.places?.some((place) => inPlace(channel, place.id)));
  const row = (channel: RawChannel): Channel => ({
    id: channel.id,
    name: channel.name ?? "",
    isPrivate: channel.is_private,
    archived: channel.is_archived,
    unread: unread[channel.id] ?? 0,
    mentions: mentioned[channel.id] ?? 0,
    badge: (from.badged?.has(channel.id) ? unread : mentioned)[channel.id] ?? 0,
    draft: from.drafted.has(channel.id), marked: from.marked === channel.id,
    starred: channel.is_starred,
    temporary: channel.temporary_until,
    latest: Number(channel.latest_ts ?? 0),
    places: placesOf(channel),
    agent: channel.record_channel?.record_type === "agent_channel",
    // A code channel the reader took off their list, till they open it again.
    hidden: (channel.record_channel?.record_type === "agent_channel" && channel.is_open === false && channel.id !== current?.id) || undefined,
    shared: channel.is_ext_shared,
  });
  // Alphabetical in the reader's language: on a Korean screen Hangul names come
  // before Latin ones.
  const byName = (a: Channel, b: Channel) => order(a.name, b.name);
  const shownChannels = kept.filter((channel) => !from.view || inPlace(channel, from.view)).map(row).sort(byName);
  if (!from.view) tellApart(shownChannels, from.places ?? []);
  // What a channel picker offers (a workflow's): the channels one is in of
  // every workspace shown, whichever one the sidebar keeps to.
  const picks = tellApart(kept.filter((channel) => channel.is_member && !channel.is_archived).map(row).sort(byName), from.places ?? []);
  picked = picks;
  putAway = from.channels.filter((channel) => channel.is_archived && channel.name && !channel.is_im && !channel.is_mpim).map(row).sort(byName);
  const dmOf: Record<string, string> = {};
  const latestOf: Record<string, number> = {};
  // Whose direct message the reader starred, and hid: closed, nothing said
  // in it since, and not the one open. It leaves the sidebar alone — it is
  // known, named and found as any other.
  const starredWith = new Set<string>();
  const hidden = new Set<string>();
  for (const channel of channels) {
    if (channel.is_im && channel.user) dmOf[channel.user] = channel.id;
    if ((channel.is_im || channel.is_mpim) && channel.is_open === false && !unread[channel.id] && channel.id !== from.current?.id) hidden.add(channel.id);
    latestOf[channel.id] = Number(channel.latest_ts ?? 0);
    if (channel.is_im && channel.user && channel.is_starred) starredWith.add(channel.user);
  }
  const talks: Person[] = inNameOrder(names, language)
    // A bot that wrote to the reader has its conversation here, as a person;
    // so has someone of another organization, only with one, and someone who
    // left, with one that something was said in.
    .filter(([id]) => id !== me?.id && ((!from.gone.has(id) && !isOutsider(id)) || Boolean(dmOf[id])))
    .filter(([id]) => from.gone.get(id) !== "left" || latestOf[dmOf[id]] > 0 || dmOf[id] === current?.id)
    .map(([id, name]) => ({
      id,
      name,
      bot: from.gone.get(id) === "bot" || undefined,
      left: from.gone.get(id) === "left" || undefined,
      unread: dmOf[id] ? (unread[dmOf[id]] ?? 0) : 0,
      draft: Boolean(dmOf[id] && from.drafted.has(dmOf[id])), marked: Boolean(from.marked) && from.marked === dmOf[id],
      starred: starredWith.has(id),
      conversation: dmOf[id],
      latest: dmOf[id] ? latestOf[dmOf[id]] : 0,
      hidden: Boolean(dmOf[id] && hidden.has(dmOf[id])) || undefined,
    }));
  if (me) {
    const self = dmOf[me.id];
    talks.push({ ...me, name: names[me.id] ?? me.name, unread: self ? (unread[self] ?? 0) : 0, starred: starredWith.has(me.id), conversation: self, latest: self ? latestOf[self] : 0 });
  }
  const groups: Group[] = channels
    .filter((channel) => channel.is_mpim && channel.is_member && channel.members)
    .map((channel) => ({
      id: channel.id,
      name: channel.name,
      people: (channel.members ?? [])
        .filter((id) => id !== me?.id)
        .map((id) => ({ id, name: names[id] || id }))
        .sort((a, b) => order(a.name, b.name)),
      unread: unread[channel.id] ?? 0,
      draft: from.drafted.has(channel.id), marked: from.marked === channel.id,
      starred: channel.is_starred,
      latest: Number(channel.latest_ts ?? 0),
      hidden: hidden.has(channel.id) || undefined,
    }));
  return { channels: shownChannels, people: talks.filter((one) => !one.left), talks, groups, picks };
}

// The channels a picker offers, as the screen last read them: the box's "#" lists them.
let picked: Channel[] = [];
export const channelPicks = () => picked;
// The archived ones the reader can see, which that list has after them.
let putAway: Channel[] = [];
export const archivedPicks = () => putAway;

/** Two channels of one name (each of its own workspace) told apart by their
 * workspace's name after it, in the sidebar and the channel pickers; a name listed once has
 * none. */
export function tellApart(channels: Channel[], places: Place[]): Channel[] {
  if (places.length < 2) return channels;
  const seen = new Map<string, number>();
  for (const channel of channels) seen.set(channel.name, (seen.get(channel.name) ?? 0) + 1);
  const named = new Map(places.map((place) => [place.id, place.name]));
  for (const channel of channels) {
    if ((seen.get(channel.name) ?? 0) > 1) channel.placeName = named.get(channel.places?.[0] ?? "");
  }
  return channels;
}

/** A workspace the reader is in, as client.teams says it. */
export type Place = { id: string; name: string; domain?: string; icon?: string };

/** The workspaces a channel is placed in: those it lists, else the one it is of. */
export function placesOf(channel: Partial<Pick<RawChannel, "internal_team_ids" | "context_team_id">>): string[] {
  if (channel.internal_team_ids?.length) return channel.internal_team_ids;
  return channel.context_team_id ? [channel.context_team_id] : [];
}

/** Whether a channel is in a workspace: placed there, or the whole
 * organization's (shared, its workspaces not listed). */
export function inPlace(channel: Partial<Pick<RawChannel, "internal_team_ids" | "context_team_id" | "is_org_shared">>, place: string): boolean {
  if (channel.is_org_shared && !channel.internal_team_ids?.length) return true;
  return placesOf(channel).includes(place);
}

/** Those of a picker's channels that are in one workspace, whichever one the
 * sidebar keeps to: what an invitation into that workspace may add to. */
export function picksIn<One extends { id: string }>(picks: One[], channels: RawChannel[], place: string): One[] {
  if (!place) return picks;
  const there = new Set(channels.filter((channel) => inPlace(channel, place)).map((channel) => channel.id));
  return picks.filter((one) => there.has(one.id));
}

/** The conversation before (by -1) or after (by 1) the open one in the
 * sidebar's order: channels, group messages, people. */
export function neighbour(
  sidebar: { channels: Channel[]; groups: Group[]; talks: Person[] },
  current: Conversation | null,
  by: number,
  placeOf: (id: string) => Conversation | null,
  // Only those with something unread (⌥⇧↑ ⌥⇧↓), the nearest that way.
  unreadOnly = false,
): Conversation | null {
  const rows = [...sidebar.channels.filter((one) => !one.hidden), ...sidebar.groups.filter((one) => !one.hidden), ...sidebar.talks.filter((one) => !one.hidden)];
  const order = rows.map((row) => row.id);
  const at = order.indexOf(current?.kind === "dm" ? current.person.id : (current?.id ?? ""));
  let next = order[Math.min(Math.max(at + by, 0), order.length - 1)];
  if (unreadOnly) {
    next = "";
    for (let index = at + by; index >= 0 && index < rows.length; index += by) {
      if ((rows[index].unread ?? 0) > 0) {
        next = order[index];
        break;
      }
    }
    if (!next) return null;
  }
  const person = sidebar.talks.find((one) => one.id === next);
  return person ? { kind: "dm", id: person.id, person } : placeOf(next ?? "");
}

/** A group's people's names one after another: its name until it is named,
 * and the grey words after its name once it is. */
export function peopleNames(people: Person[]): string {
  return listed(people.map((person) => person.name));
}
