// Who may post, answer in threads, call everyone and begin a huddle in a
// channel, and what the reader may there.
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { useLive } from "./liveBus";

export type Who = { type?: string[]; user?: string[]; subteam?: string[] };
export type Prefs = { who_can_post?: Who; can_thread?: Who; can_huddle?: { enabled: boolean }; enable_at_here?: { enabled: boolean }; enable_at_channel?: { enabled: boolean } };
export type ChannelRules = { prefs: Prefs; mayPost: boolean; mayThread: boolean };

// Until they are read anyone may: the server says no to who may not.
const ANYONE: ChannelRules = { prefs: {}, mayPost: true, mayThread: true };

export function useChannelRules(channel: string | undefined): ChannelRules {
  const [read, setRead] = useState<{ channel: string; rules: ChannelRules }>({ channel: "", rules: ANYONE });
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    if (!channel) return;
    let alive = true;
    void callMethod("conversations.rules", { channel }).then((answer) => {
      if (alive && answer.ok) setRead({ channel, rules: { prefs: answer.prefs as Prefs, mayPost: answer.may_post !== false, mayThread: answer.may_thread !== false } });
    });
    return () => {
      alive = false;
    };
  }, [channel, turn]);
  useLive((event) => {
    if ((event.type === "channel_rules_changed" && event.channel === channel) || event.type === "hello") setTurn((now) => now + 1);
  });
  return read.channel === channel ? read.rules : ANYONE;
}
