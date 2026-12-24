// The bot's word to one writing where no one else will read it: the first
// message the reader sends in a channel with no other person in it (apps aside)
// brings, to them alone, "현재 #채널의 메시지는 귀하만 볼 수 있습니다." with
// Invite people and "This channel is just for me" — that one keeps it from
// coming back for the channel. Once a channel a session. A message that calls
// someone has its own word about them (OutsideNote.tsx).
import { useContext, useRef } from "react";

import { AT, channelTextOf } from "./channelMark";
import { callMethod, list } from "./api";
import type { Conversation, Person } from "./Frame";
import { useLive } from "./liveBus";
import { prefNow } from "./myPrefs";
import { sayAlone } from "./remind";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";

export function useAloneNote(t: Words, current: Conversation | null, me: Person | null) {
  const { users } = useContext(PeopleContext);
  const told = useRef(new Set<string>());
  useLive((event) => {
    if (event.type !== "message" || event.subtype || !me || event.user !== me.id) return;
    if (!current || current.kind !== "channel" || event.channel !== current.id || told.current.has(current.id)) return;
    if ((typeof event.thread_ts === "string" && event.thread_ts !== event.ts) || String(event.text ?? "").includes("<@")) return;
    if (prefNow("alone_channels").split(",").includes(current.id) || current.members > 6) return;
    told.current.add(current.id);
    const place = current;
    void callMethod("conversations.members", { channel: place.id }).then((answer) => {
      const people = (list(answer, "members") ?? []).filter((id) => !users[id]?.is_bot);
      if (answer.ok && people.length === 1 && people[0] === me.id) sayAlone(place.id, channelTextOf(place.id, t("aloneHere", { channel: AT }), place.name), { kind: "alone", channel: place.id, name: place.name });
    });
  });
}
