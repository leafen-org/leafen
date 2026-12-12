import { useSyncExternalStore } from "react";
import { activeDateLocale } from "@/lib/i18n";
import { localTimeZone, safeDateReminderValue } from "@/lib/dateReminders";
import { shortTime } from "@/lib/dateWords";
import { dateKey, ownClockOf, shownDateParts } from "@/components/database/dateUtils";
import { validZone } from "@/components/database/formulaDates";
import type { MentionItem } from "./blockPickerModel";

/**
 * A to-do's own task data: the
 * people it is assigned to, in the order they were added, and its due date
 * with the end, time zone and reminder a date mention has. Both are the
 * block's data, kept in its content apart from its text — taking the "@"
 * mention the menu wrote out of the line leaves them, and the block API's read
 * shows neither — and a copy or duplicate of the block carries them; Enter
 * at a to-do's end starts the next one without them.
 */
export type TodoDue = { date: string; dateEnd?: string; dateTimeZone?: string; dateReminder?: string };

const MAX_ASSIGNEES = 50;
const DATE_VALUE = /^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?)?$/u;

export function todoAssignees(content: Record<string, unknown> | undefined): string[] {
  const value = content?.assignees;
  if (!Array.isArray(value)) return [];
  const ids: string[] = [];
  for (const id of value) {
    if (typeof id === "string" && id.trim() && !ids.includes(id.trim())) ids.push(id.trim());
    if (ids.length === MAX_ASSIGNEES) break;
  }
  return ids;
}

export function todoDue(content: Record<string, unknown> | undefined): TodoDue | null {
  const value = content?.due;
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const due = value as Record<string, unknown>;
  if (typeof due.date !== "string" || !DATE_VALUE.test(due.date)) return null;
  const end = typeof due.dateEnd === "string" && DATE_VALUE.test(due.dateEnd) ? due.dateEnd : undefined;
  const zone = typeof due.dateTimeZone === "string" && due.dateTimeZone ? due.dateTimeZone : undefined;
  const reminder = safeDateReminderValue(typeof due.dateReminder === "string" ? due.dateReminder : undefined, due.date);
  return { date: due.date, ...(end ? { dateEnd: end } : {}), ...(zone ? { dateTimeZone: zone } : {}),
    ...(reminder ? { dateReminder: reminder } : {}) };
}

/** What a to-do's "@" menu says it does: set or change the due date, set or add an assignee. */
export type TodoMenuTask = { due: boolean; assigned: boolean };

export function todoMenuTask(content: Record<string, unknown> | undefined): TodoMenuTask {
  return { due: todoDue(content) !== null, assigned: todoAssignees(content).length > 0 };
}

/** The content change that gives a to-do these assignees; none leaves the key out. */
export function todoAssigneesChange(ids: readonly string[]): Record<string, unknown> {
  return { assignees: ids.length ? ids.slice(0, MAX_ASSIGNEES) : undefined };
}

export function todoDueChange(due: TodoDue | null): Record<string, unknown> {
  return { due: due ?? undefined };
}

/** The due date a picked "@" date row sets: its date, with a reminder's time zone and reminder. */
export function todoDueOfMention(item: MentionItem & { kind: "date" }): TodoDue {
  return { date: item.date, ...(item.dateTimeZone ? { dateTimeZone: item.dateTimeZone } : {}),
    ...(item.dateReminder ? { dateReminder: item.dateReminder } : {}) };
}

// One end of a due date on the reader's clock, as its "@" mention and a date
// cell show it (shownDateParts): a time kept in a time zone, or written with
// an offset, at the moment it names there — a due date set in Seoul at 19:00
// reads 17:00 in Hanoi, as the mention beside it does; a day, and a time on
// no clock of its own, as written.
function dayOf(value: string, zone: string, now: Date) {
  const shown = shownDateParts(value, zone);
  if (!shown) return value;
  const year = shown.date.getFullYear();
  const dayText = new Intl.DateTimeFormat(activeDateLocale(), {
    month: "short", day: "numeric", ...(year !== now.getFullYear() ? { year: "numeric" as const } : {}),
  }).format(shown.date);
  if (!shown.time) return dayText;
  const [hour, minute] = shown.time.split(":").map(Number);
  return `${dayText} ${shortTime(hour, minute)}`;
}

/**
 * A due date as its window edits it: on the reader's clock, as its button
 * shows it (dayOf). The window offers no time zone (only 종료일, 시간 포함,
 * 리마인더 and 삭제), so a time kept on another clock — a time zone
 * not the reader's, or a written offset — comes to it as the moment it names
 * here, in the reader's zone, which an edit then keeps: a time typed is the
 * reader's. A due on the reader's zone, a day, and a time on no clock of its
 * own, as stored.
 */
export function todoDueOnReaderClock(due: TodoDue): TodoDue {
  const zone = due.dateTimeZone && validZone(due.dateTimeZone) ? due.dateTimeZone : "";
  const here = localTimeZone();
  if (!ownClockOf(due.date, zone) || (zone && zone === here)) return due;
  const moved = (value: string) => {
    const shown = shownDateParts(value, zone);
    return shown?.time && ownClockOf(value, zone) ? `${dateKey(shown.date)}T${shown.time}` : value;
  };
  return { ...due, date: moved(due.date), ...(due.dateEnd ? { dateEnd: moved(due.dateEnd) } : {}), dateTimeZone: here };
}

/**
 * The due date as the button at the line's end shows it: "11월 9일", its
 * year only when it isn't this year's, its time after it ("11월 10일 오전
 * 9:00"), and its end after an arrow, on the
 * reader's clock (dayOf). A date gone by reads the same, not in red.
 */
export function todoDueLabel(due: TodoDue, now = new Date()) {
  const zone = due.dateTimeZone && validZone(due.dateTimeZone) ? due.dateTimeZone : "";
  const start = dayOf(due.date, zone, now);
  return due.dateEnd ? `${start} → ${dayOf(due.dateEnd, zone, now)}` : start;
}

/**
 * What the open "@" menu of a to-do would set, shown faded at the line's end
 * while a row is highlighted: the date a date
 * row sets, or the face of the person a person row assigns.
 */
export type TodoMenuPreview = { blockId: string; due?: TodoDue; userId?: string; name?: string };

let preview: TodoMenuPreview | null = null;
const listeners = new Set<() => void>();

export function showTodoMenuPreview(next: TodoMenuPreview | null) {
  if (preview === next || (!preview && !next)) return;
  preview = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function useTodoMenuPreview(blockId: string): TodoMenuPreview | null {
  return useSyncExternalStore(subscribe, () => preview?.blockId === blockId ? preview : null, () => null);
}

/** The preview an "@" row makes in a to-do: a date row its date, a person row its face, nothing else. */
export function todoMenuPreviewOf(blockId: string, item: MentionItem | null): TodoMenuPreview | null {
  if (item?.kind === "date") return { blockId, due: todoDueOfMention(item) };
  if (item?.kind === "person") return { blockId, userId: item.userId, name: item.label };
  return null;
}
