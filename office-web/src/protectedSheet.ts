// What a protected sheet doesn't take. The spreadsheet's engine refuses what would change a locked cell, and the rows,
// columns and filters the protection doesn't allow; but it takes what Excel refuses there too: notes and comments,
// links, pictures and charts, conditional formats, data validation, tables. They are refused here, on the one way the
// page asks its engine anything (engine.ts), with why: whoever protected the sheet counts on it. What the file says the
// protection allows — Excel's Edit objects, Insert hyperlinks and Format cells — is allowed. The engine asks nobody for
// what its own panes do (a reply written in its list of comments).
import type { Control } from "./engineCalls";
import { t, type MessageKey } from "./i18n";
import { Refusal, Said, saidOf } from "./refusals";

/** What a protection may allow, of what is refused here, by Excel's ticks. */
export type Allowed = { objects: boolean; links: boolean; formats: boolean };
type Needs = keyof Allowed | "never";

const needing: Record<Needs, string[]> = {
  objects: [
    "review.newNote", "review.newComment", "review.replyComment", "review.resolveComment", "review.deleteComment", "review.convertToComments", "edit.clearComments",
    "insert.chart", "insert.recommendedCharts", "insert.pivotChart", "insert.picture", "insert.shape", "insert.icons", "insert.textBox", "insert.wordArt", "insert.equation",
    "insert.button", "insert.slider", "insert.spinButton", "insert.slicer", "table.insertSlicer", "slicer.delete",
    "object.delete", "object.move", "object.setAnchorMode", "shape.setText", "wordArt.set", "equation.edit", "control.format", "control.assign",
    "chart.set", "chart.switchRowColumn", "chart.delete", "chart.addElement", "chart.quickLayout", "chart.changeColors", "chart.selectData", "chart.setValuesRange",
    "chart.changeType", "chart.move", "chart.formatSelection", "chart.shapeFill", "chart.shapeOutline",
    "arrange.bringForward", "arrange.sendBackward", "arrange.align", "arrange.group", "arrange.rotate", "draw.stroke", "draw.inkToShape",
  ],
  links: ["insert.link", "edit.clearHyperlinks"],
  formats: ["home.conditionalFormat", "home.clearRules", "home.manageRules", "edit.clearFormats", "edit.pasteSpecial"],
  never: [
    "data.validation", "data.fromTableRange", "data.advancedFilter", "home.unmergeCells", "insert.checkbox", "insert.sparkline", "analysis.addSparklines", "insert.table", "home.formatAsTable", "table.totalRow", "table.bandedRows", "table.bandedColumns",
    "table.headerRow", "table.firstColumn", "table.lastColumn", "table.style", "table.convertToRange", "table.totalFunction", "table.resize",
  ],
};
/** Of Paste special, what brings no words along: the engine has it on a locked cell, and refuses the words itself. */
const looks = new Set(["formats", "validation", "columnWidths"]);
const needs = new Map(Object.entries(needing).flatMap(([what, commands]) => commands.map((command) => [command, what as Needs] as const)));

/** A protected sheet wouldn't take what was asked. */
export class ProtectedSheet extends Said {
  constructor() {
    super(t("menu.protectedSheet"));
  }
}

/** What to say where the engine wouldn't do what was asked: that its sheet is protected, where that is why. */
export const whyNot = (error: unknown): MessageKey =>
  error instanceof ProtectedSheet || /\bprotected sheet\b/iu.test(String((error as Error | null)?.message ?? error)) ? "menu.protectedSheet" : "menu.notHere";
/** What to say where what a window asked for couldn't be done: the screens' own words where they have them, else why the engine wouldn't. */
export const saidWhyNot = (error: unknown): string => (error instanceof Said || error instanceof Refusal ? saidOf(error) : t(whyNot(error)));

/** What the protection of each sheet of the workbook opened allows, by the sheet's name, as its file says (menus/sheetShows.ts). */
const allowances = new Map<string, Allowed>();
export function tellProtections(read: Map<string, Allowed>): void {
  allowances.clear();
  for (const [sheet, allowed] of read) allowances.set(sheet, allowed);
}

export type Guarded = Control & {
  /** Whether the sheet shown takes a command: asked before a window opens for what the command needs. */
  takes: (command: string, parameters?: object) => Promise<boolean>;
};

type Book = { activeSheet?: number; sheets?: { name: string; protected?: boolean }[] };

/** The spreadsheet's engine, refusing what its protected sheets don't take; `ask` is the engine where what it says is read. */
export function guarded(control: Control, ask: Control = control): Guarded {
  // What was asked at one moment goes to the engine together and in its order, however many of it wait for the answer.
  let looking: Promise<Book> | null = null;
  const look = () => (looking ??= (ask.execute("document.inspect", {}) as Promise<Book>).catch((): Book => ({})).then((book) => ((looking = null), book)));
  const refuses = (book: Book, command: string, parameters: object): boolean => {
    const what = needs.get(command);
    const { sheet, what: pasted } = parameters as { sheet?: unknown; what?: string };
    // The rules of a sheet are read by the command that changes them.
    if (!what || (command === "home.manageRules" && !Object.keys(parameters).length) || (command === "edit.pasteSpecial" && !looks.has(pasted ?? ""))) return false;
    const at = book.sheets?.find((one, n) => (sheet === undefined ? n === book.activeSheet : n === sheet || one.name === sheet));
    return Boolean(at?.protected) && !(what !== "never" && allowances.get(at!.name)?.[what]);
  };
  return {
    execute: (command, parameters = {}) => {
      // Protected anew, or no longer, here: what its file allowed says nothing of it.
      if (command === "review.protectSheet" || command === "review.unprotectSheet") {
        void look().then((book) => allowances.delete(book.sheets?.[book.activeSheet ?? 0]?.name ?? ""));
      }
      if (!looking && !needs.has(command)) return control.execute(command, parameters);
      return look().then((book) => {
        if (refuses(book, command, parameters)) throw new ProtectedSheet();
        return control.execute(command, parameters);
      });
    },
    takes: async (command, parameters) => !needs.has(command) || !refuses(await look(), command, { asked: true, ...parameters }),
  };
}
