// Where the messenger opens with no address saying, and the places opened
// lately, for ⌘K's list.
import { useEffect } from "react";

import type { Conversation } from "./Frame";
import type { PageState } from "./Pages";
import { nameOrder } from "./nameOrder";
import { keepRecent } from "./QuickSearch";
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
 * now among those opened lately. */
export function useRecentPlaces(current: Conversation | null, page: PageState | null) {
  useEffect(() => {
    if (current) keepRecent({ kind: "conversation", id: current.kind === "dm" ? current.person.id : current.id });
  }, [current?.id]);
  useEffect(() => {
    if (page && page.kind !== "given") keepRecent({ kind: "page", page: page.kind });
  }, [page?.kind]);
}
