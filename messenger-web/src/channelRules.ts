// Who may post, answer in threads, call everyone, begin a huddle and change
// the tabs in a channel, and what the reader may there.
import { useEffect, useSyncExternalStore } from "react";

import { callMethod } from "./api";
import type { ConversationPrefs, ConversationRestricted } from "./conversationsWire.generated";
import { listen } from "./liveBus";
import { unheard } from "./unheard";

export type Who = ConversationRestricted;
export type Prefs = ConversationPrefs;
/** What a channel's members do themselves, each by its rule: off, it is left to those who manage the channel. */
export type MemberAct = "can_archive" | "can_invite_external" | "can_manage_workflows" | "can_set_purpose" | "can_set_topic";
// mayCall: which of @here, @channel and @everyone the reader makes there; the others go as their words.
// mayAct: which of what its members do themselves the reader does (can_archive, can_set_topic…, ChannelActs.tsx).
export type ChannelRules = { prefs: Prefs; mayPost: boolean; mayThread: boolean; mayTab: boolean; mayCall: Record<string, boolean>; mayAct: Record<string, boolean> };

// Until they are read anyone may: the server says no to who may not.
const ANYONE: ChannelRules = { prefs: {}, mayPost: true, mayThread: true, mayTab: true, mayCall: {}, mayAct: {} };

// Those of the channels shown, read once for every part of the screen that
// goes by them — the messages, the tabs, the box, a thread — as the first of
// them shows it, and again as they change; what was read stays for the next.
type Kept = { rules: ChannelRules; shownBy: number; asked: number };
const kept = new Map<string, Kept>();
const drawn = new Set<() => void>();
const hear = (look: () => void) => (drawn.add(look), () => void drawn.delete(look));

function read(channel: string, one: Kept) {
  const turn = ++one.asked;
  void callMethod("conversations.rules", { channel }).then((answer) => {
    // quiet: what is known stands; the server says no to who may not.
    if (turn !== one.asked || !answer.ok) return;
    one.rules = {
      prefs: answer.prefs, mayPost: answer.may_post !== false, mayThread: answer.may_thread !== false, mayTab: answer.may_change_tabs !== false,
      mayCall: answer.may_call ?? {}, mayAct: answer.may_act ?? {},
    };
    drawn.forEach((look) => look());
  });
}

function follow(channel: string): () => void {
  const one = kept.get(channel) ?? { rules: ANYONE, shownBy: 0, asked: 0 };
  kept.set(channel, one);
  if (one.shownBy++ === 0) read(channel, one);
  return () => void one.shownBy--;
}

listen((event) => {
  const all = unheard(event, /^channel_rules_changed$/);
  if (!all && event.type !== "channel_rules_changed") return;
  for (const [channel, one] of kept) if (one.shownBy > 0 && (all || event.channel === channel)) read(channel, one);
});

/** Whether the reader does one of those there: anyone, until its rules say otherwise. */
export const acts = (rules: ChannelRules, act: MemberAct) => rules.mayAct[act] !== false;

export function useChannelRules(channel: string | undefined): ChannelRules {
  useEffect(() => (channel ? follow(channel) : undefined), [channel]);
  return useSyncExternalStore(hear, () => (channel ? kept.get(channel)?.rules : undefined) ?? ANYONE);
}
