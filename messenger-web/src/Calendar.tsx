// A day and a clock to pick: the day as a button that says today, tomorrow or
// the date and opens a month (« a year back, ‹ a month back, › and » ahead;
// days outside those allowed are dim, today ringed) — or, where one may type it
// (a status's start and end), a field that shows the whole date to type over
// while the month is open beside it —, the clock as a list of half hours.
import { useRef, useState, type FocusEvent } from "react";

import * as I from "./icons";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";
import { SelectField } from "./SelectField";

const DAY = 86_400_000;

/** Midnight of a day. */
export function startOfDay(at: Date): Date {
  return new Date(at.getFullYear(), at.getMonth(), at.getDate());
}

/** A time's day as a date field writes it (YYYY-MM-DD), in the reader's own
 * time zone — as a list beside it shows the day, both ways one zone. */
export function dayField(seconds: number): string {
  if (!seconds) return "";
  const at = new Date(seconds * 1000);
  return `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;
}

/** The second a date field's day begins — or ends, its last — in the
 * reader's own time zone; 0 for none. */
export function fromDayField(day: string, end = false): number {
  const [year, month, date] = day.split("-").map(Number);
  if (!year || !month || !date) return 0;
  return Math.round(new Date(year, month - 1, date, end ? 23 : 0, end ? 59 : 0, end ? 59 : 0).getTime() / 1000);
}

/** A day as typed into a date field — its whole date, "12/22", "2026-12-22",
 * a month's name — read in the reader's language; null for none. A year
 * left out is this one. */
export function readDay(text: string, language: string, today = new Date()): Date | null {
  const words = text.trim().toLowerCase();
  const numbers = (words.match(/\d+/g) ?? []).map((digits) => ({ value: Number(digits), long: digits.length >= 3 }));
  const named = (["long", "short"] as const)
    .map((month) => Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat(language, { month }).format(new Date(2026, i, 15)).toLowerCase().replace(/\.$/, "")))
    .map((names) => names.findIndex((name) => !/\d/.test(name) && words.includes(name)))
    .find((found) => found >= 0);
  let year = today.getFullYear();
  let month: number | undefined;
  let day: number | undefined;
  if (named !== undefined) {
    month = named;
    const yearAt = numbers.findIndex((one) => one.long);
    if (yearAt >= 0) year = numbers[yearAt].value;
    day = numbers.find((_, i) => i !== yearAt)?.value;
  } else if (numbers.length === 3 && numbers[0].long) {
    [year, month, day] = [numbers[0].value, numbers[1].value - 1, numbers[2].value];
  } else if (numbers.length === 2 || numbers.length === 3) {
    // The language's own order of day, month and year.
    const order = new Intl.DateTimeFormat(language, { year: "numeric", month: "numeric", day: "numeric" })
      .formatToParts(new Date(2026, 11, 22))
      .map((part) => part.type)
      .filter((type) => type === "year" || type === "month" || type === "day")
      .filter((type) => numbers.length === 3 || type !== "year");
    for (const [i, type] of order.entries()) {
      const value = numbers[i].value;
      if (type === "year") year = value < 100 ? 2000 + value : value;
      else if (type === "month") month = value - 1;
      else day = value;
    }
  }
  if (month === undefined || day === undefined) return null;
  const at = new Date(year, month, day);
  return at.getMonth() === month && at.getDate() === day ? at : null;
}

// whole: the day as a date even today and tomorrow, as the pause window says it. A
// value of null is none picked yet: "날짜 선택" stands in it (or what the field asks
// for, empty), its month today's.
export function DateField(props: {
  t: Words;
  language: string;
  label: string;
  value: Date | null;
  min?: Date;
  // The last day that can be picked (a message scheduled, within how far ahead
  // it may be; a DM's history, today), and a calendar before the day's words.
  max?: Date;
  icon?: boolean;
  typed?: boolean;
  whole?: boolean;
  empty?: string;
  onPick: (day: Date) => void;
}) {
  const { t, language } = props;
  const [open, setOpen] = useState(false);
  // What is typed while the field is in use; null shows the day.
  const [typing, setTyping] = useState<string | null>(null);
  const box = useRef<HTMLInputElement>(null);
  // A day pressed in the month leaves the field without taking what was typed.
  const picked = useRef(false);
  const value = startOfDay(props.value ?? new Date());
  const today = startOfDay(new Date());
  const days = Math.round((value.getTime() - today.getTime()) / DAY);
  const whole = new Intl.DateTimeFormat(language, { dateStyle: "long" });
  const words = !props.value ? (props.empty ?? t("pickDate")) : props.whole ? whole.format(value) : days === 0 ? t("today") : days === 1 ? t("tomorrow") : whole.format(value);
  // A day typed is taken at Enter and on leaving, kept to the days allowed;
  // one that can't be read leaves the day as it was.
  const take = (text: string) => {
    const day = readDay(text, language);
    if (!day) return;
    const first = props.min && startOfDay(props.min), last = props.max && startOfDay(props.max);
    props.onPick(first && day < first ? first : last && day > last ? last : day);
  };
  const month = (
    <MonthPicker
      t={t}
      language={language}
      value={props.value ? value : []}
      min={props.min}
      max={props.max}
      onPick={(day) => {
        setOpen(false);
        props.onPick(day);
        // Picked, the field is done with and says the day as out of use: today, tomorrow or the date.
        if (props.typed) {
          picked.current = true;
          setTyping(null);
          box.current?.blur();
        }
      }}
    />
  );
  if (props.typed) {
    return (
      <span className="m-date-field">
        <span className="m-pick-field m-date-typed">
          <I.Calendar size={16} />
          <input
            ref={box}
            aria-label={props.label}
            placeholder={t("pickDate")}
            value={typing ?? words}
            onFocus={(event: FocusEvent<HTMLInputElement>) => {
              const field = event.currentTarget;
              setTyping(whole.format(value));
              setOpen(true);
              requestAnimationFrame(() => field.select());
            }}
            onChange={(event) => setTyping(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== "Enter") return;
              event.preventDefault();
              take(typing ?? "");
            }}
            onBlur={() => {
              if (!picked.current) take(typing ?? "");
              picked.current = false;
              setTyping(null);
              setOpen(false);
            }}
          />
          <I.Caret size={14} />
        </span>
        {open && (
          <>
            <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
            {/* A press in the month keeps the field in use. */}
            <span onMouseDown={(event) => event.preventDefault()}>{month}</span>
          </>
        )}
      </span>
    );
  }
  return (
    <span className="m-date-field">
      <button type="button" className="m-pick-field" aria-label={`${props.label}: ${words}`} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(!open)}>
        {props.icon && <I.Calendar size={16} />}
        <span>{words}</span>
        <I.Caret size={14} />
      </button>
      {open && (
        <>
          <div className="m-menu-catch" role="presentation" onClick={() => setOpen(false)} />
          {month}
        </>
      )}
    </span>
  );
}

// value: the day picked, or those picked (a span's two ends); month: the
// month shown, where its window keeps it (onMonth told of each turn); max:
// the last day that can be picked; turns: the arrows of its head — all four,
// or only those back or ahead where two months stand side by side. Today is
// ringed.
export function MonthPicker(props: {
  t: Words;
  language: string;
  value: Date | Date[];
  min?: Date;
  max?: Date;
  month?: Date;
  turns?: "both" | "back" | "ahead";
  onMonth?: (month: Date) => void;
  onPick: (day: Date) => void;
}) {
  const { t, language } = props;
  const picks = (Array.isArray(props.value) ? props.value : [props.value]).map((day) => startOfDay(day).getTime());
  const [own, setOwn] = useState(() => new Date(...firstOfMonth(Array.isArray(props.value) ? (props.value[0] ?? new Date()) : props.value)));
  const month = props.month ?? own;
  const first = props.min ? startOfDay(props.min).getTime() : -Infinity;
  const last = props.max ? startOfDay(props.max).getTime() : Infinity;
  const today = startOfDay(new Date()).getTime();
  const move = (months: number) => {
    const next = new Date(month.getFullYear(), month.getMonth() + months, 1);
    if (!props.month) setOwn(next);
    props.onMonth?.(next);
  };
  // Sunday first.
  const lead = month.getDay();
  const count = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const weekday = new Intl.DateTimeFormat(language, { weekday: "short" });
  const full = new Intl.DateTimeFormat(language, { dateStyle: "full" });
  const turns = props.turns ?? "both";
  const turn = (label: string, words: string, months: number, shown: boolean) =>
    shown ? <button type="button" className="m-icon-button" aria-label={label} onClick={() => move(months)}>{words}</button> : <span className="m-month-turn-room" />;
  return (
    <div className="m-menu m-month" role="dialog" aria-label={t("date")}>
      <div className="m-month-head">
        {turns === "both" && turn(t("yearBefore"), "«", -12, true)}
        {turn(t("monthBefore"), "‹", -1, turns !== "ahead")}
        <strong>{new Intl.DateTimeFormat(language, { year: "numeric", month: "long" }).format(month)}</strong>
        {turn(t("monthAfter"), "›", 1, turns !== "back")}
        {turns === "both" && turn(t("yearAfter"), "»", 12, true)}
      </div>
      <div className="m-month-grid">
        {Array.from({ length: 7 }, (_, i) => (
          <span key={i} className="m-month-name">{weekday.format(new Date(2023, 0, 1 + i))}</span>
        ))}
        {Array.from({ length: lead }, (_, i) => <span key={`lead${i}`} />)}
        {Array.from({ length: count }, (_, i) => {
          const day = new Date(month.getFullYear(), month.getMonth(), i + 1);
          const at = day.getTime();
          const picked = picks.includes(at);
          return (
            <button
              key={i}
              type="button"
              className={`m-month-day${picked ? " m-picked" : ""}${at === today ? " m-today" : ""}`}
              aria-label={full.format(day)}
              aria-pressed={picked}
              aria-current={at === today ? "date" : undefined}
              disabled={at < first || at > last}
              onClick={() => props.onPick(day)}
            >
              {i + 1}
            </button>
          );
        })}
      </div>
    </div>
  );
}

const firstOfMonth = (day: Date): [number, number, number] => [day.getFullYear(), day.getMonth(), 1];

/** A clock written by hand ("5:52", "오전 5:52", "5:52 PM", "17:05"), by its hour and minute; null for no clock. */
function readClock(text: string, language: string): [number, number] | null {
  const found = /(\d{1,2})\s*[:.시]\s*(\d{1,2})?/.exec(text) ?? /^\D*(\d{1,2})\D*$/.exec(text);
  const hour = Number(found?.[1]), minute = Number(found?.[2] ?? 0);
  if (!found || hour > 23 || minute > 59) return null;
  // The half of the day, by the words the reader's own clock has for it.
  const half = (at: number) => new Intl.DateTimeFormat(language, { hour: "numeric", hour12: true }).formatToParts(new Date(2026, 0, 1, at)).find((part) => part.type === "dayPeriod")?.value.toLowerCase();
  const said = text.toLowerCase(), has = (words?: string) => Boolean(words && said.includes(words));
  if (hour < 12 && (has(half(15)) || /\bp\.?m/.test(said))) return [hour + 12, minute];
  return hour === 12 && (has(half(3)) || /\ba\.?m/.test(said)) ? [0, minute] : [hour, minute];
}

/** A clock: the half hours of its day still allowed (quarters, step 15), and its own time when it is none of them;
 * typed, any time written in it. */
export function TimeField(props: { t: Words; language: string; label: string; value: Date; min?: Date; step?: number; typed?: boolean; onPick: (at: Date) => void }) {
  const day = startOfDay(props.value);
  const first = props.min?.getTime() ?? -Infinity;
  const clock = new Intl.DateTimeFormat(props.language, clockShape());
  const step = props.step ?? 30;
  const times = Array.from({ length: (24 * 60) / step }, (_, i) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), 0, i * step)).filter((at) => at.getTime() >= first);
  const listed = times.some((at) => at.getTime() === props.value.getTime()) ? times : [props.value, ...times].sort((a, b) => a.getTime() - b.getTime());
  const written = (words: string) => {
    const said = readClock(words, props.language);
    const at = said && new Date(day.getFullYear(), day.getMonth(), day.getDate(), ...said);
    return at && at.getTime() >= first ? { value: String(at.getTime()), label: clock.format(at) } : undefined;
  };
  return (
    <span className="m-pick-field m-time-field">
      <I.Clock size={16} />
      {/* A list of the times, found as a time is typed. */}
      <SelectField label={props.label} search value={String(props.value.getTime())} onChange={(value) => props.onPick(new Date(Number(value)))}
        options={listed.map((at) => ({ value: String(at.getTime()), label: clock.format(at) }))} written={props.typed ? written : undefined} />
    </span>
  );
}
