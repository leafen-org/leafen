// The cells of a document's tables that don't hold what their column's type
// asks for, which are marked with a red corner (ColumnMarks.tsx draws it). A
// Word table has no column types: a typed column is known by the content
// controls Set column type put in it, which say so by their tag, and one whose
// every cell had words of its own, where none was put, by what was set here
// while the file is open. Nothing is written in the file for it.
import { perFrame, together, type Call, type Control } from "../engineCalls";
import { entriesOf, partPieces } from "../zip";
import { columnTags, kindOf, type ColumnKind, type Pos } from "./chipColumns";
import { fileIdOf } from "./chipSources";
import { controlsAt, type FoundControl } from "./controls";

type Typed = Exclude<ColumnKind, "none">;
type Table = { index: number; rows: number; cols: number; cells: string[][] };
/** Where the engine says a place in the document is: its page, and the cell around it in points of the page. */
type Place = { page: number; pageWidth: number; cell: { x: number; y: number; w: number; h: number } | null } | null;
export type Mark = { kind: Typed; path: number[]; place: NonNullable<Place> & { cell: NonNullable<NonNullable<Place>["cell"]> } };
/** The marks of a document, and where its caret was as they were read. */
export type Marks = { marks: Mark[]; caret: number[] };

/**
 * Columns given a type here whose cells all had words, so that nothing in the file says it: the table by which it is
 * of the document's, of as many as there were and as wide as it was, or it is another now.
 */
type Given = { nth: number; tables: number; cols: number; column: number; kind: Typed };
let given: Given[] = [];
const ofTable = ({ nth, tables, cols }: Given, at: number, all: Table[]) => nth === at && tables === all.length && cols === all[at].cols;

const tablesOf = (inspected: unknown): Table[] =>
  ((inspected as { blocks?: (Partial<Table> & { index: number; type: string })[] } | null)?.blocks ?? [])
    .flatMap((block) => (block.type === "table" ? [{ index: block.index, rows: block.rows ?? 0, cols: block.cols ?? 0, cells: block.cells ?? [] }] : []));

/**
 * Whether the file open may have a typed column: it had one as it opened (typedIn), or a column was given a type here. A
 * document's tables are its words whole to read, which most files are spared: the engine tells of no control by its tag
 * but by a failure (controls.ts).
 */
let typedHere = false;
const isColumns = (tag?: string) => (Object.values(columnTags) as string[]).includes(tag ?? "");
/** A control met where the caret is: a column's own, in words pasted from another document, says there is one too. */
export const metControl = (found: FoundControl | null): void => void (typedHere ||= isColumns(found?.tag));

/** Whether a file's body has a control a column's type put in, looked for across it a piece at a time. */
export async function typedIn(bytes: Uint8Array | null): Promise<boolean> {
  const entry = bytes && entriesOf(bytes)?.find(({ name }) => name === "word/document.xml");
  if (!bytes || !entry) return false;
  const letters = new TextDecoder();
  const tags = Object.values(columnTags).map((tag) => `"${tag}"`);
  let [before, found] = ["", false];
  await partPieces(bytes, entry, (piece) => {
    const words = before + letters.decode(piece, { stream: true });
    before = words.slice(-32);
    return (found = tags.some((tag) => words.includes(tag)));
  });
  return found;
}

/** Keeps, or forgets, that a column of the document's own table was given a type with nothing put in it. */
export async function keepColumn(control: Control, table: number[], column: number, kind: ColumnKind, put: boolean): Promise<void> {
  if (kind !== "none") typedHere = true;
  const tables = tablesOf(await control.execute("document.inspect").catch(() => null));
  const nth = table.length === 1 ? tables.findIndex(({ index }) => index === table[0]) : -1;
  if (nth < 0) return;
  given = given.filter((one) => !(ofTable(one, nth, tables) && one.column === column));
  if (kind !== "none" && !put) given.push({ nth, tables: tables.length, cols: tables[nth].cols, column, kind });
}

/** The types of the tables' columns as last read, for the menu's check: a cell of words tells none of its own. */
let typed = new Map<string, Typed>();
const named = (table: number, column: number) => `${table}:${column}`;
export const columnKindAt = (path: number[]): ColumnKind => (path.length === 4 ? typed.get(named(path[0], path[2])) ?? "none" : "none");

/** Whether a paragraph is a person's or a file's chip: a link of its kind. */
function linked(read: unknown, kind: Typed): boolean {
  const { runs = [] } = (read as { paragraph?: { runs?: { props?: { link?: string } }[] } } | null)?.paragraph ?? {};
  return runs.some(({ props }) => (kind === "person" ? /^mailto:/iu.test(props?.link ?? "") : kind === "file" && fileIdOf(props?.link ?? "") !== null));
}

/** Reads a document's typed columns and the cells in them of other words; `opened`, whether its file had any as it opened. */
export async function readMarks(control: Control, opened: boolean): Promise<Marks> {
  const quietly: Control = { execute: (command, parameters) => control.execute(command, parameters).catch(() => null) };
  const kinds = Object.keys(columnTags) as Typed[];
  const selection = (await quietly.execute("document.selection")) as { focus?: Pos } | null;
  const caret = selection?.focus?.path ?? [];
  const columns = new Map<string, Typed>();
  if (!opened && !typedHere) return (typed = columns, { marks: [], caret });
  const tables = tablesOf(await quietly.execute("document.inspect"));
  if (!tables.length) return (typed = columns, { marks: [], caret });
  const cells = tables.flatMap(({ index, cells }) => cells.flatMap((row, r) => row.map((words, c) => ({ path: [index, r, c, 0], words }))));
  const at = ({ path }: { path: number[] }): Pos => ({ story: "body", path, off: 0 });
  const controls: (FoundControl | null)[] = await controlsAt(quietly, cells.map(at));
  cells.forEach(({ path }, n) => {
    const kind = kinds.find((one) => controls[n]?.tag === columnTags[one]);
    if (kind) columns.set(named(path[0], path[2]), kind);
  });
  for (const one of given) if (tables[one.nth] && ofTable(one, one.nth, tables)) columns.set(named(tables[one.nth].index, one.column), one.kind);
  typed = columns;
  const other = cells.flatMap((cell, n) => {
    const kind = columns.get(named(cell.path[0], cell.path[2]));
    return kind && cell.words.trim() && kindOf(controls[n]) !== kind ? [{ ...cell, kind }] : [];
  });
  const chips = other.filter(({ kind }) => kind === "person" || kind === "file");
  const read = await together(quietly, chips.map(({ path }): Call => ["document.paragraph", { path }]));
  const right = new Set(chips.filter(({ kind }, n) => linked(read[n], kind)));
  const wrong = other.filter((cell) => !right.has(cell));
  const places: Place[] = [];
  // The engine answers for as many places as it is asked in one command.
  for (let from = 0; from < wrong.length; from += perFrame * 8) {
    const { places: some = [] } = ((await quietly.execute("document.layout", { at: wrong.slice(from, from + perFrame * 8).map(at) })) ?? {}) as { places?: Place[] };
    places.push(...some);
  }
  return { caret, marks: wrong.flatMap(({ kind, path }, n) => {
    const place = places[n];
    return place?.cell ? [{ kind, path, place: { ...place, cell: place.cell } }] : [];
  }) };
}
