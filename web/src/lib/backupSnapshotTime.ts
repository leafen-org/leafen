import { displayDateTime } from "@/lib/displayDate";

/**
 * When a backup was made, as its name says it: "20261004T063601Z", the moment
 * in the world's time, reads as the clock here would have. A backup still
 * locked says it so too. The second made in one moment is named with "-2"
 * after it. "" for a name that is no such moment.
 */
export function backupSnapshotTime(name: string): string {
  const parts = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})Z(?:-\d+)?$/.exec(name);
  if (!parts) return "";
  const [, year, month, day, hour, minute, second] = parts.map(Number);
  return displayDateTime(new Date(Date.UTC(year, month - 1, day, hour, minute, second)).toISOString());
}
