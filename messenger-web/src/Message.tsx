// One message as Slack shows it: its sender and time, its words, files, link
// previews, reactions and replies under it, the tools that come over it, and
// editing it in place.
import { useContext, useState, type KeyboardEvent } from "react";

import { emojiChar, emojiTitle, useEmojiNames } from "./emoji";
import { Composer } from "./Composer";
import { EmojiFace } from "./EmojiFace";
import { FailedLine } from "./FailedLine";
import { drawn } from "./kit/model";
import { MessageKit, type Card } from "./kit/MessageKit";
import { KitPlaceContext } from "./kit/screen";
import { SharedCard } from "./Forward";
import { givenIn } from "./givenLinks";
import { GivenCards } from "./GivenCards";
import { LinkCards, type Preview } from "./LinkPreview";
import { linksIn } from "./serviceLinks";
import { ServiceLinkCards } from "./ServiceLinkCards";
import { MessageFiles, type ShownFile } from "./MessageFiles";
import * as I from "./icons";
import { Tools } from "./MessageTools";
import { richBlocks } from "./richtext";
import { fromNow, spanWords } from "./useTodos";
import type { Room } from "./huddle/call";
import { HuddleLine } from "./huddle/HuddleBits";
import type { Assisted } from "./kit/Talk";
import { MessageButtons } from "./MessageButtons";
import { AlsoSent, RepliedTo } from "./Broadcast";
import { MrkdwnText, RichBlocks } from "./MessageText";
import { useHold } from "./phone";
import { ExternalMark, StatusEmoji } from "./Presence";
import { Avatar } from "./ui";
import { serviceIconUrl } from "@leafen/shared-web/serviceIcons";
import { PeopleContext } from "./usePeople";
import type { ReminderNote } from "./remind";
import { ScreenBoundary } from "./ScreenBoundary";
import { WorkObjectCard } from "./WorkObject";
import type { Words } from "./words";
import { clockShape, useMyPref } from "./myPrefs";
import { useHiddenPeople } from "./hidePeople";

// Slackbot's line with buttons (a request to invite someone, to an administrator).
const hasButtons = (blocks: unknown) => Array.isArray(blocks) && blocks.some((block) => (block as { type?: string })?.type === "actions");

export type ShownReaction = { name: string; users: string[]; count: number };
export type ShownMessage = {
  ts: string;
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
  // Its links' previews (Slack's unfurl attachments).
  previews?: Preview[];
  // Its files (Slack's file objects).
  files?: ShownFile[];
  shared?: SharedOriginal;
};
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

export type MessageActions = {
  me: string;
  onReact: (ts: string, emoji: string, add: boolean) => void;
  onThread?: (ts: string) => void;
  // What went wrong (null when it went), the edit box kept open when it did.
  onEdit: (ts: string, text: string, blocks?: string) => Promise<string | null> | void;
  onDelete: (ts: string) => void;
  // A button of a bot's message pressed, by what it carries.
  onPress?: (ts: string, value: string) => Promise<void>;
  onPin: (ts: string, pin: boolean) => void;
  // A message's open to-do; a reminder set on it (null: done); the to-dos.
  todoAt?: (ts: string) => { due?: number } | undefined;
  onRemind?: (ts: string, due: Date | null | undefined) => void;
  onOpenTodos?: () => void;
  onSave: (ts: string, save: boolean) => void;
  // Marking it unread, forwarding it elsewhere, and copying its link.
  onMarkUnread?: (ts: string) => void;
  onForward?: (message: ShownMessage) => void;
  onCopyLink?: (ts: string) => void;
  // A link's preview taken off the reader's own message.
  onRemovePreview?: (ts: string, id: number, block: boolean) => void;
  // Whether the reader left a draft in a message's thread.
  threadDraftAt?: (ts: string) => boolean;
};

// The emoji the messenger draws by name, the quick three first, as Slack's
// message tools offer them; a name it lacks shows as :name:.
/** A message of emoji alone, 1 to 23 of them (Slack's jumbo emoji). */
function jumboText(text: string): boolean {
  const codes = text.match(/:[a-z0-9_+'-]+(?:::skin-tone-[2-6])?:/g) ?? [];
  const rest = text.replace(/:[a-z0-9_+'-]+(?:::skin-tone-[2-6])?:/g, "");
  const faces = rest.match(/\p{Extended_Pictographic}(\u{FE0F}|\u{200D}\p{Extended_Pictographic}|[\u{1F3FB}-\u{1F3FF}])*/gu) ?? [];
  const left = rest.replace(/\p{Extended_Pictographic}|\u{FE0F}|\u{200D}|[\u{1F3FB}-\u{1F3FF}]|\s/gu, "");
  const count = codes.length + faces.length;
  return left === "" && count >= 1 && count <= 23;
}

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
};

/** A message, wherever it stands; one of a person the reader hid is covered
 * until they ask to see it, its writer never named. */
export function Message(props: MessageProps) {
  const { t, message, actions, names } = props;
  const hidden = useHiddenPeople();
  const [seen, setSeen] = useState(false);
  if (!message.user || message.user === actions.me || !hidden.includes(message.user)) return <WholeMessage {...props} />;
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
}

function WholeMessage(props: MessageProps) {
  const { t, language, message, follows, actions, names, highlighted } = props;
  const [editing, setEditing] = useState(false);
  // An edit the server refused: what was written, back in the box, and why.
  const [refused, setRefused] = useState<{ text: string; blocks?: string; why: string } | null>(null);
  // What a key asked of the message's tools: its emoji picker or deleting.
  const [asked, setAsked] = useState<"react" | "delete" | "remind" | "menu" | null>(null);
  const held = useHold(() => setAsked("menu"));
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
  const kit = !workflow && !asks && (drawn(message.blocks) || Boolean(message.cards));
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
      {!message.hidden && (tombstone || (!(kit && drawn(message.blocks)) && (message.text.trim() || !(message.shared || message.files || kit)))) && (
        <div className={`m-text${tombstone ? " m-tombstone" : ""}${!tombstone && jumbo && jumboText(message.text) ? " m-jumbo" : ""}`}>
          {tombstone ? (
            t("deleted")
          ) : richBlocks(message.blocks).length > 0 ? (
            <RichBlocks blocks={richBlocks(message.blocks)} names={names} me={actions.me} />
          ) : (
            <span className={message.subtype === "me_message" ? "m-me-message" : undefined}><MrkdwnText text={message.text} names={names} me={actions.me} /></span>
          )}
          {message.edited && !tombstone && <span className="m-edited"> {t("edited")}</span>}
        </div>
      )}
      {kit && !tombstone && (
        <ScreenBoundary t={t} card>
          <MessageKit
            channel={channel}
            ts={message.ts}
            ephemeral={message.ephemeral}
            blocks={drawn(message.blocks) ? message.blocks : undefined}
            cards={message.cards}
            language={language}
          />
        </ScreenBoundary>
      )}
      {(workflow || asks) && !tombstone && <MessageButtons blocks={message.blocks} names={names} me={actions.me} onPress={actions.onPress && ((value) => actions.onPress!(message.ts, value))} />}
      {message.shared && !tombstone && <ScreenBoundary t={t} card><SharedCard t={t} language={language} shared={message.shared} names={names} me={actions.me} /></ScreenBoundary>}
      {message.files && !tombstone && <MessageFiles t={t} language={language} files={message.files} me={actions.me} sender={who} at={at} />}
      {!tombstone && <GivenCards t={t} language={language} given={givenIn(linksIn(message.text, message.blocks))} names={names} me={actions.me} />}
      {!tombstone && <ServiceLinkCards t={t} text={message.text} blocks={message.blocks} />}
      {message.previews?.filter((one) => one.entity).map((one) => (
        <ScreenBoundary key={one.id} t={t} card>
          <WorkObjectCard t={t} place={{ channel, ts: message.ts, url: one.url, entity: one.entity!, app: one.app }} />
        </ScreenBoundary>
      ))}
      {message.previews && !tombstone && (
        <ScreenBoundary t={t} card>
          <LinkCards t={t} previews={message.previews.filter((one) => !one.entity)} mine={message.user === actions.me} me={actions.me}
            onRemove={(id, block) => actions.onRemovePreview?.(message.ts, id, block)} />
        </ScreenBoundary>
      )}
      <Reactions t={t} message={message} actions={actions} onMore={() => setAsked("react")} />
      {(message.replyCount ?? 0) > 0 && actions.onThread && (
        <button type="button" className="m-thread-link" onClick={() => actions.onThread?.(message.ts)}>
          {(message.replyUsers ?? []).slice(0, 5).map((user) => (
            <Avatar key={user} name={names[user] ?? user} size={24} id={user} />
          ))}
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
  const tools = !editing && !tombstone && !message.ephemeral && (
    <Tools t={t} language={language} message={message} actions={actions} onEdit={() => setEditing(true)} asked={asked} onAsked={() => setAsked(null)} />
  );
  const todo = actions.todoAt?.(message.ts);
  const className = `m-message${follows && !message.pinnedBy && !message.saved && !todo ? " m-follow" : ""}${editing ? " m-editing" : ""}${
    highlighted || message.pinnedBy ? " m-highlight" : ""
  }${message.saved || todo ? " m-saved" : ""}`;
  const marker = message.ephemeral ? (
    <div className="m-marker"><I.Eye size={12} /> {t("onlyYouSee")}</div>
  ) : todo ? (
    <div className="m-marker m-marker-saved">
      <I.CheckCircle size={12} />{" "}
      {todo.due
        ? (todo.due * 1000 < Date.now() ? t("todoOverdue", { when: fromNow(language, todo.due), span: spanWords(language, todo.due) }) : t("todoDue", { when: fromNow(language, todo.due) }))
        : t("todoNoDue")}{" "}
      · <button type="button" className="m-marker-link" onClick={actions.onOpenTodos}>{t("viewTodos")}</button>
    </div>
  ) : message.saved ? (
    <div className="m-marker m-marker-saved">
      <I.Bookmark size={12} /> {t("savedForLater")} · <span className="m-marker-link">{t("viewSaved")}</span>
    </div>
  ) : message.pinnedBy ? (
    <div className="m-marker m-marker-pin">
      📌 {message.pinnedBy === actions.me ? t("pinnedByYou") : t("pinnedBy", { name: names[message.pinnedBy] ?? message.pinnedBy })}
    </div>
  ) : null;
  if (message.subtype === "huddle_thread" && message.room)
    return <HuddleLine t={t} room={message.room} channel={message.room.channels[0] ?? ""} me={actions.me} names={names} when={clock.format(at)} />;
  // A message with the focus, as Slack's: ↑↓ to the one before or after,
  // E edit, Delete delete (one's own), R react, T or → its thread, P pin,
  // A to-do, ⇧⌘S save.
  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || tombstone) return;
    const mine = message.user === actions.me;
    const key = event.key.toLowerCase();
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
    else if (event.metaKey || event.ctrlKey || event.altKey) return;
    else if (key === "e" && mine) run(() => setEditing(true));
    else if ((event.key === "Delete" || event.key === "Backspace") && mine) run(() => setAsked("delete"));
    else if (key === "r") run(() => setAsked("react"));
    else if ((key === "t" || event.key === "ArrowRight") && actions.onThread) run(() => actions.onThread?.(message.ts));
    else if (key === "p") run(() => actions.onPin(message.ts, !message.pinnedBy));
    else if (key === "l" && actions.onCopyLink) run(() => actions.onCopyLink?.(message.ts));
    else if (key === "u" && actions.onMarkUnread) run(() => actions.onMarkUnread?.(message.ts));
    else if (key === "f" && actions.onForward) run(() => actions.onForward?.(message));
    else if (key === "m" && actions.onRemind) run(() => setAsked("remind"));
    else if (key === "a" && actions.onRemind) run(() => actions.onRemind?.(message.ts, actions.todoAt?.(message.ts) ? null : undefined));
  };
  if (follows && !marker) {
    return (
      <div className={className} role="listitem" tabIndex={-1} data-ts={message.ts} data-mine={message.user === actions.me || undefined} onKeyDown={onKeyDown} {...(tools ? held : {})}>
        <span className="m-follow-time">{clock.format(at).replace(/^\D+\s?/, "")}</span>
        <div>{body}</div>
        {tools}
      </div>
    );
  }
  return (
    <div className={className} role="listitem" tabIndex={-1} data-ts={message.ts} data-mine={message.user === actions.me || undefined} onKeyDown={onKeyDown} {...(tools ? held : {})}>
      {marker && <div className="m-marker-row">{marker}</div>}
      {message.under?.emoji ? (
        <span className="m-avatar m-kit-under" aria-hidden="true"><EmojiFace name={message.under.emoji} /></span>
      ) : message.under?.image ? (
        <img className="m-avatar m-kit-under" src={message.under.image} alt="" />
      ) : slackbot ? (
        <img className="m-avatar m-app-avatar" src={serviceIconUrl("messenger", 72)} width={36} height={36} alt="" />
      ) : (
        <Avatar name={who} size={36} id={props.unnamed ? undefined : message.user} />
      )}
      <div>
        {tombstone ? <span className="m-sender" /> : <SenderName id={message.bot || props.unnamed ? undefined : message.user} who={who} />}
        {message.bot && !slackbot && !tombstone && <span className="m-bot-word">{t(workflow ? "wfWorkflowWord" : "appWord")}</span>}
        {message.subtype === "slackbot_response" && (
          <span className="m-auto-info" role="img" title={t("autoSetBy")} aria-label={t("autoSetBy")}><I.Info size={14} /></span>
        )}
        {!tombstone && <ExternalMark t={t} id={message.user} />}
        {!tombstone && !props.unnamed && <StatusEmoji t={t} language={language} id={message.user} />}
        <span className="m-time">{clock.format(at)}</span>
        {message.via && <span className="m-time">{t("sentVia", { app: message.via })}</span>}
        {broadcastReply && actions.onThread && <RepliedTo t={t} root={props.root} names={names} me={actions.me} onOpen={() => actions.onThread?.(message.thread ?? "")} />}
        {body}
        {broadcastReply && props.alsoIn && <AlsoSent t={t} {...props.alsoIn} ts={message.ts} />}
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
      className="m-sender m-sender-button"
      onClick={() => people.open?.(id)}
      onMouseEnter={(event) => people.hover?.(id, event.currentTarget.getBoundingClientRect())}
      onMouseLeave={() => people.hover?.(null)}
    >
      {who}
    </button>
  );
}
