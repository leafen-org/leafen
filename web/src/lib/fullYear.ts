/**
 * The year a date's written digits stand for, as every date read from text
 * takes them (a date field, a pasted cell, a CSV's preview): two digits from
 * 61 are the last century's ("12/31/99" is 1999), those to 60 this one's
 * ("12/31/60" is 2060); a year of more digits is as written. The server reads
 * an import and a text column made a date by the same rule
 * (internal/app/two_digit_years.go). `ahead` is how many years ahead of the
 * Gregorian the calendar the digits are written in counts: 543 in Thai, whose
 * "69" is 2569, the year 2026.
 */
export function fullYear(written: string, ahead = 0): number {
  const first = 1961 + ahead;
  return written.length > 2 ? Number(written) : first + (((Number(written) - first) % 100) + 100) % 100;
}
