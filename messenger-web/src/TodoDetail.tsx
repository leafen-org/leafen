// The to-dos tab's right side, when it isn't a message's conversation: what to
// do with nothing picked, the box a to-do of one's own words is added in (with
// a reminder), and such a to-do itself.
import { useEffect, useRef, useState } from "react";

import { Composer } from "./Composer";
import { CustomTime } from "./CustomTime";
import type { Person } from "./Frame";
import * as I from "./icons";
import { MrkdwnText } from "./MessageText";
import { reminderChoices } from "./schedule";
import { Catch } from "./Under";
import type { Todo } from "./useTodos";
import { Avatar } from "./ui";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

export type TodoPick = { kind: "add" } | { kind: "todo"; id: string } | null;

/** When something was, as a to-do says it: "오늘 at 오전 6:34". */
function atWords(t: Words, language: string, seconds: number): string {
  const at = new Date(seconds * 1000);
  const now = new Date();
  const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
  const day =
    at.toDateString() === now.toDateString()
      ? t("todayWord")
      : at.toDateString() === yesterday.toDateString()
        ? t("yesterdayWord")
        : new Intl.DateTimeFormat(language, { month: "long", day: "numeric" }).format(at);
  return t("dayAtTime", { day, time: new Intl.DateTimeFormat(language, clockShape()).format(at) });
}

export function TodoDetail(props: {
  t: Words;
  language: string;
  pick: TodoPick;
  todo?: Todo;
  me: Person | null;
  names: Record<string, string>;
  people: Person[];
  onClose: () => void;
  // Why the to-do wasn't added (null when it was).
  onAdd: (title: string, due?: Date) => Promise<string | null>;
  onComplete: (todo: Todo, done: boolean) => void;
}) {
  const { t, language, pick, todo } = props;
  const [due, setDue] = useState<{ label: string; at: Date } | null>(null);
  const [reminding, setReminding] = useState(false);
  const [custom, setCustom] = useState(false);
  // The box takes the caret as it opens, and again after each to-do added.
  const body = useRef<HTMLDivElement>(null);
  const caret = () => window.setTimeout(() => body.current?.querySelector<HTMLElement>(".m-editor")?.focus(), 0);
  useEffect(() => {
    if (pick?.kind === "add") caret();
  }, [pick?.kind]);
  if (!pick || (pick.kind === "todo" && !todo)) {
    return <p className="m-todo-pick-note">{t("pickTodo")}</p>;
  }
  const me = props.me?.name ?? "";
  return (
    <div className="m-todo-detail">
      <div className="m-header">
        <span className="m-title m-todo-detail-title">{t("todos")}</span>
        <div className="m-header-end">
          <button type="button" className="m-icon-button" aria-label={t("close")} title={t("close")} onClick={props.onClose}>
            <I.Close size={18} />
          </button>
        </div>
      </div>
      <div className="m-todo-detail-body" ref={body}>
        {pick.kind === "add" ? (
          <>
            <Composer
              t={t}
              language={language}
              people={props.people}
              names={props.names}
              placeholder={t("todoPlaceholder")}
              addLabel={t("addWord")}
              onSend={async (text) => {
                const why = await props.onAdd(text, due?.at);
                if (!why) setDue(null);
                caret();
                return why;
              }}
            />
            <div className="m-todo-remind">
              <button type="button" className="m-marker-link" aria-expanded={reminding} onClick={() => setReminding(!reminding)}>
                {due ? t("reminderWhen", { when: due.label }) : t("addReminderShort")}
              </button>
              {due && (
                <button type="button" className="m-icon-button" aria-label={t("clearReminder")} title={t("clearReminder")} onClick={() => setDue(null)}>
                  <I.Close size={14} />
                </button>
              )}
              {reminding && <Catch onClose={() => setReminding(false)} />}
              {reminding && (
                <div className="m-menu m-todo-remind-menu" role="menu">
                  {reminderChoices(t, language).map(([label, at]) => (
                    <button key={label} type="button" role="menuitem" onClick={() => { setReminding(false); setDue({ label, at }); }}>
                      <span>{label}</span>
                    </button>
                  ))}
                  <button type="button" role="menuitem" onClick={() => { setReminding(false); setCustom(true); }}>
                    <span>{t("customEllipsis")}</span>
                  </button>
                </div>
              )}
            </div>
          </>
        ) : todo ? (
          <>
            {todo.done && (
              <div className="m-todo-state">
                <button type="button" className="m-tool m-tool-done" aria-label={t("markNotDone")} title={t("markNotDone")} onClick={() => props.onComplete(todo, false)}>
                  <I.CheckCircle size={20} filled />
                </button>
                <strong>{t("completedTodos")}</strong>
                <span className="m-todo-bar" aria-hidden="true" />
                <span>{todo.completed ? atWords(t, language, todo.completed).split(" at ")[0] : ""}</span>
              </div>
            )}
            <div className="m-todo-card">
              <Avatar name={me} size={36} />
              <div>
                <strong>{me}</strong>
                <div className="m-todo-card-text"><MrkdwnText text={todo.title} names={props.names} me={props.me?.id ?? ""} /></div>
                <div className="m-todo-card-when">{atWords(t, language, todo.created)}</div>
              </div>
            </div>
          </>
        ) : null}
      </div>
      {custom && (
        <CustomTime
          t={t}
          language={language}
          title={t("addReminderShort")}
          onClose={() => setCustom(false)}
          onPick={(at) => {
            setCustom(false);
            setDue({ label: new Intl.DateTimeFormat(language, { month: "long", day: "numeric", ...clockShape() }).format(at), at });
          }}
        />
      )}
    </div>
  );
}
