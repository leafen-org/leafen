import { rowAfterInRun } from "@/lib/dragReorderOwnPlace";
import { mapItems } from "@/lib/rowsReplaced";

/**
 * A grouped view's line of a row: the row under one of its groups. A row
 * whose value holds several members — tags, people, related pages — stands
 * under each member's group, lists, galleries, boards and timelines show it
 * (tableGroupsOf), so a drag names the line it moves: the group's key and the
 * row's id. Where the view is not grouped a line is its row's id alone.
 */
const MARK = "\u001f";

export function groupLine(group: string | undefined, rowId: string) {
  return group === undefined ? rowId : `${group}${MARK}${rowId}`;
}

/** The lines each group of a view shows, or, without groups, its rows as one; with those `chosen` rows whole, not lines, each group's rows. */
export function groupsLines(groups: readonly { key: string; rows: readonly { id: string }[] }[] | null | undefined, rows: readonly { id: string }[],
  chosen?: readonly string[]): string[][] {
  const whole = chosen?.every((id) => lineRowId(id) === id);
  return groups ? groups.map((group) => group.rows.map(({ id }) => whole ? id : groupLine(group.key, id))) : [rows.map(({ id }) => id)];
}

/**
 * A group's own place among a view's lines: a line of the group with no row.
 * Rows let go over the group where it has no row to land beside — empty, or
 * collapsed — land on it (useDragReorder's zones), and go where placeInGroup says.
 */
export function groupPlace(group: string) {
  return groupLine(group, "");
}

/** The place of the group a line stands in. */
export function linePlace(line: string) {
  const group = lineGroup(line);
  return group === undefined ? undefined : groupPlace(group);
}

/**
 * Where rows dropped beside `targetId` go, or on their group's own place (no
 * `targetId`): before the first of the group's top rows (`rows`) not among
 * them, which a collapsed group doesn't draw; null, the group having none,
 * where they keep their places in the view's order and take its value alone.
 */
export function placeInGroup(rows: readonly { id: string }[] | undefined, moving: readonly string[],
  targetId: string, side: "before" | "after"): { id: string; side: "before" | "after" } | null {
  if (targetId) return { id: targetId, side };
  const first = rows?.find(({ id }) => !moving.includes(id));
  return first ? { id: first.id, side: "before" } : null;
}

export function lineRowId(line: string) {
  return line.slice(line.lastIndexOf(MARK) + 1);
}

export function lineGroup(line: string) {
  const at = line.lastIndexOf(MARK);
  return at < 0 ? undefined : line.slice(0, at);
}

/**
 * The rows a view's choice holds, each once: each chosen line's, and each row
 * chosen whole — copies just made, rows brought back, a row a menu chose.
 * A row stands chosen on all its lines, every line of a row one of whose
 * lines is chosen tinted.
 */
export function chosenRowsOf(chosen: Iterable<string>): ReadonlySet<string> {
  return new Set(Array.from(chosen, lineRowId));
}

/**
 * A view's choice read on its lines (`lines`, in order): by the line
 * pressed; a row chosen whole stands for its first line (the copies of 나's
 * two lines came chosen under x, their first group), and so does a chosen
 * line no longer shown, its row's value having moved it. A chosen row the
 * view doesn't show (a filter hides it) stays as it is. The same set while
 * each is a line shown.
 */
export function chosenAsLines(chosen: ReadonlySet<string>, lines: readonly string[]): ReadonlySet<string> {
  if (!chosen.size) return chosen;
  const shown = new Set(lines);
  if ([...chosen].every((id) => shown.has(id))) return chosen;
  const first = new Map<string, string>();
  for (const line of lines) if (!first.has(lineRowId(line))) first.set(lineRowId(line), line);
  return new Set([...chosen].map((id) => shown.has(id) ? id : first.get(lineRowId(id)) ?? id));
}

/**
 * The lines a drag of `source` carries among a view's lines in their order:
 * where it or its row is chosen, each chosen line under its own parent, in
 * that order — a row chosen whole by its line in the source's group where it
 * stands there too, else its first (chosenCarried), a row chosen under
 * another group carried from that group; else it alone.
 */
export function chosenLinesCarried(lines: readonly { line: string; parentId?: string | null }[], chosen: ReadonlySet<string>, source: string): string[] {
  if (!chosen.has(source) && !chosen.has(lineRowId(source))) return [source];
  const group = lineGroup(source), parentId = lines.find(({ line }) => line === source)?.parentId ?? null;
  const kept = new Set<string>(), whole = new Map<string, string>();
  for (const { line, parentId: parent } of lines) {
    const rowId = lineRowId(line);
    if ((parent ?? null) !== parentId) continue;
    if (chosen.has(line)) kept.add(line);
    else if (chosen.has(rowId) && (!whole.has(rowId) || (lineGroup(line) === group && lineGroup(whole.get(rowId)!) !== group))) whole.set(rowId, line);
  }
  for (const line of whole.values()) kept.add(line);
  const carried = lines.flatMap(({ line }) => kept.has(line) ? [line] : []);
  return carried.includes(source) ? carried : [source];
}

/**
 * A drag of lines (`carried`) let go beside `target`'s: the rows it moves,
 * the row it lands beside, the group each stood in or lands in — the line's
 * own, which a row under several takes its value from (groupDropValue: tags
 * x and y dragged from y to z are x and z) — and the lines then chosen,
 * each row's in the group it lands in.
 */
export function linesMoved(carried: readonly string[], target: string) {
  const groups = new Map<string, string | undefined>();
  for (const line of carried) if (!groups.has(lineRowId(line))) groups.set(lineRowId(line), lineGroup(line));
  const to = lineGroup(target), rowIds = [...groups.keys()];
  return { rowIds, targetId: lineRowId(target), to, groupOf: (rowId: string) => groups.get(rowId), landed: rowIds.map((rowId) => groupLine(to, rowId)) };
}

/** A view's line read as a row's: its line's name, parent and depth. */
type LineRead = { line: string; parentId: string | null; depth: number };
/** What a view's lines read as rows, kept for each list of lines (viewLinesDrag). */
export type LinesReadKept<Line> = { read: WeakMap<readonly Line[], readonly (LineRead | undefined)[]>; shown: WeakMap<readonly LineRead[], readonly string[]> };

/**
 * How a view's rows are dragged by their lines — a table's, a list's: `rowOf`
 * reads each of its lines (`lines`, in order) that is a row's, its line's
 * name, parent and depth. A chosen row's line carries a line of each chosen
 * row (chosenLinesCarried), none of whose lines it lands on (`takes`); the
 * row right after one in its run takes them after itself (rowAfterInRun).
 * `shown` are the rows' lines in order.
 */
export function viewLinesDrag<Line extends { kind: string; depth?: number }>(lines: readonly Line[],
  rowOf: (line: Line, index: number) => LineRead | undefined, chosen: ReadonlySet<string>, kept?: LinesReadKept<Line>) {
  // Kept (a rowOf that reads the line alone), a list of lines spliced from one read (rows another session put in) is
  // read again for the lines put in alone (mapItems), and its rows' lines too where every line is a row's; what only
  // a drag reads is worked out at the drag.
  const read = kept ? mapItems(lines, kept.read, (line) => rowOf(line, -1)) : lines.map(rowOf);
  const allRows = read.every(Boolean);
  let rows: readonly LineRead[] | null = null, run: Parameters<typeof rowAfterInRun>[0] | null = null;
  const rowsOf = () => rows ??= allRows ? read as readonly LineRead[] : read.flatMap((row) => row ? [row] : []);
  let asked: { source: string; rows: ReadonlySet<string> } | null = null;
  const carry = (source: string) => chosenLinesCarried(rowsOf(), chosen, source);
  return {
    shown: kept && allRows ? mapItems(read as readonly LineRead[], kept.shown, ({ line }) => line) : rowsOf().map(({ line }) => line),
    /** The line at `index` among the view's lines, where it is a row's. */
    lineAt: (index: number) => read[index]?.line,
    next: (source: string) => rowAfterInRun(run ??= lines.map((line, index) => {
      const row = read[index];
      return row ? { kind: "row", item: { row: { id: row.line }, depth: row.depth } } : line;
    }), source),
    carry,
    /** Whether a dragged line may land beside a line of row `rowId`: not one of the rows it carries. */
    takes(source: string, rowId: string) {
      if (asked?.source !== source) asked = { source, rows: new Set(carry(source).map(lineRowId)) };
      return !asked.rows.has(rowId);
    },
    moved: linesMoved,
    /** A drag of `source` let go on group `group`'s own place (groupPlace): the view's top rows alone, a sub-item staying under its row. */
    into(source: string, group: string) {
      return rowsOf().find(({ line }) => line === source)?.parentId ? null : linesMoved(carry(source), groupPlace(group));
    },
    rowOf: lineRowId,
  };
}

/** A view's lines in order: each group's rows under it where it is `grouped`, else its rows. */
export function viewLinesOf(groups: readonly { key: string; rows: readonly { row: { id: string } }[] }[], grouped: boolean) {
  return groups.flatMap((group) => group.rows.map(({ row }) => groupLine(grouped ? group.key : undefined, row.id)));
}

/**
 * The lines a Shift+press on `line` chooses from the one pressed before
 * (`anchor`), among a view's lines in order: those between them where both
 * stand in one group, else it alone.
 */
export function linesBetween(lines: readonly string[], anchor: string, line: string) {
  const from = lines.indexOf(anchor), to = lines.indexOf(line);
  return from < 0 || to < 0 || lineGroup(anchor) !== lineGroup(line) ? [line] : lines.slice(Math.min(from, to), Math.max(from, to) + 1);
}

/** Rows each as many times as a line of it is chosen (or it is, whole): what the menu for several counts. */
export function rowsPerLine<Row extends { id: string }>(rows: readonly Row[], chosen: ReadonlySet<string>): Row[] {
  const lines = new Map<string, number>();
  for (const id of chosen) lines.set(lineRowId(id), (lines.get(lineRowId(id)) ?? 0) + 1);
  return rows.flatMap((row) => Array.from({ length: lines.get(row.id) ?? 0 }, () => row));
}
