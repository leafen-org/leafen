// One item of the Activity tab, as Slack's: who and when, what it says and
// where it came from, unread ones lit; on hover marking it read or unread,
// clearing it and its ⋮ menu; a reminder's "완료로 표시".
import { useState, type ReactNode, type MouseEvent } from "react";
import { fileNameInLine } from "@leafen/shared-web/fileNames";

import { ActivityMenu } from "./ActivityMenu";
import { EmojiFace, EmojiWords } from "./EmojiFace";
import { useCovered } from "./hidePeople";
import * as I from "./icons";
import { MrkdwnText } from "./MessageText";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

export type FeedItem = {
  key: string;
  feed_ts: string;
  is_unread: boolean;
  is_cleared: boolean;
  item: {
    type: string;
    user?: string;
    channel?: string;
    channel_type?: string;
    message?: { ts: string; text?: string; user?: string; thread_ts?: string };
    reaction?: string;
    file_comment?: { id: string; file: string; title: string; filetype: string; anchor: string; thread?: string; text: string };
    // Named in a canvas: which, the section, and its words.
    canvas_mention?: { file: string; title: string; section: string; text: string };
    list_record?: { id: string; list_id: string; list_title: string; text: string };
    todo?: { id: string; title: string; status: string; channel_id?: string; message_ts?: string; text?: string };
  };
};

export const MENTION_KINDS = ["at_user", "at_channel", "at_everyone", "keyword", "canvas_mention"];

/** When an item came: its time today, "어제", else its day. */
export function itemTime(t: Words, language: string, at: Date): string {
  const today = new Date();
  const yesterday = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (at.toDateString() === today.toDateString()) return new Intl.DateTimeFormat(language, clockShape()).format(at);
  if (at.toDateString() === yesterday.toDateString()) return t("yesterday");
  return new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
}

export type RowActions = {
  open: (item: FeedItem) => void;
  mark: (keys: string[], how: "read" | "unread" | "clear") => void;
  clearThrough: (item: FeedItem) => void;
  addTodo: (item: FeedItem) => void;
  copyLink: (item: FeedItem) => void;
  complete: (item: FeedItem) => void;
  mute: (item: FeedItem) => void;
  // A reminder on its message then, or asking when.
  remind: (item: FeedItem, due?: Date) => void;
  openAtHome: (item: FeedItem) => void;
};

export function ActivityRow(props: {
  t: Words;
  language: string;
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
  const reminder = item.type === "reminder";
  const channel = item.channel ?? item.todo?.channel_id ?? "";
  const place = channel ? props.placeName(channel) : "";
  const shownPlace = item.channel_type === "channel" || item.channel_type === "group" || (reminder && channel.startsWith("C")) ? `# ${place}` : place;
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
    : item.list_record ? item.list_record.text || t("untitledItem") : (item.canvas_mention?.text ?? item.file_comment?.text ?? item.message?.text ?? "");
  const where: [ReactNode, string] = item.type === "keyword"
    ? [<I.At size={14} />, t("activityKeywordIn", { place: shownPlace })]
    : item.type === "channel_post"
    ? [<I.Hash size={14} />, t("activityPostIn", { place: shownPlace })]
    : item.canvas_mention
    ? [<I.Canvas size={14} />, t("activityMentionIn", { place: fileNameInLine(item.canvas_mention.title ?? "") || t("untitled") })]
    : MENTION_KINDS.includes(item.type)
    ? [<I.At size={14} />, t("activityMentionIn", { place: shownPlace })]
    : item.type === "thread_v2"
      ? [<I.Thread size={14} />, t("activityThreadIn", { place: shownPlace })]
      : item.type === "message_reaction"
        ? [<I.Smile size={14} />, t("activityReactionIn", { place: shownPlace })]
        : item.type === "internal_channel_invite"
          ? [<I.Send size={14} />, t("activityInvitedTo", { place: shownPlace })]
          : item.file_comment
            ? [<I.Thread size={14} />, t("activityCommentIn", { file: fileNameInLine(item.file_comment.title ?? "") || t("untitled") })]
          : item.list_record
            ? [<I.ListTable size={14} />, t(item.type === "list_record_updated" ? "activityUpdatedIn" : "activityAssignedIn", { list: item.list_record.list_title || t("untitledList") })]
          : reminder
            ? [<I.Bookmark size={14} />, channel ? t("activityReminderIn", { place: shownPlace }) : t("reminder")]
            : [null, t("directMessage")];
  const body =
    item.type === "internal_channel_invite" ? (
      <span>{t("activityInvited", { name: who, place: shownPlace })}</span>
    ) : item.type === "message_reaction" ? (
      <span className="m-activity-reacted">
        <span className="m-activity-emoji"><EmojiFace name={item.reaction ?? ""} /></span>
        <MrkdwnText text={text} names={names} me={props.me} />
      </span>
    ) : (
      <MrkdwnText text={text} names={names} me={props.me} />
    );
  const at = new Date(Number(feed.feed_ts) * 1000);
  const tools = (
    <span className="m-activity-tools" onClick={(event) => event.stopPropagation()}>
      <button type="button" className="m-icon-button" aria-label={t(feed.is_unread ? "markRead" : "markUnread")} title={t(feed.is_unread ? "markRead" : "markUnread")} onClick={() => actions.mark([feed.key], feed.is_unread ? "read" : "unread")}>
        {feed.is_unread ? <I.Check size={16} /> : <I.Bell size={16} />}
      </button>
      {!feed.is_cleared && (
        <button type="button" className="m-icon-button" aria-label={t("clearItem")} title={t("clearItem")} onClick={() => actions.mark([feed.key], "clear")}>
          <I.Eraser size={16} />
        </button>
      )}
      <button
        type="button"
        className="m-icon-button"
        aria-label={t("moreActions")}
        aria-expanded={Boolean(menu)}
        onClick={(event) => {
          const box = event.currentTarget.getBoundingClientRect();
          setMenu(menu ? null : { x: box.right - 260, y: box.bottom + 4 });
        }}
      >
        <I.Kebab size={16} />
      </button>
      {menu && <ActivityMenu t={t} language={props.language} feed={feed} at={menu} actions={actions} onClose={() => setMenu(null)} />}
    </span>
  );
  const pick = props.picking && (
    <input type="checkbox" className="m-activity-pick" aria-label={text} checked={props.picked} onClick={(event) => event.stopPropagation()} onChange={props.onPick} />
  );
  const face = reminder ? <span className="m-activity-icon"><I.Clock size={18} /></span> : <Avatar name={who || "?"} size={props.compact ? 20 : 36} id={hidden ? undefined : item.user} />;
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
  if (props.compact) {
    return (
      <div {...own} className={`m-activity-row m-compact${feed.is_unread ? " m-unread" : ""}`}>
        {pick}
        {face}
        <strong className="m-activity-who">{who}</strong>
        <span className="m-activity-kind">{where[0]}</span>
        <span className="m-activity-line">{body}</span>
        <span className="m-activity-place">
          {item.type === "dm" ? t("directMessage") : <EmojiWords text={item.list_record?.list_title ?? item.file_comment?.title ?? item.canvas_mention?.title ?? shownPlace} />}
        </span>
        <span className="m-activity-when">{itemTime(t, props.language, at)}</span>
        {tools}
      </div>
    );
  }
  return (
    <div {...own} className={`m-activity-row${feed.is_unread ? " m-unread" : ""}`}>
      {pick}
      {face}
      <div className="m-activity-words">
        <span className="m-activity-top">
          <strong>{who}</strong>
          <span className="m-activity-when">{itemTime(t, props.language, at)}</span>
        </span>
        <span className="m-activity-text">{body}</span>
        {reminder && item.todo && (
          item.todo.status === "completed" ? (
            <span className="m-activity-done"><I.Check size={14} /> {t("todoDone")}</span>
          ) : (
            <button type="button" className="m-activity-complete" onClick={(event) => (event.stopPropagation(), actions.complete(feed))}>
              <I.Check size={14} /> {t("markDone")}
            </button>
          )
        )}
        <span className="m-activity-where">{where[0]}<EmojiWords text={where[1]} /></span>
      </div>
      {!feed.is_unread && <span className="m-activity-seen"><I.Check size={14} /></span>}
      {tools}
    </div>
  );
}
