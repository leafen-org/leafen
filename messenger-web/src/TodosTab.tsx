// The to-dos tab as a whole, as Slack's: whether it is on, its list in the
// sidebar's place (at a width kept in this browser), which to-do is picked
// and what the right side shows for it — a message's conversation at the
// message, a to-do of one's own words, the box a new one is added in, or
// what to do with nothing picked — and what its tools and clean-up do.
import { useState } from "react";

import { callMethod } from "./api";
import { broadcast } from "./liveBus";
import type { Person } from "./Frame";
import { TodoDetail, type TodoPick } from "./TodoDetail";
import { TodoList, type Tidy } from "./Todos";
import type { Todo, useTodos } from "./useTodos";
import type { Words } from "./words";
import { keep, useKept } from "./kept";

const WIDTH = "todos-width";
const DAY = 86400;

export function useTodosTab(o: {
  t: Words;
  language: string;
  todos: ReturnType<typeof useTodos>;
  me: Person | null;
  names: Record<string, string>;
  people: Person[];
  placeName: (channel: string) => string;
  // The conversation opened at a message, on this tab or on Home.
  goTo: (channel: string, ts: string) => void;
  goHome: (channel: string, ts: string) => void;
  loadSaved: () => Promise<void>;
  toast: (text: string) => void;
}) {
  const { t, todos } = o;
  const [on, setOn] = useState(false);
  const [pick, setPick] = useState<TodoPick>(null);
  const width = Number(useKept(WIDTH)) || 683;
  const picked = pick?.kind === "todo" ? todos.todos.find((todo) => todo.id === pick.id) : undefined;

  const complete = (todo: Todo, done: boolean) => {
    void todos.complete(todo.id, done).then((went) => went && o.toast(t(done ? "todoMarkedDone" : "todoMarkedOpen")));
  };
  const remove = (todo: Todo) => {
    if (pick?.kind === "todo" && pick.id === todo.id) setPick(null);
    void todos.remove(todo.id);
  };
  // The message saved first, the to-do let go only once it is: whether it
  // moved.
  const save = async (todo: Todo) => {
    if (!todo.channel || !todo.ts) return false;
    const answer = await callMethod("stars.add", { channel: todo.channel, timestamp: todo.ts });
    if (!answer.ok && answer.error !== "already_starred") {
      broadcast({ type: "refused", why: answer.error });
      return false;
    }
    const moved = await todos.remove(todo.id);
    void o.loadSaved();
    return moved;
  };
  // What the clean-up menu does, to every to-do it names — stopping at the
  // first the server refuses, which says why; the rest stay as they are.
  const tidy = async (way: Tidy) => {
    const now = Date.now() / 1000;
    const all = todos.todos;
    if (way.kind === "save") {
      for (const todo of all.filter((todo) => todo.channel && !todo.done && (way.days === null || todo.created >= now - way.days * DAY))) if (!(await save(todo))) return;
    } else if (way.kind === "complete") {
      const due = (todo: Todo) => way.overdueDays === null || (todo.due !== undefined && todo.due < now - way.overdueDays * DAY);
      for (const todo of all.filter((todo) => !todo.done && due(todo))) if (!(await todos.complete(todo.id, true))) return;
    } else if (way.kind === "clear") {
      for (const todo of all.filter((todo) => way.which === "all" || (way.which === "done") === todo.done)) if (!(await todos.remove(todo.id))) return;
    } else {
      for (const todo of all.filter((todo) => todo.gone)) if (!(await todos.remove(todo.id))) return;
    }
    if (way.kind !== "complete") setPick(null);
  };

  const pickOne = (todo: Todo) => {
    setPick({ kind: "todo", id: todo.id });
    if (todo.channel && todo.ts) o.goTo(todo.channel, todo.ts);
  };
  const list = on ? (
    <TodoList
      t={t}
      language={o.language}
      todos={todos.todos}
      me={o.me?.id ?? ""}
      names={o.names}
      placeName={o.placeName}
      picked={pick?.kind === "todo" ? pick.id : undefined}
      onPick={pickOne}
      onAdd={() => setPick({ kind: "add" })}
      onComplete={complete}
      onRemind={(todo, due) => void todos.update(todo.id, { due })}
      onRemove={remove}
      onSave={(todo) => void save(todo)}
      onHome={(todo) => {
        if (!todo.channel || !todo.ts) return;
        setOn(false);
        o.goHome(todo.channel, todo.ts);
      }}
      onTidy={(way) => void tidy(way)}
    />
  ) : undefined;
  // The right side, unless it is a message's conversation.
  const detail =
    on && !(picked?.channel && picked.ts) ? (
      <TodoDetail
        t={t}
        language={o.language}
        pick={pick}
        todo={picked}
        me={o.me}
        names={o.names}
        people={o.people}
        onClose={() => setPick(null)}
        onAdd={async (title, due) => {
          const made = await todos.add({ title }, due);
          if (made.ok) o.toast(t("todoAdded"));
          return made.ok ? null : made.why;
        }}
        onComplete={complete}
      />
    ) : undefined;
  return {
    on,
    list,
    detail,
    width,
    setWidth: (next: number) => keep(WIDTH, String(next)),
    show: () => setOn(true),
    hide: () => setOn(false),
    close: () => setPick(null),
    pickOne,
  };
}
