// The reader's to-dos: messages they set a reminder on (and words of their
// own), when each is due, and which are done.
import { useCallback, useEffect, useRef, useState } from "react";

import { randomUUID } from "@leafen/shared-web/browserCrypto";

import { act, acted } from "./act";
import { callMethod, nextCursor } from "./api";
import { holdTodos, type CanvasDay } from "./heldTodos";
import { useLive } from "./liveBus";
import { clockShape } from "./myPrefs";
import type { TodoChangedEvent, TodoObject, TodoRemovedEvent } from "./todosWire.generated";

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
  // Who wrote the message it is of.
  writer?: string;
  // The canvas or list (or other file) a to-do is of; and of a list, the
  // item it is about, of a canvas, the day in it, and its title.
  file?: { id: string; kind: "canvas" | "list" | "file" };
  record?: string;
  listTitle?: string;
};
// A to-do as the server says it; one the live line tells of is read the same way.
type Raw = TodoObject;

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
    writer: raw.message_user,
    file: raw.file_id ? { id: raw.file_id, kind: raw.file_type === "list" ? "list" : raw.file_type === "quip" ? "canvas" : "file" } : undefined,
    record: raw.record_id,
    listTitle: raw.file_title,
  };
}

// The ID of a to-do drawn before the server has given it one begins so.
const DRAWN = "drawn-";

const seconds = (at: Date) => String(Math.floor(at.getTime() / 1000));

export function useTodos() {
  const [todos, setTodos] = useState<Todo[]>([]);
  const now = useRef(todos);
  now.current = todos;
  // One the server has takes the place of the one drawn for it meanwhile.
  const keep = useCallback((raw: Raw) => {
    const todo = fromRaw(raw);
    const drawnFor = (other: Todo) => other.id.startsWith(DRAWN) && other.channel === todo.channel && other.ts === todo.ts && other.title === todo.title;
    setTodos((now) => [...now.filter((other) => other.id !== todo.id && !drawnFor(other)), todo]);
  }, []);
  // Draws one before the server has it; what puts it back as it was.
  const draw = useCallback((todo: Todo, before?: Todo) => {
    const without = (now: Todo[]) => now.filter((other) => other.id !== todo.id);
    setTodos((now) => [...without(now), todo]);
    return () => setTodos((now) => (before ? [...without(now), before] : without(now)));
  }, []);
  // The server's ID of each one drawn before it had one, "" where it was refused.
  const made = useRef(new Map<string, Promise<string>>());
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
      all.push(...answer.todos);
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
      const due_ = due ? Number(seconds(due)) : undefined;
      const drawn = DRAWN + randomUUID();
      const putBack = known
        ? draw({ ...known, done: false, due: due_ }, known)
        : draw({ id: drawn, title: "title" in place ? place.title : "", done: false, due: due_, created: Date.now() / 1000, ...("channel" in place ? place : {}) });
      const asked = known
        ? callMethod("todos.update", { todo_id: known.id, status: "pending", date_due: due ? seconds(due) : "0" })
        : callMethod("todos.create", {
            ...("channel" in place ? { channel_id: place.channel, message_ts: place.ts } : { title: place.title }),
            ...(due ? { date_due: seconds(due) } : {}),
          });
      if (!known) made.current.set(drawn, asked.then((answer) => (answer.ok ? answer.todo.id : "")));
      const answer = await asked;
      putBack();
      if (!answer.ok) return { ok: false as const, why: answer.error };
      keep(answer.todo);
      return { ok: true as const, todo: fromRaw(answer.todo) };
    },
    [keep, draw],
  );
  /** A reminder on a day in a canvas: the to-do of it, due then, open again
   * where it was done. */
  const remindDay = useCallback(
    async (day: CanvasDay, due: Date) => {
      const known = now.current.find((todo) => todo.record === day.record && todo.file?.id === day.file);
      const putBack = draw({ ...(known ?? { id: DRAWN + randomUUID(), created: Date.now() / 1000 }), title: day.title, done: false, due: Number(seconds(due)),
        file: { id: day.file, kind: "canvas" }, record: day.record }, known);
      const answer = await acted("todos.create", { file_id: day.file, record_id: day.record, title: day.title, date_due: seconds(due) }, putBack);
      if (answer.ok) keep(answer.todo);
    },
    [keep, draw],
  );
  const complete = useCallback(
    async (pressed: string, done = true) => {
      // One pressed again before the server gave it its ID waits for that.
      const id = (await made.current.get(pressed)) ?? pressed;
      if (!id) return false;
      const known = now.current.find((todo) => todo.id === id);
      const putBack = known && draw({ ...known, done, completed: done ? Date.now() / 1000 : undefined }, known);
      const answer = await acted("todos.update", { todo_id: id, status: done ? "completed" : "pending" }, putBack);
      if (answer.ok) keep(answer.todo);
      return answer.ok;
    },
    [keep, draw],
  );
  /** A new reminder (null takes it away) or new words of one's own. */
  const update = useCallback(
    async (id: string, change: { due?: Date | null; title?: string }) => {
      const args: Record<string, string> = { todo_id: id };
      if (change.due !== undefined) args.date_due = change.due ? seconds(change.due) : "0";
      if (change.title !== undefined) args.title = change.title;
      const answer = await acted("todos.update", args);
      if (answer.ok) keep(answer.todo);
    },
    [keep, draw],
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
    (event: { type: string }) => {
      if (event.type === "todo_changed") keep((event as TodoChangedEvent).todo);
      else if (event.type === "todo_removed") {
        const gone = (event as TodoRemovedEvent).todo_id;
        setTodos((now) => now.filter((todo) => todo.id !== gone));
      }
    },
    [keep, draw],
  );
  // A message deleted makes its to-dos say so at once, as reading them again would.
  useLive((event) => {
    if (event.type !== "message" || event.subtype !== "message_deleted" || typeof event.channel !== "string") return;
    const of = (todo: Todo) => todo.channel === event.channel && todo.ts === String(event.deleted_ts ?? "");
    setTodos((now) => (now.some(of) ? now.map((todo) => (of(todo) ? { ...todo, gone: true } : todo)) : now));
  });
  /** A message's open to-do. */
  const at = useCallback((channel: string, ts: string) => todos.find((todo) => !todo.done && todo.channel === channel && todo.ts === ts), [todos]);
  // What is drawn apart from the messenger's screens finds them too.
  useEffect(() => holdTodos({ todos, remindDay, complete, remove }), [todos, remindDay, complete, remove]);
  return { todos, load, add, complete, update, remove, onEvent, at };
}

/** When something is due or was: "in 30 minutes", "3 minutes ago". */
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
 * "9 hours" — "To-do overdue by 9 hours". */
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

/** What the toast says of a reminder set ("Reminder set for today at 12:42 AM"). */
export function reminderWords(t: (word: "reminderSet" | "reminderSetToday" | "reminderSetTomorrow", fill?: Record<string, string>) => string, language: string, due: Date): string {
  const now = new Date();
  const tomorrow = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 1);
  const time = new Intl.DateTimeFormat(language, clockShape()).format(due);
  if (due.toDateString() === now.toDateString()) return t("reminderSetToday", { time });
  if (due.toDateString() === tomorrow.toDateString()) return t("reminderSetTomorrow", { time });
  return t("reminderSet", { day: new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(due), time });
}
