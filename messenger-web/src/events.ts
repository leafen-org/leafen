// What the live line says, applied to the open screen: new, changed and
// deleted messages, replies, reactions, pins, saves, and changes to the
// conversations themselves (made, renamed, joined, left, read elsewhere).
import type { Dispatch, SetStateAction } from "react";

import type { MessageChangedEvent, MessageDeletedEvent } from "./chatWire.generated";
import type { PinEvent } from "./pinsWire.generated";
import type { ReactionEvent } from "./reactionsWire.generated";
import type { StarEvent } from "./starsWire.generated";
import { skinToneFrom } from "./emoji";
import { addToPage } from "./keptPages";
import { codeChannelsOf } from "./codeChannels";
import { withCodeEvent } from "./codeStates";
import { cardsOf } from "./kit/MessageKit";
import { previewsOf } from "./LinkPreview";
import { broadcast, useLive } from "./liveBus";
import { editedShown, shownOf, withRepliesOf, type Counts, type RawChannel, type RawMessage, type Thread } from "./raw";
import type { Conversation, Person, ShownMessage } from "./Frame";
import { inviteesGone, withWhoCame } from "./invitees";
import type { LiveEvent } from "./live";
import type { ShownReaction } from "./Message";
import { mentions } from "./mrkdwn";
import { broadcastsHere } from "./useNotifyPrefs";
import { isWatched } from "./seen";
import { backIn } from "./useMessageChange";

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

/** What this screen says of a thread of the open conversation: read to its newest reply, or followed or
 * not from now on; whether it was such. */
function ofThread(event: LiveEvent, change: EventScope["change"]): boolean {
  if (event.type === "thread_seen") change(String(event.thread_ts), (old) => (old.threadUnread ? { ...old, threadUnread: undefined, threadRead: String(event.ts) } : old));
  else if (event.type === "thread_followed") change(String(event.thread_ts), (old) => ({ ...old, followed: event.on === true, ...(event.on === true ? {} : { threadUnread: undefined }) }));
  else return false;
  return true;
}

/** Hears it for the App's conversation, whose own events come from the server alone. */
export function useThreadMarks(current: { current: { id: string } | null }, change: EventScope["change"]) {
  useLive((event) => void (event.channel === current.current?.id && ofThread(event, change)));
}

export function onLiveEvent(event: LiveEvent, scope: EventScope): void {
    // Whatever listens beside the App hears every event too.
    broadcast(event);
    applyLive(event, scope);
}

/** What one event does to the screen: to the conversation open in a scope —
 * the App's, or a split view's beside it, whose scope leaves what all
 * conversations share to the App's — and to what is known of them all. */
export function applyLive(event: LiveEvent, scope: EventScope): void {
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
      const { text = "", blocks, attachments, assistant_app_thread: talk, room, hidden_by: hiddenBy } = message;
      const files = Array.isArray(message.files) ? { files: shownOf(message, {}).files } : {};
      scope.change(message.ts, (old) => ({
        ...old, text, blocks, edited: editedShown(message), hidden: Boolean(hiddenBy), previews: previewsOf(attachments), cards: cardsOf(attachments),
        codeChannels: codeChannelsOf(attachments), talk, room, ...files,
        // One more said by a line there: who else updated a canvas, another tab an agent added.
        editors: message.editors, canvas_title: message.canvas_title, agentViews: message.agent_views,
      }));
      // A reply sent to its channel after it was written, or taken out of it: there, or no longer.
      const before = (event as unknown as MessageChangedEvent).previous_message as RawMessage | undefined;
      if (message.thread_ts && message.thread_ts !== message.ts && before && (before.subtype ?? "") !== (message.subtype ?? "") && open?.id === channel) {
        const shown = scope.shown(message);
        scope.change(message.ts, (old) => ({ ...old, subtype: shown.subtype }));
        scope.setMessages((now) => (shown.subtype === "thread_broadcast" ? backIn(now, shown) : now.filter((one) => one.ts !== shown.ts)));
      }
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
    // Someone only invited came, or their invitation was taken back: who came
    // stands where they did, nothing read again.
    const gone = inviteesGone(event);
    if (gone) {
      scope.setMessages((now) => withWhoCame(now, gone));
      scope.setThread((now) => withWhoCame(now, gone));
      scope.setCurrent((now) => withWhoCame(now, gone));
      return;
    }
    if (event.type === "workspace_changed" || event.type === "team_rename" || event.type === "team_icon_change") return scope.reload();
    // Names shown otherwise (admin › settings): written again.
    if (event.type === "team_pref_change" && (event.name === "display_real_names" || event.name === "display_real_names_in_mentions")) return scope.reload();
    if (open?.id === channel && ofThread(event, scope.change)) return;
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
      const { deleted_ts: gone, thread } = event as unknown as MessageDeletedEvent;
      scope.change(gone, (old) =>
        (old.replyCount ?? 0) > 0 ? { ...old, subtype: "tombstone", text: "", reactions: [] } : null,
      );
      // A reply: its thread counts it no more.
      if (thread) scope.change(thread.ts, (old) => withRepliesOf(old, thread as RawMessage));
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
          const self = scope.me?.id ?? "", own = message.user === self;
          scope.change(parentTS, (parent) => {
            // One the reader began, answered or is called in is followed, unless they said otherwise.
            const followed = own || parent.followed || mentions(raw.text ?? "", self, false) || (parent.followed === undefined && parent.user === self);
            return {
              ...parent,
              replyCount: (parent.replyCount ?? 0) + 1,
              replyUsers: [...new Set([...(parent.replyUsers ?? []), message.user])],
              latestReply: message.ts,
              followed,
              ...(own ? { threadUnread: undefined, threadRead: message.ts } : followed ? { threadUnread: true } : {}),
            };
          });
          scope.setThread((now) =>
            now && now.parent.ts === parentTS && !now.replies.some((r) => r.ts === message.ts)
              ? { ...now, replies: [...now.replies, message] }
              : now,
          );
        }
        if (!inThreadOnly(raw)) scope.append(message);
      } else if (!inThreadOnly(raw)) addToPage(channel, scope.shown(raw));
      // It is the conversation's newest message now.
      if (!inThreadOnly(raw)) {
        scope.patchChannel(channel, (old) => (Number(old.latest_ts ?? 0) < Number(raw.ts)
          ? { ...old, latest_ts: raw.ts, ...(old.is_open === false && !old.record_channel ? { is_open: true } : {}) } : old));
      }
      // Unread until the reader sees it: the open conversation's list says
      // so as it draws it, when it is before them (seen.ts). Who came or went
      // is nothing to read.
      if (raw.subtype !== "channel_join" && raw.subtype !== "channel_leave" && event.user !== scope.me?.id && !inThreadOnly(raw) && !(open?.id === channel && isWatched())) {
        scope.setUnread((counts) => ({ ...counts, [channel]: (counts[channel] ?? 0) + 1 }));
        if (scope.me && mentions(raw.text ?? "", scope.me.id, broadcastsHere(channel))) {
          scope.setMentioned((counts) => ({ ...counts, [channel]: (counts[channel] ?? 0) + 1 }));
        }
      }
      return;
    }
    if (event.type === "reaction_added" || event.type === "reaction_removed") {
      const item = (event as unknown as ReactionEvent).item;
      if (!open || item.channel !== open.id || !item.ts) return;
      const add = event.type === "reaction_added";
      scope.change(item.ts, (old) => ({ ...old, reactions: reacted(old.reactions, String(event.reaction), String(event.user), add) }));
      return;
    }
    if (event.type === "pin_added" || event.type === "pin_removed") {
      const item = (event as unknown as PinEvent).item;
      if (!open || item.channel !== open.id || !item.message?.ts) return;
      const by = event.type === "pin_added" ? String(event.user) : undefined;
      scope.change(item.message.ts, (old) => ({ ...old, pinnedBy: by }));
      void scope.loadPins(open.id);
      return;
    }
    if (event.type === "star_added" || event.type === "star_removed") {
      const item = (event as unknown as StarEvent).item;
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
    } else if (/^(channel_converted_to_p(rivate|ublic)|channel_deleted|group_deleted|channel_(un)?shared|channel_members_changed)$/.test(event.type)) {
      // Private, public, shared with another organization or no more, fewer in it, or gone now: read again (gone for those not in it).
      scope.touchChannel(channel);
    } else if (event.type === "group_converted_to_channel") {
      // A group direct message made a private channel: read again, and the
      // open one shown as the channel it is now.
      scope.touchChannel(channel);
      const name = String(event.name ?? "");
      scope.setCurrent((now) => (now?.kind === "group" && now.id === channel ? { kind: "channel", id: channel, name, members: now.people.length + 1 } : now));
    } else if (event.type === "channel_left" || event.type === "group_left") {
      scope.touchChannel(channel);
      // Out of the open public channel without leaving it here (a temporary
      // membership over, another window's leave): it shows as it would
      // opened anew, not joined — its join card in place of the box.
      if (event.type === "channel_left") {
        scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel && now.member !== false ? { ...now, member: false } : now));
      }
    } else if (event.type === "channel_joined") {
      // In it for good now (a temporary membership kept): read again.
      scope.touchChannel((event.channel as { id?: string } | undefined)?.id);
    } else if (event.type === "channel_created" || event.type === "im_created") {
      // A direct message begun by someone else stands on the list at once, before anything is said in it.
      const made = event.channel as { id?: string } | undefined;
      scope.touchChannel(made?.id);
    } else if (event.type === "member_joined_channel" || event.type === "member_left_channel") {
      scope.touchChannel(channel, typeof event.user === "string" ? event.user : undefined);
      // The reader joined the channel open here in another window: its box in place of the join card.
      if (event.type === "member_joined_channel" && event.user === scope.me?.id) {
        scope.setCurrent((now) => (now?.kind === "channel" && now.id === channel && now.member === false ? { ...now, member: true } : now));
      }
    } else if (event.type === "agent_channel_changed" || (event.type === "agent_session" && !event.thread_ts)) {
      // How a code channel's work stands, or its pull request.
      scope.patchChannel(channel || String(event.channel_id), (old) => withCodeEvent(old, event));
    } else if (/^(im|mpim|code_channel)_(open|close)$/.test(event.type) && channel) {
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
    } else if (event.type === "all_unmarked") {
      // Taken back: how far each had been read is read anew.
      scope.reload();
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
