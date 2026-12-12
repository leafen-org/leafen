import { clockOffset, formulaTimeZone, parseFormulaDate, validZone } from "@/components/database/formulaDates";
import { FormulaDate } from "@/components/database/formulaSyntax";

/**
 * A time a person sets on the screen — a date's time in its editor, a form's
 * answer, an automation's date, a bar drawn or moved on a timeline — is the
 * moment it names on the clock they set it on, and it keeps that clock by its
 * time zone's name (a time kept on America/New_York moved by someone in
 * Seoul from November to July reads back at "-04:00", where one written with
 * a bare "-05:00" stays at "-05:00"). Saved as a wall-clock time alone,
 * the screen, the agents and the public API read three moments; saved with
 * its offset alone, a later edit onto a day across a summer-time switch kept
 * the old offset, an hour off. So the screen writes it as {start, end,
 * timeZone}: each time as its wall time with its zone's offset there
 * ("2026-07-15T10:00:00-04:00" — what a reader of the moment alone reads),
 * and the zone's name, by which every later edit or move takes its new day's
 * offset. A day, and a time with an offset or a "Z" of its own and no zone
 * (an agent's or the API's, a fixed clock), stay as they are.
 */
const TIMED = /^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2})(?::\d{2}(?:\.\d+)?)?(z|[+-]\d{2}:?\d{2})?$/iu;

type ZonedDate = Record<string, string> & { start: string; timeZone: string };

const pad = (value: number) => String(value).padStart(2, "0");

function offsetMinutes(text: string) {
  if (/^z$/iu.test(text)) return 0;
  const digits = text.slice(1).replace(":", "");
  return (Number(digits.slice(0, 2)) * 60 + Number(digits.slice(2))) * (text.startsWith("-") ? -1 : 1);
}

// The zone's offset, in minutes, at a moment.
const zoneMinutes = (zone: string, instant: number) => Math.round(clockOffset({ zone }, instant) / 60_000);

/**
 * One end of a date kept on `zone`: a time as its wall time there with the
 * zone's offset at it. A day stays as it is, and so does a time written on an
 * offset the zone uses neither in winter nor in summer (a clock of its own).
 */
export function onZone(part: string, zone: string): string {
  const match = TIMED.exec(part.trim());
  if (!match || !validZone(zone)) return part;
  const wall = `${match[1]}T${match[2]}`;
  const moment = parseFormulaDate(new FormulaDate(wall, zone), zone);
  if (!moment) return part;
  const minutes = zoneMinutes(zone, moment.instant);
  if (match[3]) {
    const year = Number(match[1].slice(0, 4));
    const used = [minutes, zoneMinutes(zone, Date.UTC(year, 0, 1)), zoneMinutes(zone, Date.UTC(year, 6, 1))];
    if (!used.includes(offsetMinutes(match[3]))) return part;
  }
  return `${wall}:00${minutes < 0 ? "-" : "+"}${pad(Math.floor(Math.abs(minutes) / 60))}:${pad(Math.abs(minutes) % 60)}`;
}

const floating = (part: unknown) => typeof part === "string" && TIMED.test(part.trim()) && !TIMED.exec(part.trim())![3];

/**
 * A date the screen writes — "start" or "start/end", or {start, end, …} —
 * with its times kept on their zone: its own zone's, or `zone` (the device's)
 * for a time on none. The value itself when nothing changes.
 */
export function dateOnWritersClock<T>(value: T, zone = formulaTimeZone(undefined)): T | ZonedDate {
  if (typeof value === "string") {
    const parts = value.split("/");
    if (!parts.some(floating)) return value;
    const [start, end] = parts.map((part) => onZone(part, zone));
    return { start, ...(end ? { end } : {}), timeZone: zone };
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) return value;
  const date = value as Record<string, unknown>;
  if (typeof date.start !== "string") return value;
  const own = typeof date.timeZone === "string" ? date.timeZone : "";
  if (!own && !floating(date.start)) return value;
  const kept = own || zone;
  const start = onZone(date.start, kept), end = typeof date.end === "string" ? onZone(date.end, kept) : date.end;
  return own && start === date.start && end === date.end ? value
    : { ...date, start, ...(end === undefined ? {} : { end }), timeZone: kept } as ZonedDate;
}

/** A row's date values as the writer's moments (dateOnWritersClock); the row itself when none changes. */
export function rowDatesOnWritersClock<R extends { values: Record<string, { type?: string; value?: unknown } | undefined> }>(row: R): R {
  let changed = false;
  const values = Object.fromEntries(Object.entries(row.values).map(([id, cell]) => {
    const value = cell?.type === "date" ? dateOnWritersClock(cell.value) : cell?.value;
    if (!cell || value === cell.value) return [id, cell];
    changed = true;
    return [id, { ...cell, value }];
  }));
  return changed ? { ...row, values } as R : row;
}

/**
 * Whether a date's time was written on the device's clock: its offset is the
 * one the device's zone has at that moment, so an edit takes the zone's
 * offset at its new time (summer's or winter's) rather than keeping that one.
 */
export function writtenOnDevicesClock(value: unknown, zone = formulaTimeZone(undefined)): boolean {
  const start = typeof value === "string" ? value.split("/")[0]
    : value && typeof value === "object" ? (value as { start?: unknown }).start : undefined;
  const text = typeof start === "string" ? start.trim() : "";
  if (!/[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?[+-]\d{2}:?\d{2}$/u.test(text)) return false;
  const moment = parseFormulaDate(text, zone);
  return Boolean(moment?.own && "offset" in moment.own && moment.own.offset === clockOffset({ zone }, moment.instant));
}
