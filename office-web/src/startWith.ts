// What a file opened from File › New asks to be done as it opens — a
// spreadsheet's New › Table, a table put in its first cell —, read from the
// page's address before the editor writes its own there.
const asked = new URLSearchParams(window.location.search).get("then");

/** What the page was opened to do first, once: "table", or null. */
let left: string | null = asked === "table" ? asked : null;
export function startWith(): string | null {
  const now = left;
  left = null;
  return now;
}
