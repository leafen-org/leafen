// A conversation's messages, as Slack shows them: days apart, one person's
// run of messages under one name, the lines the messenger writes, older and
// newer pages read as the list reaches its ends, and what came while the
// reader is further up, counted over it.
import { useEffect, useRef, type ReactNode } from "react";

import { ReadFailed } from "./FailedLine";
import { ReminderNoteView } from "./ReminderNote";
import { DayLine } from "./DayLine";
import { EmojiWords } from "./EmojiFace";
import { HuddleLine } from "./huddle/HuddleBits";
import * as I from "./icons";
import { Message, followsLast, when, type ShownMessage, type MessageActions } from "./Message";
import { useLinkAsks } from "./LinkAccessAsk";
import { broadcast } from "./liveBus";
import { useListPlace } from "./useListPlace";
import type { Word, Words } from "./words";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { clockShape } from "./myPrefs";
import { useMyPref } from "./myPrefs";
import { useHiddenPeople } from "./hidePeople";
import { SaidAloud } from "./SaidAloud";
import { unseenName } from "./UserMention";

/** A read of a conversation that failed: why, where, and reading it again. */
// The lines Slack writes in a channel in the reader's language.
const CHANNEL_LINES: Record<string, Word> = {
  channel_convert_to_private: "lineMadePrivate",
  channel_convert_to_public: "lineMadePublic",
  channel_posting_permissions: "linePostingChanged",
};

export type ReadFailure = { why: string; at: "top" | "bottom"; again: () => void };

export function MessageList(props: {
  t: Words;
  language: string;
  channelName: string;
  welcome: ReactNode;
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
  // The read message the "새 항목" line comes after, and the line seen.
  newLine?: string;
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
  const place = useListPlace({ messages, key: scrollKey, me: actions.me, start, behind: Boolean(behind), jump, onOlder, onNewer, onSeen: props.onSeen });
  // 환경설정 › 메시지 및 미디어 › 테마: 컴팩트 — no pictures, each line "time name words".
  const compact = useMyPref("message_theme") === "compact";
  // 환경설정 › 비공개 및 가시성 › 숨긴 사람: nothing is said of their coming
  // and going; what they write is covered (Message.tsx).
  const hiddenPeople = useHiddenPeople();
  const asks = useLinkAsks({ t, channel: props.channel ?? "", me: actions.me ?? "", names, clock });
  // The newest message, told a screen reader as it comes (SaidAloud.tsx).
  const newest = messages.length > 0 && !behind ? messages[messages.length - 1]! : null;
  const rows: ReactNode[] = [];
  let lastDay = "";
  let last: ShownMessage | null = null;
  let lineDrawn = false;
  const came: { same: string; names: string[]; row: ReactNode } = { same: "", names: [], row: null };
  for (const message of messages) {
    // Who came or went is nothing to read (events.ts): no line before them.
    const moved = message.subtype === "channel_join" || message.subtype === "channel_leave";
    if (moved && message.user !== actions.me && hiddenPeople.includes(message.user)) continue;
    if (props.newLine && !lineDrawn && !moved && Number(message.ts) > Number(props.newLine) && message.user !== actions.me) {
      rows.push(<NewLine key="new-line" t={t} onSeen={props.onLineSeen} />);
      lineDrawn = true;
    }
    const at = when(message.ts);
    const day = at.toDateString();
    if (day !== lastDay) {
      rows.push(
        <DayLine key={`day-${day}`} t={t} language={language} at={at} />,
      );
      lastDay = day;
      last = null;
    }
    if (moved) {
      // Those who came one after another, or were added by the same person,
      // in one line, as Slack's.
      const same = message.subtype + (message.inviter ?? "");
      const name = names[message.user] || message.name;
      if (came.same === same && came.row && rows.at(-1) === came.row) {
        rows.pop();
        came.names.push(name);
      } else Object.assign(came, { same, names: [name] });
      came.row = (
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Person size={16} /></span>
          <span>{cameWords(t, language, message, came.names, message.inviter ? names[message.inviter] || message.inviter : "", channelName)}</span>
          <span className="m-time">{clock.format(at)}</span>
        </div>
      );
      rows.push(came.row);
      last = null;
      continue;
    }
    if (message.subtype === "canvas_update") {
      // A canvas tab's update, as Slack's line says it: who, and the canvas.
      const who = (message.editors ?? message.user ?? "").split(",").filter(Boolean).map((id) => names[id] || id).join(", ");
      const [before, after] = t("canvasUpdated", { name: who, canvas: "\u0000" }).split("\u0000");
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Canvas size={16} /></span>
          <span>
            {before}
            <button type="button" className="m-canvas-chip" onClick={() => broadcast({ type: "open_canvas", file: message.canvas })}>
              <I.Canvas size={14} /><EmojiWords text={message.canvas_title || t("untitled")} />
            </button>
            {after}
          </span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "retention_changed") {
      // A conversation's message history changed: who set it, and to what.
      const name = names[message.user] || message.name || message.user;
      const days = message.retention_days ?? "";
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Clock size={16} /></span>
          <span>{days === "default" ? t("retentionChangedDefault", { name }) : days === "0" ? t("retentionChangedAll", { name }) : t("retentionChangedDays", { name, count: Number(days) })}</span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "huddle_thread" && message.room) {
      const room = message.room;
      rows.push(
        <div key={message.ts} className="m-huddle-message" role="listitem" data-ts={message.ts}>
          <HuddleLine t={t} room={room} channel={room.channels[0] ?? ""} me={actions.me} names={names} when={clock.format(at)} />
          {(message.replyCount ?? 0) > 0 && actions.onThread && (
            <button type="button" className="m-thread-link" onClick={() => actions.onThread?.(message.ts)}>
              <span className="m-thread-count">{message.replyCount === 1 ? t("oneReply") : t("replies", { count: message.replyCount ?? 0 })}</span>
            </button>
          )}
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "channel_archive" || message.subtype === "channel_unarchive") {
      // Slack says these in the screen's language, unlike the topic's.
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Archive size={16} /></span>
          <span>{t(message.subtype !== "channel_archive" ? "unarchivedLine" : message.frozen ? "frozenLine" : "archivedLine", { name: names[message.user] || message.name, channel: channelName })}</span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "mpim_name") {
      // As Slack's, in English on every screen.
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Bubbles size={16} /></span>
          <span>{`${names[message.user] || message.name} ${message.text}`}</span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype && CHANNEL_LINES[message.subtype]) {
      // A channel made private or public, or its posting rule changed: in
      // the reader's language, as Slack's — "**…**" bold, a lone "*" as it
      // shows (Slack's Korean line keeps it).
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Hash size={16} /></span>
          <span>
            {`${names[message.user] || message.name} `}
            {t(CHANNEL_LINES[message.subtype]!).split(/(\*\*[^*]+\*\*)/).map((part, at) =>
              part.startsWith("**") && part.endsWith("**") ? <strong key={at}>{part.slice(2, -2)}</strong> : part,
            )}
          </span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "channel_topic" || message.subtype === "channel_purpose" || message.subtype === "channel_name") {
      // Slack leaves these lines in English on every screen, its message's
      // words after the person's name.
      const said =
        message.subtype === "channel_name"
          ? `renamed the channel from \u201c${message.fields?.old_name ?? ""}\u201d to \u201c${message.fields?.name ?? ""}\u201d.`
          : message.text;
      rows.push(
        <div key={message.ts} className="m-system" role="listitem">
          <span className="m-system-icon"><I.Hash size={16} /></span>
          <span>{`${names[message.user] || message.name} ${said}`}</span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "channel_teams") {
      // A channel put in other workspaces: Slack says it in its own name, in
      // English on every screen, the person who did it named first.
      rows.push(
        <div key={message.ts} className="m-message" role="listitem">
          <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
          <div>
            <span className="m-sender">{t("systemName")}</span>
            <span className="m-time">{clock.format(at)}</span>
            <div className="m-text"><span className="m-mention">@{names[message.user] || message.name}</span> {message.text}</div>
          </div>
        </div>,
      );
      last = null;
      continue;
    }
    if (message.subtype === "ephemeral") {
      rows.push(
        <div key={message.ts} className="m-message m-ephemeral" role="listitem">
          <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
          <div>
            <div className="m-ephemeral-head">{t("onlyYou")}</div>
            <span className="m-sender">{t("systemName")}</span>
            <span className="m-time">{clock.format(at)}</span>
            <div className="m-text">{message.text}</div>
            {message.note && <ReminderNoteView t={t} note={message.note} ts={message.ts} />}
          </div>
        </div>,
      );
      last = null;
      continue;
    }
    // A newcomer's arrival, as Slack's: a message of theirs, in words the
    // server leaves to the screen.
    const shown = message.subtype === "joiner_notification_for_inviter" ? { ...message, text: t("joinedByInvite", { name: names[message.user] || message.name }) } : message;
    const follows = followsLast(last, shown);
    rows.push(
      <Message
        key={message.ts}
        t={t}
        language={language}
        message={shown}
        follows={follows}
        actions={actions}
        names={names}
        highlighted={highlight === message.ts}
        root={shown.subtype === "thread_broadcast" ? messages.find((one) => one.ts === shown.thread) : undefined}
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
      <div className={`m-messages${compact ? " m-compact-theme" : ""}`} role="list" ref={place.box} onScroll={place.onScroll}>
        <div className="m-messages-end" />
        {failed?.at === "top" ? failedLine : start ? welcome : <div className="m-older" aria-busy="true" />}
        {rows}
        {[...asks.values()].flat()}
        {failed?.at === "bottom" ? failedLine : behind && <div className="m-older" aria-busy="true" />}
        <div ref={place.end} className="m-messages-foot" />
      </div>
      <SaidAloud
        key={scrollKey}
        newest={newest && { ts: newest.ts, mine: newest.user === actions.me, words: `${newest.name}: ${newest.text.replace(/<@(\w+)(?:\|[^>]*)?>/g, (_, id: string) => `@${names[id] ?? unseenName()}`)}` }}
      />
      {place.below > 0 && (
        <div className="m-new-below">
          <button type="button" onClick={place.toNew}>
            <I.Caret size={14} />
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

// Who came or went, up to three by name: "A 님, B가 #…에 참여했습니다."
function cameWords(t: Words, language: string, message: ShownMessage, names: string[], inviter: string, channel: string): string {
  const named = names.length > 3 ? names.slice(0, 2) : names;
  const name = language.startsWith("ko") ? named.join(" 님, ") : new Intl.ListFormat(language, { type: "conjunction" }).format(named);
  const more = names.length - named.length;
  if (message.subtype === "channel_leave") return t("leftChannel", { name: names.join(language.startsWith("ko") ? " 님, " : ", "), channel });
  if (more > 0) return t(inviter ? "addedMore" : "joinedMore", { name: named.join(language.startsWith("ko") ? " 님, " : ", "), count: more, inviter, channel });
  return t(inviter ? "addedBy" : "joined", { name, inviter, channel });
}

/** Slack's "새 항목" line over what the reader hasn't read yet; seen, said. */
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
