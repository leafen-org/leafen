import type { TFunction } from "i18next";
import { isDiagnosticReference } from "@/lib/diagnosticTrace";
import { NativeArchiveNewerError } from "@/lib/nativeArchiveZip";
import { joinSentences } from "@/lib/sentenceGap";
import { workspaceImportErrorCodes, type WorkspaceImportJob } from "@/workspaceImportWire.generated";

/** What stopped a bundle on its way in: the file not read, and why, or the import that refused it. */
export type ToolBundleRefusal = { stage: "read"; file: File; why?: unknown } | { stage: "import"; job: WorkspaceImportJob };

// A Leafen file the person chose that doesn't come in is told in words for
// them, what went wrong and what to do — not the reader's English, which
// names a ZIP's parts and a descriptor's streams for whoever makes such files
// (2026-12-09: six kinds of bad file each showed it, every one asking for the
// file to be exported again, a ZIP that never was a Leafen file too). A ZIP
// with no Leafen part is another app's, for the content import; one with them
// that doesn't read was damaged or zipped again; one a later Leafen made comes
// in once this one is updated; one read but not brought in stopped on Leafen's
// side, said with its diagnostic ID.
export async function leafenFileRefusal(t: TFunction, refusal: ToolBundleRefusal): Promise<string> {
  if (refusal.stage === "read" ? refusal.why instanceof NativeArchiveNewerError : refusal.job.errorCode === workspaceImportErrorCodes.archiveNewer) {
    return t("importDialog:archive.fileNewer");
  }
  if (refusal.stage === "read") {
    return await zipHoldsLeafenParts(refusal.file) === false
      ? t("importDialog:archive.notLeafenFile", { box: t("importDialog:browse.dropTitle") })
      : t("importDialog:archive.fileDamaged");
  }
  const { job } = refusal;
  if (job.errorCode === workspaceImportErrorCodes.invalid) return t("importDialog:archive.fileDamaged");
  return joinSentences([t("importDialog:archive.fileStopped"),
    isDiagnosticReference(job.diagnosticReference) ? t("importDialog:archive.diagnosticId", { id: job.diagnosticReference }) : ""]);
}

// A bundle an app made that doesn't come in is told the same way, in the
// person's words: it couldn't be read, it doesn't fit what Leafen imports, or
// Leafen stopped on its side, with its diagnostic ID. What exactly was wrong,
// in the format's English, goes to the app that made it (toolBundleFinding),
// and stands folded under these words: the window takes the app's screen away,
// so whoever makes the app saw it nowhere, nor could a person tell their agent.
export async function toolBundleRefusal(t: TFunction, refusal: ToolBundleRefusal): Promise<string> {
  if (refusal.stage === "read") return t("importDialog:tools.bundleUnreadable");
  const { job } = refusal;
  if (job.errorCode === workspaceImportErrorCodes.invalid) return t("importDialog:tools.bundleNotFitting");
  return joinSentences([t("importDialog:tools.bundleStopped"),
    isDiagnosticReference(job.diagnosticReference) ? t("importDialog:archive.diagnosticId", { id: job.diagnosticReference }) : ""]);
}

/**
 * What the app that made a refused bundle is told, as "code: what was wrong"
 * — the import's code and its errorDetail (docs/bundle.md, "Checking a
 * bundle"), or the reader's words for a bundle that didn't read.
 */
export function toolBundleFinding(refusal: ToolBundleRefusal, readFailure: unknown): string {
  if (refusal.stage === "read") {
    return `${workspaceImportErrorCodes.invalid}: ${readFailure instanceof Error ? readFailure.message : "The bundle couldn't be read."}`;
  }
  const { job } = refusal;
  return `${job.errorCode || "failed"}: ${job.errorDetail || "The import stopped."}`;
}

/** Whether a ZIP's directory names a Leafen file's part (leafen/…), read as
 *  any ZIP tool lists it; null for a file whose directory doesn't read. */
async function zipHoldsLeafenParts(file: File): Promise<boolean | null> {
  const tailStart = Math.max(0, file.size - 65_557);
  const tail = new DataView(await file.slice(tailStart).arrayBuffer());
  for (let at = tail.byteLength - 22; at >= 0; at -= 1) {
    if (tail.getUint32(at, true) !== 0x06054b50) continue;
    const count = tail.getUint16(at + 10, true), size = tail.getUint32(at + 12, true), offset = tail.getUint32(at + 16, true);
    if (offset + size > file.size) return null;
    const central = new DataView(await file.slice(offset, offset + size).arrayBuffer());
    const names = new TextDecoder();
    let cursor = 0;
    for (let index = 0; index < count && cursor + 46 <= central.byteLength; index += 1) {
      if (central.getUint32(cursor, true) !== 0x02014b50) return null;
      const nameBytes = central.getUint16(cursor + 28, true);
      const name = names.decode(new Uint8Array(central.buffer, central.byteOffset + cursor + 46, Math.min(nameBytes, central.byteLength - cursor - 46)));
      if (name === "leafen" || name.startsWith("leafen/")) return true;
      cursor += 46 + nameBytes + central.getUint16(cursor + 30, true) + central.getUint16(cursor + 32, true);
    }
    return false;
  }
  return null;
}
