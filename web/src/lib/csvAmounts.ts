/**
 * A CSV column of amounts in one currency reads as a number column, in the
 * CSV window and a ZIP's import alike: every filled
 * value is the currency's sign as an en-US screen writes it ("$", "£", "€",
 * "¥", "₹", "₩", "A$", "CN¥", "R$" …, or the code where that screen writes
 * one: "CHF", "SGD"), then a space or none, a minus or none, and digits with
 * or without a point — no thousands comma, no minus before the sign, one
 * currency in the column. The server reads them by the same table
 * (workspace_import_csv_amounts.go).
 */
const AMOUNT_SIGNS = new Set([
  "$", "A$", "CA$", "SGD", "€", "£", "¥", "RUB", "₹", "₩", "CN¥", "R$", "TRY", "IDR", "CHF", "HK$", "NZ$", "SEK",
  "NOK", "MX$", "ZAR", "NT$", "DKK", "PLN", "THB", "HUF", "CZK", "₪", "CLP", "₱", "AED", "COP", "SAR", "MYR",
  "RON", "ARS", "UYU", "PEN", "₫", "PKR", "NGN",
]);

const AMOUNT = /^(\D+?)\s*(-?)\s*(\d+(?:\.\d+)?)$/u;

/** An amount so written: its sign and its number; null for any other cell. */
export function readCSVAmount(value: string): { sign: string; number: number } | null {
  const match = AMOUNT.exec(value.trim());
  if (!match || !AMOUNT_SIGNS.has(match[1]!)) return null;
  const number = Number(`${match[2]}${match[3]}`);
  return Number.isFinite(number) ? { sign: match[1]!, number } : null;
}

/** An amount so written without its sign ("SGD-320.00" "-320.00"); null for any other cell. */
export function csvAmountNumberText(value: string): string | null {
  const match = AMOUNT.exec(value);
  return match && AMOUNT_SIGNS.has(match[1]!) ? `${match[2]}${match[3]}` : null;
}

/** Whether filled cells are all amounts in one currency. */
export function csvAmountsColumn(values: readonly string[]) {
  const signs = new Set<string>();
  for (const value of values) {
    const amount = readCSVAmount(value);
    if (!amount) return false;
    signs.add(amount.sign);
  }
  return signs.size === 1;
}
