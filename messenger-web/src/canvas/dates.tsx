// A day in a canvas's line: a chip that says it, a clock on it while the reader
// has a reminder there — red once that is past —, its card under the pointer
// (the day, when the reminder is due, "완료로 표시" or "리마인더 추가", "날짜
// 편집") and, pressed, a month to pick another with when to be reminded. The
// day is the canvas's; the reminder is the reader's own to-do (heldTodos.ts),
// kept by the day's own mark in the canvas.
import { mergeAttributes, Node } from "@tiptap/core";
import type { Node as DocNode } from "@tiptap/pm/model";
import { NodeViewWrapper, ReactNodeViewRenderer, type NodeViewProps } from "@tiptap/react";
import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { sidesOf } from "@leafen/shared-web/readingSides";

import { sayTodo } from "../act";
import { MonthPicker } from "../Calendar";
import { AT, channelTextOf } from "../channelMark";
import { CustomTime } from "../CustomTime";
import { useHeldTodos } from "../heldTodos";
import * as I from "../icons";
import { clockShape, reminderClock } from "../myPrefs";
import { SelectField } from "../SelectField";
import { longDay, useMinute } from "../threadTime";
import { fromNow, spanWords } from "../useTodos";
import type { Word, Words } from "../words";
import { useNames, type CanvasNames } from "./canvasNames";
import { chipDay, daysFrom, dayOf, keptDay, wholeDay } from "./dayWords";
import "./dates.css";

const LETTERS = "abcdefghijklmnopqrstuvwxyz0123456789";
/** A day's own mark in its canvas, by which the reader's reminder on it is known. */
export const dayMark = () => `d${[...crypto.getRandomValues(new Uint8Array(19))].map((byte) => LETTERS[byte % LETTERS.length]).join("")}`;

// The day just put in, whose month opens as it is drawn.
let fresh = "";
/** Today, put in a line: its month opens at once. */
export function freshDay() {
  fresh = dayMark();
  return { type: "date", attrs: { date: keptDay(new Date()), mark: fresh } };
}

export const DateNode = Node.create({
  name: "date",
  group: "inline",
  inline: true,
  atom: true,
  addAttributes: () => ({
    date: { default: "", parseHTML: (element: HTMLElement) => element.getAttribute("data-date"), renderHTML: (kept: Record<string, unknown>) => ({ "data-date": kept.date }) },
    mark: { default: null, parseHTML: (element: HTMLElement) => element.getAttribute("data-mark"), renderHTML: (kept: Record<string, unknown>) => (kept.mark ? { "data-mark": kept.mark } : {}) },
  }),
  parseHTML: () => [{ tag: "span[data-canvas-date]" }],
  renderHTML: ({ HTMLAttributes }) => ["span", mergeAttributes(HTMLAttributes, { "data-canvas-date": "" })],
  renderText: ({ node }) => String(node.attrs.date ?? ""),
  addNodeView: () => ReactNodeViewRenderer(DateMark, { as: "span" }),
});

// What the line a day stands in says, for the to-do of its reminder: the
// day at its place in it (own) as it is now.
function lineWords(line: DocNode, names: CanvasNames, own: number, now: Date): string {
  let words = "";
  line.forEach((part, at) => {
    const id = String(part.attrs.user ?? part.attrs.channel ?? "");
    if (part.isText) words += part.text;
    else if (part.type.name === "date") {
      const day = at === own ? now : dayOf(String(part.attrs.date));
      words += day ? longDay(names.language, day) : "";
    } else if (part.type.name === "mention") words += `@${names.names[id] ?? id}`;
    else if (part.type.name === "channel") words += channelTextOf(id, `#${AT}`, names.channelName(id) ?? "");
    else if (part.type.name === "emoji") words += `:${String(part.attrs.name)}:`;
    else if (part.type.name === "hardBreak") words += " ";
  });
  return words.trim().slice(0, 500);
}

const BEFORE: [string, Word][] = [["0", "dayRemindOn"], ["1", "dayRemindOne"], ["2", "dayRemindTwo"], ["7", "dayRemindWeek"]];
const at = (day: Date, before: number) => new Date(day.getFullYear(), day.getMonth(), day.getDate() - before, ...reminderClock());

/** When a reminder comes, as its field says it: today's by its clock alone. */
function dueWords(t: Words, language: string, due: Date): string {
  const clock = new Intl.DateTimeFormat(language, clockShape()).format(due);
  return daysFrom(due) === 0 ? clock : `${chipDay(t, language, due)} ${clock}`;
}

/** "리마인더 받기...": the times before the day offered, one of one's own, and none. */
function RemindField(props: { names: CanvasNames; day: Date; due: Date | null; onDue: (due: Date | null) => void }) {
  const { t, language } = props.names;
  const [custom, setCustom] = useState(false);
  const { day, due } = props;
  const value = due ? (BEFORE.find(([days]) => at(day, Number(days)).getTime() === due.getTime())?.[0] ?? "custom") : "";
  return (
    <>
      <span className="m-day-remind">
        <strong>{t("dayRemind")}</strong>
        <SelectField
          label={t("dayRemind")}
          value={value}
          said={due ? dueWords(t, language, due) : undefined}
          options={[{ value: "", label: t(due ? "dayRemindClear" : "dayRemindNone") }, ...BEFORE.map(([days, word]) => ({ value: days, label: t(word) })), { value: "custom", label: t("dayRemindCustom") }]}
          onChange={(next) => (next === "custom" ? setCustom(true) : props.onDue(next ? at(day, Number(next)) : null))}
        />
      </span>
      {custom && <CustomTime t={t} language={language} title={t("reminderTitle")} side start={due ?? undefined} day={day} onClose={() => setCustom(false)} onPick={(time) => (setCustom(false), props.onDue(time))} />}
    </>
  );
}

/** The month a chip opens, in the middle of the window: another day, when to be reminded, 취소 · 저장. */
function DayPick(props: { names: CanvasNames; day: Date; due: Date | null; onClose: () => void; onSave: (day: Date, due: Date | null) => void }) {
  const { names } = props;
  const { t } = names;
  const [day, setDay] = useState(props.day);
  const [due, setDue] = useState(props.due);
  // A time so long before the day stays so as another is picked.
  const pick = (next: Date) => {
    const before = due && BEFORE.find(([days]) => at(day, Number(days)).getTime() === due.getTime());
    setDay(next);
    if (before) setDue(at(next, Number(before[0])));
  };
  return (
    <>
      <div className="m-menu-catch m-day-catch" role="presentation" onClick={props.onClose} />
      <div className="m-day-pick" role="dialog" aria-label={t("dayOptions")}>
        <MonthPicker t={t} language={names.language} value={day} onPick={pick} />
        <RemindField names={names} day={day} due={due} onDue={setDue} />
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={props.onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" onClick={() => props.onSave(day, due)}>{t("save")}</button>
        </div>
      </div>
    </>
  );
}

function DateMark({ node, updateAttributes, editor, getPos }: NodeViewProps) {
  const names = useNames();
  const { t, language } = names;
  const held = useHeldTodos();
  const now = useMinute();
  const mark = String(node.attrs.mark ?? "");
  const day = dayOf(String(node.attrs.date ?? ""));
  const todo = mark && names.id ? held?.todos.find((one) => !one.done && one.record === mark && one.file?.id === names.id) : undefined;
  const past = Boolean(todo?.due && todo.due * 1000 < now.getTime());
  const chip = useRef<HTMLButtonElement>(null);
  const [card, setCard] = useState<DOMRect | null>(null);
  const [asking, setAsking] = useState(false);
  const [picking, setPicking] = useState(() => {
    const own = editor.isEditable && mark !== "" && mark === fresh;
    if (own) fresh = "";
    return own;
  });
  // The card comes a moment after the pointer does, and stays while it is on either.
  const timer = useRef(0);
  const soon = (then: () => void, wait: number) => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(then, wait);
  };
  useEffect(() => () => window.clearTimeout(timer.current), []);
  // Under the chip, or over it where there is no room.
  const place = card && (card.bottom + 200 > window.innerHeight ? { bottom: window.innerHeight - card.top + 13 } : { top: card.bottom + 13 });
  const over = () => !picking && soon(() => chip.current && setCard(chip.current.getBoundingClientRect()), card ? 0 : 300);
  const away = () => soon(() => (setCard(null), setAsking(false)), 250);
  const shut = () => (window.clearTimeout(timer.current), setCard(null), setAsking(false));
  if (!day) return <NodeViewWrapper as="span" className="m-canvas-date">{String(node.attrs.date ?? "")}</NodeViewWrapper>;

  const writes = editor.isEditable;
  // A reminder is by the day's own mark: one that has none yet is given it by who may write here.
  const reminds = Boolean(held && names.id && (mark || writes));
  const remind = (on: Date, due: Date | null, own = mark || dayMark()) => {
    const place = getPos();
    const line = typeof place === "number" ? editor.state.doc.resolve(place) : null;
    const change = { ...(keptDay(on) !== node.attrs.date ? { date: keptDay(on) } : {}), ...(due && own !== mark ? { mark: own } : {}) };
    if (writes && Object.keys(change).length > 0) updateAttributes(change);
    if (!held || !names.id) return;
    const says = (line && lineWords(line.parent, names, line.parentOffset, on)) || longDay(language, on);
    if (due && (due.getTime() / 1000 !== todo?.due || change.date)) void held.remindDay({ file: names.id, record: own, title: says }, due);
    else if (!due && todo) void held.remove(todo.id).then((went) => went && sayTodo(t("todoCleared"), true));
  };
  // Writing goes on right after it.
  const goOn = () => {
    const place = getPos();
    editor.commands.focus(typeof place === "number" ? place + node.nodeSize : undefined);
  };
  return (
    <NodeViewWrapper as="span" className="m-canvas-date" data-mark={mark || undefined}>
      <button
        ref={chip}
        type="button"
        className={todo ? (past ? "m-day-past" : "m-day-reminds") : undefined}
        aria-haspopup={writes ? "dialog" : undefined}
        aria-expanded={writes ? picking : undefined}
        onMouseEnter={over}
        onMouseLeave={away}
        onClick={() => writes && (shut(), setPicking(true))}
      >
        {todo ? <I.Clock size={14} /> : <I.Calendar size={14} />}
        <span>{chipDay(t, language, day)}</span>
      </button>
      {card && createPortal(
        <div className="m-day-card" role="dialog" aria-label={wholeDay(language, day)} onMouseEnter={over} onMouseLeave={away}
          style={{ insetInlineStart: Math.max(8, Math.min(sidesOf(card).start + 5, window.innerWidth - 332)), ...place }}>
          <div className="m-day-card-head"><span aria-hidden="true"><I.Calendar size={20} /></span><strong>{wholeDay(language, day)}</strong></div>
          {todo?.due && (
            <p><I.Clock size={20} />{past ? t("dayOverdue", { when: language.startsWith("en") ? spanWords(language, todo.due) : fromNow(language, todo.due) }) : t("dueLine", { when: fromNow(language, todo.due) })}</p>
          )}
          {asking ? (
            <RemindField names={names} day={day} due={null} onDue={(due) => (shut(), due && remind(day, due))} />
          ) : (
            <div className="m-day-card-tools">
              {todo ? (
                <button type="button" onClick={() => void held!.complete(todo.id).then((went) => went && sayTodo(t("todoMarkedDone")))}>{t("dayDone")}</button>
              ) : reminds && <button type="button" onClick={() => setAsking(true)}>{t("dayAddReminder")}</button>}
              {writes && <button type="button" onClick={() => (shut(), setPicking(true))}>{t("dayEdit")}</button>}
            </div>
          )}
        </div>,
        document.body,
      )}
      {picking && createPortal(
        <DayPick
          names={names}
          day={day}
          due={todo?.due ? new Date(todo.due * 1000) : null}
          onClose={() => (setPicking(false), goOn())}
          onSave={(next, due) => (setPicking(false), remind(next, due), goOn())}
        />,
        document.body,
      )}
    </NodeViewWrapper>
  );
}
