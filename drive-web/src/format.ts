// How the screens write sizes, times and kinds of file.
import { FOLDER, SHORTCUT, type DriveFile } from "./api";
import { formatNumber, language, t, type MessageKey } from "./i18n";

export type Kind = "folder" | "shortcut" | "word" | "excel" | "csv" | "tsv" | "powerpoint" | "hangul" | "pdf" | "image" | "video" | "audio" | "archive" | "text" | "file";

const byType: [RegExp, Kind][] = [
  [/wordprocessingml|msword|opendocument\.text/, "word"],
  [/spreadsheetml|ms-excel|opendocument\.spreadsheet/, "excel"],
  [/^text\/csv/, "csv"],
  [/^text\/tab-separated-values/, "tsv"],
  [/presentationml|ms-powerpoint|opendocument\.presentation/, "powerpoint"],
  [/hwp/, "hangul"],
  [/^application\/pdf$/, "pdf"],
  [/^image\//, "image"],
  [/^video\//, "video"],
  [/^audio\//, "audio"],
  [/zip|x-7z|x-rar|x-tar|gzip/, "archive"],
  [/^text\/|json$|xml$|markdown/, "text"],
];

/** What kind of item a file is, for its icon and its type's name. */
export function kindOf(mimeType: string): Kind {
  if (mimeType === FOLDER) return "folder";
  if (mimeType === SHORTCUT) return "shortcut";
  for (const [pattern, kind] of byType) if (pattern.test(mimeType)) return kind;
  return "file";
}

/** The item a shortcut points to's kind, or the item's own. */
export function shownKind(file: DriveFile): Kind {
  if (file.mimeType === SHORTCUT && file.shortcutDetails?.targetMimeType) return kindOf(file.shortcutDetails.targetMimeType);
  return kindOf(file.mimeType);
}

/** A kind's name; values parted by tabs are a text by name, though their mark is a table's of values. */
export function kindName(kind: Kind): string {
  return t(`kind.${kind === "tsv" ? "text" : kind}` as MessageKey);
}

/** A size as the drive writes one: 37KB, 1.2MB. */
export function formatSize(bytes: number | string | undefined): string {
  if (bytes === undefined) return t("size.none");
  const value = typeof bytes === "string" ? Number(bytes) : bytes;
  if (!Number.isFinite(value)) return t("size.none");
  if (value < 1024) return t("size.bytes", { n: value, count: value });
  const units = ["KB", "MB", "GB", "TB"];
  let size = value / 1024;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit++;
  }
  // Kilobytes whole (1KB, 8KB); larger units to a tenth below ten.
  return `${formatNumber(size, { maximumFractionDigits: unit === 0 || size >= 10 ? 0 : 1, useGrouping: false })}${units[unit]}`;
}

/**
 * A time as the list writes it: the time today, the day and month this year, and before it the language's own medium date —
 * "2024. 4. 18." in Korean, "Apr 18, 2024" in English.
 */
export function formatWhen(iso: string | undefined): string {
  if (!iso) return "";
  const when = new Date(iso);
  const now = new Date();
  const sameDay = when.toDateString() === now.toDateString();
  if (sameDay) return when.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  const sameYear = when.getFullYear() === now.getFullYear();
  return when.toLocaleDateString(language(), sameYear ? { month: "short", day: "numeric" } : { dateStyle: "medium" });
}

/**
 * A time as the versions window writes it: the time today, the weekday and the time in the week before ("토 오후
 * 5:36"), and the date as the list writes it before that.
 */
export function formatRecent(iso: string | undefined): string {
  if (!iso) return "";
  const when = new Date(iso);
  const now = new Date();
  const days = Math.round((new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() - new Date(when.getFullYear(), when.getMonth(), when.getDate()).getTime()) / 86400000);
  if (days > 0 && days < 7) return `${when.toLocaleDateString(language(), { weekday: "short" })} ${formatTime(iso)}`;
  return formatWhen(iso);
}

/** The time of day. */
export function formatTime(iso: string): string {
  return new Date(iso).toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
}

/** The time of day, to the second. */
export function formatSeconds(iso: string): string {
  return new Date(iso).toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit", second: "2-digit" });
}

/** The day something was done, as a history heads it: today, yesterday, its weekday this week, its date before. */
export function formatDay(iso: string): string {
  const when = new Date(iso);
  const now = new Date();
  const days = Math.round((new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime() - new Date(when.getFullYear(), when.getMonth(), when.getDate()).getTime()) / 86400000);
  if (days <= 0) return t("group.today");
  if (days === 1) return t("group.yesterday");
  if (days < 7) return when.toLocaleDateString(language(), { weekday: "long" });
  return when.toLocaleDateString(language(), when.getFullYear() === now.getFullYear() ? { month: "long", day: "numeric" } : { year: "numeric", month: "long", day: "numeric" });
}

/** A day by its whole date. */
export function formatDate(iso: string | undefined): string {
  return iso ? new Date(iso).toLocaleDateString(language(), { year: "numeric", month: "long", day: "numeric" }) : "";
}

/** A day by its numbers alone, as the details pane writes it ("2026. 12. 15." in Korean, "12/15/2026" in English). */
export function formatNumericDay(iso: string | undefined): string {
  return iso ? new Date(iso).toLocaleDateString(language(), { year: "numeric", month: "numeric", day: "numeric" }) : "";
}

/** Days as a filter names them, given as YYYY-MM-DD: one, or from one to another, with the year when it isn't this one. */
export function formatDays(from: string, to = from): string {
  const days = [from, to].map((day) => new Date(`${day}T00:00:00`));
  if (days.some((day) => Number.isNaN(day.getTime()))) return from === to ? from : `${from} – ${to}`;
  const thisYear = days.every((day) => day.getFullYear() === new Date().getFullYear());
  const shown = new Intl.DateTimeFormat(language(), { month: "long", day: "numeric", year: thisYear ? undefined : "numeric" });
  return from === to ? shown.format(days[0]) : shown.formatRange(days[0], days[1]);
}

/** A full date and time, for the details pane. */
export function formatFull(iso: string | undefined): string {
  if (!iso) return "";
  return new Date(iso).toLocaleString(language(), { year: "numeric", month: "long", day: "numeric", hour: "numeric", minute: "2-digit" });
}

/** The owner as the list names them: "me", or their name. */
export function ownerName(file: DriveFile): string {
  const owner = file.owners?.[0];
  if (!owner) return "";
  return owner.me ? t("owner.me") : owner.displayName || owner.emailAddress;
}

/** A person's initials for their round picture, as every service's head has them. */
export { initials } from "@leafen/shared-web/initials";
