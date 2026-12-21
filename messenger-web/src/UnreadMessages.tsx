// One conversation's messages on the Unreads page (UnreadsPage.tsx), the
// oldest first, from where the reader last read: read as the conversation
// comes near the screen and on to its end as the reader scrolls, as Slack's
// — no "show more" —, one person's run under one name as in the
// conversation itself, and what comes while the page is open added below.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { callMethod, list } from "./api";
import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import { DayLine } from "./DayLine";
import { ReadFailed } from "./FailedLine";
import { conversationName, type Conversation } from "./Frame";
import { useLive } from "./liveBus";
import { followsLast, Message, type MessageActions, type ShownMessage } from "./Message";
import { clockShape } from "./myPrefs";
import { shownOf, type RawMessage } from "./raw";
import { ReadEnd } from "./ReadEnd";
import { systemLines, worded } from "./SystemLine";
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
  // Days apart, the messenger's own lines as the conversation has them, and
  // one person's run of messages under one name.
  const drawLine = systemLines({
    t, language, names, me: actions.me ?? "", channelName: conversationName(props.place), clock: new Intl.DateTimeFormat(language, clockShape()), onThread: actions.onThread,
  });
  const rows: ReactNode[] = [];
  let day = "";
  let last: ShownMessage | null = null;
  for (const message of read.items) {
    const at = new Date(Number(message.ts) * 1000);
    if (at.toDateString() !== day) {
      rows.push(<DayLine key={`day-${at.toDateString()}`} t={t} language={language} at={at} />);
      day = at.toDateString();
      last = null;
    }
    if (drawLine(message, rows)) {
      last = null;
      continue;
    }
    const said = worded(t, names, message);
    rows.push(<Message key={message.ts} t={t} language={language} message={said} follows={followsLast(last, said)} actions={actions} names={names} />);
    last = said;
  }
  return (
    <div ref={own} aria-busy={!read.known && !read.why}>
      {rows}
      {read.why ? <ReadFailed t={t} why={read.why} words={t("unreadsFailed")} onRetry={read.again} /> : near && <ReadEnd t={t} read={read} words={t("unreadsFailed")} />}
    </div>
  );
}
