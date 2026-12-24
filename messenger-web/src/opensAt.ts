// Where the messenger opens with no address saying, the places opened
// lately, for ⌘K's list, and where the reader goes when the open
// conversation goes away.
import { useEffect, useRef } from "react";

import type { Channel, Conversation, Group, Person } from "./Frame";
import type { PageState } from "./Pages";
import { nameOrder } from "./nameOrder";
import { keepRecent, readRecent } from "./QuickSearch";
import { nameRulesNow } from "./quick";
import type { RawChannel } from "./raw";

/** The general channel — the first workspace's (home), when the reader is in
 * several —; on this browser's first time there, the channel its
 * administrators chose for new members (admin › settings › default
 * channels). One in no general channel — a guest, let into some channels
 * alone — opens at the first of theirs, as the sidebar lists them, never at
 * nothing. */
export function firstChannel(all: RawChannel[], home: string): RawChannel | undefined {
  const generals = all.filter((channel) => channel.is_general && channel.is_member);
  const general = generals.find((channel) => channel.context_team_id === home) ?? generals[0];
  const started = `messenger.started.${home}`;
  const start = localStorage.getItem(started) ? undefined : all.find((channel) => channel.id === nameRulesNow().startChannel && channel.is_member);
  localStorage.setItem(started, "1");
  return start ?? general ?? theirs(all, home);
}

/** The first channel the reader is in, by name as the sidebar sorts them —
 * the first workspace's (home) before another's. */
function theirs(all: RawChannel[], home: string): RawChannel | undefined {
  const mine = all.filter((channel) => channel.is_member && !channel.is_im && !channel.is_mpim && !channel.is_archived && channel.name);
  const order = nameOrder(document.documentElement.lang || navigator.language);
  const sorted = mine.sort((a, b) => order(a.name ?? "", b.name ?? ""));
  return sorted.find((channel) => channel.context_team_id === home) ?? sorted[0];
}

/** Keeps the conversation (a person's for a direct message) or the page open
 * now among those opened lately; the conversation open before this one, for
 * wayOn. */
export function useRecentPlaces(current: Conversation | null, page: PageState | null) {
  const before = useRef<Conversation | null>(null);
  const now = useRef<Conversation | null>(null);
  useEffect(() => {
    if (current) keepRecent({ kind: "conversation", id: current.kind === "dm" ? current.person.id : current.id });
    if (now.current && now.current.id !== current?.id) before.current = now.current;
    now.current = current;
  }, [current?.id]);
  useEffect(() => {
    if (page && page.kind !== "given") keepRecent({ kind: "page", page: page.kind });
  }, [page?.kind]);
  return before;
}

/** Where the reader goes from the open conversation as it goes away —
 * left, archived or closed —: the one open before it, while it is still on the sidebar, ready to
 * open at once; with none since the messenger opened, the one they were in last of all; else the
 * sidebar's first channel. */
export function wayOn(before: Conversation | null, leaving: string | undefined, lists: { channels: Channel[]; talks: Person[]; groups: Group[] }): Conversation | undefined {
  const lately = readRecent().flatMap((one) => (one.kind === "conversation" ? [one.id] : []));
  for (const id of [...(before ? [before.kind === "dm" ? before.person.id : before.id] : []), ...lately]) {
    const there = onSidebar(id, lists);
    if (there && there.id !== leaving) return there;
  }
  const first = lists.channels.find((channel) => channel.id !== leaving);
  return first && { kind: "channel", id: first.id, name: first.name, members: 0 };
}

/** A conversation the sidebar shows, by its ID — a direct message's by its person's. */
function onSidebar(id: string, lists: { channels: Channel[]; talks: Person[]; groups: Group[] }): Conversation | undefined {
  const channel = lists.channels.find((one) => one.id === id);
  if (channel) return { kind: "channel", id, name: channel.name, members: 0 };
  const group = lists.groups.find((one) => one.id === id && !one.hidden);
  if (group) return { kind: "group", id, people: group.people, name: group.name };
  const person = lists.talks.find((one) => one.id === id && !one.hidden && one.conversation);
  return person && { kind: "dm", id: person.conversation!, person };
}
