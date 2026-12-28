import {
  workspaceImportBounds, workspaceImportLeftOutWhats, type WorkspaceImportBatchLeftOut, type WorkspaceImportLeftOutWhat,
} from "@/workspaceImportWire.generated";

/**
 * What of a document couldn't come in as it was, by kind and by name, as its
 * conversion meets it: the server keeps it with the page the document
 * becomes, and the import's end, its row under Completed and its log page
 * say it (import_left_out.go). A kind is one of the server's
 * (workspaceImportLeftOutWhats), whose words are importDialog's leftOutKinds.
 */
export class ImportLeftOuts {
  private kinds = new Map<WorkspaceImportLeftOutWhat, { count: number; names: string[] }>();

  /** Counts one for each name, "" for one with none, or `count` of them when a number is given. */
  add(what: WorkspaceImportLeftOutWhat, names: readonly string[] | number) {
    const count = typeof names === "number" ? names : names.length;
    if (count < 1) return;
    const kind = this.kinds.get(what) ?? { count: 0, names: [] };
    this.kinds.set(what, kind);
    kind.count += count;
    if (typeof names !== "number") kind.names.push(...names.map(inLine).filter(Boolean));
  }

  list(): WorkspaceImportBatchLeftOut[] {
    return Object.values(workspaceImportLeftOutWhats).flatMap((what) => {
      const kind = this.kinds.get(what);
      if (!kind) return [];
      const names = kind.names.slice(0, workspaceImportBounds.batchLeftOutNames);
      return [{ what, count: kind.count, ...(names.length ? { names } : {}) }];
    });
  }
}

/** A name in one line, as long as the server keeps one. */
function inLine(name: string) {
  const letters = [...name.replace(/\s+/g, " ").trim()];
  const most = workspaceImportBounds.batchLeftOutNameRunes;
  return letters.length > most ? `${letters.slice(0, most - 1).join("")}…` : letters.join("");
}
