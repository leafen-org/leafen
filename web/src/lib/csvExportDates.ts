/**
 * A date cell as Leafen's and Notion's Markdown & CSV exports write it, read
 * as the server reads it for an import or a merge (workspace_import_csv_dates.go),
 * so the window's preview shows what the import keeps: a day in words or
 * numbers ("December 31, 2026", "2026년 12월 31일", "12/31/2026") with a
 * 12- or 24-hour time after it ("11:30 PM", "오후 11:30", "23:30"), the clock
 * it is on named in brackets after it ("(GMT+9)", "(UTC)", "(EST)"), and a
 * range's two ends joined by "→", an end on its start's day by its time alone
 * ("… (GMT+9) → 오후 4:30"). The preview takes the start.
 */

const CLOCK_NAME = /^(.*\S)\s*\(([^()]+)\)$/u;
const OFFSET_NAME = /^(?:GMT|UTC)\s*([+-])(\d{1,2})(?::?(\d{2}))?$/u;
const TWELVE_HOUR = /^(.*\S)\s+(\d{1,2}):(\d{2})\s*([ap])\.?\s?m\.?$/iu;
const MERIDIEM = /^(.*\S)\s+(오전|오후)\s*(\d{1,2}):(\d{2})$/u;
const DAY_CLOCK = /^(.*\S)\s+(\d{1,2}):(\d{2})$/u;
const TIME_ALONE = /^(?:(?:오전|오후)\s*)?\d{1,2}:\d{2}(?:\s*[ap]\.?\s?m\.?)?(?:\s*\([^()]+\))?$/iu;

/** The zones' short names an export may name a clock by, in minutes east of UTC (time_zone_names.generated.go). */
const ZONE_NAMES: Record<string, number> = {
  GMT: 0, "GMT+0": 0, ADT: -180, AST: -240, EDT: -240, CDT: -300, EST: -300, CST: -360, MDT: -360,
  MST: -420, PDT: -420, AKDT: -480, PST: -480, AKST: -540, HADT: -540, HAST: -600, HST: -600,
};

function zoneOffset(name: string): number | null {
  const trimmed = name.trim();
  const upper = trimmed.toUpperCase();
  if (upper === "UTC" || upper === "GMT" || upper === "Z") return 0;
  const match = OFFSET_NAME.exec(upper);
  if (match) {
    const [hours, minutes] = [Number(match[2]), Number(match[3] ?? 0)];
    if (hours > 14 || minutes > 59) return null;
    return (match[1] === "-" ? -1 : 1) * (hours * 60 + minutes);
  }
  return ZONE_NAMES[trimmed] ?? null;
}

function offsetText(minutes: number) {
  if (minutes === 0) return "Z";
  const sign = minutes < 0 ? "-" : "+";
  const size = Math.abs(minutes);
  return `${sign}${String(Math.floor(size / 60)).padStart(2, "0")}:${String(size % 60).padStart(2, "0")}`;
}

type ReadDay = (words: string) => string | null;

/** One end: its day, or its day and time, with the offset of the clock it names. The whole of it is read first (`readWhole`), then the day before its time. */
function readEnd(value: string, readDay: ReadDay, readWhole = readDay): string | null {
  let words = value.trim();
  const whole = words ? readWhole(words) : null;
  if (whole) return whole;
  let offset: number | null = null;
  const named = CLOCK_NAME.exec(words);
  if (named) {
    offset = zoneOffset(named[2]);
    if (offset === null) return null;
    words = named[1];
  }
  let clock: [number, number] | null = null;
  let match: RegExpExecArray | null;
  if ((match = TWELVE_HOUR.exec(words))) {
    const hour = Number(match[2]);
    if (hour < 1 || hour > 12) return null;
    clock = [hour % 12 + (match[4].toLowerCase() === "p" ? 12 : 0), Number(match[3])];
    words = match[1];
  } else if ((match = MERIDIEM.exec(words))) {
    const hour = Number(match[3]);
    if (hour > 12) return null;
    clock = [hour % 12 + (match[2] === "오후" ? 12 : 0), Number(match[4])];
    words = match[1];
  } else if ((match = DAY_CLOCK.exec(words))) {
    clock = [Number(match[2]), Number(match[3])];
    words = match[1];
  }
  if ((!clock && offset !== null) || (clock && (clock[0] > 23 || clock[1] > 59))) return null;
  const day = readDay(words);
  if (!day) return null;
  if (!clock) return day;
  const time = `${day}T${String(clock[0]).padStart(2, "0")}:${String(clock[1]).padStart(2, "0")}`;
  return offset === null ? time : `${time}:00${offsetText(offset)}`;
}

/**
 * A range's end written as its time alone: on its start's day, on the clock
 * it names or else the start's. Null for any other words, or after a start
 * without a time.
 */
export function readCSVExportEndTime(value: string, start: string): string | null {
  const raw = value.trim();
  if (start.length < 16 || !TIME_ALONE.test(raw)) return null;
  const end = readEnd(`${start.slice(0, 10)} ${raw}`, (day) => (day === start.slice(0, 10) ? day : null));
  return !end || end.length > 16 ? end : end + start.slice(16);
}

/** The start of a date cell an export wrote, null for one it didn't. */
export function readCSVExportDateStart(value: string, readDay: ReadDay, readWhole = readDay): string | null {
  const ends = value.split("→");
  if (ends.length > 2) return null;
  const start = readEnd(ends[0] ?? "", readDay, readWhole);
  if (!start || ends.length === 1) return start;
  return (readEnd(ends[1] ?? "", readDay, readWhole) ?? readCSVExportEndTime(ends[1] ?? "", start)) ? start : null;
}
