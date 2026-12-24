// One item of the Activity tab: who and when, what it says and where it came
// from; at its end how many wait unread in it, or that the reader has answered
// it since or done it. Unread ones stand out by their words. On hover marking it
// read or unread, clearing it and its ⋮ menu, a reminder putting it off; and a
// reminder's "완료로 표시".
import { useState, type ReactNode, type MouseEvent } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";

import { ActivityMenu, SnoozeMenu } from "./ActivityMenu";
import { MENTION_KINDS } from "./activityViews";
import { AT, ChannelWords, useChannelLocked } from "./channelMark";
import { commentWords } from "./commentWords";
import { EmojiFace, EmojiWords } from "./EmojiFace";
import { useCovered } from "./hidePeople";
import * as I from "./icons";
import { MrkdwnText } from "./MessageText";
import { heldIn, heldWords } from "./messageHeld";
import { plainLines } from "./mrkdwn";
import type { RawMessage } from "./raw";
import type { CanvasMention } from "./canvasesWire.generated";
import type { ListRecordNamed } from "./listsWire.generated";
import type { TodoObject } from "./todosWire.generated";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { itemTime } from "./threadTime";

export type FeedItem = {
  key: string;
  feed_ts: string;
  is_unread: boolean;
  is_cleared: boolean;
  // How many messages of its conversation or thread wait unread, and what the reader first wrote there after it.
  unread_count?: number;
  answered?: { ts: string; text: string };
  item: {
    type: string;
    user?: string;
    channel?: string;
    channel_type?: string;
    message?: { ts: string; text?: string; user?: string; thread_ts?: string } & Pick<RawMessage, "files" | "attachments">;
    reaction?: string;
    file_comment?: { id: string; file: string; title: string; filetype: string; anchor: string; thread?: string; text: string; files?: { name?: string }[] };
    // Named in a canvas: which, the section, and its words.
    canvas_mention?: CanvasMention;
    list_record?: ListRecordNamed;
    // A reminder's to-do, as todos.list has it.
    todo?: TodoObject;
  };
};

export type RowActions = {
  open: (item: FeedItem) => void;
  mark: (keys: string[], how: "read" | "unread" | "clear") => void;
  clearThrough: (item: FeedItem) => void;
  // The to-do it is of or its message has, none as undefined; making one, or taking it away.
  todo: (item: FeedItem) => string | undefined;
  addTodo: (item: FeedItem) => void;
  copyLink: (item: FeedItem) => void;
  complete: (item: FeedItem) => void;
  mute: (item: FeedItem) => void;
  // A reminder on its message then, or asking when; null takes a reminder's own away.
  remind: (item: FeedItem, due?: Date | null) => void;
  openAtHome: (item: FeedItem) => void;
};

export function ActivityRow(props: {
  t: Words;
  language: string;
  // Now, a minute at a time (threadTime.ts).
  now: Date;
  feed: FeedItem;
  names: Record<string, string>;
  me: string;
  placeName: (channel: string) => string;
  compact: boolean;
  picking: boolean;
  picked: boolean;
  onPick: () => void;
  // Open beside the list now; the one the keys go to first.
  opened: boolean;
  first: boolean;
  actions: RowActions;
}) {
  const { t, feed, names, actions } = props;
  const { item } = feed;
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null);
  const [snoozing, setSnoozing] = useState(false);
  const reminder = item.type === "reminder";
  const channel = item.channel ?? item.todo?.channel_id ?? "";
  const place = channel ? props.placeName(channel) : "";
  // A channel is named with its mark, a private one's lock (channelMark.tsx); the Web API's "group" is a private channel.
  const marked = item.channel_type === "channel" || item.channel_type === "group" || (reminder && channel.startsWith("C"));
  const locked = useChannelLocked(channel, item.channel_type === "group");
  const shownPlace = marked ? AT : place;
  const placed = (said: string) =>
    said.includes(AT) ? <span><ChannelWords said={said} name={place} locked={locked} marking="always" hashIcon size={13} /></span> : <EmojiWords text={said} />;
  // One a person the reader hid did — come before they were hidden — is
  // theirs unnamed, and what they wrote covered, as their message is.
  const covered = useCovered(props.me);
  const hidden = !reminder && covered(item.user);
  const theirs = covered(item.message?.user) || (hidden && Boolean(item.file_comment || item.canvas_mention));
  const who = reminder ? t("reminder") : hidden ? t("hiddenPerson") : (item.user && names[item.user]) || "";
  const text = theirs && !item.todo?.title
    ? t("hiddenPersonMessage")
    : reminder
    ? (item.todo?.title || `${names[item.message?.user ?? ""] ?? ""}: ${item.todo?.text ?? ""}`)
    : item.list_record ? item.list_record.text || t("untitledItem")
    : item.canvas_mention?.text ?? (item.file_comment ? commentWords(item.file_comment) : item.message?.text || heldWords(t, heldIn({ text: "", ...item.message })));
  // A keyword is said as a mention ("…의 멘션").
  const inThread = Boolean(item.message?.thread_ts && item.message.thread_ts !== item.message.ts);
  const where: [ReactNode, string] = item.type === "channel_post"
    ? [null, shownPlace]
    : item.canvas_mention
    ? [<I.Canvas size={16} />, t("activityMentionIn", { place: fileNameInLine(item.canvas_mention.title ?? "") || t("untitled") })]
    : MENTION_KINDS.includes(item.type)
    ? [<I.At size={16} />, t(inThread ? "activityMentionInThread" : "activityMentionIn", { place: shownPlace })]
    : item.type === "thread_v2"
      ? [<I.Thread size={16} />, t("activityThreadIn", { place: shownPlace })]
      : item.type === "message_reaction"
        ? [<I.Smile size={16} />, t("activityReactionIn", { place: shownPlace })]
        : item.type === "internal_channel_invite"
          ? [<I.Send size={16} />, t("activityInvitedTo", { place: shownPlace })]
          : item.file_comment
            ? [<I.Thread size={16} />, t("activityCommentIn", { file: fileNameInLine(item.file_comment.title ?? "") || t("untitled") })]
          : item.list_record
            ? [<I.ListTable size={16} />, t(item.type === "list_record_updated" ? "activityUpdatedIn" : "activityAssignedIn", { list: item.list_record.list_title || t("untitledList") })]
          : reminder
            ? [<I.Bookmark size={16} />, channel ? t("activityReminderIn", { place: shownPlace }) : item.todo?.file_title ? t("activityReminderIn", { place: fileNameInLine(item.todo.file_title) }) : t("reminder")]
            : [null, item.channel_type === "mpim" && place ? place : t("directMessage")];
  const body =
    item.type === "internal_channel_invite" ? (
      <span>{placed(t("activityInvited", { name: who, place: shownPlace }))}</span>
    ) : item.type === "message_reaction" ? (
      <span className="m-activity-reacted">
        <span className="m-activity-emoji"><EmojiFace name={item.reaction ?? ""} /></span>
        <MrkdwnText text={text} names={names} me={props.me} cut />
      </span>
    ) : (
      <MrkdwnText text={text} names={names} me={props.me} cut />
    );
  const at = new Date(Number(feed.feed_ts) * 1000);
  const tools = (
    <span className="m-activity-tools" role="group" onClick={(event) => event.stopPropagation()}>
      {reminder && item.todo && (
        <span className="m-menu-holder">
          <button type="button" className="m-icon-button" aria-label={t("reminderAgain")} title={t("reminderAgain")} aria-haspopup="menu" aria-expanded={snoozing} onClick={() => setSnoozing(!snoozing)}>
            <I.Clock size={18} />
          </button>
          {snoozing && <SnoozeMenu t={t} language={props.language} feed={feed} actions={actions} onClose={() => setSnoozing(false)} />}
        </span>
      )}
      <button type="button" className="m-icon-button" aria-label={t(feed.is_unread ? "markRead" : "markUnread")} title={t(feed.is_unread ? "markRead" : "markUnread")} onClick={() => actions.mark([feed.key], feed.is_unread ? "read" : "unread")}>
        {feed.is_unread ? <I.Check size={18} /> : <I.Unreads size={18} />}
      </button>
      {!feed.is_cleared && (
        <button type="button" className="m-icon-button" aria-label={t("clearItem")} title={t("clearItem")} onClick={() => actions.mark([feed.key], "clear")}>
          <I.Eraser size={18} />
        </button>
      )}
      <button
        type="button"
        className="m-icon-button"
        aria-label={t("moreActions")}
        aria-expanded={Boolean(menu)}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setMenu(menu ? null : { x: fromStart(sidesOf(box).end - 300), y: box.bottom + 4 });
        }}
      >
        <I.Kebab size={18} />
      </button>
      {menu && <ActivityMenu t={t} language={props.language} feed={feed} at={menu} actions={actions} onClose={() => setMenu(null)} />}
    </span>
  );
  const pick = props.picking && (
    <input type="checkbox" className="m-activity-pick" aria-label={text} checked={props.picked} onClick={(event) => event.stopPropagation()} onChange={props.onPick} />
  );
  const face = reminder ? <span className="m-activity-icon"><I.Clock size={20} /></span> : <Avatar name={who || "?"} size={props.compact ? 20 : 28} id={hidden ? undefined : item.user} />;
  // Answered or done, whatever is read of it since.
  const doneWords = item.todo?.status === "completed" ? t("activityDone") : feed.answered ? t("activityAnswered", { text: plainLines(feed.answered.text, names) }) : "";
  const state = feed.is_unread && item.type !== "message_reaction" ? <span className="m-activity-count" aria-label={t("activityUnreadCount", { count: feed.unread_count ?? 1 })}>{feed.unread_count ?? 1}</span>
    : doneWords ? <span className="m-activity-seen" role="img" aria-label={doneWords} title={doneWords}><I.Check size={12} /></span> : null;
  const own = {
    role: "listitem", "data-leads": "", "data-key": feed.key,
    tabIndex: props.opened || props.first ? 0 : -1, "aria-current": props.opened || undefined,
    onClick: () => actions.open(feed),
    onContextMenu: (event: MouseEvent) => {
      if (event.target instanceof Element && event.target.closest(".m-menu, .m-menu-catch")) return;
      event.preventDefault();
      setMenu({ x: event.clientX, y: event.clientY });
    },
  };
  const placed_ = <span className="m-activity-place">
    {item.type === "dm" ? where[1] : placed(item.list_record?.list_title ?? item.file_comment?.title ?? item.canvas_mention?.title ?? shownPlace)}
  </span>;
  const when = <span className="m-activity-when">{itemTime(t, props.language, at, props.now)}</span>;
  const row = `m-activity-row${props.compact ? " m-compact" : ""}${feed.is_unread ? " m-unread" : ""}${props.picked ? " m-picked" : ""}`;
  return (
    <div className="m-activity-one" role="presentation">
      {pick}
      {props.compact ? (
        <div {...own} className={row}>
          {face}
          <strong className="m-activity-who">{who}</strong>
          <span className="m-activity-state">{state}</span>
          <span className="m-activity-kind">{item.type === "channel_post" ? <I.Hash size={20} /> : where[0] ?? <I.Bubbles size={20} />}</span>
          <span className="m-activity-line">{body}</span>
          {placed_}
          {when}
          {tools}
        </div>
      ) : (
        <div {...own} className={row}>
          {face}
          <div className="m-activity-words">
            <span className="m-activity-top"><strong>{who}</strong>{when}</span>
            <span className="m-activity-text">{body}</span>
            {reminder && item.todo && item.todo.status !== "completed" && (
              <button type="button" className="m-activity-complete" onClick={(event) => (event.stopPropagation(), actions.complete(feed))}>
                <I.Check size={14} /> {t("markDone")}
              </button>
            )}
            <span className="m-activity-where">{where[0]}{placed(where[1])}</span>
          </div>
          {state}
          {tools}
        </div>
      )}
    </div>
  );
}
