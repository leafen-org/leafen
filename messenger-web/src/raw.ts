// What the server's Web API answers of conversations and messages, as the
// messenger reads them, and a message as the screens show it.
import type { ConversationObject } from "./conversationsWire.generated";
import type { MessageObject } from "./messagesWire.generated";
import type { ReminderNote } from "./remind";
import { personOfBot } from "./botPeople";
import { filesOf, type ShownFile } from "./MessageFiles";
import { codeChannelsOf } from "./codeChannels";
import { cardsOf } from "./kit/MessageKit";
import type { Room } from "./huddle/call";
import type { Assisted } from "./kit/Talk";
import { previewsOf } from "./LinkPreview";
import type { ShownMessage } from "./Message";

/** A conversation as conversations.list and .info answer it. */
export type RawChannel = ConversationObject;
/** A message as conversations.history, .replies and the live line carry it;
 * its huddle and its thread with an app as the screens read them, and a
 * reminder note of Slackbot's (the screen's own, never sent). */
export type RawMessage = Omit<MessageObject, "room" | "assistant_app_thread" | "root"> & {
  room?: Room;
  assistant_app_thread?: Assisted;
  root?: RawMessage;
  note?: ReminderNote;
};

/** A forwarded message's original, from Slack's share attachment, its files
 * those of the message it names — and what that forwarded in turn. */
function sharedOf(attachments: unknown, files: ShownFile[]): ShownMessage["shared"] {
  const share = Array.isArray(attachments) ? (attachments as Record<string, unknown>[]).find((one) => one?.is_share === true) : undefined;
  if (!share) return undefined;
  const blocks = Array.isArray(share.message_blocks) ? (share.message_blocks[0] as { message?: { blocks?: unknown } })?.message?.blocks : undefined;
  return {
    channelID: String(share.channel_id ?? ""),
    channelName: typeof share.channel_name === "string" ? share.channel_name : undefined,
    ts: String(share.ts ?? ""),
    author: String(share.author_id ?? ""),
    authorName: String(share.author_name ?? ""),
    text: String(share.text ?? ""),
    blocks,
    private: share.is_private === true,
    files: files.filter((file) => sharedFiles(share).has(file.id)),
    carried: sharedOf(share.attachments, files),
  };
}

const sharedFiles = (share: Record<string, unknown>) => new Set(Array.isArray(share.files) ? (share.files as { id?: string }[]).map((file) => String(file.id)) : []);

/** The files forwarded originals show themselves, not the message again. */
/** Someone's contact a message shares: by their ID here, when this server knows them. */
function contactOf(attachments: unknown): ShownMessage["contact"] {
  const card = Array.isArray(attachments) ? (attachments as Record<string, unknown>[]).find((one) => one?.is_contact === true) : undefined;
  if (!card) return undefined;
  return { id: typeof card.author_id === "string" ? card.author_id : undefined, name: String(card.author_name ?? ""), org: String(card.author_subname ?? "") };
}

function shownInShares(attachments: unknown): Set<string> {
  const ids = new Set<string>();
  const look = (list: unknown) => {
    for (const one of Array.isArray(list) ? (list as Record<string, unknown>[]) : []) {
      if (one?.is_share !== true) continue;
      for (const id of sharedFiles(one)) ids.add(id);
      look(one.attachments);
    }
  };
  look(attachments);
  return ids;
}
export type Counts = Record<string, number>;
// A thread as read; reading says more of its replies are on their way,
// stopped why its later ones couldn't be read.
export type Thread = { parent: ShownMessage; replies: ShownMessage[]; reading?: boolean; stopped?: string };

/** A message as the screens show it, its writer named as the workspace
 * names them now. */
/** Whether a message is marked edited: an app's its app changed
 * (chat.update) isn't on Slack's screen, though its API says it was — only
 * a person's is. */
export const editedShown = (raw: Pick<RawMessage, "edited" | "bot_id">) => Boolean(raw.edited) && !raw.bot_id;

export function shownOf(raw: RawMessage, names: Record<string, string>): ShownMessage {
  const files = filesOf(raw.files) ?? [];
  const inShares = shownInShares(raw.attachments);
  const own = files.filter((file) => !inShares.has(file.id));
  return {
  ts: raw.ts,
  client: raw.client_msg_id,
  user: raw.user ?? personOfBot(raw.bot_id),
  name: raw.username || (raw.user && names[raw.user]) || raw.bot_profile?.name || raw.user || "",
  // A reminder's line keeps Slack's leading space, which Slack's screen doesn't draw.
  text: raw.subtype === "reminder_add" ? (raw.text ?? "").trimStart() : raw.text ?? "",
  subtype: raw.subtype,
  inviter: raw.inviter,
  canvas: raw.canvas,
  canvas_title: raw.canvas_title,
  editors: raw.editors,
  retention_days: raw.retention_days,
  pinnedBy: raw.pinned_info ? raw.pinned_info.pinned_by ?? "" : undefined,
  saved: raw.is_starred,
  edited: editedShown(raw),
  bot: raw.bot_id,
  via: raw.via,
  hidden: Boolean(raw.hidden_by),
  frozen: raw.frozen === "1" || undefined,
  under: raw.username || raw.icons ? { name: raw.username, emoji: raw.icons?.emoji || undefined, image: raw.icons?.image_48 || undefined } : undefined,
  cards: cardsOf(raw.attachments),
  codeChannels: codeChannelsOf(raw.attachments),
  ephemeral: raw.is_ephemeral,
  note: raw.note,
  reactions: raw.reactions,
  thread: raw.thread_ts,
  replyCount: raw.reply_count,
  replyUsers: raw.reply_users,
  latestReply: raw.latest_reply,
  root: raw.root && shownOf(raw.root, names),
  blocks: raw.blocks,
  talk: raw.assistant_app_thread,
  room: raw.room,
  shared: sharedOf(raw.attachments, files),
  contact: contactOf(raw.attachments),
  previews: previewsOf(raw.attachments),
  files: own.length > 0 ? own : undefined,
  fields: Object.fromEntries(
    (["topic", "purpose", "name", "old_name"] as const).flatMap((field) => (raw[field] !== undefined ? [[field, raw[field] ?? ""]] : [])),
  ),
};
}

/** The conversations with where the reader last read one of them — or, with
 * no one named, each at its newest. */
export const readAt = (channels: RawChannel[], id: string, ts = ""): RawChannel[] =>
  channels.map((one) => (id && one.id !== id ? one : { ...one, last_read: ts || (one.latest_ts ?? one.last_read) }));
