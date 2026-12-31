import { touchScreen } from "@/lib/screenKind";

import styles from "./databaseSheet";
import { readOnlyStop } from "./cellReadOnly";

/**
 * A checkbox property's box, in its cell and on its page. Where its value is only shown — a visitor's table or page, a
 * locked row — it is the same box, which nothing presses.
 */
export function PropertyCheckboxCell({ checked, readOnly = false, wide = false, label, onChange }: {
  checked: boolean;
  readOnly?: boolean;
  /** On a page's line its whole value is the box's to press, as every other value's is, and on a touch screen its whole table
   * cell (`label.cellCheck`); under a mouse a table's cell answers its own press. */
  wide?: boolean;
  label: string;
  onChange?(checked: boolean): void;
}) {
  const Pressed = wide || touchScreen() ? "label" : "span";
  return (
    <Pressed className={styles.cellCheck}>
      <input
        type="checkbox"
        aria-label={label}
        checked={checked}
        {...readOnlyStop(readOnly)}
        onChange={(event) => { if (!readOnly) onChange?.(event.target.checked); }}
        // In a table the press also chooses its cell, focus going to the cell so
        // the arrow keys go on from it.
        onClick={(event) => event.currentTarget.closest<HTMLElement>("[data-table-cell]")?.focus({ preventScroll: true })}
      />
    </Pressed>
  );
}
