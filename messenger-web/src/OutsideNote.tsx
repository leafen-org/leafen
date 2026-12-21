// The word to one who mentioned someone who isn't in the channel, as
// Slack's: to them alone, under the message or in its thread, "내가 @이름
// 님을 멘션했지만, 해당 멤버가 이 채널에 없습니다." with Add, Dismiss and
// Don't show again — the last kept for the channel, and turned back on in
// its settings (ChannelHabits.tsx). Apps and people gone aren't told of.
import { useContext, useRef } from "react";

import { callMethod, list } from "./api";
import type { Conversation, Person } from "./Frame";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { useLive } from "./liveBus";
import { prefNow } from "./myPrefs";
import { sayAlone } from "./remind";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

const SENT = new Set(["", "file_share", "me_message", "thread_broadcast"]);

export function useOutsideNote(t: Words, current: Conversation | null, closed: boolean, me: Person | null) {
  const { users } = useContext(PeopleContext);
  const guest = useGuest();
  const frontline = useFrontline();
  const told = useRef(new Set<string>());
  useLive((event) => {
    if (event.type !== "message" || !me || event.user !== me.id || !SENT.has(String(event.subtype ?? ""))) return;
    if (current?.kind !== "channel" || event.channel !== current.id || told.current.has(String(event.ts))) return;
    const named = [...new Set([...String(event.text ?? "").matchAll(/<@([A-Z0-9]+)(?:\|[^>]*)?>/g)].map((one) => one[1]!))]
      .filter((id) => id !== me.id && users[id] && !users[id].is_bot && !users[id].deleted);
    if (named.length === 0 || !mayAddAndLeave(guest, { is_private: closed }, frontline) || prefNow("unsuggested_channels").split(",").includes(current.id)) return;
    told.current.add(String(event.ts));
    const channel = current.id;
    const thread = typeof event.thread_ts === "string" && event.thread_ts !== event.ts ? event.thread_ts : undefined;
    void callMethod("conversations.members", { channel }).then((answer) => {
      const there = answer.ok && list<string>(answer, "members");
      const outside = there ? named.filter((id) => !there.includes(id)) : [];
      if (outside.length === 0) return;
      sayAlone(channel, t(closed ? "outsideMentionPrivate" : "outsideMention", { people: outside.map((id) => `<@${id}>`).join(", ") }), { kind: "outside", channel, users: outside, thread }, thread);
    });
  });
}
