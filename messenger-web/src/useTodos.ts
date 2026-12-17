// The reader's to-dos, as Slack's: messages they set a reminder on (and
// words of their own), when each is due, and which are done.
import { useCallback, useRef, useState } from "react";

import { act, acted } from "./act";
import { callMethod, nextCursor } from "./api";
import { clockShape } from "./myPrefs";

// A message's to-do carries the message's words for its row, and whether
// the message was deleted since.
export type Todo = {
  id: string;
  title: string;
  done: boolean;
  due?: number;
  channel?: string;
  ts?: string;
  created: number;
  completed?: number;
  text?: string;
  gone?: boolean;
  // The canvas or list (or other file) a to-do is of.
  file?: { id: string; kind: "canvas" | "list" | "file" };
};
type Raw = {
  id: string;
  title?: string;
  status?: string;
  date_due?: number;
  channel_id?: string;
  message_ts?: string;
  date_created?: number;
  date_completed?: number;
  text?: string;
  message_deleted?: boolean;
  file_id?: string;
  file_type?: string;
};

function fromRaw(raw: Raw): Todo {
  return {
    id: raw.id,
    title: raw.title ?? "",
    done: raw.status === "completed",
    due: raw.date_due,
    channel: raw.channel_id,
    ts: raw.message_ts,
    created: raw.date_created ?? 0,
    completed: raw.date_completed,
    text: raw.text,
    gone: raw.message_deleted,
    file: raw.file_id ? { id: raw.file_id, kind: raw.file_type === "list" ? "list" : raw.file_type === "quip" ? "canvas" : "file" } : undefined,
  };
}

const seconds = (at: Date) => String(Math.floor(at.getTime() / 1000));

export function useTodos() {
  const [todos, setTodos] = useState<Todo[]>([]);
  const now = useRef(todos);
  now.current = todos;
  const keep = useCallback((raw: Raw) => {
    const todo = fromRaw(raw);
    setTodos((now) => [...now.filter((other) => other.id !== todo.id), todo]);
  }, []);
  // Every one, done ones too, fifty at a time (todos.list); a read that fails
  // leaves the to-dos as they were and is tried again.
  const load = useCallback(async () => {
    const all: Raw[] = [];
    let cursor = "";
    do {
      const answer = await callMethod("todos.list", { status: "all", limit: "50", ...(cursor ? { cursor } : {}) });
      if (!answer.ok || !Array.isArray(answer.todos)) {
        window.setTimeout(() => void load(), 3000);
        return;
      }
      all.push(...(answer.todos as Raw[]));
      cursor = nextCursor(answer);
    } while (cursor);
    setTodos(all.map(fromRaw));
  }, []);
  /** A reminder on a message (due then, or with no time) — the message's
   * to-do again, open, when it has one —, or words of one's own: the to-do
   * made, or why it wasn't. */
  const add = useCallback(
    async (place: { channel: string; ts: string } | { title: string }, due?: Date) => {
      const known = "channel" in place ? now.current.find((todo) => todo.channel === place.channel && todo.ts === place.ts) : undefined;
      const answer = known
        ? await callMethod("todos.update", { todo_id: known.id, status: "pending", date_due: due ? seconds(due) : "0" })
        : await callMethod("todos.create", {
            ...("channel" in place ? { channel_id: place.channel, message_ts: place.ts } : { title: place.title }),
            ...(due ? { date_due: seconds(due) } : {}),
          });
      if (!answer.ok) return { ok: false as const, why: answer.error };
      keep(answer.todo as Raw);
      return { ok: true as const, todo: fromRaw(answer.todo as Raw) };
    },
    [keep],
  );
  const complete = useCallback(
    async (id: string, done = true) => {
      const answer = await acted("todos.update", { todo_id: id, status: done ? "completed" : "pending" });
      if (answer.ok) keep(answer.todo as Raw);
      return answer.ok;
    },
    [keep],
  );
  /** A new reminder (null takes it away) or new words of one's own. */
  const update = useCallback(
    async (id: string, change: { due?: Date | null; title?: string }) => {
      const args: Record<string, string> = { todo_id: id };
      if (change.due !== undefined) args.date_due = change.due ? seconds(change.due) : "0";
      if (change.title !== undefined) args.title = change.title;
      const answer = await acted("todos.update", args);
      if (answer.ok) keep(answer.todo as Raw);
    },
    [keep],
  );
  const remove = useCallback(async (id: string) => {
    let gone: Todo | undefined;
    setTodos((now) => {
      gone = now.find((todo) => todo.id === id) ?? gone;
      return now.filter((todo) => todo.id !== id);
    });
    return act("todos.remove", { todo_id: id }, () => gone && setTodos((now) => [...now.filter((todo) => todo.id !== id), gone as Todo]));
  }, []);
  const onEvent = useCallback(
    (event: { type: string; todo?: unknown; todo_id?: unknown }) => {
      if (event.type === "todo_changed" && event.todo) keep(event.todo as Raw);
      else if (event.type === "todo_removed" && typeof event.todo_id === "string") setTodos((now) => now.filter((todo) => todo.id !== event.todo_id));
    },
    [keep],
  );
  /** A message's open to-do. */
  const at = useCallback((channel: string, ts: string) => todos.find((todo) => !todo.done && todo.channel === channel && todo.ts === ts), [todos]);
  return { todos, load, add, complete, update, remove, onEvent, at };
}

/** When something is due or was, as Slack says it: "in 30 minutes", "3 minutes ago". */
export function fromNow(language: string, at: number, now = Date.now()): string {
  const seconds = at - now / 1000;
  const format = new Intl.RelativeTimeFormat(language, { numeric: "always" });
  const minutes = Math.round(seconds / 60);
  if (minutes === 0) return new Intl.RelativeTimeFormat(language, { numeric: "auto" }).format(0, "second");
  if (Math.abs(minutes) < 60) return format.format(minutes, "minute");
  const hours = Math.round(seconds / 3600);
  if (Math.abs(hours) < 24) return format.format(hours, "hour");
  return format.format(Math.round(seconds / 86400), "day");
}

/** How long from now a time is, or was, as words without "ago" or "in":
 * "9 hours" — Slack's English "To-do overdue by 9 hours". */
export function spanWords(language: string, at: number, now = Date.now()): string {
  const seconds = Math.abs(at - now / 1000);
  const words = (count: number, unit: "minute" | "hour" | "day") =>
    new Intl.NumberFormat(language, { style: "unit", unit, unitDisplay: "long" }).format(count);
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return words(minutes, "minute");
  const hours = Math.round(seconds / 3600);
  if (hours < 24) return words(hours, "hour");
  return words(Math.round(seconds / 86400), "day");
}

/** What the toast says of a reminder set: "today at 12:42 AM", as Slack's
 * (its "at" in Korean too). */
export function reminderWords(t: (word: "reminderSet" | "todayWord" | "tomorrowWord", fill?: Record<string, string>) => string, language: string, due: Date): string {
  const now = new Date();
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  const day =
    due.toDateString() === now.toDateString()
      ? t("todayWord")
      : due.toDateString() === tomorrow.toDateString()
        ? t("tomorrowWord")
        : new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(due);
  return t("reminderSet", { day, time: new Intl.DateTimeFormat(language, clockShape()).format(due) });
}
