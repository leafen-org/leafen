import { clockOffset, validZone } from "@/components/database/formulaDates";

/**
 * The rule by which a task's related tasks move when its dates change, as
 * the server applies it (internal/app/database_dependency_date_shift.go and
 * database_dependency_date_overlap.go), read here so the screen draws the
 * moves in the frame after the press: only when the dates now overlap (read
 * to the minute), by the same amount to keep their spacing, or not at all,
 * optionally never starting or ending on a weekend and keeping the
 * working-day length. A moved task moves by days and keeps each value's
 * time, time zone and reminder. The server's answer stays the last word.
 */

export type DependencyShiftSettings = {
  shiftMode: string;
  avoidWeekends: boolean;
  separate: boolean;
  datePropertyId: string;
  startDatePropertyId: string;
  endDatePropertyId: string;
  predecessorPropertyId: string;
  successorPropertyId: string;
};

/** A task's dates: days counted from 1970-01-01, each with whatever time and offset followed its day, and each value's time zone. */
export type TaskSpan = {
  start: number; end: number;
  startSuffix: string; endSuffix: string;
  startZone: string; endZone: string;
  hasEnd: boolean;
};

const DAY = 86_400_000;
const DAY_TEXT = /^(\d{4})-(\d{2})-(\d{2})$/u;

function dayOf(text: string): number | null {
  const match = DAY_TEXT.exec(text);
  if (!match) return null;
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])];
  const at = Date.UTC(year, month - 1, day);
  const date = new Date(at);
  return date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day ? at / DAY : null;
}

export const dayText = (day: number) => new Date(day * DAY).toISOString().slice(0, 10);

function parseTaskDay(value: string): [number, string] | null {
  if (value.length < 10) return null;
  const day = dayOf(value.slice(0, 10));
  return day === null ? null : [day, value.slice(10)];
}

/** A date value's start, end and time zone, as the server reads one ("start/end" text or {start, end, timeZone}). */
export function dateParts(value: unknown): { start: string; end: string; zone: string } | null {
  if (typeof value === "string") {
    const [start, end = ""] = value.trim().split("/");
    value = { start: start.trim(), end: end.trim() };
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const date = value as Record<string, unknown>;
  const start = typeof date.start === "string" ? date.start.trim() : "";
  if (!start || !parseTaskDay(start)) return null;
  const end = typeof date.end === "string" ? date.end.trim() : "";
  const zone = typeof date.timeZone === "string" ? date.timeZone : "";
  return { start, end, zone };
}

/** A row's task dates through `value` (a property's stored or written value). */
export function taskSpanOf(settings: DependencyShiftSettings, value: (propertyId: string) => unknown): TaskSpan | null {
  let startValue: string, endValue: string, hasEnd: boolean, startZone: string, endZone: string;
  if (settings.separate) {
    const start = dateParts(value(settings.startDatePropertyId)), end = dateParts(value(settings.endDatePropertyId));
    if (!start) return null;
    [startValue, endValue, hasEnd, startZone, endZone] = [start.start, end?.start ?? "", Boolean(end), start.zone, end?.zone ?? ""];
  } else {
    const date = dateParts(value(settings.datePropertyId));
    if (!date) return null;
    [startValue, endValue, hasEnd, startZone, endZone] = [date.start, date.end, date.end !== "", date.zone, date.zone];
  }
  const start = parseTaskDay(startValue);
  if (!start) return null;
  const span: TaskSpan = { start: start[0], startSuffix: start[1], startZone, end: start[0], endSuffix: start[1], endZone: startZone, hasEnd: false };
  const end = hasEnd ? parseTaskDay(endValue) : null;
  if (end && end[0] >= span.start) Object.assign(span, { end: end[0], endSuffix: end[1], endZone, hasEnd: true });
  return span;
}

const weekday = (day: number) => ((day % 7) + 7 + 4) % 7;
const weekend = (day: number) => weekday(day) === 0 || weekday(day) === 6;

function weekdays(start: number, end: number) {
  if (end < start) return 0;
  const days = end - start + 1;
  let count = Math.trunc(days / 7) * 5;
  for (let offset = 0; offset < days % 7; offset += 1) if (!weekend(start + offset)) count += 1;
  return count;
}

// Advance by working days; a weekend's first working day takes one step.
function advanceWeekdays(day: number, days: number) {
  if (weekend(day)) {
    while (weekend(day)) day += 1;
    if (days > 0) days -= 1;
  }
  let offset = Math.trunc(days / 5) * 7;
  const remainder = days % 5;
  if (weekday(day) + remainder > 5) offset += 2;
  return day + offset + remainder;
}

function retreatWeekdays(day: number, days: number) {
  if (weekend(day)) {
    while (weekend(day)) day -= 1;
    if (days > 0) days -= 1;
  }
  let offset = Math.trunc(days / 5) * 7;
  const remainder = days % 5;
  if (weekday(day) - remainder < 1) offset += 2;
  return day - offset - remainder;
}

type Clock = { zone: string } | { offset: number };

const instantOnZone = (wall: number, zone: string) => {
  const first = wall - clockOffset({ zone }, wall);
  return wall - clockOffset({ zone }, first);
};
const midnight = (day: number, clock: Clock) => "zone" in clock ? instantOnZone(day * DAY, clock.zone) : day * DAY - clock.offset;
const OFFSET_TIME = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?(Z|[+-]\d{2}:\d{2})$/u;
const WALL_TIME = /^(\d{4}-\d{2}-\d{2})T(\d{2}):(\d{2})(?::(\d{2}))?$/u;

/** One end of a task's dates as the minute it is, with the clock it reads on; a day alone is no moment. */
function taskMoment(day: number, suffix: string, zone: string): { instant: number; clock: Clock } | null {
  if (!suffix.trim()) return null;
  const named = zone && validZone(zone) ? zone : "";
  const text = (dayText(day) + suffix).replace(" ", "T").trim();
  const offsetTime = OFFSET_TIME.exec(text);
  const wallTime = offsetTime ? null : WALL_TIME.exec(text);
  const match = offsetTime ?? wallTime;
  if (!match) return null;
  const date = dayOf(match[1]);
  const [hour, minute, second] = [Number(match[2]), Number(match[3]), Number(match[4] ?? 0)];
  if (date === null || hour > 23 || minute > 59 || second > 59) return null;
  const wall = date * DAY + (hour * 60 + minute) * 60_000;
  if (offsetTime) {
    const sign = offsetTime[5].startsWith("-") ? -1 : 1;
    const offset = offsetTime[5] === "Z" ? 0 : sign * (Number(offsetTime[5].slice(1, 3)) * 60 + Number(offsetTime[5].slice(4, 6))) * 60_000;
    return { instant: wall - offset, clock: named ? { zone: named } : { offset } };
  }
  return { instant: named ? instantOnZone(wall, named) : wall, clock: named ? { zone: named } : { offset: 0 } };
}

/** Whether `successor` starts no later than `predecessor` ends, read to the minute. */
export function taskOverlaps(predecessor: TaskSpan, successor: TaskSpan) {
  const end = taskMoment(predecessor.end, predecessor.endSuffix, predecessor.endZone);
  const start = taskMoment(successor.start, successor.startSuffix, successor.startZone);
  if (!end && !start) return successor.start <= predecessor.end;
  const endAt = end ? end.instant : midnight(predecessor.end, start!.clock);
  const startAt = start ? start.instant : midnight(successor.start, end!.clock);
  return startAt <= endAt;
}

export const startDiffers = (one: TaskSpan, other: TaskSpan) =>
  one.start !== other.start || one.startSuffix !== other.startSuffix || one.startZone !== other.startZone;
export const endDiffers = (one: TaskSpan, other: TaskSpan) =>
  one.end !== other.end || one.endSuffix !== other.endSuffix || one.endZone !== other.endZone;

/** A task after the one it follows moved from `before` to `after`, or null where it stays. */
export function shiftedSuccessor(settings: DependencyShiftSettings, before: TaskSpan, after: TaskSpan, dependent: TaskSpan): TaskSpan | null {
  if (settings.avoidWeekends) {
    let gap = 1;
    if (settings.shiftMode === "maintain_spacing") {
      if (after.end === before.end) return null;
      gap = Math.max(1, weekdays(before.end + 1, dependent.start));
    } else if (settings.shiftMode === "overlap") {
      if (!taskOverlaps(after, dependent)) return null;
    } else return null;
    const start = advanceWeekdays(after.end, gap);
    if (settings.shiftMode === "overlap" && start < dependent.start) return null;
    const end = advanceWeekdays(start, Math.max(1, weekdays(dependent.start, dependent.end)) - 1);
    return start !== dependent.start || end !== dependent.end ? { ...dependent, start, end } : null;
  }
  let days = 0;
  if (settings.shiftMode === "maintain_spacing") days = after.end - before.end;
  else if (settings.shiftMode === "overlap" && taskOverlaps(after, dependent)) days = Math.max(0, after.end + 1 - dependent.start);
  return days ? { ...dependent, start: dependent.start + days, end: dependent.end + days } : null;
}

/** A task before the one it blocks, whose start moved from `before` to `after`, or null where it stays. */
export function shiftedPredecessor(settings: DependencyShiftSettings, before: TaskSpan, after: TaskSpan, predecessor: TaskSpan): TaskSpan | null {
  if (settings.avoidWeekends) {
    let gap = 1;
    if (settings.shiftMode === "maintain_spacing") {
      if (after.start === before.start) return null;
      gap = Math.max(1, weekdays(predecessor.end + 1, before.start));
    } else if (settings.shiftMode === "overlap") {
      if (!taskOverlaps(predecessor, after)) return null;
    } else return null;
    const end = retreatWeekdays(after.start, gap);
    if (settings.shiftMode === "overlap" && end > predecessor.end) return null;
    const start = retreatWeekdays(end, Math.max(1, weekdays(predecessor.start, predecessor.end)) - 1);
    return start !== predecessor.start || end !== predecessor.end ? { ...predecessor, start, end } : null;
  }
  let days = 0;
  if (settings.shiftMode === "maintain_spacing") days = after.start - before.start;
  else if (settings.shiftMode === "overlap" && taskOverlaps(predecessor, after)) days = Math.min(0, after.start - 1 - predecessor.end);
  return days ? { ...predecessor, start: predecessor.start + days, end: predecessor.end + days } : null;
}

const ZONED_TIME = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}):(\d{2})(?::\d{2}(?:\.\d+)?)?([Zz]|[+-]\d{2}:?\d{2})$/u;
const offsetText = (minutes: number) => {
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${minutes < 0 ? "-" : "+"}${pad(Math.floor(Math.abs(minutes) / 60))}:${pad(Math.abs(minutes) % 60)}`;
};

/** One end of a date kept on `zone` with the zone's offset at its wall time, or the end as it is. */
function onZone(text: string, zone: string) {
  const match = ZONED_TIME.exec(text.trim());
  if (!match || !zone || zone === "Local" || !validZone(zone)) return text;
  const day = dayOf(match[1]);
  if (day === null) return text;
  const wall = day * DAY + (Number(match[2]) * 60 + Number(match[3])) * 60_000;
  const digits = match[4].replace(":", "");
  const written = digits.length === 5 ? (digits[0] === "-" ? -1 : 1) * (Number(digits.slice(1, 3)) * 60 + Number(digits.slice(3, 5))) : 0;
  const minutesAt = (instant: number) => Math.round(clockOffset({ zone }, instant) / 60_000);
  const at = minutesAt(instantOnZone(wall, zone));
  const year = new Date(wall).getUTCFullYear();
  if (![at, minutesAt(Date.UTC(year, 0, 1, 12)), minutesAt(Date.UTC(year, 6, 1, 12))].includes(written)) return text;
  return `${match[1]}T${match[2]}:${match[3]}:00${offsetText(at)}`;
}

/** A moved task's dates as values, each keeping its other fields (time zone, reminder). */
export function taskSpanValues(settings: DependencyShiftSettings, span: TaskSpan, current: (propertyId: string) => unknown) {
  const values: Record<string, { type: "date"; value: Record<string, unknown> }> = {};
  const put = (propertyId: string, fields: Record<string, unknown>) => {
    const stored = current(propertyId);
    const kept = stored && typeof stored === "object" && !Array.isArray(stored) ? stored as Record<string, unknown> : {};
    values[propertyId] = { type: "date", value: { ...kept, ...fields } };
  };
  const start = onZone(dayText(span.start) + span.startSuffix, span.startZone);
  const end = onZone(dayText(span.end) + span.endSuffix, span.endZone);
  if (settings.separate) {
    put(settings.startDatePropertyId, { start });
    if (span.hasEnd) put(settings.endDatePropertyId, { start: end });
  } else put(settings.datePropertyId, span.hasEnd ? { start, end } : { start });
  return values;
}
