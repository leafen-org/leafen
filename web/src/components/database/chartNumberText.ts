import { cutNumberText, joinNumberText, SHOWN_DECIMALS } from "@/lib/numberText";
import { compactCurrencyText, formatNumberValue, numberFormatCode, plainDigitsText, type NumberFormat } from "./numberFormat";

/**
 * A value at two decimal places, rounded half away from zero from its own
 * shortest text (cutNumberText): 0.123456 is 0.12, 2.005 is 2.01, 0.0075 is
 * 0.01, 999.999 is 1000, anything nearer zero than 0.005 is 0. One its text
 * writes with an exponent past 1e21 stays as it is.
 */
export function chartRoundedValue(value: number) {
  if (!Number.isFinite(value) || Math.abs(value) >= 1e21) return value;
  if (Math.abs(value) < 0.005) return 0;
  return Number(joinNumberText(cutNumberText(value, 2))) || 0;
}

/**
 * A number as a chart writes it on its bars, points, slices and tips, in a
 * donut's middle and along its value axis. With decimal places chosen in its
 * settings, as a cell writes it with those places. Otherwise the value is kept
 * to two places first (chartRoundedValue) — a chart is read at a glance, and a
 * long fraction would crowd its bars and axis — then written in its format:
 * a plain number without group marks ("1234567.89", "0.12", "0"), with commas
 * ("12,345.68"), as a percent of the kept value ("12%" for 0.123456, "1%" for
 * 0.0075), a currency in the reader's short words ("US$1.2" for 1.23 dollars,
 * "US$1.2천", "₩123만"), bitcoin as its cell writes it.
 */
export function chartNumberText(value: number, format: NumberFormat, decimals?: number) {
  if (decimals !== undefined) return formatNumberValue(value, format, decimals);
  const kept = chartRoundedValue(value);
  return format !== "bitcoin" && numberFormatCode(format) ? compactCurrencyText(kept, format) : formatNumberValue(kept, format);
}

/**
 * A donut slice's share of the whole, as its label and tip write it beside its
 * value: a whole percent as it is ("9%", "50%" — a share the division leaves a
 * hair off whole, 70.00000000000001 for 0.7 of 1, counts as whole), any other
 * to one decimal place, its zero kept ("28.3%", "9.0%" for 9.04, "0.0%" for a
 * sliver, "100.0%" for 99.96), at the decimal mark its value takes ("28,3%").
 */
export function chartShareText(value: number, total: number) {
  if (!(total > 0)) return "0%";
  const share = (value / total) * 100;
  const kept = Number(share.toFixed(SHOWN_DECIMALS));
  return Number.isInteger(kept) ? `${kept}%` : `${plainDigitsText(share.toFixed(1))}%`;
}
