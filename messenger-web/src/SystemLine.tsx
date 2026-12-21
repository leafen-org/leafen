// The lines the messenger writes in a conversation by itself, as Slack words
// and draws them: who came and went, a canvas updated, the message history
// changed, a huddle (one begun in a thread too), an archive, a name, a topic, posting rules, what is
// said to one person alone. A conversation's list and the unread messages
// draw them here alike, so one is never a message with no words.
import { shownFileName } from "@leafen/shared-web/fileNames";
import type { ReactNode } from "react";

import { EmojiWords } from "./EmojiFace";
import { HuddleInThreadLine, HuddleLine } from "./huddle/HuddleBits";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { when, type ShownMessage } from "./Message";
import { ARRIVED } from "./MessageParts";
import { OwnWords, RichBlocks } from "./MessageText";
import { ReminderNoteView } from "./ReminderNote";
import { richBlocks } from "./richtext";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import type { Word, Words } from "./words";

// The lines Slack writes in a channel in the reader's language.
const CHANNEL_LINES: Record<string, Word> = {
  channel_convert_to_private: "lineMadePrivate",
  channel_convert_to_public: "lineMadePublic",
  channel_posting_permissions: "linePostingChanged",
};

/** What the messenger says to the reader alone, in a conversation or a thread. */
export function AloneLine({ t, message, who, time }: { t: Words; message: ShownMessage; who: { names: Record<string, string>; me: string }; time: string }) {
  return (
    <div className="m-message m-ephemeral" role="listitem">
      <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
      <div>
        <div className="m-ephemeral-head">{t("onlyYou")}</div>
        <span className="m-sender">{t("systemName")}</span>
        <span className="m-time">{time}</span>
        <div className="m-text">
          {/* The messenger's own words, set out in blocks where it gives them (a channel's template ready). */}
          {richBlocks(message.blocks).length > 0 ? <RichBlocks blocks={richBlocks(message.blocks)} names={who.names} me={who.me} /> : <OwnWords text={message.text} who={who} />}
        </div>
        {message.note && <ReminderNoteView t={t} note={message.note} ts={message.ts} />}
      </div>
    </div>
  );
}

/**
 * Draws the messenger's own lines among a list's rows, each conversation's
 * list its own: whether a message was one. Those who came one after another
 * share a line.
 */
export function systemLines(o: {
  t: Words;
  language: string;
  names: Record<string, string>;
  me: string;
  channelName: string;
  clock: Intl.DateTimeFormat;
  onThread?: (ts: string) => void;
  // The message a reply's thread began with, where the list has it.
  rootOf?: (message: ShownMessage) => ShownMessage | undefined;
}): (message: ShownMessage, rows: ReactNode[]) => boolean {
  const { t, language, names, channelName, clock } = o;
  const came: { same: string; names: string[]; row: ReactNode } = { same: "", names: [], row: null };
  return (message, rows) => {
    const at = when(message.ts);
    if (message.subtype === "channel_join" || message.subtype === "channel_leave") {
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
      return true;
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
              <I.Canvas size={14} /><EmojiWords text={shownFileName(message.canvas_title ?? "") || t("untitled")} />
            </button>
            {after}
          </span>
          <span className="m-time">{clock.format(at)}</span>
        </div>,
      );
      return true;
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
      return true;
    }
    if (message.subtype === "huddle_thread" && message.room) {
      const room = message.room;
      rows.push(
        <div key={message.ts} className="m-huddle-message" role="listitem" data-ts={message.ts}>
          <HuddleLine t={t} room={room} channel={room.channels[0] ?? ""} me={o.me} names={names} when={clock.format(at)} />
          {(message.replyCount ?? 0) > 0 && o.onThread && (
            <button type="button" className="m-thread-link" onClick={() => o.onThread?.(message.ts)}>
              <span className="m-thread-count">{message.replyCount === 1 ? t("oneReply") : t("replies", { count: message.replyCount ?? 0 })}</span>
            </button>
          )}
        </div>,
      );
      return true;
    }
    if (message.subtype === "thread_broadcast" && message.room) {
      rows.push(
        <HuddleInThreadLine key={message.ts} t={t} room={message.room} root={o.rootOf?.(message) ?? message.root} names={names} me={o.me} when={clock.format(at)} ts={message.ts}
          onOpen={() => o.onThread?.(message.thread ?? "")} />,
      );
      return true;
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
      return true;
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
      return true;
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
      return true;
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
      return true;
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
      return true;
    }
    if (message.subtype === "ephemeral") {
      rows.push(<AloneLine key={message.ts} t={t} message={message} who={{ names, me: o.me }} time={clock.format(at)} />);
      return true;
    }
    return false;
  };
}

/** A message as a list shows its words: a newcomer's arrival, which the
 * server leaves to the screen to say. */
export const worded = (t: Words, names: Record<string, string>, message: ShownMessage): ShownMessage =>
  message.subtype === ARRIVED ? { ...message, text: t("joinedByInvite", { name: names[message.user] || message.name }) } : message;

// Who came or went, up to three by name: "A 님, B가 #…에 참여했습니다."
function cameWords(t: Words, language: string, message: ShownMessage, names: string[], inviter: string, channel: string): string {
  const named = names.length > 3 ? names.slice(0, 2) : names;
  const name = language.startsWith("ko") ? named.join(" 님, ") : new Intl.ListFormat(language, { type: "conjunction" }).format(named);
  const more = names.length - named.length;
  if (message.subtype === "channel_leave") return t("leftChannel", { name: names.join(language.startsWith("ko") ? " 님, " : ", "), channel });
  if (more > 0) return t(inviter ? "addedMore" : "joinedMore", { name: named.join(language.startsWith("ko") ? " 님, " : ", "), count: more, inviter, channel });
  return t(inviter ? "addedBy" : "joined", { name, inviter, channel });
}
