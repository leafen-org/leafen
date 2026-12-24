// A conversation's messages: days apart, one person's run of messages under one
// name, the lines the messenger writes, older and newer pages read as the list
// reaches its ends, and what came while the reader is further up, counted over
// it.
import { useEffect, useRef, useState, type ReactNode } from "react";

import { ReadFailed } from "./FailedLine";
import { pastLast } from "./focusPlaces";
import { DayLine, DayRows, type DayWays } from "./DayLine";
import * as I from "./icons";
import { Message, followsLast, when, type ShownMessage, type MessageActions } from "./Message";
import { useLinkAsks } from "./LinkAccessAsk";
import { newestThere, rowKey } from "./outgoing";
import { systemLines, worded } from "./SystemLine";
import { useListPlace } from "./useListPlace";
import { countsNew } from "./useReadStart";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { useCompact } from "./looksPrefs";
import { useNamed } from "./hidePeople";
import { aloudWords, SaidAloud } from "./SaidAloud";
import { useChannelLocked } from "./channelMark";
import "./messageKeys.css";

/** A read of a conversation that failed: why, where, and reading it again. */
export type ReadFailure = { why: string; at: "top" | "bottom"; again: () => void };

/** Where a conversation's new messages start: after which one, whether the
 * reader marked it so, and reading them all after all. */
export type NewFrom = { after: string; marked?: boolean; onRead: () => void };

export function MessageList(props: {
  t: Words;
  language: string;
  channelName: string;
  // An agent's code channel (its lines name it with no "#").
  codeChannel?: boolean;
  welcome: ReactNode;
  // What stands after the newest message, not one itself.
  after?: ReactNode;
  messages: ShownMessage[];
  // Whether the conversation's first message is shown (its welcome above
  // it), and reading the page before the oldest shown.
  start?: boolean;
  // A read that failed: said where its messages would be, with trying again.
  failure?: ReadFailure | null;
  onOlder?: () => Promise<void>;
  actions: MessageActions;
  names: Record<string, string>;
  scrollKey: string;
  highlight?: string;
  // A message to bring to the middle of the list once it is drawn (gone to
  // from elsewhere), whether newer messages are left to read below, and
  // reading them.
  jump?: { ts: string; n: number; top?: boolean };
  behind?: boolean;
  onNewer?: () => Promise<void>;
  // The newest message seen: the list in front of the reader, at its end.
  onSeen?: (ts: string) => void;
  // Not the open conversation's own list (the split view's): the reader at its end is not watching that one.
  apart?: boolean;
  // The read message the "새 항목" line comes after, and the line seen.
  newLine?: NewFrom;
  onLineSeen?: () => void;
  // The conversation shown, whose links the reader puts in it are asked
  // about (LinkAccessAsk), each question after its message.
  channel?: string;
}) {
  const { t, language, channelName, welcome, messages, actions, names, scrollKey, highlight, onOlder, jump, behind, onNewer } = props;
  // Its beginning is shown only when it is known to be reached.
  const start = props.start ?? false;
  const failed = props.failure;
  const failedLine = failed && <ReadFailed t={t} why={failed.why} words={t("readFailed")} onRetry={failed.again} />;
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const place = useListPlace({ messages, key: scrollKey, me: actions.me, start, behind: Boolean(behind), jump, onOlder, onNewer, onSeen: props.onSeen, apart: props.apart });
  // 환경설정 › 메시지 및 미디어 › 테마: 컴팩트 — no pictures, each line "time name words".
  const compact = useCompact();
  // 환경설정 › 비공개 및 가시성 › 숨긴 사람: their coming and going, as any
  // line naming them, says "name hidden"; what they write is covered
  // (Message.tsx).
  const named = useNamed(t, language, actions.me);
  const covered = named.covered;
  const asks = useLinkAsks({ t, channel: props.channel ?? "", me: actions.me ?? "", names, clock });
  // A private channel's lines name it with a lock, those before it was made so too.
  const locked = useChannelLocked(props.channel ?? "");
  // The newest message, told a screen reader as it comes (SaidAloud.tsx) —
  // of a person the reader hid, not: heard of nowhere, as no notice is.
  const newest = behind ? undefined : newestThere(messages);
  const ways = waysOf(messages, start, Boolean(behind));
  const days: { key: string; rows: ReactNode[] }[] = [{ key: "before", rows: [] }];
  let rows = days[0].rows;
  let lastDay = "";
  let last: ShownMessage | null = null;
  let lineDrawn = false;
  const drawLine = systemLines({ t, language, names: named.names(names), me: actions.me ?? "", channelName, channel: props.channel, code: props.codeChannel, locked, clock, actions,
    rootOf: (shown) => messages.find((one) => one.ts === shown.thread) });
  for (const message of messages) {
    // Who came or went is nothing to read (events.ts), nor what the reader wrote: no line before them.
    if (props.newLine && !lineDrawn && Number(message.ts) > Number(props.newLine.after) && countsNew(message, actions.me)) {
      rows.push(<NewLine key="new-line" t={t} onSeen={props.onLineSeen} />);
      lineDrawn = true;
    }
    const at = when(message.ts);
    const day = at.toDateString();
    if (day !== lastDay) {
      days.push({ key: day, rows: (rows = []) });
      rows.push(
        <DayLine key={`day-${day}`} t={t} language={language} at={at} ways={ways} />,
      );
      lastDay = day;
      last = null;
    }
    if (drawLine(message, rows)) {
      last = null;
      continue;
    }
    const shown = worded(t, names, message);
    const follows = followsLast(last, shown);
    rows.push(
      <Message
        key={rowKey(message)}
        t={t}
        language={language}
        message={shown}
        follows={follows}
        actions={actions}
        names={names}
        highlighted={highlight === message.ts}
        root={shown.subtype === "thread_broadcast" ? (messages.find((one) => one.ts === shown.thread) ?? shown.root) : undefined}
      />,
    );
    last = shown;
    // Asked of its links, the question stands right after it.
    const asked = asks.get(message.ts);
    if (asked) {
      rows.push(...asked);
      asks.delete(message.ts);
      last = null;
    }
  }
  return (
    <div className="m-list">
      <div className={`m-messages${compact ? " m-compact-theme" : ""}`} role="list" ref={place.box} onScroll={place.onScroll} onKeyDown={pastLast}>
        <div className="m-messages-end" />
        {failed?.at === "top" ? failedLine : start ? welcome : <div className="m-older" aria-busy="true" />}
        {days.map((one) => one.rows.length > 0 && <DayRows key={one.key}>{one.rows}</DayRows>)}
        {[...asks.values()].flat()}
        {!behind && props.after}
        {failed?.at === "bottom" ? failedLine : behind && <div className="m-older" aria-busy="true" />}
        <div ref={place.end} className="m-messages-foot" />
      </div>
      <SaidAloud
        key={scrollKey}
        newest={newest ? { ts: newest.ts, mine: newest.user === actions.me, words: covered(newest.user) ? "" : aloudWords(t, newest, names, actions.me) } : null}
      />
      {place.below === 0 && props.newLine?.marked && (
        <MarkedPill t={t} count={messages.filter((one) => !one.sending && Number(one.ts) > Number(props.newLine?.after) && countsNew(one, actions.me)).length} onClose={props.newLine.onRead} />
      )}
      {place.below > 0 && (
        <div className="m-new-below">
          <button type="button" onClick={place.toNew}>
            <I.ArrowDown size={14} />
            {t("newMessages", { count: place.below })}
          </button>
          <button type="button" aria-label={t("markAsRead")} onClick={place.dismiss}>
            <I.Close size={12} />
          </button>
        </div>
      )}
    </div>
  );
}

// Known only of what is read here: its newest day is what the menu's first line leads to already.
function waysOf(messages: ShownMessage[], start: boolean, behind: boolean): DayWays {
  const day = (one: ShownMessage | undefined) => (one ? when(one.ts).toDateString() : "");
  const now = new Date();
  const from = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1), name = from.toDateString();
  const first = messages[0], last = messages.at(-1);
  const read = start || (first !== undefined && when(first.ts) < from);
  return {
    yesterday: (behind || day(last) !== name) && (!read || messages.some((one) => day(one) === name)),
    beginning: !start || behind || day(first) !== day(last),
  };
}

/** The pill over a conversation a message was marked unread in: to the first
 * of its new messages, whichever way that is, or all of it read. */
function MarkedPill({ t, count, onClose }: { t: Words; count: number; onClose?: () => void }) {
  const own = useRef<HTMLDivElement>(null);
  const [above, setAbove] = useState(false);
  const lineOf = () => own.current?.parentElement?.querySelector<HTMLElement>('[data-ts="new-line"]');
  useEffect(() => {
    const line = lineOf();
    if (!line) return;
    const watch = new IntersectionObserver(([seen]) => seen && setAbove(!seen.isIntersecting && seen.boundingClientRect.top < (seen.rootBounds?.top ?? 0) + 1), { root: line.closest(".m-messages") });
    watch.observe(line);
    return () => watch.disconnect();
  }, [count]);
  if (count === 0) return null;
  return (
    <div className="m-new-below" ref={own}>
      <button type="button" onClick={() => lineOf()?.scrollIntoView({ block: "start" })}>
        {above ? <I.ArrowUp size={14} /> : <I.ArrowDown size={14} />}
        {t("newMessages", { count })}
      </button>
      <button type="button" aria-label={t("markAsRead")} onClick={onClose}>
        <I.Close size={12} />
      </button>
    </div>
  );
}

/** The "새 항목" line over what the reader hasn't read yet; seen, said. */
function NewLine({ t, onSeen }: { t: Words; onSeen?: () => void }) {
  const line = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const here = line.current;
    if (!here || !onSeen) return;
    const watch = new IntersectionObserver((seen) => seen.some((one) => one.isIntersecting) && (watch.disconnect(), onSeen()));
    watch.observe(here);
    return () => watch.disconnect();
  }, []);
  return (
    <div ref={line} className="m-new-line" data-ts="new-line" role="separator">
      <span>{t("newItems")}</span>
    </div>
  );
}
