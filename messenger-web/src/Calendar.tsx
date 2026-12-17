// A day and a clock to pick, as Slack's fields: the day as a button that
// says today, tomorrow or the date and opens a month (« a year back, ‹ a
// month back, › and » ahead; days before the first allowed are dim) — or,
// where Slack lets one type it (a status's start and end), a field that
// shows the whole date to type over while the month is open beside it —,
// the clock as a list of half hours.
import { useState, type FocusEvent } from "react";

import * as I from "./icons";
import type { Words } from "./words";
import { clockShape } from "./myPrefs";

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

export function DateField(props: { t: Words; language: string; label: string; value: Date; min?: Date; typed?: boolean; onPick: (day: Date) => void }) {
  const { t, language } = props;
  const [open, setOpen] = useState(false);
  // What is typed while the field is in use; null shows the day.
  const [typing, setTyping] = useState<string | null>(null);
  const value = startOfDay(props.value);
  const today = startOfDay(new Date());
  const days = Math.round((value.getTime() - today.getTime()) / DAY);
  const whole = new Intl.DateTimeFormat(language, { dateStyle: "long" });
  const words = days === 0 ? t("today") : days === 1 ? t("tomorrow") : whole.format(value);
  // A day typed is taken at Enter and on leaving, kept to the first allowed;
  // one that can't be read leaves the day as it was.
  const take = (text: string) => {
    const day = readDay(text, language);
    if (day) props.onPick(props.min && day < startOfDay(props.min) ? startOfDay(props.min) : day);
  };
  const month = (
    <MonthPicker
      t={t}
      language={language}
      value={value}
      min={props.min}
      onPick={(day) => {
        setOpen(false);
        if (props.typed) setTyping(whole.format(day));
        props.onPick(day);
      }}
    />
  );
  if (props.typed) {
    return (
      <span className="m-date-field">
        <span className="m-pick-field m-date-typed">
          <I.Calendar size={16} />
          <input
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
              take(typing ?? "");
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

export function MonthPicker(props: { t: Words; language: string; value: Date; min?: Date; onPick: (day: Date) => void }) {
  const { t, language } = props;
  const [month, setMonth] = useState(() => new Date(props.value.getFullYear(), props.value.getMonth(), 1));
  const first = props.min ? startOfDay(props.min).getTime() : -Infinity;
  const move = (months: number) => setMonth(new Date(month.getFullYear(), month.getMonth() + months, 1));
  // Sunday first, as Slack's.
  const lead = month.getDay();
  const count = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const weekday = new Intl.DateTimeFormat(language, { weekday: "short" });
  const full = new Intl.DateTimeFormat(language, { dateStyle: "full" });
  const turn = (label: string, words: string, months: number) => (
    <button type="button" className="m-icon-button" aria-label={label} onClick={() => move(months)}>{words}</button>
  );
  return (
    <div className="m-menu m-month" role="dialog" aria-label={t("date")}>
      <div className="m-month-head">
        {turn(t("yearBefore"), "«", -12)}
        {turn(t("monthBefore"), "‹", -1)}
        <strong>{new Intl.DateTimeFormat(language, { year: "numeric", month: "long" }).format(month)}</strong>
        {turn(t("monthAfter"), "›", 1)}
        {turn(t("yearAfter"), "»", 12)}
      </div>
      <div className="m-month-grid">
        {Array.from({ length: 7 }, (_, i) => (
          <span key={i} className="m-month-name">{weekday.format(new Date(2023, 0, 1 + i))}</span>
        ))}
        {Array.from({ length: lead }, (_, i) => <span key={`lead${i}`} />)}
        {Array.from({ length: count }, (_, i) => {
          const day = new Date(month.getFullYear(), month.getMonth(), i + 1);
          const picked = day.getTime() === startOfDay(props.value).getTime();
          return (
            <button
              key={i}
              type="button"
              className={`m-month-day${picked ? " m-picked" : ""}`}
              aria-label={full.format(day)}
              aria-pressed={picked}
              disabled={day.getTime() < first}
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

/** A clock: the half hours of its day still allowed, and its own time when it is none of them. */
export function TimeField(props: { t: Words; language: string; label: string; value: Date; min?: Date; onPick: (at: Date) => void }) {
  const day = startOfDay(props.value);
  const first = props.min?.getTime() ?? -Infinity;
  const clock = new Intl.DateTimeFormat(props.language, clockShape());
  const halves = Array.from({ length: 48 }, (_, i) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), Math.floor(i / 2), (i % 2) * 30)).filter((at) => at.getTime() >= first);
  const listed = halves.some((at) => at.getTime() === props.value.getTime()) ? halves : [props.value, ...halves].sort((a, b) => a.getTime() - b.getTime());
  return (
    <span className="m-pick-field m-time-field">
      <I.Clock size={16} />
      <select aria-label={props.label} value={props.value.getTime()} onChange={(event) => props.onPick(new Date(Number(event.target.value)))}>
        {listed.map((at) => <option key={at.getTime()} value={at.getTime()}>{clock.format(at)}</option>)}
      </select>
    </span>
  );
}
