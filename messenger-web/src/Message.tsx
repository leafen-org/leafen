// One message as Slack shows it: its sender and time, its words, files, link
// previews, reactions and replies under it, the tools that come over it, and
// editing it in place.
import { copyText } from "@leafen/shared-web/copyText";
import { memo, useContext, useState, type KeyboardEvent, type MouseEvent } from "react";

import { emojiChar, emojiTitle, useEmojiNames } from "./emoji";
import { Composer } from "./Composer";
import { EmojiFace, useOwnEmoji } from "./EmojiFace";
import { FailedLine } from "./FailedLine";
import { drawn } from "./kit/model";
import type { Card } from "./kit/MessageKit";
import { KitPlaceContext } from "./kit/screen";
import type { Preview } from "./LinkPreview";
import type { MessageActions } from "./messageActionsType";
import type { ShownFile } from "./MessageFiles";
import { ARRIVED, MessageParts, NoMoreArrivals } from "./MessageParts";
import { useMessageName } from "./messageReading";
import * as I from "./icons";
import { letterKey } from "./keyboardLayout";
import { broadcast } from "./liveBus";
import { plainLines } from "./mrkdwn";
import { focusThread, Tools } from "./MessageTools";
import { richBlocks } from "./richtext";
import { TodoDue } from "./TodoDue";
import type { Room } from "./huddle/call";
import { HuddleInThreadLine, HuddleLine, HuddleReply } from "./huddle/HuddleBits";
import { LeftLine } from "./LeftLine";
import type { Assisted } from "./kit/Talk";
import { AlsoSent, RepliedTo } from "./Broadcast";
import { jumboText } from "./jumboText";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { Picture } from "./OutsidePicture";
import { useHold } from "./phone";
import { ExternalMark, StatusEmoji } from "./Presence";
import { Avatar } from "./ui";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { PeopleContext } from "./usePeople";
import type { ReminderNote } from "./remind";
import { withoutOrigin, type CodeChannel } from "./codeChannels";
import { ScreenBoundary } from "./ScreenBoundary";
import type { Words } from "./words";
import { clockShape, useDrawnBy, useMyPref } from "./myPrefs";
import { HiddenFace, useCovered } from "./hidePeople";

// Slackbot's line with buttons (a request to invite someone, to an administrator).
const hasButtons = (blocks: unknown) => Array.isArray(blocks) && blocks.some((block) => (block as { type?: string })?.type === "actions");

export type ShownReaction = { name: string; users: string[]; count: number };
export type ShownMessage = {
  ts: string;
  // The ID its sender's screen gave it, and whether it is still on its way
  // to the server (outgoing.ts): nothing can be done to it yet.
  client?: string;
  sending?: boolean;
  // One an earlier page left on its way (leftSends.ts): it waits to go, or
  // wasn't sent, and why the server didn't take it.
  left?: "waits" | "not";
  refused?: string;
  user: string;
  name: string;
  text: string;
  subtype?: string;
  edited?: boolean;
  // The bot it is from — a workflow's (Wf…) or an app's —, the name and
  // picture an app posted it under, and the app's attachments; shown to the
  // reader alone, kept nowhere.
  bot?: string;
  under?: { name?: string; emoji?: string; image?: string };
  // The app installed on the server that wrote it for its writer.
  via?: string;
  // An administrators' rule hid what it says.
  hidden?: boolean;
  // An archiving line that is for good (a copy cut off from its host).
  frozen?: boolean;
  cards?: Card[];
  ephemeral?: boolean;
  // What a reminder note of Slackbot's offers.
  note?: ReminderNote;
  reactions?: ShownReaction[];
  // The thread it begins or is a reply in.
  thread?: string;
  replyCount?: number;
  replyUsers?: string[];
  latestReply?: string;
  // The message that began its thread, of a reply also sent to the conversation.
  root?: ShownMessage;
  inviter?: string;
  // A canvas tab's update line: the canvas, its title then, who updated it.
  canvas?: string;
  canvas_title?: string;
  editors?: string;
  retention_days?: string;
  pinnedBy?: string;
  saved?: boolean;
  // A system message's fields: a channel's new topic, description or name.
  fields?: Record<string, string>;
  // Its rich text blocks, as Slack's message carries them.
  blocks?: unknown;
  // The conversation with an app it begins.
  talk?: Assisted;
  // The huddle it stands for.
  room?: Room;
  // What it forwards: the original, as it was when forwarded.
  // The code channels made from it (CodeChannelCard.tsx).
  codeChannels?: CodeChannel[];
  // Its links' previews (Slack's unfurl attachments).
  previews?: Preview[];
  // Its files (Slack's file objects).
  files?: ShownFile[];
  shared?: SharedOriginal;
  // Someone's contact it shares (ContactCard.tsx).
  contact?: SharedContact;
};
export type SharedContact = { id?: string; name: string; org: string };
export type SharedOriginal = {
  channelID: string;
  channelName?: string;
  ts: string;
  author: string;
  authorName: string;
  text: string;
  blocks?: unknown;
  private: boolean;
  files?: ShownFile[];
  // What the original itself forwarded.
  carried?: SharedOriginal;
};

export type { MessageActions };

/** An emoji by its name, as its character; one the messenger lacks as :name:. */
export function emojiOf(name: string): string {
  return emojiChar(name) ?? `:${name}:`;
}

// A message's time as a Date: its ts is seconds and microseconds.
export function when(ts: string): Date {
  return new Date(Math.floor(Number(ts) * 1000));
}

export function dayLabel(t: Words, language: string, day: Date): string {
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (day.toDateString() === today.toDateString()) return t("today");
  if (day.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { ...(day.getFullYear() === today.getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric", weekday: "long" }).format(day);
}

// Messages from one person within five minutes of each other, with nothing
// else between, show under one name, as Slack's do.
export const GROUP_GAP = 5 * 60 * 1000;

/** Whether a message shows under the one drawn before it (null after a day
 * line or any other row): the same person's under the same name and picture
 * (an app may post under others), within GROUP_GAP, neither one a deleted
 * message's mark. */
export function followsLast(last: ShownMessage | null, message: ShownMessage): boolean {
  if (last === null || last.user !== message.user || last.subtype === "tombstone" || message.subtype === "tombstone" || message.subtype === "thread_broadcast") return false;
  if (postedAs(last) !== postedAs(message)) return false;
  return when(message.ts).getTime() - when(last.ts).getTime() < GROUP_GAP;
}

// The name and picture a message was posted under, where not its writer's.
const postedAs = (message: ShownMessage) => [message.under?.name ?? "", message.under?.emoji ?? "", message.under?.image ?? ""].join("\n");

// A message edited in place, as Slack's: the box a message is written in,
// holding the message's rich text (its formatting tools above; +, Aa and
// emoji below; Cancel and Save on the right), Enter saving and Esc leaving
// it as it was.
function Editor(props: {
  t: Words;
  language: string;
  message: ShownMessage;
  names: Record<string, string>;
  // A refused edit's words and why, back in the box.
  refused?: { text: string; blocks?: string; why: string };
  onSave: (text: string, blocks: string) => Promise<string | null>;
  onCancel: () => void;
}) {
  const { t, message } = props;
  const blocks = props.refused?.blocks
    ? JSON.parse(props.refused.blocks)
    : richBlocks(message.blocks).length > 0
      ? message.blocks
      : [{ type: "rich_text", elements: [{ type: "rich_text_section", elements: [{ type: "text", text: props.refused?.text ?? message.text }] }] }];
  const people = Object.entries(props.names).map(([id, name]) => ({ id, name }));
  return (
    <div className="m-edit" onKeyDown={(event) => event.key === "Escape" && props.onCancel()}>
      {props.refused && <FailedLine t={t} why={props.refused.why} edit onClose={props.onCancel} />}
      <Composer t={t} language={props.language} people={people} names={props.names} draft={blocks} inlineEdit={{ onSave: props.onSave, onCancel: props.onCancel }} />
    </div>
  );
}

function Reactions({ t, message, actions, onMore }: { t: Words; message: ShownMessage; actions: MessageActions; onMore: () => void }) {
  useEmojiNames();
  if (!message.reactions?.length) return null;
  return (
    <div className="m-reactions">
      {message.reactions.map((reaction) => {
        const mine = reaction.users.includes(actions.me);
        return (
          <button
            key={reaction.name}
            type="button"
            className={`m-reaction${mine ? " m-mine" : ""}`}
            aria-pressed={mine}
            aria-label={t("reactionPill", { count: reaction.count, emoji: emojiTitle(reaction.name, true) })}
            onClick={() => actions.onReact(message.ts, reaction.name, !mine)}
          >
            <span><EmojiFace name={reaction.name} /></span>
            <span>{reaction.count}</span>
          </button>
        );
      })}
      <button type="button" className="m-reaction m-reaction-add" aria-label={t("addReaction")} onClick={onMore}>
        <I.Smile size={14} />
      </button>
    </div>
  );
}

type MessageProps = {
  t: Words;
  language: string;
  message: ShownMessage;
  follows: boolean;
  actions: MessageActions;
  names: Record<string, string>;
  highlighted?: boolean;
  // One of a person the reader hid, shown all the same: not who they are.
  unnamed?: boolean;
  // A reply also sent: its thread's first message (in the conversation), or
  // the conversation it was also sent to (in the thread).
  root?: ShownMessage;
  alsoIn?: { channel: string; kind: "channel" | "dm" | "group" };
  // Among the pinned messages alone: when it was sent, said whole; no pin's mark.
  sent?: string;
};

// Whether nothing a message shows has changed.
const same = (was: MessageProps, is: MessageProps) =>
  (Object.keys({ ...was, ...is }) as (keyof MessageProps)[]).every((key) =>
    key === "alsoIn" ? was.alsoIn?.channel === is.alsoIn?.channel && was.alsoIn?.kind === is.alsoIn?.kind : Object.is(was[key], is[key]),
  );

/** A message, wherever it stands, drawn again only as it changes; one of a
 * person the reader hid is covered until they ask to see it, its writer
 * never named. */
export const Message = memo(function Message(props: MessageProps) {
  const { t, message, actions, names } = props;
  const covered = useCovered(actions.me);
  const [seen, setSeen] = useState(false);
  if (!covered(message.user)) return <WholeMessage {...props} />;
  if (seen) return <WholeMessage {...props} unnamed message={{ ...message, name: t("hiddenPerson"), under: undefined }} names={{ ...names, [message.user]: t("hiddenPerson") }} />;
  return (
    <div className="m-message m-covered" role="listitem" tabIndex={-1} data-ts={message.ts}>
      <span className="m-avatar m-covered-mark" aria-hidden="true"><I.EyeOff size={18} /></span>
      <div>
        <span className="m-dim">{t("hiddenPersonMessage")}</span>{" "}
        <button type="button" className="m-link-button" onClick={() => setSeen(true)}>{t("showAnyway")}</button>
      </div>
    </div>
  );
}, same);

function WholeMessage(props: MessageProps) {
  const { t, language, message, follows, actions, names, highlighted } = props;
  const covered = useCovered(actions.me);
  const [editing, setEditing] = useState(false);
  // An edit the server refused: what was written, back in the box, and why.
  const [refused, setRefused] = useState<{ text: string; blocks?: string; why: string } | null>(null);
  // What a key asked of the message's tools: its emoji picker or deleting.
  const [asked, setAsked] = useState<"react" | "delete" | "unpin" | "remind" | "menu" | null>(null);
  const held = useHold(() => setAsked("menu"));
  // What its words and times are drawn by, where no part of it asks itself.
  useDrawnBy();
  useOwnEmoji();
  useEmojiNames();
  const clock = new Intl.DateTimeFormat(language, clockShape());
  const at = when(message.ts);
  const tombstone = message.subtype === "tombstone";
  const broadcastReply = message.subtype === "thread_broadcast" && Boolean(message.thread) && !editing;
  // 환경설정 › 메시지 및 미디어: emoji alone shown big (on as it comes).
  const jumbo = useMyPref("emoji_jumbo") !== "false" && useMyPref("emoji_plain") !== "true";
  // A person's name as the workspace knows it now (a newcomer's arrives a
  // moment after their first line).
  // Slackbot's own line (a channel's reminder come) is the messenger's.
  const slackbot = message.user === "USLACKBOT";
  const who = slackbot ? t("systemName") : message.under?.name || names[message.user] || message.name;
  // What an app drew stands in place of the message's words.
  const workflow = message.bot?.startsWith("Wf");
  // Another service's bot telling of a request for access, with its buttons (links.requests.decide).
  const asks = message.bot?.startsWith("BACC") || (slackbot && hasButtons(message.blocks));
  const channel = useContext(KitPlaceContext)?.channel ?? "";
  // Blocks beyond words stand whoever the message is by: an app may write as
  // the person who let it.
  const kit = !workflow && !asks && (drawn(withoutOrigin(message.blocks)) || Boolean(message.cards));
  const body = editing ? (
    <Editor
      t={t}
      language={language}
      message={message}
      names={names}
      refused={refused ?? undefined}
      onCancel={() => {
        setEditing(false);
        setRefused(null);
      }}
      onSave={async (text, blocks) => {
        setEditing(false);
        setRefused(null);
        if (text === message.text && blocks === JSON.stringify(message.blocks ?? null)) return null;
        const why = await actions.onEdit(message.ts, text, blocks);
        if (why) {
          setRefused({ text, blocks, why });
          setEditing(true);
        }
        return null;
      }}
    />
  ) : (
    <>
      {message.hidden && <div className="m-text m-tombstone">{t("hiddenByRule")}</div>}
      {!message.hidden && (tombstone || (!(kit && drawn(withoutOrigin(message.blocks))) && (message.text.trim() || !(message.shared || message.files || kit)))) && (
        <div className={`m-text${tombstone ? " m-tombstone" : ""}${!tombstone && jumbo && jumboText(message.text) ? " m-jumbo" : ""}`}>
          {tombstone ? (
            t("deleted")
          ) : (
            <ScreenBoundary t={t} card of={message}>
              {richBlocks(message.blocks).length > 0 ? (
                <RichBlocks blocks={richBlocks(message.blocks)} names={names} me={actions.me} />
              ) : (
                <span className={message.subtype === "me_message" ? "m-me-message" : undefined}><MrkdwnText text={message.text} names={names} me={actions.me} /></span>
              )}
              {message.subtype === ARRIVED && <NoMoreArrivals t={t} />}
            </ScreenBoundary>
          )}
          {message.edited && !tombstone && <span className="m-edited"> {t("edited")}</span>}
        </div>
      )}
      {!tombstone && (
        <MessageParts t={t} language={language} message={message} names={names} actions={actions} channel={channel} sender={who} at={at}
          kit={kit} buttons={Boolean(workflow || asks)} />
      )}
      <LeftLine t={t} message={message} actions={actions} />
      <Reactions t={t} message={message} actions={actions} onMore={() => setAsked("react")} />
      {(message.replyCount ?? 0) > 0 && actions.onThread && (
        <button type="button" className="m-thread-link" onClick={() => actions.onThread?.(message.ts)}>
          {/* One the reader hid among them stands as one hidden, as Slack's. */}
          {(message.replyUsers ?? []).slice(0, 5).map((user) => (covered(user) ? <HiddenFace key={user} size={24} />
            : <Avatar key={user} name={names[user] ?? user} size={24} id={user} />))}
          <span className="m-thread-count">
            {actions.threadDraftAt?.(message.ts)
              ? t("repliesWithDraft", { count: message.replyCount ?? 0 })
              : message.replyCount === 1
                ? t("oneReply")
                : t("replies", { count: message.replyCount ?? 0 })}
          </span>
        </button>
      )}
    </>
  );
  const tools = !editing && !tombstone && !message.ephemeral && !message.sending && (
    <Tools t={t} language={language} message={message} actions={actions} onEdit={() => setEditing(true)} asked={asked} onAsked={() => setAsked(null)} />
  );
  const todo = actions.todoAt?.(message.ts);
  // A thread's first message of a person the reader hid isn't said over a reply to it.
  const saidRoot = covered(props.root?.user) ? undefined : props.root;
  const [name, focusing] = useMessageName(message, { t, language, names, who, me: actions.me, draft: actions.threadDraftAt?.(message.ts), todo: Boolean(todo), root: saidRoot });
  const className = `m-message${follows && !message.pinnedBy && !message.saved && !todo ? " m-follow" : ""}${editing ? " m-editing" : ""}${
    highlighted || (message.pinnedBy && !props.sent) ? " m-highlight" : ""
  }${message.saved || todo ? " m-saved" : ""}${message.left ? " m-left" : ""}`;
  const marker = message.ephemeral ? (
    <div className="m-marker"><I.Eye size={12} /> {t("onlyYouSee")}</div>
  ) : todo ? (
    <div className="m-marker m-marker-saved">
      <I.CheckCircle size={12} />{" "}
      {todo.due ? <TodoDue t={t} language={language} due={todo.due} /> : t("todoNoDue")}{" "}
      · <button type="button" className="m-marker-link" onClick={actions.onOpenTodos}>{t("viewTodos")}</button>
    </div>
  ) : message.saved ? (
    <div className="m-marker m-marker-saved">
      <I.Bookmark size={12} /> {t("savedForLater")} · <button type="button" className="m-marker-link" onClick={() => broadcast({ type: "open_saved" })}>{t("viewSaved")}</button>
    </div>
  ) : message.pinnedBy && !props.sent ? (
    <div className="m-marker m-marker-pin">
      📌 {message.pinnedBy === actions.me ? t("pinnedByYou") : t("pinnedBy", { name: names[message.pinnedBy] ?? message.pinnedBy })}
    </div>
  ) : null;
  if (message.subtype === "huddle_thread" && message.room)
    return <HuddleLine t={t} room={message.room} channel={message.room.channels[0] ?? ""} me={actions.me} names={names} when={clock.format(at)} />;
  // One begun in a thread: in a thread its reply, elsewhere its conversation's line.
  if (message.subtype === "thread_broadcast" && message.room)
    return actions.onThread ? (
      <HuddleInThreadLine t={t} room={message.room} root={props.root ?? message.root} names={names} me={actions.me} when={clock.format(at)} ts={message.ts}
        onOpen={() => actions.onThread?.(message.thread ?? "")} />
    ) : <HuddleReply t={t} room={message.room} me={actions.me} names={names} when={clock.format(at)} ts={message.ts} also={props.alsoIn} />;
  // A message with the focus, as Slack's: ↑↓ to the one before or after,
  // E edit, Delete delete (one's own), R react, T or → its thread, P pin,
  // A to-do, ⇧⌘S save, ⌘C copy its words.
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || tombstone || message.sending) return;
    const mine = message.user === actions.me;
    const key = letterKey(event);
    const run = (action: () => void) => {
      event.preventDefault();
      action();
    };
    if (event.key === "ArrowUp" || event.key === "ArrowDown") {
      run(() => {
        const all = [...(event.currentTarget.closest('[role="list"]')?.querySelectorAll<HTMLElement>(".m-message") ?? [])];
        all[all.indexOf(event.currentTarget) + (event.key === "ArrowUp" ? -1 : 1)]?.focus();
      });
    } else if (event.metaKey && event.shiftKey && key === "s") run(() => actions.onSave(message.ts, !message.saved));
    // Its words copied where nothing on the screen is chosen to be.
    else if ((event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey && key === "c" && message.text && window.getSelection()?.isCollapsed !== false)
      run(() => void copyText(plainLines(message.text, names)));
    else if (event.metaKey || event.ctrlKey || event.altKey) return;
    else if (key === "e" && mine) run(() => setEditing(true));
    else if ((event.key === "Delete" || event.key === "Backspace") && mine) run(() => setAsked("delete"));
    else if (key === "r") run(() => setAsked("react"));
    else if ((key === "t" || event.key === "ArrowRight") && actions.onThread) run(() => (actions.onThread?.(message.ts), focusThread(message.ts)));
    else if (key === "p") run(() => (message.pinnedBy ? setAsked("unpin") : actions.onPin(message.ts, true)));
    else if (key === "l" && actions.onCopyLink) run(() => actions.onCopyLink?.(message.ts));
    else if (key === "u" && actions.onMarkUnread) run(() => actions.onMarkUnread?.(message.ts));
    else if (key === "f" && actions.onForward) run(() => actions.onForward?.(message));
    else if (key === "m" && actions.onRemind) run(() => setAsked("remind"));
    else if (key === "a" && actions.onRemind) run(() => actions.onRemind?.(message.ts, actions.todoAt?.(message.ts) ? null : undefined));
  };
  const root = { className, role: "listitem", tabIndex: -1, "data-ts": message.ts, "data-mine": message.user === actions.me || undefined, "aria-label": name, ...focusing, onKeyDown, ...(tools ? held : {}),
    // ⌥ and a press: unread from it on, as U.
    onClick: (event: MouseEvent<HTMLDivElement>) => {
      if (!event.altKey || !tools || !actions.onMarkUnread || (event.target as HTMLElement).closest("a, button, input, [contenteditable]")) return;
      event.preventDefault();
      actions.onMarkUnread(message.ts);
    } };
  if (follows && !marker) {
    return (
      <div {...root}>
        <span className="m-follow-time">{clock.format(at).replace(/^\D+\s?/, "")}</span>
        <div>{body}</div>
        {tools}
      </div>
    );
  }
  return (
    <div {...root}>
      {broadcastReply && props.alsoIn && <AlsoSent t={t} {...props.alsoIn} ts={message.ts} />}
      {marker && <div className="m-marker-row">{marker}</div>}
      {message.under?.emoji ? (
        <span className="m-avatar m-kit-under" aria-hidden="true"><EmojiFace name={message.under.emoji} /></span>
      ) : message.under?.image ? (
        <Picture className="m-avatar m-kit-under" address={message.under.image} alt="" />
      ) : slackbot ? (
        <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
      ) : (
        <Avatar name={who} size={36} id={props.unnamed ? undefined : message.user} menu={!message.bot} />
      )}
      <div>
        {tombstone ? <span className="m-sender" /> : <SenderName id={message.bot || props.unnamed ? undefined : message.user} who={who} />}
        {message.bot && !slackbot && !tombstone && <span className="m-bot-word">{t(workflow ? "wfWorkflowWord" : "appWord")}</span>}
        {message.subtype === "slackbot_response" && (
          <span className="m-auto-info" role="img" title={t("autoSetBy")} aria-label={t("autoSetBy")}><I.Info size={14} /></span>
        )}
        {!tombstone && <ExternalMark t={t} id={message.user} />}
        {!tombstone && !props.unnamed && <StatusEmoji t={t} language={language} id={message.user} />}
        <span className="m-time">{props.sent ?? clock.format(at)}</span>
        {message.via && <span className="m-time">{t("sentVia", { app: message.via })}</span>}
        {broadcastReply && actions.onThread && <RepliedTo t={t} root={props.root} names={names} me={actions.me} onOpen={() => actions.onThread?.(message.thread ?? "")} />}
        {body}
      </div>
      {tools}
    </div>
  );
}

/** A sender's name: pressed, their profile; hovered a moment, their card. */
function SenderName({ id, who }: { id?: string; who: string }) {
  const people = useContext(PeopleContext);
  if (!id || !people.open) return <span className="m-sender">{who}</span>;
  return (
    <button
      type="button"
      className="m-sender m-sender-button" data-person={id}
      onClick={() => people.open?.(id)}
      onMouseEnter={(event) => people.hover?.(id, event.currentTarget.getBoundingClientRect())}
      onMouseLeave={() => people.hover?.(null)}
    >
      {who}
    </button>
  );
}
