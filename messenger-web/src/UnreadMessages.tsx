// One conversation's messages on the Unreads page (UnreadsPage.tsx), the
// oldest first, from where the reader last read: read as the conversation
// comes near the screen and on to its end as the reader scrolls — no "show
// more" —, one person's run under one name as in the conversation itself; what
// comes while the page is open waits to be asked for (unreadsTaken.ts).
import { useEffect, useRef, useState, type ReactNode } from "react";

import { callMethod, list } from "./api";
import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import { DayName } from "./DayLine";
import { ReadFailed } from "./FailedLine";
import { conversationName, type Conversation } from "./Frame";
import { broadcast, useLive } from "./liveBus";
import { followsLast, Message, type MessageActions, type ShownMessage } from "./Message";
import { clockShape } from "./myPrefs";
import { shownOf, withRepliesOf, type RawMessage } from "./raw";
import { ReadEnd } from "./ReadEnd";
import { systemLines, worded } from "./SystemLine";
import { useChannelLocked } from "./channelMark";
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

export function UnreadMessages(props: {
  t: Words; language: string; names: Record<string, string>; id: string; place: Conversation; code?: boolean; from: string; until?: number; actionsIn: ActionsIn;
}) {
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
      // What came since the page was filled waits to be asked for.
      const until = props.until || Infinity;
      return { items: items.filter((one) => Number(one.ts) <= until).map(shown), next: answer.has_more === true ? items.at(-1)?.ts ?? "" : "" };
    }));
  const change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) =>
    read.put((now) => now.flatMap((one) => (one.ts === ts ? [how(one)].filter((next): next is ShownMessage => next !== null) : [one])));
  useLive((event) => {
    if (event.type !== "message" || event.channel !== id || !read.known) return;
    const raw = event as unknown as RawMessage;
    if (raw.subtype === "message_changed") {
      const changed = (event as unknown as MessageChangedEvent).message as RawMessage;
      change(changed.ts, () => shown(changed));
    } else if (raw.subtype === "message_deleted") {
      const { deleted_ts: gone, thread } = event as unknown as MessageDeletedEvent;
      change(gone, () => null);
      if (thread) change(thread.ts, (old) => withRepliesOf(old, thread as RawMessage));
    }
  });
  const actions = props.actionsIn(props.place, change);
  const locked = useChannelLocked(props.place.kind === "channel" ? props.id : "");
  // Days apart, the messenger's own lines as the conversation has them, and
  // one person's run of messages under one name.
  const drawLine = systemLines({
    t, language, names, me: actions.me ?? "", channelName: conversationName(props.place), code: props.code, locked, clock: new Intl.DateTimeFormat(language, clockShape()), actions,
    channel: id, onView: () => broadcast({ type: "open_message", channel: id }),
  });
  const rows: ReactNode[] = [];
  let day = "";
  let last: ShownMessage | null = null;
  for (const message of read.items) {
    const at = new Date(Number(message.ts) * 1000);
    if (at.toDateString() !== day) {
      // Today's alone go without a day.
      if (day || at.toDateString() !== new Date().toDateString()) rows.push(<DayName key={`day-${at.toDateString()}`} t={t} language={language} at={at} />);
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
    <div ref={own} className="m-unreads-said" aria-busy={!read.known && !read.why}>
      {rows}
      {read.why ? <ReadFailed t={t} why={read.why} words={t("unreadsFailed")} onRetry={read.again} /> : near && <ReadEnd t={t} read={read} words={t("unreadsFailed")} />}
    </div>
  );
}
