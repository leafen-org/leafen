import type { GraphBlock } from "@/contentGraph";

/**
 * A file's name from the address typed for it: what follows its
 * last "/", decoded ("…/a%20b.pdf?x=1" → "a b.pdf?x=1", "data:text/html,hi"
 * → "html,hi"), or all of it where nothing follows ("https://example.com/",
 * "abc", "javascript:alert(1)", spaces alone).
 */
export function typedFileName(text: string) {
  const last = text.slice(text.lastIndexOf("/") + 1);
  if (!last) return text;
  try {
    return decodeURIComponent(last);
  } catch {
    return last;
  }
}

/**
 * What an empty file block keeps of the text given in its window's link tab:
 * all of it, as typed — no "http://" put before it, not trimmed, words that
 * are no link and spaces alone too, with no notice ("abc",
 * "javascript:alert(1)", "example.com/docs/a.pdf" and "   " each a file row,
 * where the embed window still refuses "abc"). Where it opens is the row's
 * own concern (linkedFileAddress), so text that is no web link opens nothing.
 */
export function typedFileContent(block: GraphBlock, typed: string) {
  const caption = Array.isArray(block.content.caption) && block.content.caption.length > 0 ? { caption: block.content.caption } : {};
  return { source: "external", url: typed, name: Array.from(typedFileName(typed)).slice(0, 255).join(""), ...caption };
}
