import type { ReactNode } from "react";
import { ClockIcon } from "@/icons/leafen";
import { reminderDateDue, safeDateReminderValue } from "@/lib/dateReminders";
import { storedDeadline } from "@/lib/deadlines";
import { useCellText } from "./cellText";
import { formatDateForProperty, storedTimeZone, writtenDate, writtenDateRange } from "./dateUtils";
import type { DbProperty } from "@/lib/types";
import { DeadlineFlag } from "./PropertyDateDeadline";
import marks from "./DateValueMarks.module.css";

/** A date value's own reminder, or "" for none. */
export function storedDateReminder(value: unknown) {
  if (!value || typeof value !== "object") return "";
  const { start, reminder } = value as { start?: unknown; reminder?: unknown };
  return typeof start === "string" && typeof reminder === "string"
    ? safeDateReminderValue(reminder, start) ?? ""
    : "";
}

/**
 * A date's text with its reminder and deadline marks, the one way a table's
 * date cell and every card's date show them: blue with its alarm clock while
 * the reminder is to come, red once it is due, a date without one as it is.
 * A deadline not to miss is Leafen's own flag after it. `reminder` is the
 * one being set, where an editor holds it ahead of the value.
 */
export function DateValueMarks({ value, text, reminder = storedDateReminder(value), className }: {
  value: unknown; text: ReactNode; reminder?: string; className?: string;
}) {
  const t = useCellText();
  const day = writtenDate(value);
  const due = Boolean(reminder && day && reminderDateDue(writtenDateRange(value).start, reminder, undefined, storedTimeZone(value)));
  return <>
    <span className={className ? `${className} ${marks.text}` : marks.text}
      data-reminder={reminder ? "true" : undefined} data-reminder-due={due ? "true" : undefined}>{text}</span>
    {reminder ? <ClockIcon size="tiny" className={marks.clock} aria-label={t("blockItem:dateMention.remind")} data-date-reminder /> : null}
    {storedDeadline(value) ? <DeadlineFlag /> : null}
  </>;
}

/**
 * A date's text and marks as one run of words, the clock and flag inline at
 * its end: a table cell's, a row page's and every card's. On one line the
 * run is cut where its place ends, words and marks alike; where words wrap
 * it wraps, the marks after the last word (DateValueMarks.module.css).
 */
export function DateValueLine(props: Parameters<typeof DateValueMarks>[0]) {
  return <span className={marks.line}><DateValueMarks {...props} /></span>;
}

/**
 * A card's date — a list's, a board's, a gallery's, a calendar's or a
 * timeline's — with its marks; nothing for none.
 */
export function CardDateValue({ value, prop, className }: { value: unknown; prop: Pick<DbProperty, "config">; className: string }) {
  const text = formatDateForProperty(value, prop);
  return text ? <span className={className}><DateValueLine value={value} text={text} /></span> : null;
}
