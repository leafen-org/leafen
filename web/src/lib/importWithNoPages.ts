import type { TFunction } from "i18next";
import { joinSentences } from "@/lib/sentenceGap";
import { workspaceImportLeftOutWhats, type WorkspaceImportJob } from "@/workspaceImportWire.generated";

/** How many of the files are named, as many as an import on the server names; it counts them all. */
const NAMED = 200;

/**
 * What is said of chosen files that make no page at all: why nothing comes
 * in, and the files, as an import that had others among them says of these.
 * `names` are theirs, a file in a ZIP by its path there; none are the ZIP's
 * that holds nothing, or only what a computer keeps in a folder.
 */
export function importWithNoPages(names: readonly string[], t: TFunction<["importDialog", "common"]>): {
  message: string; left?: WorkspaceImportJob["leftOut"];
} {
  if (!names.length) return { message: t("importDialog:batch.nothingInZip") };
  const what = workspaceImportLeftOutWhats.otherFiles;
  // Only a ZIP's PDF makes no page (collectFileImportSources).
  const pdf = names.some((name) => /\.pdf$/i.test(name));
  return {
    message: joinSentences([t("importDialog:batch.noPages"), pdf && t("importDialog:batch.pdfOnItsOwn")]),
    left: { count: names.length, kinds: [{ what, count: names.length }], places: names.slice(0, NAMED).map((name) => ({ what, name })) },
  };
}
