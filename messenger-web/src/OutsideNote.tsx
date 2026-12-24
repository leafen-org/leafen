// The word to one who mentioned someone who isn't in the channel: to them
// alone, under the message or in its thread, "내가 @이름 님을 멘션했지만, 해당
// 멤버가 이 채널에 없습니다." with Add, Dismiss and Don't show again — the last
// kept for the channel, and turned back on in its settings (ChannelHabits.tsx).
// Of an app the note is its own, with Add and Dismiss: added, it hears the
// mention it missed. People gone aren't told of.
import { useContext, useRef } from "react";

import { callMethod, list } from "./api";
import type { Conversation, Person } from "./Frame";
import { mayAddAndLeave, useFrontline, useGuest } from "./guest";
import { useLive } from "./liveBus";
import { prefNow } from "./myPrefs";
import { sayAlone } from "./remind";
import { PeopleContext } from "./usePeople";
import type { Words } from "./words";
import { listed } from "./namesSaid";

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
      .filter((id) => id !== me.id && users[id] && !users[id].deleted && (!users[id].is_bot || users[id].profile?.api_app_id));
    if (named.length === 0 || !mayAddAndLeave(guest, { is_private: closed }, frontline)) return;
    const quiet = prefNow("unsuggested_channels").split(",").includes(current.id);
    told.current.add(String(event.ts));
    const channel = current.id;
    const thread = typeof event.thread_ts === "string" && event.thread_ts !== event.ts ? event.thread_ts : undefined;
    void callMethod("conversations.members", { channel }).then((answer) => {
      const there = answer.ok && list<string>(answer, "members");
      const away = there ? named.filter((id) => !there.includes(id)) : [];
      const apps = away.filter((id) => users[id]?.is_bot), outside = quiet ? [] : away.filter((id) => !users[id]?.is_bot);
      const said = (ids: string[]) => listed(ids.map((id) => `<@${id}>`));
      if (apps.length > 0) sayAlone(channel, t("outsideApp", { count: apps.length, apps: said(apps) }), { kind: "outsideApp", channel, users: apps, ts: String(event.ts), thread }, thread);
      if (outside.length === 0) return;
      sayAlone(channel, t(closed ? "outsideMentionPrivate" : "outsideMention", { count: outside.length, people: said(outside) }), { kind: "outside", channel, users: outside, thread }, thread);
    });
  });
}
