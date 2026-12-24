// A diff (unified, as git writes it) read into its files: each one's name, how
// many lines it gained and lost, and its lines with their numbers before and
// after.

export type DiffLine = { kind: "hunk" | "add" | "del" | "same"; before?: number; after?: number; text: string };
export type DiffFile = { name: string; added: number; removed: number; lines: DiffLine[] };

const HUNK = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@/;
// A side's file as its line names it: without git's a/ or b/, and what follows a tab.
const named = (said: string) => said.replace(/\t.*$/, "").replace(/^[ab]\//, "");

export function diffFiles(text: string): DiffFile[] {
  const files: DiffFile[] = [];
  let file: DiffFile | null = null;
  // Where a hunk's next line is, before and after, and how many of either it still has.
  let before = 0, after = 0, gone = 0, come = 0, inside = false;
  const next = (name: string) => {
    file = { name, added: 0, removed: 0, lines: [] };
    files.push(file);
    inside = false;
  };
  const lines = text.replace(/\n$/, "").split("\n");
  lines.forEach((line, at) => {
    // The header of the next file, though a line taken out may look like one.
    const heads = line.startsWith("--- ") && lines[at + 1]?.startsWith("+++ ");
    // A hunk whose counts are wrong is read on for as long as its lines are a hunk's.
    if (file && inside && /^(?:$|[ +\-\\])/.test(line) && (gone > 0 || come > 0 || !heads)) {
      const kind = line.startsWith("+") ? "add" : line.startsWith("-") ? "del" : line.startsWith("\\") ? null : "same";
      if (!kind) return;
      if (kind === "add") file.added++;
      if (kind === "del") file.removed++;
      file.lines.push({ kind, text: line.slice(1), before: kind === "add" ? undefined : before, after: kind === "del" ? undefined : after });
      if (kind !== "add") (before++, gone--);
      if (kind !== "del") (after++, come--);
      return;
    }
    const git = /^diff --git a\/(.+) b\/(.+)$/.exec(line);
    if (git) return next(git[2]!);
    if (heads) {
      const old = named(line.slice(4)), now = named(lines[at + 1]!.slice(4));
      const name = now === "/dev/null" ? old : now;
      if (!file || file.lines.length > 0) next(name);
      else file.name = name;
      return;
    }
    const hunk = HUNK.exec(line);
    if (!hunk) return;
    if (!file) next("");
    [before, gone, after, come] = [Number(hunk[1]), Number(hunk[2] ?? 1), Number(hunk[3]), Number(hunk[4] ?? 1)];
    inside = true;
    file!.lines.push({ kind: "hunk", text: line });
  });
  return files;
}
