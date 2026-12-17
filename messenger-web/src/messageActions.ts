// What the reader does to a message — react, open its thread, edit, delete,
// pin, save, forward — sent to the server, the screen changed at once and
// put back, saying why, when the server refuses it.
import { callMethod } from "./api";
import { reacted } from "./events";
import { broadcast } from "./liveBus";
import type { Conversation, Person, ShownMessage } from "./Frame";
import type { MessageActions } from "./Message";
import type { useTodos } from "./useTodos";

/** Changes a message where it shows; null takes it away. */
export type Change = (ts: string, how: (message: ShownMessage) => ShownMessage | null) => void;

export function messageActions(scope: {
  me: Person | null;
  open: () => Conversation | null;
  savedChannel: (ts: string) => string | undefined;
  change: Change;
  openThread: (ts: string) => void;
  loadSaved: () => Promise<void>;
  // The reader's to-dos, what a reminder set says, and the to-dos' page.
  todos: ReturnType<typeof useTodos>;
  onReminded: (due: Date) => void;
  openTodos: () => void;
  // The window a message is forwarded from.
  forward: (message: ShownMessage) => void;
  // Whether the reader left a draft in a thread of the open conversation.
  threadDraftAt: (ts: string) => boolean;
  // Says why something done to a message didn't go; copies a message's link.
  failed: (why: string) => void;
  // A conversation left unread from a message on, until it is opened again.
  hold: (channel: string) => void;
  copyLink: (channel: string, ts: string) => void;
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
    onThread: scope.openThread,
    onForward: scope.forward,
    threadDraftAt: scope.threadDraftAt,
    onEdit: async (ts, text, blocks) => {
      const open = scope.open();
      if (!open) return "channel_not_found";
      // The edit box holds the message's rich text, which takes its place
      // (shown at once); a refused edit puts the message back as it was.
      const kept: { message?: ShownMessage } = {};
      change(ts, (old) => {
        kept.message = old;
        return { ...old, text, blocks: blocks ? JSON.parse(blocks) : undefined, edited: true };
      });
      const answer = await callMethod("chat.update", { channel: open.id, ts, text, blocks: blocks ?? "[]" });
      if (answer.ok) return null;
      const before = kept.message;
      if (before) change(ts, () => before);
      return answer.error;
    },
    onDelete: (ts) => {
      const open = scope.open();
      if (!open) return;
      void settle(callMethod("chat.delete", { channel: open.id, ts }), "message_not_found", () => undefined);
    },
    onRemovePreview: (ts, id, block) => {
      const open = scope.open();
      if (!open) return;
      change(ts, (old) => ({ ...old, previews: old.previews?.filter((one) => one.id !== id) }));
      void callMethod("chat.deleteAttachment", { channel: open.id, ts, attachment: String(id), ...(block ? { block: "true" } : {}) })
        .then((answer) => !answer.ok && scope.failed(answer.error));
    },
    onPress: async (ts, value) => {
      const open = scope.open();
      if (!open) return;
      // A request to invite someone, told an administrator by Slackbot: approved or denied as on the admin pages.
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
        if (todo) void scope.todos.complete(todo.id);
        return;
      }
      void scope.todos.add({ channel: open.id, ts }, due).then((made) => {
        if (!made.ok) scope.failed(made.why);
        else if (due) scope.onReminded(due);
      });
    },
    onOpenTodos: scope.openTodos,
    // Unread from this message on: the read cursor put just before it.
    onMarkUnread: (ts) => {
      const open = scope.open();
      if (!open) return;
      const [seconds, micros = "0"] = ts.split(".");
      const before = BigInt(seconds) * 1_000_000n + BigInt(micros.padEnd(6, "0")) - 1n;
      const at = `${before / 1_000_000n}.${String(before % 1_000_000n).padStart(6, "0")}`;
      scope.hold(open.id);
      void settle(callMethod("conversations.mark", { channel: open.id, ts: at }), "", () => undefined);
    },
    onCopyLink: (ts) => {
      const where = scope.savedChannel(ts) ?? scope.open()?.id;
      if (where) scope.copyLink(where, ts);
    },
    onSave: (ts, save) => {
      const where = scope.savedChannel(ts) ?? scope.open()?.id;
      if (!where) return;
      change(ts, (old) => ({ ...old, saved: save }));
      void settle(callMethod(save ? "stars.add" : "stars.remove", { channel: where, timestamp: ts }), save ? "already_starred" : "not_starred", () =>
        change(ts, (old) => ({ ...old, saved: !save })),
      ).then(() => scope.loadSaved());
    },
  };
}
