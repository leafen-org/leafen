import { withoutWordMarks } from "./htmlImportSpacing";
import { collapse } from "./importMarkdownBlocks";

/**
 * A <time> with a datetime is a date mention, in a page Notion's HTML export
 * wrote and in any other: the date its datetime starts, a time written without an offset
 * on UTC's clock, in the full date format — the relative one where the <time>
 * says data-notion-date-format="relative", as Notion's HTML export and
 * Leafen's mark a date shown relative to today. The importer reads
 * [words](leafen-date:<format>:<datetime>) as that mention
 * (workspace_import_date_references.go); a <time> without a datetime that is
 * a date keeps its words.
 */
const DATETIME = /^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):(\d{2})(?::(\d{2})(?:\.\d{1,9})?)?(?:Z|[+-](\d{2}):(\d{2}))?)?$/;

/** A <time>'s date mention, its words those it holds; null for one that names no date. */
export function dateMentionText(element: Element, words: string): string | null {
  const datetime = element.getAttribute("datetime")?.trim() ?? "";
  const match = DATETIME.exec(datetime);
  if (!match || !isDay(Number(match[1]), Number(match[2]), Number(match[3]))) return null;
  const [hour, minute, second, offsetHours, offsetMinutes] = match.slice(4).map((part) => Number(part ?? 0));
  if (hour! > 23 || minute! > 59 || second! > 59 || offsetHours! > 23 || offsetMinutes! > 59) return null;
  const format = element.getAttribute("data-notion-date-format")?.trim() === "relative" ? "relative" : "full";
  return `[${collapse(withoutWordMarks(words))}](leafen-date:${format}:${datetime})`;
}

function isDay(year: number, month: number, day: number) {
  const date = new Date(Date.UTC(year, month - 1, day));
  return date.getUTCFullYear() === year && date.getUTCMonth() === month - 1 && date.getUTCDate() === day;
}
