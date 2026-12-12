/**
 * A one-line field opened over a value — a URL's, an email's, a phone
 * number's or a number's, in a table's cell or in the box a pinned value is
 * written in — shows its end with the caret there, so a letter typed goes in
 * last. Focused without scrolling (preventScroll), as these are so the
 * table or the page stays where it is, a field has its caret at the end of
 * the value a script set but shows its start until a key is typed: its
 * opener calls this once it has the focus.
 */
export function showFieldEnd(field: HTMLInputElement) {
  const end = field.value.length;
  try {
    field.setSelectionRange(end, end);
  } catch {
    // A field that takes no caret position (an email or number type) keeps its own.
  }
  // Its end is at the right, or where a right-to-left field's text reads to, at the left (negative scrollLeft).
  field.scrollLeft = getComputedStyle(field).direction === "rtl" ? -field.scrollWidth : field.scrollWidth;
}
