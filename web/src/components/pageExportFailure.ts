import type { TFunction } from "i18next";
import { isDiagnosticReference } from "@/lib/diagnosticTrace";
import { errorField } from "@/lib/errorField";
import { thisWindowKey } from "@/lib/thisWindowWords";
import { workspaceExportErrorCodes } from "@/workspaceExportWire.generated";
import { joinSentences, listed } from "@/lib/sentenceGap";

/**
 * An export the server made whose file this device couldn't keep — no room
 * in the browser's storage, a storage the browser refuses to a private
 * window, the app's save to the device failing: the server's part went well,
 * so the words say the save failed, not the export, naming the window it is
 * read in — this browser, or this device in Leafen's own app
 * (thisWindowWords.ts).
 */
export const PAGE_EXPORT_SAVE_FAILED = "LEAFEN_PAGE_EXPORT_SAVE_FAILED";

// What each failure the server keeps on its job says to the person: one that
// a try again mends, one only the server's keeper can, one of access. The
// rest keep the general words.
const CAUSES: Record<string, string> = {
  [workspaceExportErrorCodes.sourceChanged]: "pageExport:failure.changed",
  [workspaceExportErrorCodes.storageUnavailable]: "pageExport:failure.storage",
  [workspaceExportErrorCodes.databaseBusy]: "pageExport:failure.busy",
  [workspaceExportErrorCodes.documentTooLarge]: "pageExport:failure.tooLarge",
  [workspaceExportErrorCodes.printTooLarge]: "pageExport:failure.printTooLarge",
  LEAFEN_PERMISSION_DENIED: "pageExport:failure.permission",
};

/**
 * What a failed page export says (PageExportDialog): its cause, as the
 * export's job or the device's save names it, and the reference its cause is
 * kept under in the server's log, so a failure no try mends can be found
 * (2026-12-02: a large tree's export said only "try again", twice).
 */
export function pageExportFailureWords(caught: unknown, t: TFunction): string {
  const causes: Record<string, string> = { ...CAUSES, [PAGE_EXPORT_SAVE_FAILED]: thisWindowKey("pageExport:failure.save", "pageExport:failure.saveApp") };
  const code = [errorField(caught, "causeCode"), errorField(caught, "code")]
    .find((value): value is string => typeof value === "string" && value in causes);
  const words = String(t(code ? causes[code] : "pageExport:failed"));
  const reference = errorField(caught, "diagnosticReference");
  return isDiagnosticReference(reference) ? joinSentences([words, String(t("pageExport:failure.reference", { reference }))]) : words;
}

/** The names a failed archive gives of the databases outside its page, those it can be made with. */
export function outsideDatabaseNames(databases: unknown, t: TFunction): string[] {
  return Array.isArray(databases)
    ? databases.map((database) => String(errorField(database, "title") ?? "").trim() || String(t("common:labels.untitled"))) : [];
}

/** How many of those databases are named; the rest are counted. */
const OUTSIDE_NAMED = 5;

/** What an archive that leads to databases outside its page says: which they are, and what comes along with them. */
export function pageExportOutsideWords(names: readonly string[], t: TFunction): string {
  const shown = names.slice(0, OUTSIDE_NAMED), more = names.length - shown.length;
  return String(t("pageExport:outside", { count: names.length,
    names: listed(more > 0 ? [...shown, String(t("pageExport:outsideMore", { count: more }))] : shown) }));
}
