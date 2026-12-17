// One conversation's messages on the Unreads page (UnreadsPage.tsx), the
// oldest first, from where the reader last read: read as the conversation
// comes near the screen and on to its end as the reader scrolls, as Slack's
// — no "show more" —, one person's run under one name as in the
// conversation itself, and what comes while the page is open added below.
import { useEffect, useRef, useState } from "react";

import { callMethod, list } from "./api";
import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import { DayLine } from "./DayLine";
import { ReadFailed } from "./FailedLine";
import type { Conversation } from "./Frame";
import { useLive } from "./liveBus";
import { followsLast, Message, type MessageActions, type ShownMessage } from "./Message";
import { shownOf, type RawMessage } from "./raw";
import { ReadEnd } from "./ReadEnd";
import { useRead } from "./useRead";
import type { Words } from "./words";

export type ActionsIn = (place: Conversation, change: (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void) => MessageActions;

// How many conversations are read at once.
const AT_ONCE = 4;
const queue: (() => void)[] = [];
let going = 0;

async function inTurn<T>(work: () => Promise<T>): Promise<T> {
  if (going >= AT_ONCE) await new Promise<void>((go) => queue.push(go));
  going++;
  try {
    return await work();
  } finally {
    going--;
    queue.shift()?.();
  }
}

export function UnreadMessages(props: { t: Words; language: string; names: Record<string, string>; id: string; place: Conversation; from: string; actionsIn: ActionsIn }) {
  const { t, language, names, id } = props;
  // From where it was read as it came here.
  const from = useRef(Number(props.from) > 0 ? props.from : "0.000001").current;
  const [near, setNear] = useState(false);
  const own = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const watch = new IntersectionObserver((seen) => seen.some((one) => one.isIntersecting) && (watch.disconnect(), setNear(true)), { root: own.current?.closest(".m-unreads-list") ?? null, rootMargin: "600px 0px" });
    if (own.current) watch.observe(own.current);
    return () => watch.disconnect();
  }, []);
  const shown = (raw: RawMessage) => shownOf(raw, names);
  const read = useRead<ShownMessage>(near ? id : "", (cursor) =>
    inTurn(async () => {
      const answer = await callMethod("conversations.history", { channel: id, oldest: cursor || from, limit: "50" });
      const page = list<RawMessage>(answer, "messages");
      if (!page) return { why: answer.ok ? "network" : answer.error };
      const items = [...page].reverse();
      return { items: items.map(shown), next: answer.has_more === true ? items.at(-1)?.ts ?? "" : "" };
    }));
  const change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    read.put((now) => now.flatMap((one) => (one.ts === ts ? [how(one)].filter((next): next is ShownMessage => next !== null) : [one])));
  useLive((event) => {
    if (event.type !== "message" || event.channel !== id || !read.known) return;
    const raw = event as unknown as RawMessage;
    if (raw.subtype === "message_changed") {
      const changed = (event as unknown as MessageChangedEvent).message as RawMessage;
      change(changed.ts, () => shown(changed));
    } else if (raw.subtype === "message_deleted") change((event as unknown as MessageDeletedEvent).deleted_ts, () => null);
    else if (!event.hidden && !read.left && !(raw.thread_ts && raw.thread_ts !== raw.ts && raw.subtype !== "thread_broadcast"))
      read.put((now) => (now.some((one) => one.ts === raw.ts) ? now : [...now, shown(raw)]));
  });
  const actions = props.actionsIn(props.place, change);
  const day = (ts: string) => new Date(Number(ts) * 1000);
  return (
    <div ref={own} aria-busy={!read.known && !read.why}>
      {read.items.map((message, index) => {
        const before = read.items[index - 1];
        const newDay = !before || day(message.ts).toDateString() !== day(before.ts).toDateString();
        return (
          <div key={message.ts}>
            {newDay && <DayLine t={t} language={language} at={day(message.ts)} />}
            <Message t={t} language={language} message={message} follows={followsLast(newDay ? null : before ?? null, message)} actions={actions} names={names} />
          </div>
        );
      })}
      {read.why ? <ReadFailed t={t} why={read.why} words={t("unreadsFailed")} onRetry={read.again} /> : near && <ReadEnd t={t} read={read} />}
    </div>
  );
}
