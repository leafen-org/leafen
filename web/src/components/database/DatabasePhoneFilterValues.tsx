import { useState, type ReactNode } from "react";
import { CheckIcon, ChevronDown, XCircleIcon } from "@/icons/leafen";
import type { DbProperty, FilterOperator, RelativeDateFilterUnit, RelativeDateFilterValue, ViewFilter } from "@/lib/types";
import { isRelativeFilterDay, RELATIVE_FILTER_DAYS, relativeFilterDay } from "@/shared/database/queryRelativeDate.mjs";
import { PhoneSheet, PhoneSheetMenu, PhoneSheetRow, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { dateKey } from "./dateUtils";
import { DateFilterCalendar, relativeFilterSpan } from "./DateFilterEditor";
import { relativeFilterDayText } from "./DateFilterDayChoice";
import { PhoneDateField, phoneDateFieldStyles } from "./PhoneDateField";
import { PhoneDateRangeFilterValue } from "./PhoneDateRangeFilterValue";
import { relationFilterTarget, useFilterPages, useFilterPeople } from "./filterPickLists";
import { useFilterPageMaker } from "./filterPageMaker";
import { PhoneChoiceList } from "./PhoneChoiceList";
import { NO_VALUE_FILTERS, dateFilterLabels, relativeDateUnitLabels } from "./databaseFilterLabels";
import { dateFilterRelativeValue, effectiveFilterOperator, filterOperatorSign } from "./databaseFilterPolicy";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { databaseViewLabels } from "./databaseViewLabels";
import { NumberTextInput } from "./NumberTextInput";
import { useRelativeDateCount } from "./relativeDateCount";
import styles from "./DatabasePhoneFilterValues.module.css";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";

// A filter's value in a phone's sheet: a number's field after its grey
// sign on a band edge to edge, a date's relative parts each in a box of
// its own over its calendar, and people or pages found by a search field
// and chosen as many as wanted.

/** A number's value: the band, its sign grey 8px in, the field after it and its "ⓧ" while it holds one. */
export function PhoneNumberFilterValue({ property, operator, value, onChange }: {
  property: DbProperty;
  operator: FilterOperator;
  value: unknown;
  onChange(value: number | null): void;
}) {
  const labels = databaseViewLabels();
  return (
    <div className={styles.band} data-filter-number-value="">
      <span className={styles.sign} aria-hidden="true">{filterOperatorSign(operator, property)}</span>
      <NumberTextInput className={styles.field} ariaLabel={labels.filterValueFor(property.name)} value={value} placeholder={labels.value} live onChange={onChange} />
      {typeof value === "number" ? <PhoneFilterValueClear onClear={() => onChange(null)} /> : null}
    </div>
  );
}

/**
 * A typed value's "ⓧ" at its field's end, emptying it: a 20px circle in a
 * 24px box running 4px past the field's row, and the focus goes with it, so
 * the keyboard folds away.
 */
export function PhoneFilterValueClear({ onClear }: { onClear(): void }) {
  const labels = databaseViewLabels();
  return (
    <button type="button" className={`${styles.clear} ${styles.typedClear}`} tabIndex={-1} aria-label={labels.sheetClearValue}
      data-filter-value-clear="" onClick={onClear}>
      <XCircleIcon size="regular" aria-hidden="true" />
    </button>
  );
}

function today() {
  return dateKey(new Date());
}

/**
 * A filter value's short choices rising from the bottom, the chosen one
 * ticked at its end; a pick closes it.
 */
export function PhoneFilterChoiceMenu<Key extends string>({ label, value, options, onPick, onClose }: {
  label: string;
  value: Key;
  options: ReadonlyArray<{ value: Key; label: string }>;
  onPick(value: Key): void;
  onClose(): void;
}) {
  return (
    <PhoneSheetMenu label={label} onClose={onClose}>
      {options.map((option) => (
        <PhoneSheetRow key={option.value} label={option.label} small more={false}
          data={{ "data-phone-choice": option.value, "data-chosen": option.value === value ? "true" : undefined }}
          value={option.value === value ? <CheckIcon size="regular" className={styles.choiceCheck} aria-hidden="true" /> : undefined}
          onPress={() => {
            onClose();
            if (option.value !== value) onPick(option.value);
          }} />
      ))}
    </PhoneSheetMenu>
  );
}

/** A choice in an edged box of its own, "⌄" at its end, its choices rising from the bottom (PhoneFilterChoiceMenu). */
function PhoneSelectBox<Key extends string>({ label, value, options, onChange }: {
  label: string;
  value: Key;
  options: ReadonlyArray<{ value: Key; label: string }>;
  onChange(value: Key): void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className={styles.choiceBox} aria-label={label} aria-haspopup="dialog" aria-expanded={open} onClick={() => setOpen(true)}>
        <span className={styles.choiceLabel}>{options.find((option) => option.value === value)?.label}</span>
        <ChevronDown size="tiny" className={styles.chevron} aria-hidden="true" />
      </button>
      {open ? <PhoneFilterChoiceMenu label={label} value={value} options={options} onPick={onChange} onClose={() => setOpen(false)} /> : null}
    </>
  );
}

/** A relative date's count in its field, the filter's as it is typed (useRelativeDateCount), cleared by its "ⓧ". */
function PhoneCountBox({ label, value, onChange }: { label: string; value: number; onChange(value: number): void }) {
  const labels = databaseViewLabels();
  const count = useRelativeDateCount(value, onChange);
  const draft = count.draft;
  return (
    <label className={styles.countBox}>
      <input type="number" className={styles.field} min={1} step={1} inputMode="numeric" aria-label={label} value={draft}
        onChange={(event) => count.type(event.target.value)} onBlur={count.leave}
        onKeyDown={(event) => {
          if (imeComposing(event)) return;
          if (fieldEnter(event)) event.currentTarget.blur();
        }} />
      {draft ? (
        <button type="button" className={styles.clear} aria-label={labels.sheetClearValue} onMouseDown={(event) => event.preventDefault()}
          onClick={(event) => { count.clear(); (event.currentTarget.previousElementSibling as HTMLInputElement | null)?.focus(); }}>
          <XCircleIcon size="regular" aria-hidden="true" />
        </button>
      ) : null}
    </label>
  );
}

/**
 * A date's value: the relative date's "이번"/"지난"/"다음", its count and its
 * unit each in a box, a day or a range in fields, then the month in a card,
 * and under a relative date a note in a card that the filter follows today's
 * date.
 */
export function PhoneDateFilterValue({ filter, property, onChange }: {
  filter: ViewFilter;
  property: DbProperty;
  onChange(patch: Partial<ViewFilter>): void;
}) {
  const labels = databaseViewLabels();
  const dateLabels = dateFilterLabels();
  const operator = effectiveFilterOperator(property, filter.operator);
  if (NO_VALUE_FILTERS.has(operator) && operator !== "relative_to_today") return null;
  if (operator === "relative_to_today") {
    const value = dateFilterRelativeValue(filter);
    const days = relativeFilterSpan(value);
    const write = (next: RelativeDateFilterValue) => onChange({ operator, value: next });
    const units = relativeDateUnitLabels(value);
    return (
      <div className={styles.stack} data-date-filter-value="relative">
        <PhoneSelectBox label={labels.relativeDateDirectionFor(property.name)} value={value.direction}
          options={(["past", "next", "this"] as const).map((direction) => ({ value: direction, label: labels.relativeDateDirections[direction] }))}
          onChange={(direction) => write(direction === "this" ? { direction, unit: value.unit }
            : { direction, count: value.direction === "this" ? 1 : value.count, unit: value.unit })} />
        {value.direction !== "this" ? (
          <PhoneCountBox label={labels.relativeDateCountFor(property.name)} value={value.count} onChange={(count) => write({ ...value, count })} />
        ) : null}
        <PhoneSelectBox label={labels.relativeDateUnitFor(property.name)} value={value.unit}
          options={(["day", "week", "month", "year"] as const).map((unit) => ({ value: unit, label: units[unit] }))}
          onChange={(unit) => write({ ...value, unit: unit as RelativeDateFilterUnit })} />
        <div className={styles.card}><DateFilterCalendar phone start={days?.start} end={days?.end} /></div>
        <p className={styles.note}>{dateLabels.relativeNote}</p>
      </div>
    );
  }
  if (operator === "is_between") return <PhoneDateRangeFilterValue filter={filter} property={property} onChange={onChange} />;
  // A day named from today shows its words dimmed in the field, its day in
  // the calendar and the note under it; the field's "ⓧ" empties it and its
  // "⌄" lists the days to name; an empty field shows no words.
  const named = isRelativeFilterDay(filter.value);
  const day = named ? relativeFilterDay(filter.value, today()) ?? "" : typeof filter.value === "string" ? dateKey(filter.value) : "";
  const write = (value: string | undefined) => onChange({ operator, value });
  return (
    <div className={styles.stack} data-date-filter-value="day">
      <div className={styles.dayField} data-named={named ? "true" : undefined}>
        {named ? <input className={styles.field} value={relativeFilterDayText(filter.value)} disabled aria-label={labels.filterValueFor(property.name)} />
          : <PhoneDateField className={`${styles.dayValue} ${phoneDateFieldStyles.inDay}`} value={day} ariaLabel={labels.filterValueFor(property.name)}
            onChange={(next) => write(next ?? undefined)} />}
        {filter.value ? (
          <button type="button" className={styles.clear} aria-label={labels.sheetClearValue} onClick={() => write(undefined)}>
            <XCircleIcon size="regular" aria-hidden="true" />
          </button>
        ) : null}
        <PhoneDayChoice label={property.name} value={filter.value} onChange={write} />
      </div>
      <div className={styles.card}>
        <DateFilterCalendar phone start={day || undefined} end={day || undefined} onPick={write} />
      </div>
      {named ? <p className={styles.note}>{dateLabels.relativeNote}</p> : null}
    </div>
  );
}

const CUSTOM_DAY = "custom";

/**
 * A day field's "⌄": the days named from today and "사용자 지정 날짜" in a
 * short list rising from the bottom (PhoneFilterChoiceMenu); choosing
 * "사용자 지정 날짜" from a named day empties the value.
 */
function PhoneDayChoice({ label, value, onChange }: { label: string; value: unknown; onChange(value: string | undefined): void }) {
  const labels = dateFilterLabels();
  const [open, setOpen] = useState(false);
  const chosen = isRelativeFilterDay(value) ? value : CUSTOM_DAY;
  const options = [...RELATIVE_FILTER_DAYS.map((word) => ({ value: word as string, label: labels.relativeDays(word) })), { value: CUSTOM_DAY, label: labels.customDay }];
  return (
    <>
      <button type="button" className={styles.dayChoice} aria-label={labels.relativeDayFor(label)} aria-haspopup="dialog" aria-expanded={open}
        onClick={() => setOpen(true)}>
        <ChevronDown size="micro" aria-hidden="true" />
      </button>
      {open ? (
        <PhoneFilterChoiceMenu label={labels.relativeDayFor(label)} value={chosen} options={options} onClose={() => setOpen(false)}
          onPick={(next) => onChange(next === CUSTOM_DAY ? undefined : next)} />
      ) : null}
    </>
  );
}

/** A person filter's people: "나", then everyone else with their picture. */
export function PhonePeopleFilterValue({ property, value, snapshot, onChange, onClear }: {
  property: DbProperty;
  value: unknown;
  snapshot: DatabaseFilterSnapshot;
  onChange(value: unknown): void;
  /** Its field's "ⓧ": empties the value and closes the sheet (PhoneChoiceList). */
  onClear(): void;
}) {
  const labels = databaseViewLabels();
  const { leads, picks, others } = useFilterPeople(snapshot, value, false);
  return <PhoneChoiceList label={labels.filterValueFor(property.name)} placeholder={labels.sheetSearchPeople}
    leads={leads} choices={picks} others={others} value={value} onChange={onChange} onClear={onClear} />;
}

/**
 * A relation filter's pages as the desktop's list gives them (useFilterPages):
 * a sprint relation's places first, then "이 페이지" where the view names one
 * — a template's own page by its name, "이 템플릿" beside it — then the related
 * database's pages in the relation picker's order.
 */
export function PhonePagesFilterValue({ property, value, snapshot, onChange, onClear }: {
  property: DbProperty;
  value: unknown;
  snapshot: DatabaseFilterSnapshot;
  onChange(value: unknown): void;
  /** Its field's "ⓧ": empties the value and closes the sheet (PhoneChoiceList). */
  onClear(): void;
}) {
  const labels = databaseViewLabels();
  const { leads, picks, others, empty } = useFilterPages(property, snapshot, value);
  const maker = useFilterPageMaker(relationFilterTarget(property));
  return <PhoneChoiceList label={labels.filterValueFor(property.name)} placeholder={labels.sheetSearchPages}
    leads={leads} choices={picks} others={others} empty={empty} value={value} pages maker={maker} onChange={onChange} onClear={onClear} />;
}

/**
 * A rule's value on a screen of its own, from an advanced filter's "값
 * 선택", "원하는 만큼 선택" or "페이지 선택": the property's name and "완료" at its
 * head.
 */
export function PhoneFilterValueScreen({ property, onClose, children }: {
  property: DbProperty;
  onClose(): void;
  children: ReactNode;
}) {
  const labels = databaseViewLabels();
  return (
    <PhoneSheet size="screen" title={property.name} onClose={onClose} action={{ label: labels.sheetDone, onPress: onClose }}
      data={{ "data-phone-filter-value": "" }}>
      <div className={sheetStyles.stack}>{children}</div>
    </PhoneSheet>
  );
}
