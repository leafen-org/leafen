// The words a number shows in its cell's format — on the light view's sheet (light-sheet.js, light-sheet-formulas.js)
// and in a published workbook's values between commas or tabs (the office's publishedBook.ts) —, where the formatter
// SheetJS has can't say them and leaves the cell without words, drawn and written then as a bare number: a sign no
// format has a meaning for (₩, 원, 年) stands for itself, quoted or not, and so does a full stop between a date's parts
// ("yyyy. m. d", "dd.mm.yyyy"), as spreadsheets read them; SheetJS reads either once it is quoted.

const quoted = /"[^"]*"|\\.|\[[^\]]*\]/gu;

/** A cell's number format as the file says it, "" for a plain one. */
export function formatOf(XLSX, book, cell) {
  const id = book.Styles?.CellXf?.[cell.xf ?? 0]?.numFmtId ?? 0;
  const format = id ? book.SSF?.[id] ?? XLSX.SSF.get_table()[id] ?? "" : "";
  return /^general$/iu.test(format) ? "" : format;
}

/** A format SheetJS reads, of one it may not: its signs and a date's full stops quoted. */
function readable(format) {
  const bare = format.replace(quoted, "");
  // A date or a time: its parts, and no digit's place but the tenths of a second.
  const day = /[ymdhs]/iu.test(bare) && !/[0#?]/u.test(bare.replace(/[s]\.0+/giu, ""));
  return format.replace(/"[^"]*"|\\.|\[[^\]]*\]|[^\x00-\x7f]+|\.(?!0)/gu, (part) => {
    if (/^["\\[]/u.test(part)) return part;
    if (part === ".") return day ? '"."' : part;
    return `"${part}"`;
  });
}

/** A number in a number format, as a spreadsheet shows it; the number as it is where even so it can't be said. */
export function numberWords(XLSX, format, number, date1904) {
  const options = { date1904: Boolean(date1904) };
  try {
    return XLSX.SSF.format(format || "General", number, options);
  } catch {
    try {
      return XLSX.SSF.format(readable(format), number, options);
    } catch {
      return String(number);
    }
  }
}

/**
 * Gives words to each number of `cells` SheetJS left without them, its format being one SheetJS couldn't say it in:
 * the format by `formatOf`, the number a cell's own.
 */
export function sayNumbers(XLSX, cells, formatOf, date1904) {
  for (const cell of cells) {
    if (cell?.t !== "n" || cell.w !== undefined || typeof cell.v !== "number") continue;
    const format = formatOf(cell);
    if (format) cell.w = numberWords(XLSX, format, cell.v, date1904);
  }
}
