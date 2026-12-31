import { i18next } from "@/i18n";
import { plainTitleOf } from "@/lib/closedMentions";
import { peopleNameAsRead } from "@/lib/peopleDatabaseName";
import { PEOPLE_DATABASE_ICON } from "@/lib/peopleDatabasePage";
import { listed, together } from "@/lib/sentenceGap";
import { asName } from "../../../../shared-web/src/countedWords";

export const DEFAULT_DATABASE_TITLE = "";

// Locale-aware display default for a new inline database. It is shown only as
// a placeholder and never stored as the database's title.
export function inlineDatabasePlaceholderTitle(): string {
  return i18next.t("databaseTitles:inlineDatabasePlaceholder");
}

/**
 * What an untitled data source is called:
 * while it is its database's only source it is the database, "새
 * 데이터베이스"; once the database holds more than one, each untitled one is
 * "새 데이터 소스". A source made in a database is made with no name.
 */
export function untitledDataSourceTitle(sourceCount = 1): string {
  return sourceCount > 1 ? i18next.t("databaseView:newDataSource") : inlineDatabasePlaceholderTitle();
}

/**
 * What a database or a source is named by: itself, wherever its spans are
 * held — whom and what its name mentions then read by their names now, as in
 * any title (closedMentions.ts) — or its title alone, which says the words it
 * was written with.
 */
type NamedByTitle = string | { title?: string | null; titleSpans?: readonly unknown[]; icon?: string | null } | null | undefined;

function saidTitle(named: NamedByTitle): string {
  return plainTitleOf(typeof named === "string" ? { title: named } : named).trim();
}

/** A database's name as words alone say it — a menu, a band, a label — a mention its reader may not open in it as any title says one, or an untitled one's. */
export function databaseDisplayTitle(named: NamedByTitle): string {
  return saidTitle(named) || inlineDatabasePlaceholderTitle();
}

/** A data source's name in a list, a mention its reader may not open in it as any title says one (closedMentions.ts). */
export function dataSourceDisplayTitle(named: NamedByTitle, sourceCount = 1): string {
  const title = saidTitle(named);
  // People's source is known by the icon the server reads it with (people_database_icon.go).
  if (title && typeof named === "object" && named?.icon === PEOPLE_DATABASE_ICON) return peopleNameAsRead(title);
  return title || untitledDataSourceTitle(sourceCount);
}

/**
 * One of the names an untitled database of several sources is listed by: a
 * source's title, or — one the database shows from another — that title
 * marked linked, as the server sends it (internal/app/database_source_titles.go).
 */
export type DatabaseSourceTitle = string | { title: string; linked: true };

/** Whether a value read from a stored or projected block is one of those names. */
export function isDatabaseSourceTitle(value: unknown): value is DatabaseSourceTitle {
  if (typeof value === "string") return true;
  const entry = value as { title?: unknown; linked?: unknown } | null;
  return typeof entry === "object" && entry !== null && typeof entry.title === "string" && entry.linked === true;
}

/** The title one of those names holds. */
export function databaseSourceTitleText(entry: DatabaseSourceTitle): string {
  return typeof entry === "string" ? entry : entry.title;
}

/** Whether one of those names is a source the database shows from another. */
export function databaseSourceTitleLinked(entry: DatabaseSourceTitle): boolean {
  return typeof entry !== "string" && entry.linked === true;
}

/**
 * Whether a database a page's body holds, as the workspace lists it, is a
 * linked view of another's: a view block named by sources each shown from
 * another database (internal/app/sidebar_inline_linked_views.go).
 */
export function listedLinkedView(database: { viewBlock?: boolean; sourceTitles?: readonly DatabaseSourceTitle[] }): boolean {
  const titles = database.sourceTitles;
  return database.viewBlock === true && titles !== undefined && titles.length > 0 && titles.every(databaseSourceTitleLinked);
}

/**
 * An untitled database's name while it holds several sources, in its page
 * title, path and window alike: two are "A 및 B",
 * three "A, B, C", four or more the first two and how many more, "A, B 외
 * 18개" — a source it shows from another database by that one's linked
 * view's name, "C 및 X 보기", "A, B, X 보기" (its placeholder opened alone,
 * window, path and mentions; linkedDatabaseName). A name, kept and copied as
 * one: without the marks a line drawn sets names apart by.
 */
export function untitledDatabaseSourcesName(titles: readonly DatabaseSourceTitle[]): string {
  const names = titles.map((entry) => databaseSourceTitleLinked(entry)
    ? linkedDatabaseName(undefined, databaseSourceTitleText(entry))
    : dataSourceDisplayTitle(databaseSourceTitleText(entry), titles.length));
  if (names.length > 3) return i18next.t("databaseTitles:sourcesMore", { names: asName(listed(names.slice(0, 2))), count: names.length - 2, copied: true });
  return asName(names.length === 2 ? together(names) : listed(names));
}

/**
 * A linked database's name: its own, or "〈source〉 보기" while it has none,
 * in its window, its page and its rename field.
 */
export function linkedDatabaseName(ownTitle: string | undefined, sourceTitle: string): string {
  return ownTitle?.trim() || i18next.t("databaseView:savedViewTitle", { title: sourceTitle.trim() || inlineDatabasePlaceholderTitle(), copied: true });
}

const DATABASE_SLASH_TITLE_ALIASES = new Set([
  "board",
  "/board",
  "calendar",
  "/calendar",
  "database",
  "/database",
  "db",
  "/db",
  "gallery",
  "/gallery",
  "inline database",
  "/inline database",
  "/inline-database",
  "/inline_database",
  "inline-database",
  "inline_database",
  "list",
  "/list",
  "table",
  "/table",
  "timeline",
  "/timeline",
]);

function normalizeDatabaseTitle(title: string | undefined) {
  return title
    ?.normalize("NFKC")
    .replace(/[\u200B-\u200D\uFEFF]/g, "")
    .replace(/\u00A0/g, " ")
    .trim()
    .toLowerCase()
    .replace(/\s+/g, " ");
}

function isDatabaseSlashCommandTitle(title: string | undefined) {
  const normalized = normalizeDatabaseTitle(title);
  return !!normalized && DATABASE_SLASH_TITLE_ALIASES.has(normalized);
}

function meaningfulInlineDatabaseTitle(title: string | undefined) {
  const clean = title?.trim();
  return clean
    && !isDatabaseSlashCommandTitle(clean)
    ? clean
    : undefined;
}

/**
 * Resolve the inline-database title to render, its placeholder while it has
 * none. `ownTitle` must be the raw stored title, never a display fallback, so
 * clearing a title restores the placeholder without persisting it.
 */
export function inlineDatabaseTitleDisplay(input: {
  ownTitle?: string;
  importedSurfaceTitle?: string;
  resolvedLinkedTitle?: string;
  preferResolvedLinked?: boolean;
  /** What stands in for no name (untitledDataSourceTitle); a database's by default. */
  placeholder?: string;
}): { text: string } {
  const imported = meaningfulInlineDatabaseTitle(input.importedSurfaceTitle);
  const own = meaningfulInlineDatabaseTitle(input.ownTitle) ? input.ownTitle : undefined;
  const resolvedLinked = meaningfulInlineDatabaseTitle(input.resolvedLinkedTitle);
  const text =
    (input.preferResolvedLinked ? resolvedLinked : undefined) ||
    imported ||
    own ||
    resolvedLinked ||
    input.placeholder ||
    inlineDatabasePlaceholderTitle();
  return { text };
}
