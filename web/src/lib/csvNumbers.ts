/**
 * How a CSV's numbers read, as the server reads them
 * (workspace_import_csv_numbers.go): each as the same words typed into a cell
 * (writtenNumber.ts), its unit left out ("2시간" 2), in its column's decimal
 * mark. A file from another program is written in that program's marks, not
 * its importer's, so the column says which its decimal mark is
 * (decimalMark.ts): with a "0.125" in it "1.234" is 1.234 whoever brings it,
 * with a "169,64" 1234. Only a column whose cells all read two ways is read
 * as its importer writes numbers; one holding both kinds reads each cell as
 * it shows, the rest as its importer writes.
 */
import { csvAmountNumberText } from "./csvAmounts";
import { commaIsDecimal, POINT_MARKS, sharedDecimalMark, WORD_POINT, type DecimalMark, type NumberMarks } from "./decimalMark";
import { asciiDigitsText } from "./typedDigits";
import { readWrittenNumber, writtenNumberTexts } from "./writtenNumber";

/** How a column's numbers read: its importer's marks, and the decimal mark its own cells agree on. */
export type CSVNumberReading = { marks: NumberMarks; settled: DecimalMark | null };

/** A currency as an export writes one, its sign or code before it ("₩19,500", "-US$12.50", "SGD 1,234.50", "₿-1,234.567"). */
const CURRENCY_NUMBER = /^([+-]?)(?:[A-Z]{0,3}\p{Sc}|[A-Z]{3}[ \u00a0])\s*([+-]?)(\d.*)$/u;

/**
 * A cell's number without its currency ("₩１９，５００" "19,500", "SGD320.00"
 * "320.00", and "SEK", whose E would be an exponent), nor the point that ends
 * a shortened word ("Rs.1,234" 1234, not the 0.1234 a cell takes from it, where
 * whoever types it sees so); empty for one signed twice.
 */
function withoutCurrency(value: string): string {
  const text = asciiDigitsText(value).trim().replace(WORD_POINT, ""), amount = csvAmountNumberText(text);
  if (amount !== null) return amount;
  const currency = CURRENCY_NUMBER.exec(text);
  if (!currency) return text;
  return currency[1] && currency[2] ? "" : `${currency[1]}${currency[2]}${currency[3]}`;
}

/** How a column of these cells reads, brought by one who writes numbers with `marks`. */
export function csvNumberReading(cells: Iterable<string>, marks: NumberMarks): CSVNumberReading {
  const numbers = function* () { for (const cell of cells) yield* writtenNumberTexts(withoutCurrency(cell)); };
  return { marks, settled: sharedDecimalMark(numbers()) };
}

/** A cell's number as its column reads; null for none. */
export function readCSVNumber(value: string, { marks, settled }: CSVNumberReading = { marks: POINT_MARKS, settled: null }): number | null {
  return readWrittenNumber(withoutCurrency(value), (number) => commaIsDecimal(number, marks, settled)) ?? null;
}
