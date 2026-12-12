import type { WorkspaceSearchFile } from "@/workspaceSearchWire.generated";

/** The highlights read for a found page: its lines, and the file each came from (none for the page's own lines). */
export type HighlightsRead = { highlights: string[]; files: (WorkspaceSearchFile | null)[] };

/** A run of a found page's highlights under one file, or the page's own (no file). */
export type HighlightGroup = { file?: WorkspaceSearchFile; lines: string[] };

const sameFile = (a: WorkspaceSearchFile, b: WorkspaceSearchFile) => (a.blockId || b.blockId ? a.blockId === b.blockId : a.name === b.name);

/**
 * A found page's highlights, each under the file its line came from, so a line one of a page's files
 * holds never reads as another's (2026-12-09: five files' lines showed under the first file's name):
 * the page's own lines first, then the file the result's line came from (`inFile`, with that line,
 * `preview`, first), then the page's other files in the order their lines come.
 */
export function searchHighlightGroups(lines: string[], files: (WorkspaceSearchFile | null)[], inFile?: WorkspaceSearchFile,
  preview = ""): HighlightGroup[] {
  const page: HighlightGroup = { lines: [] };
  const groups: HighlightGroup[] = inFile ? [{ file: inFile, lines: preview ? [preview] : [] }] : [];
  lines.forEach((line, index) => {
    const file = files[index];
    if (!file) {
      page.lines.push(line);
      return;
    }
    const group = groups.find((each) => each.file && sameFile(each.file, file));
    if (group) group.lines.push(line);
    else groups.push({ file, lines: [line] });
  });
  return [...(page.lines.length ? [page] : []), ...groups];
}
