// A workbook's formula as an OpenDocument file writes it (OpenFormula):
// references in brackets with their sheet after a dollar sign, arguments
// parted by semicolons, a list of ranges by "~" and where two meet by "!",
// rows of an array parted by "|". A formula that shares another cell's is
// moved by how far it stands from that cell, as the program moves it. One
// with what has no form there — another workbook, several sheets at once, a
// table's columns, a function OpenFormula has no name for, a lost
// reference — has none: the cell keeps its value alone.
import { functionNamed } from "./odsFunctions";
import { columnOf, lettersOf } from "./xlsxParts";

export type Moved = { rows: number; cols: number };

const lastRow = 1048576;
const lastCol = 16384;

/** A sheet's name as a reference writes it: quoted, quotes doubled, unless it is a plain word. */
export const sheetNamed = (name: string): string => (/^[A-Za-z_][A-Za-z0-9_]*$/u.test(name) ? name : `'${name.replace(/'/gu, "''")}'`);

/** One end of a reference, moved where it is relative; null where it moves off the sheet. */
function moved(dollar: string, part: string, by: number, column: boolean): string | null {
  if (dollar) return `$${part}`;
  if (column) {
    const at = columnOf(part) + by;
    return at < 0 || at >= lastCol ? null : lettersOf(at);
  }
  const at = Number(part) + by;
  return at < 1 || at > lastRow ? null : String(at);
}

const cellPattern = /^(\$?)([A-Za-z]{1,3})(\$?)(\d{1,7})(?::(\$?)([A-Za-z]{1,3})(\$?)(\d{1,7}))?(?![\w.(\\])/u;
const columnsPattern = /^(\$?)([A-Za-z]{1,3}):(\$?)([A-Za-z]{1,3})(?![\w.(\\])/u;
const rowsPattern = /^(\$?)(\d{1,7}):(\$?)(\d{1,7})(?![\w.(\\])/u;
const namePattern = /^[\p{L}_\\][\p{L}\p{N}_.?\\]*/u;

/** A reference read at the start of `rest` and written as OpenFormula: its text and how long it was; null where none starts there or it can't be moved. */
function referenceOf(rest: string, sheet: string | null, by: Moved): { written: string; used: number } | null | "lost" {
  const where = sheet === null ? "." : `$${sheetNamed(sheet)}.`;
  const cell = cellPattern.exec(rest);
  if (cell && columnOf(cell[2]) >= 0 && (!cell[6] || columnOf(cell[6]) >= 0) && Number(cell[4]) <= lastRow && (!cell[8] || Number(cell[8]) <= lastRow)) {
    const one = [moved(cell[1], cell[2].toUpperCase(), by.cols, true), moved(cell[3], cell[4], by.rows, false)];
    const two = cell[6] ? [moved(cell[5], cell[6].toUpperCase(), by.cols, true), moved(cell[7], cell[8], by.rows, false)] : [];
    if ([...one, ...two].some((part) => part === null)) return "lost";
    return { written: `[${where}${one.join("")}${two.length ? `:.${two.join("")}` : ""}]`, used: cell[0].length };
  }
  const columns = columnsPattern.exec(rest);
  if (columns && columnOf(columns[2]) >= 0 && columnOf(columns[4]) >= 0) {
    const [one, two] = [moved(columns[1], columns[2].toUpperCase(), by.cols, true), moved(columns[3], columns[4].toUpperCase(), by.cols, true)];
    return one === null || two === null ? "lost" : { written: `[${where}${one}:.${two}]`, used: columns[0].length };
  }
  const rows = rowsPattern.exec(rest);
  if (rows) {
    const [one, two] = [moved(rows[1], rows[2], by.rows, false), moved(rows[3], rows[4], by.rows, false)];
    return one === null || two === null ? "lost" : { written: `[${where}${one}:.${two}]`, used: rows[0].length };
  }
  return null;
}

/** An array written in a formula, {1,2;3,4}, as OpenFormula writes it, {1;2|3;4}; null where it isn't one closed. */
function arrayOf(rest: string): { written: string; used: number } | null {
  let written = "";
  for (let at = 1; at < rest.length; at += 1) {
    const letter = rest[at];
    if (letter === "}") return { written: `{${written}}`, used: at + 1 };
    if (letter === '"') {
      const words = /^"(?:[^"]|"")*"/u.exec(rest.slice(at));
      if (!words) return null;
      written += words[0];
      at += words[0].length - 1;
    } else written += letter === "," ? ";" : letter === ";" ? "|" : letter;
  }
  return null;
}

/** The formula in OpenFormula, "of:=" before it; null where it has no form there. `names` are the workbook's names that are carried, in capitals. */
export function openFormulaOf(text: string, by: Moved, names: Set<string>): string | null {
  const written: string[] = [];
  const open: ("call" | "group")[] = [];
  // What was written last: something a value comes of, an operator, or an opening.
  let last: "operand" | "operator" = "operator";
  let spaced = false;
  const operand = (part: string) => {
    if (spaced && last === "operand") written.push("!");
    written.push(part);
    last = "operand";
    spaced = false;
  };
  for (let at = 0; at < text.length; ) {
    const rest = text.slice(at);
    const space = /^[ \t\r\n\u00a0]+/u.exec(rest);
    if (space) {
      spaced = true;
      at += space[0].length;
      continue;
    }
    const words = /^"(?:[^"]|"")*"/u.exec(rest);
    const error = /^#(NULL!|DIV\/0!|VALUE!|REF!|NAME\?|NUM!|N\/A|GETTING_DATA|SPILL!|CALC!)/iu.exec(rest);
    if (words) {
      operand(words[0]);
      at += words[0].length;
      continue;
    }
    if (error) {
      if (/^#REF!/iu.test(error[0])) return null;
      operand(error[0].toUpperCase());
      at += error[0].length;
      continue;
    }
    if (rest[0] === "{") {
      const array = arrayOf(rest);
      if (!array) return null;
      operand(array.written);
      at += array.used;
      continue;
    }
    // A sheet before a reference: 'Its name'! or Name!; several sheets (A:B!) or another workbook ([1]) have no form.
    const quoted = /^'((?:[^']|'')+)'!/u.exec(rest);
    const plain = quoted ? null : /^([\p{L}_][\p{L}\p{N}_.]*)!/u.exec(rest);
    if (quoted || plain) {
      const sheet = quoted ? quoted[1].replace(/''/gu, "'") : plain![1];
      if (/[:[\]]/u.test(sheet)) return null;
      const used = (quoted ?? plain)![0].length;
      const reference = referenceOf(rest.slice(used), sheet, by);
      if (!reference || reference === "lost") return null;
      operand(reference.written);
      at += used + reference.used;
      continue;
    }
    const call = /^((?:_xlfn\.|_xlws\.)*)([A-Za-z][A-Za-z0-9_.]*)\(/u.exec(rest);
    if (call) {
      const named = functionNamed(call[2]);
      if (!named) return null;
      operand(`${named}(`);
      last = "operator";
      open.push("call");
      at += call[0].length;
      continue;
    }
    const truth = /^(TRUE|FALSE)(?![\w.(])/iu.exec(rest);
    if (truth) {
      operand(`${truth[1].toUpperCase()}()`);
      at += truth[0].length;
      continue;
    }
    if (/^[$A-Za-z0-9]/u.test(rest)) {
      const reference = referenceOf(rest, null, by);
      if (reference === "lost") return null;
      if (reference) {
        operand(reference.written);
        at += reference.used;
        continue;
      }
    }
    const number = /^(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?/u.exec(rest);
    if (number) {
      operand(number[0]);
      at += number[0].length;
      continue;
    }
    const name = namePattern.exec(rest);
    if (name) {
      // A name of the workbook's, or one a LET gives a value (_xlpm.), which LibreOffice reads as it is.
      if (!(names.has(name[0].toUpperCase()) || /^_xlpm\./iu.test(name[0])) || rest[name[0].length] === "[") return null;
      operand(name[0]);
      at += name[0].length;
      continue;
    }
    const sign = /^(<>|<=|>=|[-+*/^&=<>%:])/u.exec(rest);
    if (rest[0] === "(") {
      operand("(");
      last = "operator";
      open.push("group");
      at += 1;
    } else if (rest[0] === ")") {
      if (!open.pop()) return null;
      written.push(")");
      last = "operand";
      at += 1;
    } else if (rest[0] === ",") {
      const inside = open[open.length - 1];
      if (!inside) return null;
      written.push(inside === "call" ? ";" : "~");
      last = "operator";
      at += 1;
    } else if (sign) {
      written.push(sign[0]);
      last = sign[0] === "%" ? "operand" : "operator";
      at += sign[0].length;
    } else return null;
    spaced = false;
  }
  return open.length ? null : `of:=${written.join("")}`;
}
