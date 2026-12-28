import styles from "./editorStyles.generated.module.css";

/**
 * A block's marks ("💬 N", "☺ N") in a column stand in the gap past it,
 * where the "+ ⋮⋮" of the next column's block at that height stand too: the
 * gap holds one of them. The marks are there with nothing pointed at, so
 * they keep the place and every press on it, whichever way the pointer comes
 * and whatever the block across the gap reaches out there (its handles, an
 * inline database's own, its rows'); that block's handles stand between the
 * marks and its words instead, its ⋮⋮ alone, which the room left holds.
 */

/** The marks standing in columns now. */
const inColumns = new Set<HTMLElement>();
/** The rows holding such marks, and how many. */
const holding = new Map<HTMLElement, number>();

/**
 * Raises a column block's marks over the blocks of the columns beside it:
 * its row, and each it is held in, drawn over those holding none
 * (data-holds-marks, EditorBlocks.module.css), as a row's boxes stand by the
 * row's own place among the others.
 */
export function raiseColumnMarks(marks: HTMLElement) {
  const rows: HTMLElement[] = [];
  for (let row = marks.closest<HTMLElement>(`.${styles.blockRow}`); row?.closest("[data-column-id]");
    row = row.parentElement?.closest<HTMLElement>(`.${styles.blockRow}`) ?? null) rows.push(row);
  inColumns.add(marks);
  for (const row of rows) {
    holding.set(row, (holding.get(row) ?? 0) + 1);
    row.setAttribute("data-holds-marks", "");
  }
  return () => {
    inColumns.delete(marks);
    for (const row of rows) {
      const left = (holding.get(row) ?? 1) - 1;
      if (left) holding.set(row, left);
      else {
        holding.delete(row);
        row.removeAttribute("data-holds-marks");
      }
    }
  };
}

/**
 * Whether a column's marks stand where a row's handles would: the handles
 * then keep to the room past the marks (data-handles-aside). Told as the
 * row's handles are drawn, where they stand by their own rule.
 */
export function standHandlesClearOfMarks(row: HTMLElement) {
  row.removeAttribute("data-handles-aside");
  if (!inColumns.size || !row.closest("[data-column-id]")) return;
  const gutter = [...row.children].find((child) => child.classList.contains(styles.gutter));
  if (!gutter) return;
  const handles = [...gutter.children].filter((child) => child.classList.contains(styles.gutterBtn)).map((button) => button.getBoundingClientRect());
  const covered = [...inColumns].some((marks) => !row.contains(marks) && [...marks.children].some((mark) => {
    const box = mark.getBoundingClientRect();
    return handles.some((handle) => box.left < handle.right && handle.left < box.right && box.top < handle.bottom && handle.top < box.bottom);
  }));
  if (covered) row.setAttribute("data-handles-aside", "");
}
