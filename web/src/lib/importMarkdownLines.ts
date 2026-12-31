/** A line's quote marks, and the marks of the list items it opens after them. */
const QUOTE_MARKS = /^(?:[ \t]*>)*[ \t]*/;
const ITEM_MARKS = /^(?:(?:[-*+]|\d{1,9}[.)])[ \t]+)*/;
const LIST_ITEM = /^[ \t]*(?:[-*+]|\d{1,9}[.)])(?:[ \t]|$)/;

/** The run a line opens code with: three or more backticks, no other after them, or tildes. */
const OPENING_FENCE = /^(`{3,})[^`]*$|^(~{3,})/;

/** The column a line's words start in, a tab going to the next fourth one. */
function startOf(line: string) {
  let column = 0;
  for (const character of line) {
    if (character === " ") column += 1;
    else if (character === "\t") column += 4 - column % 4;
    else break;
  }
  return column;
}

/**
 * A Markdown document's lines, and whether each stands in a code block, its
 * fences too. A block may open in a quote or on a list item's own line
 * ("- ```"), as the server reads one, and is closed by its own kind of run,
 * as long or longer: a fence missed there turned what is code and what isn't
 * around for the rest of the document. Lines four columns in after a blank
 * one are code as well, but under a list item, whose words they may be.
 */
export function markdownLines(markdown: string) {
  let fence = "", blank = true, indented = false, listed = false;
  return markdown.split("\n").map((line) => {
    const words = line.replace(QUOTE_MARKS, "").trimEnd();
    if (fence) {
      if (words.startsWith(fence) && words === fence[0]!.repeat(words.length)) fence = "";
      return { line, code: true };
    }
    if (!line.trim()) {
      blank = true;
      return { line, code: false };
    }
    const start = startOf(line);
    indented = start > 3 && !listed && (blank || indented);
    listed = !indented && (LIST_ITEM.test(line) || listed && (start > 0 || !blank));
    blank = false;
    if (indented) return { line, code: true };
    const opened = OPENING_FENCE.exec(words.replace(ITEM_MARKS, ""));
    fence = opened?.[1] ?? opened?.[2] ?? "";
    return { line, code: fence !== "" };
  });
}
