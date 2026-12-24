// What the reader does to a message — react, open its thread, edit, delete,
// pin, save, forward — sent to the server, the screen changed at once and
// put back, saying why, when the server refuses it.
import { callMethod } from "./api";
import { reacted } from "./events";
import { broadcast } from "./liveBus";
import type { Conversation, Person, ShownMessage } from "./Frame";
import type { MessageActions } from "./Message";
import { picturesHere } from "./sendFiles";
import type { useTodos } from "./useTodos";
import { waitingArgs } from "./waitingFiles";

/** Changes a message where it shows; null takes it away. */
export type Change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void;

export function messageActions(scope: {
  me: Person | null;
  open: () => Conversation | null;
  savedChannel: (ts: string) => string | undefined;
  change: Change;
  // Puts a message taken away back where it stood, where the screen can: one
  // that can't takes it away once the server has.
  putBack?: (message: ShownMessage) => void;
  openThread: (ts: string) => void;
  loadSaved: () => Promise<void>;
  // The reader's to-dos, what a reminder set says, and the to-dos' page.
  todos: ReturnType<typeof useTodos>;
  onReminded: (due: Date) => void;
  // Says that a message was made a to-do — one saved moved there —, its to-do done or taken away, or that it was saved.
  onTodo: (what: "added" | "moved" | "done" | "cleared" | "saved") => void;
  // Says what was done to a screen reader, which the screen shows by itself.
  told: (what: "pinnedAloud" | "unpinnedAloud" | "unreadAloud") => void;
  openTodos: () => void;
  // The window a message is forwarded from.
  forward: (message: ShownMessage) => void;
  // Whether the reader left a draft in a thread of the open conversation.
  threadDraftAt: (ts: string) => boolean;
  // Those the reader scheduled in one.
  threadScheduledAt: MessageActions["threadScheduledAt"];
  // Says why something done to a message didn't go; copies a message's link.
  failed: (why: string) => void;
  // A conversation left unread after a time, until it is opened again; what undoes it, null where nobody else wrote since.
  unreadFrom: (channel: string, after: string) => (() => void) | null;
  copyLink: (channel: string, ts: string) => void;
  // What is done with a message that wasn't sent, by the ID it has here.
  left: { again: (client: string) => void; drop: (client: string) => void };
}): MessageActions {
  const { me, change } = scope;
  // A change shown at once that the server then refused is put back and
  // said; a refusal saying it was already so changes nothing.
  const settle = async (call: Promise<{ ok: boolean; error?: string }>, already: string, putBack: () => void) => {
    const answer = await call;
    if (answer.ok || answer.error === already) return;
    putBack();
    scope.failed(answer.error ?? "network");
  };
  // Kept for later or no more, as the server is told.
  const star = (where: string, ts: string, save: boolean) => {
    change(ts, (old) => ({ ...old, saved: save }));
    return settle(callMethod(save ? "stars.add" : "stars.remove", { channel: where, timestamp: ts }), save ? "already_starred" : "not_starred", () =>
      change(ts, (old) => ({ ...old, saved: !save })),
    ).then(() => scope.loadSaved());
  };
  return {
    me: me?.id ?? "",
    onReact: (ts, name, add) => {
      const open = scope.open();
      if (!open || !me) return;
      change(ts, (old) => ({ ...old, reactions: reacted(old.reactions, name, me.id, add) }));
      void settle(callMethod(add ? "reactions.add" : "reactions.remove", { channel: open.id, timestamp: ts, name }), add ? "already_reacted" : "no_reaction", () =>
        change(ts, (old) => ({ ...old, reactions: reacted(old.reactions, name, me.id, !add) })),
      );
    },
    onSendAgain: scope.left.again,
    onDropSend: scope.left.drop,
    onThread: scope.openThread,
    onForward: scope.forward,
    threadDraftAt: scope.threadDraftAt,
    threadScheduledAt: scope.threadScheduledAt,
    onEdit: async (ts, text, blocks, changed) => {
      const open = scope.open();
      if (!open) return "channel_not_found";
      // The edit box holds the message's rich text, which takes its place
      // (shown at once); a refused edit puts the message back as it was.
      const kept: { message?: ShownMessage } = {};
      change(ts, (old) => {
        kept.message = old;
        const files = changed ? { files: changed.files.flatMap(({ id }) => [...(old.files ?? []), ...changed.shown].find((file) => file.id === id) ?? []) } : {};
        return { ...old, text, blocks: blocks ? JSON.parse(blocks) : undefined, ...files, edited: true };
      });
      const said: Record<string, string> = { channel: open.id, ts, text, blocks: blocks ?? "[]" };
      if (changed) said.files = waitingArgs(changed.files).files ?? "[]";
      for (const file of changed?.shown ?? []) if (file.mimetype.startsWith("image/") && file.url.startsWith("blob:")) picturesHere.set(file.id, file.url);
      const answer = await callMethod("chat.update", said);
      if (answer.ok) return null;
      const before = kept.message;
      if (before) change(ts, () => before);
      return answer.error;
    },
    onBroadcast: scope.putBack && ((reply, on) => {
      const open = scope.open();
      if (!open || !scope.putBack) return;
      // In the conversation (or out of it) at once; back as it was where the server refuses.
      scope.putBack({ ...reply, subtype: on ? "thread_broadcast" : "" });
      void settle(callMethod("chat.update", { channel: open.id, ts: reply.ts, reply_broadcast: String(on) }), "", () => scope.putBack?.(reply));
    }),
    onDelete: (ts) => {
      const open = scope.open();
      if (!open) return;
      // Gone at once, as the live line takes it away: one with replies leaves its mark.
      const kept: { message?: ShownMessage } = {};
      if (scope.putBack) {
        change(ts, (old) => {
          kept.message = old;
          return (old.replyCount ?? 0) > 0 ? { ...old, subtype: "tombstone", text: "", reactions: [] } : null;
        });
      }
      // Refused after the reader went on to another conversation, it is there as theirs is read again.
      void settle(callMethod("chat.delete", { channel: open.id, ts }), "message_not_found", () => {
        if (kept.message && scope.open()?.id === open.id) scope.putBack?.(kept.message);
      });
    },
    onRemovePreview: (ts, id, block) => {
      const open = scope.open();
      if (!open) return;
      change(ts, (old) => ({ ...old, previews: old.previews?.filter((one) => one.id !== id) }));
      void callMethod("chat.deleteAttachment", { channel: open.id, ts, attachment: String(id), ...(block ? { block: block === "link" ? "link" : "true" } : {}) })
        .then((answer) => !answer.ok && scope.failed(answer.error));
    },
    onRemoveCard: (ts, url) => {
      const open = scope.open();
      if (open) void callMethod("chat.deleteAttachment", { channel: open.id, ts, link: url }).then((answer) => !answer.ok && scope.failed(answer.error));
    },
    onPress: async (ts, value) => {
      const open = scope.open();
      if (!open) return;
      // A request to invite someone, told an administrator by the messenger's bot: approved or denied as on the
      // admin pages.
      if (value.startsWith("invite_request|")) {
        const [, id, what] = value.split("|");
        const answer = await callMethod(`admin.inviteRequests.${what === "approve" ? "approve" : "deny"}`, { invite_request_id: id });
        if (!answer.ok) scope.failed(answer.error);
        else if (answer.link) broadcast({ type: "invite_links", links: [{ email: answer.email ?? "", ok: true, link: answer.link, mailed: answer.mailed === true }] });
        return;
      }
      // A workflow's button, or a request for access's (another service's bot).
      const answer = await callMethod(value.startsWith("access|") ? "links.requests.decide" : "workflows.steps.press", { channel: open.id, ts, value });
      if (!answer.ok) scope.failed(answer.error);
    },
    onPin: (ts, pin) => {
      const open = scope.open();
      if (!open || !me) return;
      const was: { by?: string } = {};
      change(ts, (old) => {
        was.by = old.pinnedBy;
        return { ...old, pinnedBy: pin ? me.id : undefined };
      });
      scope.told(pin ? "pinnedAloud" : "unpinnedAloud");
      void settle(callMethod(pin ? "pins.add" : "pins.remove", { channel: open.id, timestamp: ts }), pin ? "already_pinned" : "no_pin", () =>
        change(ts, (old) => ({ ...old, pinnedBy: was.by })),
      );
    },
    todoAt: (ts) => {
      const open = scope.open();
      return open ? scope.todos.at(open.id, ts) : undefined;
    },
    // A reminder at a time, a to-do with none (undefined), or done (null).
    onRemind: (ts, due) => {
      const open = scope.open();
      if (!open) return;
      const todo = scope.todos.at(open.id, ts);
      if (due === null) {
        if (todo) void scope.todos.complete(todo.id).then((went) => went && scope.onTodo("done"));
        return;
      }
      // One kept for later is a to-do from then on: it stands in one place.
      const was: { saved?: boolean } = {};
      change(ts, (old) => ((was.saved = old.saved), old));
      void scope.todos.add({ channel: open.id, ts }, due).then((made) => {
        if (!made.ok) return scope.failed(made.why);
        if (was.saved) void star(open.id, ts, false);
        if (due) scope.onReminded(due);
        else scope.onTodo(was.saved ? "moved" : "added");
      });
    },
    onClearTodo: (ts) => {
      const open = scope.open();
      const todo = open && scope.todos.at(open.id, ts);
      if (todo) void scope.todos.remove(todo.id).then((went) => went && scope.onTodo("cleared"));
    },
    onOpenTodos: scope.openTodos,
    // Unread from this message on: the read cursor put just before it.
    onMarkUnread: (ts) => {
      const open = scope.open();
      if (!open) return;
      const [seconds, micros = "0"] = ts.split(".");
      const before = BigInt(seconds) * 1_000_000n + BigInt(micros.padEnd(6, "0")) - 1n;
      const at = `${before / 1_000_000n}.${String(before % 1_000_000n).padStart(6, "0")}`;
      // One's own words are never unread: with nobody else's after it, nothing waits.
      const undo = scope.unreadFrom(open.id, at);
      if (!undo) return;
      scope.told("unreadAloud");
      void settle(callMethod("conversations.mark", { channel: open.id, ts: at }), "", undo);
    },
    onCopyLink: (ts) => {
      const where = scope.savedChannel(ts) ?? scope.open()?.id;
      if (where) scope.copyLink(where, ts);
    },
    onSave: (ts, save) => {
      const where = scope.savedChannel(ts) ?? scope.open()?.id;
      if (!where) return;
      // A to-do put back among what is kept for later is one no more.
      const todo = save ? scope.todos.at(where, ts) : undefined;
      if (todo) void scope.todos.remove(todo.id);
      void star(where, ts, save);
      if (save) scope.onTodo("saved");
    },
  };
}
