// A document table's column types (Format › Table › Set column type), as
// the original's: the column the caret is in, every cell of it at once. A
// Word table has no types of its own, so a column's empty cells take the
// kind's content control — a date picker, a drop-down list, a person's or a
// file's chip waiting to be filled (placeholderChips.ts) — and a dropdown's
// cells whose words are one of its choices take it with that choice; what
// is written in the others stays (the engine's controls take the place of
// the words they are put over); None takes the controls away, what was
// chosen in them kept as text.
import { t } from "../i18n";
import type { Doing } from "./types";

export type ColumnKind = "none" | "date" | "dropdown" | "file" | "person";
type Pos = { story: unknown; path: number[]; off: number };
type Control = { type?: string; tag?: string; showingPlaceholder?: boolean; start?: Pos };

/** The tags a person's and a file's chip waiting to be filled are known by, in the file and in Word. */
export const chipTags = { person: "chip-person", file: "chip-file" } as const;

/** What a control is, as Set column type names its kinds. */
export function kindOf(control: Control | null | undefined): ColumnKind {
  if (control?.type === "date") return "date";
  if (control?.type === "dropDown") return "dropdown";
  if (control?.tag === chipTags.person) return "person";
  if (control?.tag === chipTags.file) return "file";
  return "none";
}

type Engine = (command: string, params?: object) => Promise<unknown>;
/** What the engine answers, or null where it refuses: a cell without a control, a row without the cell. */
const quietly = (engine: Engine, command: string, params: object) => engine(command, params).catch(() => null);

/** Puts the kind's control where the caret is, in a cell left empty. */
async function fill(engine: Engine, kind: Exclude<ColumnKind, "none">, items: string[]) {
  if (kind === "date") {
    await engine("developer.datePicker", { format: t("date.format") });
    return engine("developer.properties", { placeholder: t("insert.placeholderDate") });
  }
  if (kind === "dropdown") {
    await engine("developer.dropDown", { items });
    return engine("developer.properties", { placeholder: t("chips.choose") });
  }
  await engine("developer.plainText", { tag: chipTags[kind] });
  return engine("developer.properties", { placeholder: t(kind === "person" ? "insert.placeholderPerson" : "insert.placeholderFile") });
}

/** Gives the column the caret is in a type, cell by cell from its top, the caret put back where it was. */
export async function setColumn(doing: Doing, kind: ColumnKind, items: string[] = []) {
  const engine = doing.chips?.engine;
  if (!engine) return;
  const at = (await quietly(engine, "document.selection", {})) as { focus?: Pos } | null;
  const path = at?.focus?.path ?? [];
  if (path.length < 4) return;
  const table = path.slice(0, -3);
  const column = path[path.length - 2];
  const { blocks = [] } = ((await quietly(engine, "document.inspect", {})) ?? {}) as { blocks?: { index: number; type: string; rows?: number }[] };
  // A table of the document's own says how many rows it has; one in a cell is read till a row has no such cell.
  const rows = table.length === 1 ? (blocks.find((block) => block.index === table[0] && block.type === "table")?.rows ?? 0) : 1000;
  for (let row = 0; row < rows; row++) {
    const cell: Pos = { story: at!.focus!.story, path: [...table, row, column, 0], off: 0 };
    const paragraph = await quietly(engine, "document.paragraph", { path: cell.path });
    if (!paragraph) {
      if (table.length === 1) continue;
      break;
    }
    const control = (await quietly(engine, "developer.control", { at: cell })) as Control | null;
    if (control && kindOf(control) === kind) continue;
    if (control) await quietly(engine, "developer.removeControl", { at: cell });
    if (kind === "none") continue;
    const now = (await quietly(engine, "document.paragraph", { path: cell.path })) as { paragraph?: { text?: string } } | null;
    const words = now?.paragraph?.text ?? "";
    const choice = kind === "dropdown" ? items.indexOf(words.trim()) : -1;
    if (words.trim() && choice < 0) continue;
    if (words) await engine("select.range", { anchor: cell, focus: { ...cell, off: new TextEncoder().encode(words).length } });
    else await engine("caret.set", { pos: cell });
    await fill(engine, kind, items);
    if (choice >= 0) await engine("developer.chooseItem", { index: choice });
  }
  // Back where it was, the menus told where the person is.
  if (at?.focus) await quietly(engine, "caret.set", { pos: at.focus });
  await doing.run("document.selection");
}
