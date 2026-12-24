// What the server's Web API answers of conversations and messages, as the
// messenger reads them, and a message as the screens show it.
import type { ConversationObject } from "./conversationsWire.generated";
import type { MessageObject } from "./messagesWire.generated";
import type { ReminderNote } from "./remind";
import { personOfBot } from "./botPeople";
import { filesOf } from "./MessageFiles";
import { codeChannelsOf } from "./codeChannels";
import { cardsOf } from "./kit/MessageKit";
import type { Room } from "./huddle/picks";
import type { Assisted } from "./kit/Talk";
import { broadcast } from "./liveBus";
import { previewsOf } from "./LinkPreview";
import { bridgeOf } from "./BridgeLine";
import { movedOf } from "./MovedLine";
import { reminderOf } from "./ReminderLine";
import { sharedOf, shownInShares } from "./sharedOriginals";
import { sharedSectionOf } from "./sharedSections";
import type { ShownMessage } from "./Message";
import { unseenName } from "./UserMention";

/** A conversation as conversations.list and .info answer it. */
export type RawChannel = ConversationObject;
/** A message as conversations.history, .replies and the live line carry it;
 * its huddle and its thread with an app as the screens read them, and a reminder note of the bot's
 * (the screen's own, never sent). */
export type RawMessage = Omit<MessageObject, "room" | "assistant_app_thread" | "root"> & {
  room?: Room;
  assistant_app_thread?: Assisted;
  root?: RawMessage;
  note?: ReminderNote;
};

/** Someone's contact a message shares: by their ID here, when this server knows them. */
function contactOf(attachments: unknown): ShownMessage["contact"] {
  const card = Array.isArray(attachments) ? (attachments as Record<string, unknown>[]).find((one) => one?.is_contact === true) : undefined;
  if (!card) return undefined;
  return { id: typeof card.author_id === "string" ? card.author_id : undefined, name: String(card.author_name ?? ""), org: String(card.author_subname ?? "") };
}

export type Counts = Record<string, number>;
// A thread as read; reading says more of its replies are on their way,
// stopped why its later ones couldn't be read.
export type Thread = { parent: ShownMessage; replies: ShownMessage[]; reading?: boolean; stopped?: string };

/** A message as the screens show it, its writer named as the workspace
 * names them now. */
/** Whether a message is marked edited: an app's its app changed
 * (chat.update) isn't marked, though the Web API says it was — only a person's is. */
export const editedShown = (raw: Pick<RawMessage, "edited" | "bot_id">) => Boolean(raw.edited) && !raw.bot_id;

// Its conversation isn't read: a search's match carries its own there.
export function shownOf(raw: Omit<RawMessage, "channel">, names: Record<string, string>): ShownMessage {
  // One who wrote it, or brought its writer in, and is among no one known — of another workspace the channel
  // is in, or of another organization — is asked about (usePeople.tsx), never left to be named by their ID.
  const strangers = [raw.user, raw.inviter].filter((id) => id?.startsWith("U") && !names[id]);
  if (strangers.length > 0) broadcast({ type: "meet_people", users: strangers });
  const files = filesOf(raw.files) ?? [];
  const inShares = shownInShares(raw.attachments);
  const own = files.filter((file) => !inShares.has(file.id)), shared = sharedOf(raw.attachments, files);
  return {
  ts: raw.ts,
  client: raw.client_msg_id,
  user: raw.user ?? personOfBot(raw.bot_id),
  name: raw.username || (raw.user && names[raw.user]) || raw.bot_profile?.name || (raw.user ? unseenName() : ""),
  // A reminder's line keeps the Web API's leading space, which the screen doesn't
  // draw.
  text: raw.subtype === "reminder_add" ? (raw.text ?? "").trimStart() : raw.text ?? "",
  subtype: raw.subtype,
  inviter: raw.inviter,
  canvas: raw.canvas,
  canvas_title: raw.canvas_title,
  editors: raw.editors,
  retention_days: raw.retention_days,
  agentViews: raw.agent_views,
  pinnedBy: raw.pinned_info ? raw.pinned_info.pinned_by ?? "" : undefined,
  saved: raw.is_starred,
  edited: editedShown(raw),
  bot: raw.bot_id,
  via: raw.via,
  viaApp: raw.via ? raw.app_id : undefined,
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
  followed: raw.subscribed,
  threadRead: raw.last_read,
  threadUnread: (raw.unread_count ?? 0) > 0 || undefined,
  root: raw.root && shownOf(raw.root, names),
  blocks: raw.blocks,
  talk: raw.assistant_app_thread,
  room: raw.room,
  shared: shared.length > 0 ? shared : undefined,
  contact: contactOf(raw.attachments),
  section: sharedSectionOf(raw.attachments),
  previews: previewsOf(raw.attachments),
  moved: movedOf(raw.metadata),
  bridge: bridgeOf(raw.metadata),
  reminder: raw.subtype === "reminder_add" || raw.user === "USLACKBOT" ? reminderOf(raw.metadata) : undefined,
  files: own.length > 0 ? own : undefined,
  fields: Object.fromEntries(
    (["topic", "purpose", "name", "old_name", "team", "org"] as const).flatMap((field) => (raw[field] !== undefined ? [[field, raw[field] ?? ""]] : [])),
  ),
};
}

/** A thread's first message with the replies it has now, one of them deleted;
 * null for one deleted itself, once none hangs from it. */
export const withRepliesOf = (old: ShownMessage, now: RawMessage): ShownMessage | null =>
  old.subtype === "tombstone" && !now.reply_count ? null : { ...old, replyCount: now.reply_count, replyUsers: now.reply_users, latestReply: now.latest_reply };

/** The conversations with where the reader last read one of them — or, with
 * no one named, each at its newest. */
export const readAt = (channels: RawChannel[], id: string, ts = ""): RawChannel[] =>
  channels.map((one) => (id && one.id !== id ? one : { ...one, last_read: ts || (one.latest_ts ?? one.last_read) }));
