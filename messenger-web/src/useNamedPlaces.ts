// The open conversation and the places a channel ID leads to as they are
// shown — a group by the name its people gave it, a person by their name —
// and the workspace's people by name: everyone, and whose messages a search
// may keep to.
import { useMemo } from "react";

import type { Conversation, Group, Person } from "./Frame";
import { inNameOrder } from "./nameOrder";
import type { RawChannel } from "./raw";
import { peopleNames } from "./sidebar";
import type { Gone } from "./workspace";

export function useNamedPlaces(o: {
  current: Conversation | null;
  me: Person | null;
  channels: RawChannel[];
  names: Record<string, string>;
  gone: Gone;
  groups: Group[];
  language: string;
}) {
  const { current, me, channels, names, gone, language } = o;
  // The open conversation as shown: a group by the name its people gave it,
  // and the reader's own space as theirs, however it was opened — its
  // people by the names they have now, changed while it is open.
  const groupName = current?.kind === "group" ? o.groups.find((group) => group.id === current.id)?.name : undefined;
  const shownCurrent = useMemo((): Conversation | null => {
    const named = (person: Person): Person => (names[person.id] && names[person.id] !== person.name ? { ...person, name: names[person.id] } : person);
    if (current?.kind === "group") return { ...current, name: groupName, people: current.people.map(named) };
    if (current?.kind === "dm") return { ...current, person: { ...named(current.person), ...(current.person.id === me?.id ? { me: true } : {}) } };
    return current;
  }, [current, groupName, names, me?.id]);
  // Where a channel ID leads: a channel, a person's direct message or a group's.
  const placeOf = (id: string): Conversation | null => {
    const raw = channels.find((channel) => channel.id === id);
    if (!raw) return null;
    if (raw.is_im && raw.user) {
      return { kind: "dm", id, person: { id: raw.user, name: names[raw.user] ?? raw.user, conversation: id, bot: gone.get(raw.user) === "bot" || undefined } };
    }
    if (raw.is_mpim) return { kind: "group", id, people: o.groups.find((group) => group.id === id)?.people ?? [] };
    return { kind: "channel", id, name: raw.name ?? "", members: raw.num_members ?? 0 };
  };
  const placeName = (id: string) => {
    const place = placeOf(id);
    return place?.kind === "channel" ? place.name : place?.kind === "dm" ? place.person.name : place?.kind === "group" ? place.name || peopleNames(place.people) : id;
  };
  // A group's name its people gave it and their names, as a search's results name it.
  const groupOf = (id: string) => {
    const group = o.groups.find((one) => one.id === id);
    return group && { name: group.name, people: group.people.map((one) => names[one.id] ?? one.name) };
  };
  const everyone = useMemo(() => Object.entries(names).filter(([id]) => !gone.has(id)).map(([id, name]) => ({ id, name })), [names, gone]);
  // Whose messages a search may keep to: the reader first, apps last.
  const writers = useMemo(() => inNameOrder(names, language)
    .filter(([id]) => gone.get(id) !== "left")
    .map(([id, name]) => ({ id, name, me: id === me?.id, bot: gone.get(id) === "bot" }))
    .sort((a, b) => Number(b.me) - Number(a.me) || Number(a.bot) - Number(b.bot)), [names, gone, me?.id, language]);
  return { shownCurrent, placeOf, placeName, groupOf, everyone, writers };
}
