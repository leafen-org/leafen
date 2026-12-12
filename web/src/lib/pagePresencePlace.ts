/**
 * Where someone stands on a page, by the place their caret or choice is in:
 * a line (a block), or a row of an inline database's table — a row someone
 * chose, or the row of the cell they chose, is where they are as a line is.
 * The faces beside the page's lines and the bar's press that goes to someone
 * both find it here.
 */
export function presencePlaceElement(root: ParentNode, placeId: string) {
  const id = CSS.escape(placeId);
  return root.querySelector<HTMLElement>(`[data-block-id="${id}"]`)
    ?? root.querySelector<HTMLElement>(`[data-block-type="inline_database"] [data-table-row-id="${id}"]`);
}

/** Whether the place is an inline database's row rather than a line. */
export function presencePlaceIsRow(place: Element) {
  return place.hasAttribute("data-table-row-id");
}
