// A list's days in words, wherever one is shown: its cells, its filters, the
// card of a link to it.

/** A day as a column shows it ("2026-12-13", or the first and last of several). */
export function dayWords(language: string, day: string, format?: string): string {
  return day
    .split(":")
    .map((one) => {
      const [year, month, date] = one.split("-").map(Number);
      if (!year || !month || !date) return one;
      const at = new Date(year, month - 1, date);
      const two = (n: number) => String(n).padStart(2, "0");
      switch (format) {
        case "DD/MM/YYYY":
          return `${two(date)}/${two(month)}/${year}`;
        case "MM/DD/YYYY":
          return `${two(month)}/${two(date)}/${year}`;
        case "YYYY/MM/DD":
          return `${year}/${two(month)}/${two(date)}`;
        case "MMMM DD, YYYY":
        case "DD MMMM YYYY":
          return new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(at);
        default:
          return new Intl.DateTimeFormat(language, { month: "short", day: "numeric", ...(year === new Date().getFullYear() ? {} : { year: "numeric" }) }).format(at);
      }
    })
    .join(" – ");
}
