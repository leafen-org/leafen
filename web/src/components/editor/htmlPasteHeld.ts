// What a list item and a quote hold as blocks of their own rather than as their words.
export const LIST_ITEM_HOLDS = "ul,ol,details";
export const QUOTE_HOLDS = "blockquote,ul,ol,details,table,pre,figure";

/**
 * The elements a list item or a quote holds as blocks, in their order, those
 * inside boxes of layout too ("<li><div>word</div><div><ul>…"), none inside
 * another of them. Its words leave the same ones out (richFromHtmlNode): a
 * table in a quote, or a list in a box, was in neither, and gone.
 */
export function heldElements(holder: Element, holds: string) {
  return Array.from(holder.querySelectorAll(holds)).filter((element) => {
    const around = element.parentElement!.closest(holds);
    return !around || around === holder || !holder.contains(around);
  });
}
