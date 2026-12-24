// The lines the messenger writes in a conversation by itself: who came and
// went, a canvas updated, the message history changed, a huddle (one begun in a
// thread too), an archive, a name, a topic, posting rules, what is said to one
// person alone. A conversation's list and the unread messages draw them here
// alike, so one is never a message with no words; each is one to point at, as
// a message is (LineRow.tsx).
import { shownFileName } from "@leafen/shared-web/fileNames";
import { Fragment, type ReactNode } from "react";

import { AddedViews, openAgentView } from "./AgentViewCards";
import { viewMark, viewWords } from "./AgentViews";
import { AT, ChannelWords } from "./channelMark";
import { bridgeWords } from "./BridgeLine";
import { conversationLine } from "./conversationLine";
import { EmojiWords } from "./EmojiFace";
import { HuddleInThreadLine, HuddleLine } from "./huddle/HuddleBits";
import * as I from "./icons";
import { HUDDLE, LineRow } from "./LineRow";
import { broadcast } from "./liveBus";
import { when, type MessageActions, type ShownMessage } from "./Message";
import { ARRIVED } from "./MessageParts";
import { OwnWords, RichBlocks } from "./MessageText";
import { ReminderNoteView } from "./ReminderNote";
import { richBlocks } from "./richtext";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { boldWords, sentencePlaces } from "@leafen/shared-web/sentencePlaces";
import { unseenName } from "./UserMention";
import { inLine, sentences, type Word, type Words } from "./words";
import { listed, namesTogether } from "./namesSaid";

// Where the one who did it is named in a line's words.
const WHO = "\u0001";

// The lines written in a channel in the reader's language.
const CHANNEL_LINES: Record<string, Word> = {
  channel_convert_to_private: "lineChannelPrivate",
  channel_convert_to_public: "lineChannelPublic",
  channel_posting_permissions: "linePostingRule",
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
 * share a line, and so do those someone brought in right after they came.
 */
export function systemLines(o: {
  t: Words;
  language: string;
  names: Record<string, string>;
  me: string;
  channelName: string;
  // The conversation, whose tabs a line of them opens; what opens one where its tabs aren't shown.
  channel?: string;
  onView?: (view: string) => void;
  // An agent's code channel, named in its lines as it is, with no "#"; a
  // private channel, with a lock in its place (channelMark.tsx).
  code?: boolean;
  locked?: boolean;
  clock: Intl.DateTimeFormat;
  // What can be done with a line; its thread opened.
  actions?: MessageActions;
  // The message a reply's thread began with, where the list has it.
  rootOf?: (message: ShownMessage) => ShownMessage | undefined;
}): (message: ShownMessage, rows: ReactNode[]) => boolean {
  const { t, language, names, channelName, code, clock, actions } = o;
  const onThread = actions?.onThread;
  const named = (said: string, plain = code) => <ChannelWords said={said} name={channelName} locked={o.locked} marking={plain ? "none" : "said"} />;
  const doer = (message: ShownMessage) => names[message.user] || message.name;
  // A line in the reader's language, or, one it has no words for, as the server says it.
  const told = (message: ShownMessage) => conversationLine(t, { ...message.fields, subtype: message.subtype, text: message.text }, doer(message)) ?? inLine(`${doer(message)} ${message.text}`);
  // The line one after another came in: who came by themselves, and whom someone (by) brought in after.
  const came = { going: "", own: [] as string[], by: "", brought: [] as string[], all: [] as ShownMessage[], row: null as ReactNode };
  // One of the lines: its mark, its words, and when at their end, wherever they turn, its reactions under them.
  const line = (message: ShownMessage, mark: ReactNode, words: ReactNode, all?: ShownMessage[], under?: ReactNode) => {
    const said = <>{words} <span className="m-time">{clock.format(when(message.ts))}</span></>;
    return (
      <LineRow key={message.ts} t={t} language={language} names={names} message={message} all={all} actions={actions} className="m-system" mark={mark} said={said}>
        {(reactions) => (
          <>
            <span className="m-system-icon">{mark}</span>
            <div><span>{said}</span>{under}{reactions}</div>
          </>
        )}
      </LineRow>
    );
  };
  return (message, rows) => {
    const at = when(message.ts);
    if (message.subtype === "channel_join" || message.subtype === "channel_leave") {
      const by = message.inviter ?? "";
      const name = names[message.user] || message.name;
      // One reacted to stands as it was: who comes after has a line of their own.
      const last = Boolean(came.row) && rows.at(-1) === came.row && !came.all.at(-1)?.reactions?.length;
      // Brought back right after they went: that alone is said.
      const back = last && by && message.subtype === "channel_join" && came.going === "channel_leave" && came.own.length === 1 && came.own[0] === name;
      if (back) {
        rows.pop();
        came.all.push(message);
        Object.assign(came, { going: "back", row: line(message, <I.PersonPlus size={16} />, named(t("rejoinedBy", { name, inviter: names[by] || unseenName(), channel: AT })), came.all) });
        rows.push(came.row);
        return true;
      }
      const follows = last && came.going === message.subtype
        && (by ? came.brought.length === 0 || came.by === by : came.brought.length === 0);
      if (follows) rows.pop();
      else Object.assign(came, { going: message.subtype, own: [], by: "", brought: [], all: [] });
      came.all.push(message);
      if (by) came.by = by;
      const those = by ? came.brought : came.own;
      // Taken out and back in with nothing said between: named once.
      if (!those.includes(name)) those.push(name);
      came.row = line(message, <I.PersonPlus size={16} />, named(cameWords(t, language, came, Boolean(o.locked), by ? names[by] || unseenName() : "")), came.all);
      rows.push(came.row);
      return true;
    }
    if (message.subtype === "canvas_update") {
      // A canvas tab's update, as its line says it: who, and the canvas.
      const who = (message.editors ?? message.user ?? "").split(",").filter(Boolean).map((id) => names[id] || unseenName());
      rows.push(line(message, <I.Canvas size={16} />, sentencePlaces({
        canvas: <button type="button" className="m-canvas-chip" onClick={() => broadcast({ type: "open_canvas", file: message.canvas })}>
          <I.Canvas size={14} /><EmojiWords text={shownFileName(message.canvas_title ?? "") || t("untitled")} />
        </button>,
      }, (at) => t("canvasUpdated", { name: together(language, who), ...at }))));
      return true;
    }
    if (message.subtype === "agent_views_added") {
      // The tabs a code channel's agent added, one after another: each by its name, which opens it, and what they hold under the line.
      const views = message.agentViews ?? [], channel = o.channel ?? "";
      const open = o.onView ?? ((view: string) => openAgentView(channel, view));
      rows.push(line(message, <I.Canvas size={16} />, sentencePlaces({
        views: views.map((one, at) => {
          const Mark = viewMark(one.type);
          return (
            <Fragment key={one.view_id}>
              {at > 0 && ", "}
              <button type="button" className="m-canvas-chip" onClick={() => open(one.view_id)}><Mark size={14} /><EmojiWords text={viewWords(t, one)} /></button>
            </Fragment>
          );
        }),
      }, (at) => t("viewsAdded", at)), undefined, <AddedViews t={t} channel={channel} views={views} onOpen={open} />));
      return true;
    }
    if (message.subtype === "retention_changed") {
      // A conversation's message history changed: who set it, and to what.
      const name = names[message.user] || message.name;
      const days = message.retention_days ?? "";
      rows.push(line(message, <I.Clock size={16} />,
        days === "default" ? t("retentionChangedDefault", { name }) : days === "0" ? t("retentionChangedAll", { name }) : t("retentionChangedDays", { name, count: Number(days) })));
      return true;
    }
    if (message.subtype === "huddle_thread" && message.room) {
      const room = message.room;
      rows.push(
        <LineRow key={message.ts} t={t} language={language} names={names} message={message} offers={HUDDLE} actions={actions} className="m-huddle-message">
          {(reactions) => (
            <>
              <HuddleLine t={t} room={room} channel={room.channels[0] ?? ""} me={o.me} names={names} when={clock.format(at)} />
              {reactions}
              {(message.replyCount ?? 0) > 0 && onThread && (
                <button type="button" className="m-thread-link" onClick={() => onThread(message.ts)}>
                  <span className="m-thread-count">{t("replies", { count: message.replyCount ?? 0 })}</span>
                </button>
              )}
            </>
          )}
        </LineRow>,
      );
      return true;
    }
    if (message.subtype === "thread_broadcast" && message.room) {
      rows.push(
        <HuddleInThreadLine key={message.ts} t={t} room={message.room} root={o.rootOf?.(message) ?? message.root} names={names} me={o.me} when={clock.format(at)} ts={message.ts}
          onOpen={() => onThread?.(message.thread ?? "")} />,
      );
      return true;
    }
    if (message.subtype === "channel_archive" || message.subtype === "channel_unarchive") {
      // These are said in the screen's language, unlike the topic's.
      const word = message.subtype !== "channel_archive" ? "unarchivedLine" : message.frozen ? "frozenLine" : "archivedLine";
      rows.push(line(message, <I.Archive size={16} />, named(t(word, { name: doer(message), channel: AT }), false)));
      return true;
    }
    if (message.bridge) {
      // A bridged channel: whether what is said here goes to the other side.
      rows.push(line(message, <I.LinkIcon size={16} />, bridgeWords(t, message.bridge, names[message.bridge.user] || unseenName())));
      return true;
    }
    if (message.subtype === "mpim_name") {
      rows.push(line(message, <I.Bubbles size={16} />, told(message)));
      return true;
    }
    if (message.subtype && CHANNEL_LINES[message.subtype]) {
      // A channel made private or public, or its posting rule changed.
      rows.push(line(message, <I.Hash size={16} />, sentencePlaces({ who: doer(message) }, (at) => t(CHANNEL_LINES[message.subtype!]!, at), boldWords)));
      return true;
    }
    if (message.subtype === "channel_topic" || message.subtype === "channel_purpose" || message.subtype === "channel_name") {
      rows.push(line(message, <I.Hash size={16} />, <span className="m-said-lines">{told(message)}</span>));
      return true;
    }
    if (message.subtype === "channel_teams") {
      // A channel put in other workspaces is said in the messenger's own name, the person who did it named in it.
      const said = (who: string) => conversationLine(t, { ...message.fields, subtype: message.subtype, text: message.text, locked: o.locked, named: AT }, who);
      rows.push(
        <LineRow key={message.ts} t={t} language={language} names={names} message={message} actions={actions} className="m-message">
          {(reactions) => (
            <>
              <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
              <div>
                <span className="m-sender">{t("systemName")}</span>
                <span className="m-time">{clock.format(at)}</span>
                <div className="m-text">{said("") === undefined ? <><span className="m-mention">@{doer(message)}</span> {message.text}</>
                  : said(WHO)!.split(WHO).map((part, at) => <Fragment key={at}>{at > 0 && <span className="m-mention">@{doer(message)}</span>}{named(part)}</Fragment>)}</div>
                {reactions}
              </div>
            </>
          )}
        </LineRow>,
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
 * server leaves to the screen to say, and an app's webhook put in the
 * conversation, its link kept. */
export function worded(t: Words, names: Record<string, string>, message: ShownMessage): ShownMessage {
  if (message.subtype === ARRIVED) return { ...message, text: t("joinedByInvite", { name: names[message.user] || message.name }) };
  const app = message.subtype === "bot_add" && /<[^>]+>$/.exec(message.text)?.[0];
  return app ? { ...message, text: t("lineIntegration", { app }) } : message;
}

// Several people as a line names them, more of them told after or not. Korean
// gives each their 님, the last one's in the line's own words.
const together = (language: string, names: string[], more = false) =>
  language.startsWith("ko") ? names.join("님, ") : more ? listed(names) : namesTogether(names);

// Who came or went, up to three by name: "A님, B님이 #…에 참여했습니다.", AT
// where the channel is named (its mark drawn by systemLines). Those brought in
// right after others came are told with them: in a private channel, where one
// comes in no other way, that they were invited; in a public one, as the rest.
function cameWords(t: Words, language: string, came: { going: string; own: string[]; brought: string[] }, locked: boolean, inviter: string): string {
  const { own, brought } = came;
  const said = (all: string[], few: Word, many: Word) => {
    const first = all.length > 3 ? all.slice(0, 2) : all;
    const more = all.length - first.length;
    return more > 0 ? t(many, { name: together(language, first, true), count: more, inviter, channel: AT }) : t(few, { name: together(language, first), inviter, channel: AT });
  };
  if (came.going === "channel_leave") return t("leftChannel", { name: together(language, own), channel: AT });
  if (brought.length === 0) return said(own, "joined", "joinedMore");
  if (own.length === 0) return said(brought, "addedBy", "addedMore");
  if (!locked) return said([...own, ...brought.filter((name) => !own.includes(name))], "joined", "joinedMore");
  return sentences(t, [said(own, "joined", "joinedMore"), said(brought, "joinedInvited", "joinedInvitedMore")]);
}
