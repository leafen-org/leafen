import { XCircleIcon } from "@/icons/leafen";
import { dateKey } from "./dateUtils";
import { databaseViewLabels } from "./databaseViewLabels";
import styles from "./PhoneDateField.module.css";

/** Its places: `inDay` in a day's white field, `onRule` on a rule's custom day screen. */
export const phoneDateFieldStyles: Readonly<Record<"inDay" | "onRule", string>> = { inDay: styles.inDay, onRule: styles.onRule };

/**
 * A phone date filter's day field — a range's start or end, a day's own, a rule's custom day —: the system's own
 * date field. It writes its day in the system's short form ("2026. 12. 11." on a Korean phone, whatever the app's
 * language), nothing while empty, and a press opens the system's day picker, not a keyboard; emptied there, it
 * holds no day. Given `onClear`, it holds its "ⓧ" after it while it has a day, emptying it alone — a range's ends
 * and a rule's custom day alike; a day's own field leaves its "ⓧ" to its row, which a day named from today shares.
 */
export function PhoneDateField({ value, ariaLabel, className, onChange, onClear, onFocus }: {
  value: unknown;
  ariaLabel: string;
  className?: string;
  onChange(day: string | null): void;
  onClear?(): void;
  onFocus?(): void;
}) {
  const day = dateKey(value);
  return (
    <>
      <input type="date" className={className ? `${styles.field} ${className}` : styles.field} value={day}
        aria-label={ariaLabel} onFocus={onFocus} onChange={(event) => onChange(event.target.value || null)} />
      {onClear && day ? (
        // In its row's label, a press here empties the field and leaves the system's day picker shut.
        <button type="button" className={styles.clear} aria-label={databaseViewLabels().sheetClearValue} data-filter-value-clear=""
          onClick={(event) => { event.preventDefault(); onClear(); }}>
          <XCircleIcon size="regular" aria-hidden="true" />
        </button>
      ) : null}
    </>
  );
}
