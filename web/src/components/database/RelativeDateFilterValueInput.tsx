import type { RelativeDateFilterUnit, RelativeDateFilterValue } from "@/lib/types";
import { isRelativeDateFilterValue } from "@/shared/database/queryRelativeDate.mjs";
import { CountChevronDown } from "@/icons/leafen";
import { MenuSelect } from "./MenuSelect";
import { relativeDateUnitLabels } from "./databaseFilterLabels";
import { databaseViewLabels } from "./databaseViewLabels";
import styles from "./databaseSheet";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { useRelativeDateCount } from "./relativeDateCount";

const DEFAULT_RELATIVE_DATE_FILTER_VALUE: RelativeDateFilterValue = {
  direction: "past",
  count: 1,
  unit: "week",
};

// Its choices' lists: 180px, right under the button, none lit as a press opens them and the first as a key does.
const RELATIVE_MENU = { width: 180, maxHeight: 270, gap: 0 };
// Its choices' ⌄, wherever it is set: the thin one 16 tall and as wide as its 9.88 of ink.
const RELATIVE_CARET = <CountChevronDown size="small" trim aria-hidden="true" />;

/**
 * A relative date's three controls: 지난·다음·이번, a count after 지난 and 다음, and a
 * unit ("월" after 이번 and a count of 1, "개월" after a larger count,
 * relativeDateUnitLabels).
 */
export function RelativeDateFilterValueInput({
  label,
  value,
  onChange,
}: {
  label: string;
  value: unknown;
  onChange: (value: RelativeDateFilterValue) => void;
}) {
  const labels = databaseViewLabels();
  const normalized = isRelativeDateFilterValue(value)
    ? value as RelativeDateFilterValue
    : DEFAULT_RELATIVE_DATE_FILTER_VALUE;
  const directionOptions = (["past", "next", "this"] as const).map((direction) => ({
    value: direction,
    label: labels.relativeDateDirections[direction],
  }));
  const unitLabels = relativeDateUnitLabels(normalized);
  const unitOptions = (["day", "week", "month", "year"] as const).map((unit) => ({
    value: unit,
    label: unitLabels[unit],
  }));

  return (
    <div className={styles.relativeDateValue} data-direction={normalized.direction}>
      <MenuSelect firstLit="keys" menuSize={RELATIVE_MENU} menuClassName={styles.relativeChoiceMenu} optionClassName={styles.relativeChoiceOption}
        caret={RELATIVE_CARET} ariaLabel={labels.relativeDateDirectionFor(label)}
        value={normalized.direction}
        options={directionOptions}
        onChange={(direction) => {
          if (direction === "this") {
            onChange({ direction, unit: normalized.unit });
            return;
          }
          onChange({
            direction: direction as "past" | "next",
            count: normalized.direction === "this" ? 1 : normalized.count,
            unit: normalized.unit,
          });
        }}
      />
      {normalized.direction !== "this" ? (
        <RelativeDateCountInput
          ariaLabel={labels.relativeDateCountFor(label)}
          value={normalized.count}
          onChange={(count) => onChange({ ...normalized, count })}
        />
      ) : null}
      <MenuSelect firstLit="keys" menuSize={RELATIVE_MENU} menuClassName={styles.relativeChoiceMenu} optionClassName={styles.relativeChoiceOption}
        caret={RELATIVE_CARET} ariaLabel={labels.relativeDateUnitFor(label)}
        value={normalized.unit}
        options={unitOptions}
        onChange={(unit) => onChange({ ...normalized, unit: unit as RelativeDateFilterUnit })}
      />
    </div>
  );
}

function RelativeDateCountInput({
  ariaLabel,
  value,
  onChange,
}: {
  ariaLabel: string;
  value: number;
  onChange: (value: number) => void;
}) {
  const count = useRelativeDateCount(value, onChange);
  // Its Escape is the window's, the count kept as typed: a quick filter's closes, giving the focus back to what opened it;
  // an advanced filter's leaves the caret in the count (useFilterWindowKeys).
  return (
    <input
      className={styles.relativeDateCount}
      data-relative-date-count=""
      type="number"
      min={1}
      step={1}
      inputMode="numeric"
      aria-label={ariaLabel}
      value={count.draft}
      onChange={(event) => count.type(event.target.value)}
      onBlur={count.leave}
      onKeyDown={(event) => {
        if (imeComposing(event)) return;
        if (fieldEnter(event)) event.currentTarget.blur();
      }}
    />
  );
}
