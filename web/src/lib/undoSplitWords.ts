import type { TFunction } from "i18next";
import type { UndoHoldPart, UndoHoldPlace } from "@/undoHoldApi";
import { listed } from "./sentenceGap";

// Where a move that failed and couldn't all be taken back left its data, in
// words: a place by its name and what is there, for the bands and the
// administrators' list (components/page/undoSplitWords.tsx) and for what the
// failed move says as it ends (moveRefusalWords.ts).

/** A place in a sentence of the bands: its name, or the sentence that says its kind where the reader can't read it. */
export function undoPlaceSaid(t: TFunction, place: UndoHoldPlace): { place: string; context?: "otherPage" | "otherWorkspace" } {
  const context = place.title || place.id ? undefined : place.kind === "workspace" ? "otherWorkspace" as const : "otherPage" as const;
  return { place: undoPlaceName(t, place), ...(context ? { context } : {}) };
}

/** A place by its name, or by its kind where it has none or the reader can't read it. */
export function undoPlaceName(t: TFunction, place: UndoHoldPlace): string {
  if (place.title) return place.title;
  if (!place.id) return t(place.kind === "workspace" ? "topBar:splitBand.otherWorkspace" : "topBar:splitBand.otherPage");
  return t(place.kind === "workspace" ? "topBar:splitBand.untitledWorkspace" : "topBar:splitBand.untitledPage");
}

const DATABASE_PARTS = new Set<UndoHoldPart["what"]>(["database", "views", "properties", "rows", "databaseParts"]);

/** A side's parts: a database's together under its name, how many where counted. */
export function undoPartWords(t: TFunction, parts: readonly UndoHoldPart[]): string {
  const one = (part: UndoHoldPart) => {
    const count = part.count ?? 0;
    if (part.what === "blocks" || part.what === "views" || part.what === "properties" || part.what === "rows" || part.what === "databaseParts") {
      return t(`topBar:splitBand.part.${part.what}`, { count });
    }
    return t(`topBar:splitBand.part.${part.what}`);
  };
  const words: string[] = [];
  const databases = new Map<string, string[]>();
  for (const part of parts) {
    if (!DATABASE_PARTS.has(part.what)) {
      words.push(one(part));
      continue;
    }
    const name = part.name ?? "";
    if (!databases.has(name)) databases.set(name, []);
    databases.get(name)?.push(one(part));
  }
  // A database the reader can't read both places of, or with no name, is said without one.
  for (const [name, list] of databases) {
    words.push(name ? t("topBar:splitBand.databaseGroup", { name, parts: listed(list) })
      : t("topBar:splitBand.databaseGroupUnnamed", { parts: listed(list) }));
  }
  return listed(words);
}
