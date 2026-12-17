// What the live line says, applied to the open screen: new, changed and
// deleted messages, replies, reactions, pins, saves, and changes to the
// conversations themselves (made, renamed, joined, left, read elsewhere).
import type { Dispatch, SetStateAction } from "react";

import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import { skinToneFrom } from "./emoji";
import { cardsOf } from "./kit/MessageKit";
import { previewsOf } from "./LinkPreview";
import { broadcast } from "./liveBus";
import { shownOf, type Counts, type RawChannel, type RawMessage, type Thread } from "./raw";
import type { Conversation, Person, ShownMessage } from "./Frame";
import type { LiveEvent } from "./live";
import type { ShownReaction } from "./Message";
import { mentions } from "./mrkdwn";
import { isWatched } from "./seen";

export type EventScope = {
  current: () => Conversation | null;
  known: (channel: string) => boolean;
  me: Person | null;
  shown: (raw: RawMessage) => ShownMessage;
  change: (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void;
  setCurrent: Dispatch<SetStateAction<Conversation | null>>;
  setThread: Dispatch<SetStateAction<Thread | null>>;
  setMessages: Dispatch<SetStateAction<ShownMessage[]>>;
  // A new message put below the newest shown (unless newer are still to read).
  append: (message: ShownMessage) => void;
  setUnread: Dispatch<SetStateAction<Counts>>;
  setMentioned: Dispatch<SetStateAction<Counts>>;
  // A conversation (and a person not known yet) read again alone soon,
  // each once for a burst; a change said in full made without reading.
  touchChannel: (channel?: string, user?: string) => void;
  patchChannel: (id: string, how: (channel: RawChannel) => RawChannel) => void;
  // A conversation's messages of before changed at once: read again.
  historyChanged: (channel: string) => void;
  // Where the reader read a conversation to; every one to its end ("").
  setRead: (channel: string, ts?: string) => void;
  loadPins: (channel: string) => Promise<void>;
  // Everything read anew: the workspace changed as a whole.
  reload: () => void;
  loadSaved: () => Promise<void>;
  drafts: (event: LiveEvent) => void;
  todos: (event: LiveEvent) => void;
  // The reader's sidebar sections changed (in another window too).
  sections: () => void;
  // The reader's activity changed: how many items are unread.
  activity: (event: LiveEvent) => void;
  // One of the reader's other preferences changed (in another window too).
  prefs: (event: LiveEvent) => void;
};

// Whether a message is a reply that stays in its thread (not also sent to
// the channel), which the channel's view leaves out.
function inThreadOnly(raw: { ts: string; thread_ts?: string; subtype?: string }): boolean {
  return Boolean(raw.thread_ts) && raw.thread_ts !== raw.ts && raw.subtype !== "thread_broadcast";
}

export function reacted(reactions: ShownReaction[] | undefined, name: string, user: string, add: boolean): ShownReaction[] {
  const now = (reactions ?? []).map((reaction) => ({ ...reaction, users: [...reaction.users] }));
  const found = now.find((reaction) => reaction.name === name);
  if (add) {
    if (found) {
      if (!found.users.includes(user)) {
        found.users.push(user);
        found.count += 1;
      }
    } else {
      now.push({ name, users: [user], count: 1 });
    }
    return now;
  }
  if (!found) return now;
  found.users = found.users.filter((who) => who !== user);
  found.count = Math.max(0, found.count - 1);
  return now.filter((reaction) => reaction.count > 0);
}

export function onLiveEvent(event: LiveEvent, scope: EventScope): void {
    // Whatever listens beside the App hears every event too.
    broadcast(event);
    if (event.type === "pref_change" && event.name === "preferred_skin_tone") {
      skinToneFrom(event.value);
      return;
    }
    if (event.type === "pref_change") {
      scope.prefs(event);
      // Names shown otherwise by the reader's own choice: written again.
      if (event.name === "names_author" || event.name === "names_mention") scope.reload();
      return;
    }
    if (event.type === "channel_sections_changed") {
      scope.sections();
      return;
    }
    if (event.type === "activity_changed") {
      scope.activity(event);
      return;
    }
    if (event.type === "draft_update" || event.type === "draft_delete" || event.type === "drafts_changed") {
      scope.drafts(event);
      return;
    }
    if (event.type === "todo_changed" || event.type === "todo_removed") {
      scope.todos(event);
      return;
    }
    const open = scope.current();
    const channel = typeof event.channel === "string" ? event.channel : "";
    if (event.type === "message" && event.subtype === "message_changed") {
      // An edit, or its link previews coming or going (no edit: no "edited"),
      // or its files' bytes come from elsewhere (a bridged channel's).
      const message = (event as unknown as MessageChangedEvent).message as RawMessage;
      const { text = "", blocks, edited, attachments, assistant_app_thread: talk, room, hidden_by: hiddenBy } = message;
      const files = Array.isArray(message.files) ? { files: shownOf(message, {}).files } : {};
      scope.change(message.ts, (old) => ({
        ...old, text, blocks, edited: Boolean(edited), hidden: Boolean(hiddenBy), previews: previewsOf(attachments), cards: cardsOf(attachments), talk, room, ...files,
      }));
      return;
    }
    // What an app adds to a message it is writing: its words go on from
    // where they ended. Behind, it comes whole with its next writing down.
    if (event.type === "message_stream") {
      const { block = 0, from = 0, text = "" } = event as { block?: number; from?: number; text?: string };
      scope.change(String(event.ts ?? ""), (old) => {
        const blocks = Array.isArray(old.blocks) ? (old.blocks as { type?: string; text?: string }[]) : [];
        const had = blocks[block]?.text ?? "";
        if (had.length !== from) return old;
        return { ...old, text: old.text + text, blocks: blocks.map((one, at) => (at === block ? { ...one, text: had + text } : one)) };
      });
      return;
    }
    // Deleted under its people: they start anew from what is left.
    if (event.type === "workspace_deleted") return window.location.assign(import.meta.env.BASE_URL);
    if (event.type === "workspace_changed" || event.type === "team_rename" || event.type === "team_icon_change") return scope.reload();
    // Names shown otherwise (admin › settings): written again.
    if (event.type === "team_pref_change" && (event.name === "display_real_names" || event.name === "display_real_names_in_mentions")) return scope.reload();
    if (event.type === "ephemeral_gone") return scope.change(String(event.ts ?? ""), () => null);
    // A file deleted leaves every message it was on.
    if (event.type === "file_deleted") {
      const gone = String(event.file_id ?? "");
      const drop = (list: ShownMessage[]) => list.map((one) => (one.files?.some((file) => file.id === gone) ? { ...one, files: one.files.filter((file) => file.id !== gone) } : one));
      scope.setMessages(drop);
      scope.setThread((open) => (open ? { parent: drop([open.parent])[0]!, replies: drop(open.replies) } : open));
      return;
    }
    if (event.type === "message" && event.subtype === "message_deleted") {
      const gone = (event as unknown as MessageDeletedEvent).deleted_ts;
      scope.change(gone, (old) =>
        (old.replyCount ?? 0) > 0 ? { ...old, subtype: "tombstone", text: "", reactions: [] } : null,
      );
      return;
    }
    if (event.type === "message" && typeof event.ts === "string") {
      const raw = event as unknown as RawMessage;
      // A conversation the sidebar doesn't know yet: a new group direct
      // message, say.
      // So is someone met for the first time, in a channel shared with their
      // organization.
      if (channel) scope.touchChannel(scope.known(channel) ? undefined : channel, typeof event.user === "string" ? event.user : undefined);
      // Words for the reader alone: shown where they are, counted nowhere.
      if (raw.is_ephemeral) {
        if (open?.id !== channel) return;
        // In a thread, where it stands; drawn anew, in its own place.
        const alone = scope.shown(raw);
        scope.change(alone.ts, () => alone);
        if (raw.thread_ts) scope.setThread((now) => (now && now.parent.ts === raw.thread_ts && !now.replies.some((one) => one.ts === alone.ts) ? { ...now, replies: [...now.replies, alone] } : now));
        else scope.append(alone);
        return;
      }
      if (raw.subtype === "channel_topic" && open?.id === channel) {
        scope.setCurrent((now) => (now?.kind === "channel" ? { ...now, topic: raw.topic ?? "" } : now));
      }
      if (open && open.id === channel) {
        const message = scope.shown(raw);
        // A reply counts in its thread, also sent to the conversation or not;
        // one also sent stands in the conversation too.
        if (raw.thread_ts && raw.thread_ts !== raw.ts) {
          const parentTS = raw.thread_ts;
          scope.change(parentTS, (parent) => ({
            ...parent,
            replyCount: (parent.replyCount ?? 0) + 1,
            replyUsers: [...new Set([...(parent.replyUsers ?? []), message.user])],
            latestReply: message.ts,
          }));
          scope.setThread((now) =>
            now && now.parent.ts === parentTS && !now.replies.some((r) => r.ts === message.ts)
              ? { ...now, replies: [...now.replies, message] }
              : now,
          );
        }
        if (!inThreadOnly(raw)) scope.append(message);
      }
      // It is the conversation's newest message now, as conversations.list says one.
      if (!inThreadOnly(raw)) {
        scope.patchChannel(channel, (old) => (Number(old.latest?.ts ?? 0) < Number(raw.ts)
          ? { ...old, latest: raw, ...(old.is_open === false ? { is_open: true } : {}) } : old));
      }
      // Unread until the reader sees it: the open conversation's list says
      // so as it draws it, when it is before them (seen.ts). Who came or went
      // is nothing to read.
      if (raw.subtype !== "channel_join" && raw.subtype !== "channel_leave" && event.user !== scope.me?.id && !inThreadOnly(raw) && !(open?.id === channel && isWatched())) {
        scope.setUnread((counts) => ({ ...counts, [channel]: (counts[channel] ?? 0) + 1 }));
        if (scope.me && mentions(raw.text ?? "", scope.me.id)) {
          scope.setMentioned((counts) => ({ ...counts, [channel]: (counts[channel] ?? 0) + 1 }));
        }
      }
      return;
    }
    if (event.type === "reaction_added" || event.type === "reaction_removed") {
      const item = event.item as { channel?: string; ts?: string };
      if (!open || item.channel !== open.id || !item.ts) return;
      const add = event.type === "reaction_added";
      scope.change(item.ts, (old) => ({ ...old, reactions: reacted(old.reactions, String(event.reaction), String(event.user), add) }));
      return;
    }
    if (event.type === "pin_added" || event.type === "pin_removed") {
      const item = event.item as { channel?: string; message?: { ts?: string } };
      if (!open || item.channel !== open.id || !item.message?.ts) return;
      const by = event.type === "pin_added" ? String(event.user) : undefined;
      scope.change(item.message.ts, (old) => ({ ...old, pinnedBy: by }));
      void scope.loadPins(open.id);
      return;
    }
    if (event.type === "star_added" || event.type === "star_removed") {
      const item = event.item as { type?: string; channel?: string; message?: { ts?: string } };
      // A conversation starred (or not): its place in the sidebar.
      if (item.type !== "message" && item.channel) {
        const on = event.type === "star_added";
        scope.patchChannel(item.channel, (old) => ({ ...old, is_starred: on }));
        return;
      }
      if (item.message?.ts && open && item.channel === open.id) {
        const on = event.type === "star_added";
        scope.change(item.message.ts, (old) => ({ ...old, saved: on }));
      }
      void scope.loadSaved();
      return;
    }
    if (event.type === "channel_rename" || event.type === "group_rename") {
      const renamed = event.channel as { id?: string; name?: string };
      scope.setCurrent((now) => (now?.kind === "channel" && now.id === renamed.id ? { ...now, name: renamed.name ?? now.name } : now));
      if (renamed.id && renamed.name) {
        const name = renamed.name;
        scope.patchChannel(renamed.id, (old) => ({ ...old, name }));
      }
    } else if (event.type.endsWith("_archive") || event.type.endsWith("_unarchive")) {
      const archived = event.type.endsWith("_archive");
      // A copy of another server's channel, cut off from it, is frozen: shared no more, never brought back.
      const frozen = archived && event.is_frozen === true;
      scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel ? { ...now, archived, frozen } : now));
      if (channel) scope.patchChannel(channel, (old) => ({ ...old, is_archived: archived, ...(frozen ? { is_frozen: true, is_ext_shared: false } : {}) }));
    } else if (event.type === "mpim_rename") {
      // A group direct message named, or its name taken away.
      const renamed = event.channel as { id?: string; name?: string };
      if (renamed.id) scope.patchChannel(renamed.id, (old) => ({ ...old, name: renamed.name || undefined }));
    } else if (/^(channel_converted_to_p(rivate|ublic)|channel_deleted|group_deleted|channel_(un)?shared)$/.test(event.type)) {
      // Private, public, shared with another organization or no more, or gone now: read again (gone for those not in it).
      scope.touchChannel(channel);
    } else if (event.type === "group_converted_to_channel") {
      // A group direct message made a private channel: read again, and the
      // open one shown as the channel it is now.
      scope.touchChannel(channel);
      const name = String(event.name ?? "");
      scope.setCurrent((now) => (now?.kind === "group" && now.id === channel ? { kind: "channel", id: channel, name, members: now.people.length + 1 } : now));
    } else if (event.type === "channel_left" || event.type === "group_left") {
      scope.touchChannel(channel);
    } else if (event.type === "channel_joined") {
      // In it for good now (a temporary membership kept): read again.
      scope.touchChannel((event.channel as { id?: string } | undefined)?.id);
    } else if (event.type === "channel_created") {
      const made = event.channel as { id?: string } | undefined;
      scope.touchChannel(made?.id);
    } else if (event.type === "member_joined_channel" || event.type === "member_left_channel") {
      scope.touchChannel(channel, typeof event.user === "string" ? event.user : undefined);
    } else if (/^(im|mpim)_(open|close)$/.test(event.type) && channel) {
      // Hidden from the sidebar, or opened again, here or on another screen;
      // one made just now, not known here yet, read.
      if (event.type.endsWith("_open") && !scope.known(channel)) scope.touchChannel(channel);
      else scope.patchChannel(channel, (old) => ({ ...old, is_open: event.type.endsWith("_open") }));
    } else if (event.type.endsWith("_history_changed") && channel) {
      scope.historyChanged(channel);
    } else if (event.type === "all_marked") {
      scope.setUnread(() => ({}));
      scope.setMentioned(() => ({}));
      scope.setRead("");
    } else if (event.type.endsWith("_marked") && channel) {
      // Read up to where it was marked: what is left after it (some, when
      // a message was marked unread).
      const left = typeof event.unread_count_display === "number" ? event.unread_count_display : 0;
      scope.setUnread((counts) => ({ ...counts, [channel]: left }));
      // Opened again, it opens from there.
      if (typeof event.ts === "string") scope.setRead(channel, event.ts);
      if (left === 0) scope.setMentioned((counts) => ({ ...counts, [channel]: 0 }));
    }
}
