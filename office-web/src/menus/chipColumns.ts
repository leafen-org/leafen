// A document table's column types (Format › Table › Set column type), as
// the original's: the column the caret is in, every cell of it at once. A
// Word table has no types of its own, so a column's empty cells take the
// kind's content control — a date picker, a drop-down list, a person's or a
// file's chip waiting to be filled (placeholderChips.ts) — and a dropdown's
// cells whose words are one of its choices take it with that choice; what
// is written in the others stays (the engine's controls take the place of
// the words they are put over), a red corner on the cell telling that it
// isn't of the column's type (typedColumns.ts); None takes the controls away,
// what was chosen in them kept as text.
import { aside, perFrame, together, type Call } from "../engineCalls";
import { t } from "../i18n";
import { keepColumn } from "./typedColumns";
import type { Doing } from "./types";

export type ColumnKind = "none" | "date" | "dropdown" | "file" | "person";
export type Pos = { story: unknown; path: number[]; off: number };
type Control = { type?: string; tag?: string; showingPlaceholder?: boolean; start?: Pos };

/** The tags a person's and a file's chip waiting to be filled are known by, in the file and in Word. */
export const chipTags = { person: "chip-person", file: "chip-file" } as const;
/** The tags of the controls a column's type put in its cells: what tells the column's type once the file is opened again. */
export const columnTags = { date: "column-date", dropdown: "column-dropdown", person: "column-person", file: "column-file" } as const;

/** What a control is, as Set column type names its kinds. */
export function kindOf(control: Control | null | undefined): ColumnKind {
  if (control?.type === "date") return "date";
  if (control?.type === "dropDown") return "dropdown";
  if (control?.tag === chipTags.person || control?.tag === columnTags.person) return "person";
  if (control?.tag === chipTags.file || control?.tag === columnTags.file) return "file";
  return "none";
}

/** What puts the kind's control where the caret is, in a cell left empty or with its choice chosen. */
function fill(kind: Exclude<ColumnKind, "none">, items: string[]): Call[] {
  const tag = columnTags[kind];
  if (kind === "date") return [["developer.datePicker", { format: t("date.format"), tag }], ["developer.properties", { placeholder: t("insert.placeholderDate") }]];
  if (kind === "dropdown") return [["developer.dropDown", { items, tag }], ["developer.properties", { placeholder: t("chips.choose") }]];
  return [["developer.plainText", { tag }], ["developer.properties", { placeholder: t(kind === "person" ? "insert.placeholderPerson" : "insert.placeholderFile") }]];
}

/** Gives the column the caret is in a type, every cell of it, the caret left where the person has it. */
export async function setColumn(doing: Doing, kind: ColumnKind, items: string[] = []) {
  const engine = doing.chips?.engine;
  if (!engine) return;
  // What the engine answers, or null where it refuses: a cell without a control, a row without the cell.
  const quietly = { execute: (command: string, params?: object) => engine(command, params).catch(() => null) };
  const at = (await quietly.execute("document.selection", {})) as { focus?: Pos } | null;
  const path = at?.focus?.path ?? [];
  if (path.length < 4) return;
  const table = path.slice(0, -3);
  const column = path[path.length - 2];
  const words = async (cells: Pos[]) => ((await together(quietly, cells.map(({ path, story }): Call => ["document.paragraph", { path, story }]))) as ({ paragraph?: { text?: string } } | null)[])
    .map((read) => (read ? read.paragraph?.text ?? "" : null));
  const { blocks = [] } = ((await quietly.execute("document.inspect", {})) ?? {}) as { blocks?: { index: number; type: string; rows?: number }[] };
  // A table of the document's own says how many rows it has; one in a cell is read till a row has no such cell.
  const known = table.length === 1 ? (blocks.find((block) => block.index === table[0] && block.type === "table")?.rows ?? 0) : Infinity;
  const cells: Pos[] = [];
  for (let row = 0; row < known; row += perFrame) {
    const rows = Array.from({ length: Math.min(perFrame, known - row) }, (_, n): Pos => ({ story: at!.focus!.story, path: [...table, row + n, column, 0], off: 0 }));
    const read = await words(rows);
    cells.push(...rows.filter((_, n) => read[n] !== null));
    if (known === Infinity && read.includes(null)) break;
  }
  const controls = (await together(quietly, cells.map((cell): Call => ["developer.control", { at: cell }]))) as (Control | null)[];
  const other = cells.filter((_, n) => !controls[n] || kindOf(controls[n]) !== kind);
  await aside(quietly, cells.filter((cell, n) => controls[n] && other.includes(cell)).map((cell): Call[] => [["developer.removeControl", { at: cell }]]));
  // Those of the kind already, put in one by one, are the column's now.
  const own = kind === "none" ? [] : cells.filter((cell, n) => !other.includes(cell) && controls[n]?.tag !== columnTags[kind]);
  let put = cells.length > other.length;
  if (kind !== "none") {
    await aside(quietly, own.map((cell): Call[] => [["caret.set", { pos: cell }], ["developer.properties", { tag: columnTags[kind] }]]));
    const read = await words(other);
    await aside(quietly, other.flatMap((cell, n): Call[][] => {
      const text = read[n] ?? "";
      const choice = kind === "dropdown" ? items.indexOf(text.trim()) : -1;
      if (text.trim() && choice < 0) return [];
      put = true;
      const there: Call = text ? ["select.range", { anchor: cell, focus: { ...cell, off: new TextEncoder().encode(text).length } }] : ["caret.set", { pos: cell }];
      return [[there, ...fill(kind, items), ...(choice < 0 ? [] : [["developer.chooseItem", { index: choice }] as Call])]];
    }));
  }
  await keepColumn(quietly, table, column, kind, put);
  // The menus are told where the person is.
  await doing.run("document.selection");
}
