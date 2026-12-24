// What a list shows: its query, its order and its columns, by the page it
// is, the chips picked and the sort chosen.
import { FOLDER, quoted, SHORTCUT, type DriveFile } from "../api";
import type { Column } from "./columns";
import { recency } from "./dateGroups";
import { asksMore, searchTerms, writeSearch, type Search } from "./searchQuery";

export type Source =
  | { kind: "folder"; id: string }
  | { kind: "recent" }
  | { kind: "starred" }
  | { kind: "shared" }
  | { kind: "search"; text: string }
  /** What a search finds by name among installed apps' files (appPlaces.ts). */
  | { kind: "apps"; text: string }
  | { kind: "type"; mimeTypes: string[] }
  | { kind: "trash"; driveId?: string };

/** What a list goes by: a name, a time, or — a search's — how well an item matches. */
export type SortKey = "name" | "modifiedTime" | "modifiedByMeTime" | "viewedByMeTime" | "sharedWithMeTime" | "trashedTime" | "relevance";
export type Sort = { key: SortKey; descending: boolean; foldersFirst: boolean };

/** The columns the times are in. */
export const timeColumns: Partial<Record<SortKey, Column>> = {
  modifiedTime: "modified", modifiedByMeTime: "changed", viewedByMeTime: "opened", sharedWithMeTime: "sharedDate", trashedTime: "trashed",
};

/** What each list can go by, the first unless chosen otherwise; the menu lists them in its own order (menuOrder.ts). */
export function sortKeys(source: Source): SortKey[] {
  switch (source.kind) {
    case "shared":
      return ["sharedWithMeTime", "name", "modifiedTime", "modifiedByMeTime", "viewedByMeTime"];
    case "search":
      return ["relevance", "modifiedTime"];
    case "recent":
      return [];
    case "apps":
      return ["name", "modifiedTime"];
    // It goes by when each went in at first (sortOf).
    case "trash":
      return ["name", "modifiedTime", "modifiedByMeTime", "viewedByMeTime", "trashedTime"];
    default:
      return ["name", "modifiedTime", "modifiedByMeTime", "viewedByMeTime"];
  }
}

const sortPlace = (source: Source) => `leafen:drive:sort:${source.kind}`;

/** The sort a list was left at on this browser, folders first as the settings say unless it was chosen; a search starts by relevance each time. */
export function sortOf(source: Source, foldersFirst: boolean): Sort {
  const first = source.kind === "trash" ? "trashedTime" : sortKeys(source)[0];
  // The trash keeps folders among the files: its menu has no choice of it.
  const mixed = source.kind === "shared" || source.kind === "search" || source.kind === "trash";
  const fresh: Sort = { key: first ?? "modifiedTime", descending: first !== "name", foldersFirst: !mixed && foldersFirst };
  if (source.kind === "search") return fresh;
  try {
    const kept = JSON.parse(localStorage.getItem(sortPlace(source)) ?? "null") as Partial<Sort> | null;
    return kept && sortKeys(source).includes(kept.key as SortKey) ? { ...fresh, ...kept } : fresh;
  } catch {
    return fresh;
  }
}

export const keepSort = (source: Source, sort: Sort) => localStorage.setItem(sortPlace(source), JSON.stringify(sort));

/** The chips picked, as query terms; asking for the trash puts it in place of the list's first term. */
export const chipTerms = (chips: Search, terms: string[] = []): string[] => searchTerms(writeSearch(chips, ""), terms);

/** inTrash: the folder listed is in the trash, its things in with it but for what went in on its own. */
export function queryFor(source: Source, chips: Search, inTrash = false): string {
  const terms: string[] = [inTrash && source.kind === "folder" ? "explicitlyTrashed = false" : "trashed = false"];
  switch (source.kind) {
    case "folder":
      // What narrows a folder looks in the folders in it too.
      terms.unshift(`${quoted(source.id)} in ${asksMore(chips) ? "ancestors" : "parents"}`);
      break;
    case "recent":
      // A file opened by its shortcut is there itself.
      terms.push(`mimeType != ${quoted(FOLDER)}`, `mimeType != ${quoted(SHORTCUT)}`, "removedByMe = false");
      break;
    case "starred":
      terms.push("starred = true");
      break;
    case "trash":
      // The trash of My Drive is what the person owns; a shared drive's is all of its.
      terms[0] = "trashed = true";
      if (!source.driveId) terms.push("'me' in owners");
      break;
    case "shared":
      terms.push("sharedWithMe");
      break;
    case "apps":
      terms.push(`name contains ${quoted(source.text)}`);
      break;
    case "search": {
      // Read before the list's own terms are written out: is:trashed changes the first of them. What the person took out of
      // their views is found no more.
      const found = searchTerms(source.text, terms);
      return [...terms, ...found, "removedByMe = false"].join(" and ");
    }
    case "type":
      terms.push(`(${source.mimeTypes.map((type) => `mimeType = ${quoted(type)}`).join(" or ")})`);
      break;
  }
  const found = chipTerms(chips, terms);
  return [...terms, ...found].join(" and ");
}

export function orderFor(source: Source, sort: Sort): string {
  // By when the person last opened or changed each, those they never did last.
  if (source.kind === "recent") return "usedByMeTime desc,modifiedTime desc";
  // With no order asked the best match comes first, where words were searched for.
  if (sort.key === "relevance") return "";
  const parts = sort.foldersFirst ? ["folder"] : [];
  parts.push(`${sort.key}${sort.descending ? " desc" : ""}`);
  return parts.join(",");
}

/**
 * A page of a list as it shows: Recent holds what the person opened or changed themself, so it ends at the first item they
 * never did, which its order has after all of those — shared with them, or put in a shared drive, but not opened yet.
 */
export function pageOf(source: Source, items: DriveFile[], next: string | undefined): { items: DriveFile[]; next: string | undefined } {
  const end = source.kind === "recent" ? items.findIndex((file) => !recency(file)) : -1;
  return end < 0 ? { items, next } : { items: items.slice(0, end), next: undefined };
}

/**
 * A list's columns, the second the one a narrow list keeps beside the name.
 * The date is the one the list goes by. A shared drive's items have no
 * owner, so its folders show none. A list of items from many folders says
 * where each is: Starred, and one narrowed by its chips, which looks in the
 * folders in it too.
 */
export function columnsFor(source: Source, sort: Sort, chips: Search, inSharedDrive = false): { columns: Column[]; main: Column } {
  const date = timeColumns[sort.key];
  switch (source.kind) {
    case "recent":
      return { columns: ["recency", "owner", "size", "location"], main: "recency" };
    case "shared":
      return { columns: ["sharedBy", date ?? "sharedDate"], main: "sharedBy" };
    case "search":
      return { columns: ["modified", "owner", "location"], main: "modified" };
    case "apps":
      return { columns: ["modified", "size", "location"], main: "modified" };
  }
  const main = date ?? "modified";
  const where: Column[] = source.kind === "starred" || asksMore(chips) ? ["location"] : [];
  if (inSharedDrive && source.kind === "folder") return { columns: [main, "size", ...where], main };
  return { columns: ["owner", main, "size", ...where], main };
}
