import type { DbProperty, ViewFilter } from "@/lib/types";
import { DateFilterCalendar } from "./DateFilterEditor";
import { PhoneFilterValueScreen } from "./DatabasePhoneFilterValues";
import { PhoneDateField, phoneDateFieldStyles } from "./PhoneDateField";
import { PhoneDateRangeFilterValue } from "./PhoneDateRangeFilterValue";
import { databaseViewLabels } from "./databaseViewLabels";
import styles from "./PhoneRuleDateScreens.module.css";

/**
 * A rule's custom day on a screen of its own, from "날짜 선택 ›": the property's name and "완료" at its head, the
 * system's date field in a white band across the screen with its "ⓧ" once it has a day, emptying it there, and the
 * month under it, a day picked there written into the field.
 */
export function PhoneRuleDayScreen({ property, day, onChange, onClose }: {
  property: DbProperty;
  day: string;
  onChange(day: string | undefined): void;
  onClose(): void;
}) {
  const labels = databaseViewLabels();
  return (
    <PhoneFilterValueScreen property={property} onClose={onClose}>
      <label className={styles.dayBand}>
        <PhoneDateField className={phoneDateFieldStyles.onRule} value={day} ariaLabel={labels.filterValueFor(property.name)}
          onChange={(next) => onChange(next ?? undefined)} onClear={() => onChange(undefined)} />
      </label>
      <div className={styles.dayCalendar}>
        <DateFilterCalendar phone start={day || undefined} end={day || undefined} onPick={onChange} />
      </div>
    </PhoneFilterValueScreen>
  );
}

/** A rule's "범위 내" on a screen of its own, from "범위 선택 ›": its two fields and the month (PhoneDateRangeFilterValue). */
export function PhoneRuleRangeScreen({ filter, property, onChange, onClose }: {
  filter: ViewFilter;
  property: DbProperty;
  onChange(patch: Partial<ViewFilter>): void;
  onClose(): void;
}) {
  return (
    <PhoneFilterValueScreen property={property} onClose={onClose}>
      <PhoneDateRangeFilterValue filter={filter} property={property} onScreen onChange={onChange} />
    </PhoneFilterValueScreen>
  );
}
