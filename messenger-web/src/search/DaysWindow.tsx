// The days a search or the Huddles view keeps to, put in by hand, as Slack's
// window: the day typed in a field (an example of today's shape in it) over a
// month that is always open — one day, those before or after it, or, two
// fields over two months side by side, from one day to another. Days still to
// come can't be picked, and for "after" only up to yesterday.
import { useState } from "react";

import { MonthPicker, readDay, startOfDay } from "../Calendar";
import { Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { dayOf } from "./query";

export type DaysKind = "on" | "before" | "after" | "between";
export const DAYS_WORDS: Record<DaysKind, Word> = { on: "searchDay", before: "searchDayBefore", after: "searchDayAfter", between: "searchDaysBetween" };

/** A day put in by hand: what is typed, and the day it reads as (null for none yet). */
type Typed = { text: string; day: Date | null };
const none: Typed = { text: "", day: null };

/** A day's field: the day typed, an example in it while empty. */
function DayInput(props: { label: string; example: string; value: Typed; latest: Date; language: string; autoFocus?: boolean; onChange: (typed: Typed) => void }) {
  return (
    <span className="m-pick-field m-date-typed m-days-field">
      <I.Calendar size={16} />
      <input
        aria-label={props.label}
        autoFocus={props.autoFocus}
        placeholder={props.example}
        value={props.value.text}
        onChange={(event) => {
          const text = event.target.value;
          const day = readDay(text, props.language);
          props.onChange({ text, day: day && day <= props.latest ? day : null });
        }}
      />
    </span>
  );
}

// onSave is told the days as a search writes them, and the days themselves (the last
// one only for "between"); title names the window where its menu's words differ.
export function DaysWindow({ t, language, kind, title, onClose, onSave }: {
  t: Words;
  language: string;
  kind: DaysKind;
  title?: string;
  onClose: () => void;
  onSave: (days: string, first: Date, last: Date) => void;
}) {
  const today = startOfDay(new Date());
  const ago = (days: number) => new Date(today.getFullYear(), today.getMonth(), today.getDate() - days);
  // The last day that can be picked: "after" wants a day before today.
  const latest = kind === "after" ? ago(1) : today;
  const between = kind === "between";
  const [first, setFirst] = useState<Typed>(none);
  const [last, setLast] = useState<Typed>(none);
  // The month shown — the right one of the two for "between".
  const [month, setMonth] = useState(() => new Date(today.getFullYear(), today.getMonth(), 1));
  const monthOf = (day: Date) => new Date(day.getFullYear(), day.getMonth(), 1);
  // A day typed is shown in its month, kept where it already shows for two.
  const show = (day: Date | null) => {
    if (!day) return;
    const its = monthOf(day);
    const left = new Date(month.getFullYear(), month.getMonth() - 1, 1);
    if (between && (its.getTime() === left.getTime() || its.getTime() === month.getTime())) return;
    setMonth(between ? new Date(its.getFullYear(), its.getMonth() + 1, 1) : its);
  };
  const typed = (day: Date): Typed => ({ text: dayOf(day), day });
  // A press on the months: one day for one, the first and then the last for two.
  const pick = (day: Date) => {
    if (!between) return setFirst(typed(day));
    if (!first.day || last.day) return (setFirst(typed(day)), setLast(none));
    if (day < first.day) return (setLast(first), setFirst(typed(day)));
    setLast(typed(day));
  };
  // A modifier leaves out the day it names, and these two days are kept.
  const beside = (day: Date, by: number) => dayOf(new Date(day.getFullYear(), day.getMonth(), day.getDate() + by));
  const ready = between ? Boolean(first.day && last.day) : Boolean(first.day);
  const save = () => {
    if (!first.day) return;
    const end = last.day && last.day > first.day ? last.day : first.day;
    onSave(between ? `after:${beside(first.day, -1)} before:${beside(end, 1)}` : `${kind}:${dayOf(first.day)}`, first.day, end);
  };
  const picked = [first.day, last.day].filter((day): day is Date => day !== null);
  const left = new Date(month.getFullYear(), month.getMonth() - 1, 1);
  return (
    <Over onClose={onClose}>
      <form
        className={`m-modal m-search-days-window${between ? " m-days-two" : ""}`}
        role="dialog"
        aria-label={title ?? t(DAYS_WORDS[kind])}
        onClick={(event) => event.stopPropagation()}
        onKeyDown={(event) => event.key === "Escape" && onClose()}
        onSubmit={(event) => (event.preventDefault(), ready && save())}
      >
        <div className="m-dialog-head">
          <h2>{title ?? t(DAYS_WORDS[kind])}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-days-fields">
          <DayInput
            label={t(between ? "searchFirstDay" : "date")}
            example={between ? t("daysFirstExample", { day: dayOf(ago(3)) }) : t("daysExample", { day: dayOf(kind === "after" ? ago(3) : today) })}
            value={first}
            latest={latest}
            language={language}
            autoFocus
            onChange={(next) => (setFirst(next), show(next.day))}
          />
          {between && (
            <DayInput label={t("searchLastDay")} example={t("daysLastExample", { day: dayOf(today) })} value={last} latest={latest} language={language} onChange={(next) => (setLast(next), show(next.day))} />
          )}
        </div>
        <div className="m-days-months">
          {between && (
            <MonthPicker t={t} language={language} value={picked} month={left} max={latest} turns="back" onMonth={(shown) => setMonth(new Date(shown.getFullYear(), shown.getMonth() + 1, 1))} onPick={pick} />
          )}
          <MonthPicker t={t} language={language} value={picked} month={month} max={latest} turns={between ? "ahead" : "both"} onMonth={setMonth} onPick={pick} />
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="submit" className="m-green" disabled={!ready}>{t("save")}</button>
        </div>
      </form>
    </Over>
  );
}
