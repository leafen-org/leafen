import { useRef, useState } from "react";
import { XCircleIcon } from "@/icons/leafen";
import type { DbProperty, FilterOperator, ViewFilter } from "@/lib/types";
import { usePageNames } from "@/lib/pageNames";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { PhoneSheetGroup, PhoneSheetRow, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { DatabaseFilterValueInput } from "./DatabaseFilterValueInput";
import { filterOperatorChange } from "./DatabaseFilterEditors";
import { NumberTextInput } from "./NumberTextInput";
import { useRelativeDateCount } from "./relativeDateCount";
import { chosenFilterOptionList, PhoneChoiceSheet, PhoneFilterOptionsScreen, PhoneOptionPill, PhonePropertyScreen } from "./DatabasePhonePickers";
import { PhoneFilterChoiceMenu, PhoneFilterValueClear, PhoneFilterValueScreen, PhonePagesFilterValue, PhonePeopleFilterValue } from "./DatabasePhoneFilterValues";
import { PhoneRuleDayScreen, PhoneRuleRangeScreen } from "./PhoneRuleDateScreens";
import { PhoneRulePagesValue } from "./PhoneRulePagesValue";
import { PropertyIcon } from "./PropertyIcon";
import { isRelativeFilterDay, RELATIVE_FILTER_DAYS } from "@/shared/database/queryRelativeDate.mjs";
import { dateFilterShowsPart, isDateFilterProperty } from "./DateFilterEditor";
import { relativeFilterDayText } from "./DateFilterDayChoice";
import { dateRangeFilterText } from "./DateRangeFilterField";
import { activeDateLocale } from "@/lib/i18n";
import { dateKey, parseDate } from "./dateUtils";
import { NO_VALUE_FILTERS, dateFilterLabels, relativeDateUnitLabels, rollupMatchChoices, rollupMatchPatch } from "./databaseFilterLabels";
import {
  dateFilterRelativeValue,
  defaultOperator,
  defaultValue,
  effectiveFilterOperator,
  filterAsksRollupMatch,
  filterOperatorLabel,
  filterOperatorsFor,
  filterPropertyForComparison,
} from "./databaseFilterPolicy";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { filterValueText } from "./databaseFilterValueText";
import { databaseViewLabels } from "./databaseViewLabels";
import { ruleAsShown } from "@/shared/database/queryRuleOfType";
import styles from "./DatabasePhoneAdvancedFilter.module.css";

// A value picked from the property's options, on a screen of its own.
const OPTION_TYPES = new Set(["select", "multi_select", "status"]);
// A value typed in the row, with "편집" to start and a clear button once set.
const TEXT_TYPES = new Set(["title", "rich_text", "url", "email", "phone"]);
const NUMBER_TYPES = new Set(["number", "unique_id"]);
// A value chosen on a screen of its own: a checkbox's state, people, pages.
const PEOPLE_TYPES = new Set(["person", "created_by", "last_edited_by"]);
const SCREEN_TYPES = new Set(["checkbox", "relation", ...PEOPLE_TYPES]);
const DIRECTIONS = ["past", "next", "this"] as const;
const UNITS = ["day", "week", "month", "year"] as const;
// A date's conditions on a day, whose day may be named from today.
const DAY_OPERATORS = new Set<FilterOperator>(["equals", "before", "after", "on_or_before", "on_or_after"]);
const CUSTOM_DAY = "custom";

/** Whether a relation rule holds any page, "this page" or a sprint's place. */
function chosenPages(value: unknown) {
  return Array.isArray(value) ? value.length > 0 : value !== undefined && value !== null && value !== "";
}

type Picking = "property" | "operator" | "options" | "value" | "part" | "match" | "direction" | "unit" | "day" | "date" | "range" | null;

/** A custom day as a rule's row writes it, "2026년 11월 18일". */
function ruleDayText(key: string) {
  return parseDate(key)?.toLocaleDateString(activeDateLocale(), { year: "numeric", month: "long", day: "numeric" }) ?? key;
}

/**
 * A rule's date part, condition and relative date parts in 16px between its 17px property and value.
 */
function ruleText(text: string) {
  return <span className={styles.ruleText}>{text}</span>;
}

/**
 * A rule's value not yet picked ("날짜 선택", "범위 선택", "옵션 선택", "값 선택", "원하는 만큼 선택"), in a
 * fixed grey (rulePlaceholder in DatabasePhoneAdvancedFilter.module.css).
 */
function rulePlaceholder(text: string) {
  return <span className={styles.rulePlaceholder}>{text}</span>;
}

/**
 * One filter rule's rows in a phone sheet: its property ("Aa Name ›", picked
 * on a screen of properties — left out where the rule's property is fixed), a
 * date's part, its condition ("값을 포함하는 데이터 ›", picked in the "비교 연산자" half
 * sheet), a relative date's parts and its value (typed in the row with "편집",
 * or "옵션 선택 ›" on a screen of options) — each with the picker it opens. The
 * part, condition and relative parts are 16px between the property's 17px and
 * a picked value's (ruleText), a typed value 16px too. A rule's day condition
 * picked from "오늘 기준" or "범위 내" starts "오늘", in both.
 */
export function PhoneFilterRuleRows({ filter: written, properties, snapshot, showProperty = true, operatorsFor = filterOperatorsFor, onChange }: {
  filter: ViewFilter;
  properties: DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  showProperty?: boolean;
  /** The conditions offered on its property, all a filter takes unless said otherwise. */
  operatorsFor?(property: DbProperty): FilterOperator[];
  onChange(patch: Partial<ViewFilter>): void;
}) {
  const labels = databaseViewLabels();
  const [picking, setPicking] = useState<Picking>(null);
  const close = () => setPicking(null);
  const selected = properties.find(({ id }) => id === written.propertyId) ?? properties[0];
  if (!selected) return null;
  const filter = ruleAsShown(written, selected);
  const property = filterPropertyForComparison(selected, properties);
  const operator = effectiveFilterOperator(property, filter.operator);
  const dates = isDateFilterProperty(property);
  // A date's part, condition and relative parts each a row of its own ("시작일 ›", "오늘 기준 ›", "이번 ›", "주 ›").
  const relative = dates && operator === "relative_to_today" ? dateFilterRelativeValue(filter) : null;
  // A day's condition names its day from today ("오늘 ›") or, for "사용자 지정 날짜
  // ›", picks it on a screen of its own from "날짜 선택 ›".
  const dayRule = dates && DAY_OPERATORS.has(operator);
  const namedDay = dayRule && isRelativeFilterDay(filter.value);
  const customDay = dayRule && !namedDay && typeof filter.value === "string" ? dateKey(filter.value) : "";
  // "범위 내" picks its days on a screen of its own from "범위 선택 ›", as a custom day's.
  const rangeText = dates && operator === "is_between" ? dateRangeFilterText(filter.value) : null;
  return (
    <>
      {showProperty ? (
        <PhoneSheetRow icon={<PropertyIcon property={selected} size="regular" />} indent label={selected.name}
          onPress={() => setPicking("property")} data={{ "data-filter-rule-property": selected.id }} />
      ) : null}
      {filterAsksRollupMatch(selected) ? (
        <PhoneSheetRow indent label={ruleText(rollupMatchChoices().find(({ key }) => key === (filter.rollupMatch ?? "any"))?.label ?? "")}
          onPress={() => setPicking("match")} data={{ "data-filter-rule-rollup-match": filter.rollupMatch ?? "any" }} />
      ) : dates && dateFilterShowsPart(property, operator) ? (
        <PhoneSheetRow indent label={ruleText(dateFilterLabels().parts[filter.datePart === "end" ? "end" : "start"])}
          onPress={() => setPicking("part")} data={{ "data-filter-rule-part": filter.datePart ?? "start" }} />
      ) : null}
      <PhoneSheetRow indent label={ruleText(filterOperatorLabel(operator, property))} onPress={() => setPicking("operator")}
        data={{ "data-filter-rule-operator": operator }} />
      {relative ? (
        // Its parts in a column of their own, 4px of the sheet's ground between them.
        <div className={styles.relativeParts} data-filter-rule-relative="">
          <PhoneSheetRow indent label={ruleText(labels.relativeDateDirections[relative.direction])} onPress={() => setPicking("direction")}
            data={{ "data-filter-rule-direction": relative.direction }} />
          {relative.direction !== "this" ? (
            <PhoneRelativeCount count={relative.count} label={labels.relativeDateCountFor(property.name)}
              onChange={(count) => onChange({ operator, value: { ...relative, count } })} />
          ) : null}
          <PhoneSheetRow indent label={ruleText(relativeDateUnitLabels(relative)[relative.unit])}
            onPress={() => setPicking("unit")} data={{ "data-filter-rule-unit": relative.unit }} />
        </div>
      ) : dayRule ? (
        <>
          <PhoneSheetRow indent label={relativeFilterDayText(filter.value) || dateFilterLabels().customDay}
            onPress={() => setPicking("day")} data={{ "data-filter-rule-day": namedDay ? String(filter.value) : CUSTOM_DAY }} />
          {namedDay ? null : (
            <PhoneSheetRow indent onPress={() => setPicking("date")} data={{ "data-filter-rule-value": "" }}
              label={customDay ? ruleDayText(customDay) : rulePlaceholder(dateFilterLabels().pickDay)} />
          )}
        </>
      ) : rangeText !== null ? (
        <PhoneSheetRow indent onPress={() => setPicking("range")} data={{ "data-filter-rule-value": "" }}
          label={rangeText || rulePlaceholder(dateFilterLabels().pickRange)} />
      ) : NO_VALUE_FILTERS.has(operator) ? null : (
        <PhoneRuleValue filter={filter} property={property} operator={operator} properties={properties} snapshot={snapshot}
          onChange={(value) => onChange({ operator, value })}
          onOptions={() => setPicking(SCREEN_TYPES.has(property.type) ? "value" : "options")} />
      )}
      {picking === "property" ? (
        <PhonePropertyScreen properties={properties} onClose={close} onPick={(choice) => {
          const next = filterPropertyForComparison(properties.find(({ id }) => id === choice.id) ?? choice as DbProperty, properties);
          onChange({ propertyId: next.id, operator: defaultOperator(next), value: defaultValue(next), rollupMatch: undefined });
          close();
        }} />
      ) : null}
      {picking === "operator" ? (
        <PhoneChoiceSheet title={labels.sheetCondition} onClose={close} data={{ "data-filter-operators": "" }}
          choices={operatorsFor(property).map((key) => ({ key, label: filterOperatorLabel(key, property) }))}
          onPick={(key) => onChange(filterOperatorChange(filter, property, key as FilterOperator, true))} />
      ) : null}
      {picking === "value" ? (
        <PhoneFilterValueScreen property={property} onClose={close}>
          {property.type === "checkbox" ? (
            <PhoneSheetGroup>
              {[false, true].map((state) => (
                <PhoneSheetRow key={String(state)} label={state ? labels.checked : labels.unchecked} more={false}
                  onPress={() => { onChange({ operator, value: state }); close(); }}
                  data={{ "data-filter-value-checkbox": String(state) }} />
              ))}
            </PhoneSheetGroup>
          ) : PEOPLE_TYPES.has(property.type) ? (
            <PhonePeopleFilterValue property={property} value={filter.value} snapshot={snapshot} onChange={(value) => onChange({ operator, value })}
              onClear={() => { onChange({ operator, value: undefined }); close(); }} />
          ) : (
            <PhonePagesFilterValue property={property} value={filter.value} snapshot={snapshot} onChange={(value) => onChange({ operator, value })}
              onClear={() => { onChange({ operator, value: undefined }); close(); }} />
          )}
        </PhoneFilterValueScreen>
      ) : null}
      {picking === "match" ? (
        <PhoneChoiceSheet title="" onClose={close} data={{ "data-filter-rollup-matches": "" }}
          choices={rollupMatchChoices()} onPick={(key) => onChange(rollupMatchPatch(key))} />
      ) : null}
      {picking === "part" ? (
        // Headed "날짜 옵션" whatever the property's name, where a quick filter's part list has no head.
        <PhoneChoiceSheet title={dateFilterLabels().partsTitle} onClose={close} data={{ "data-filter-parts": "" }}
          choices={(["start", "end"] as const).map((key) => ({ key, label: dateFilterLabels().parts[key] }))}
          onPick={(key) => onChange({ datePart: key === "end" ? "end" : undefined })} />
      ) : null}
      {picking === "direction" || picking === "unit" ? (() => {
        // A fixed "이번 주" becomes the relative date it names once its parts change. Its parts are picked from the
        // list a quick filter's relative date boxes rise, under no head, the current one ticked (PhoneFilterChoiceMenu).
        const current = dateFilterRelativeValue(filter);
        const relativeOperator = "relative_to_today" as const;
        return picking === "direction" ? (
          <PhoneFilterChoiceMenu label={labels.relativeDateDirectionFor(property.name)} value={current.direction} onClose={close}
            options={DIRECTIONS.map((key) => ({ value: key, label: labels.relativeDateDirections[key] }))}
            onPick={(direction) => onChange({ operator: relativeOperator, value: direction === "this" ? { direction, unit: current.unit }
              : { direction, count: current.direction === "this" ? 1 : current.count, unit: current.unit } })} />
        ) : (
          <PhoneFilterChoiceMenu label={labels.relativeDateUnitFor(property.name)} value={current.unit} onClose={close}
            options={UNITS.map((key) => ({ value: key, label: relativeDateUnitLabels(current)[key] }))}
            onPick={(unit) => onChange({ operator: relativeOperator, value: { ...current, unit } })} />
        );
      })() : null}
      {picking === "day" ? (
        <PhoneChoiceSheet title={property.name} onClose={close} data={{ "data-filter-days": "" }}
          choices={[...RELATIVE_FILTER_DAYS.map((key) => ({ key: key as string, label: dateFilterLabels().relativeDays(key) })),
            { key: CUSTOM_DAY, label: dateFilterLabels().customDay }]}
          onPick={(key) => {
            if (key === (namedDay ? filter.value : CUSTOM_DAY)) return;
            onChange({ operator, value: key === CUSTOM_DAY ? undefined : key });
          }} />
      ) : null}
      {picking === "date" ? (
        <PhoneRuleDayScreen property={property} day={customDay} onClose={close} onChange={(day) => onChange({ operator, value: day })} />
      ) : null}
      {picking === "range" ? (
        <PhoneRuleRangeScreen filter={{ ...filter, operator }} property={property} onClose={close} onChange={onChange} />
      ) : null}
      {picking === "options" ? (
        <PhoneFilterOptionsScreen property={property} value={filter.value} onClose={close}
          onChange={(value) => onChange({ operator, value })} />
      ) : null}
    </>
  );
}

/**
 * A relative date's count, a number field in a white row 6px round, 16px in, its "ⓧ" at the end: a whole count over 0
 * is the rule's as it is typed. "ⓧ" empties the field and leaves the caret in it with the number keys up — looked at
 * after the press, in Chrome and in the app; a field left empty shows the count the rule still keeps, as the
 * desktop's count field.
 */
function PhoneRelativeCount({ count, label, onChange }: { count: number; label: string; onChange(count: number): void }) {
  const field = useRef<HTMLInputElement>(null);
  const typed = useRelativeDateCount(count, onChange);
  return (
    <div className={styles.relativeCount} data-filter-rule-value="" data-filter-rule-count="">
      <input ref={field} type="number" min={1} step={1} className={styles.typedInput} aria-label={label} value={typed.draft}
        onChange={(event) => typed.type(event.target.value)} onBlur={typed.leave} />
      <PhoneFilterValueClear onClear={() => { typed.clear(); field.current?.focus(); }} />
    </div>
  );
}

/**
 * A rule's value row: a typed value in the row itself, "편집" at its end to
 * start and a clear button once set; a select's "옵션 선택 ›", its chosen
 * options' pills once set; a checkbox's "값 선택 ›", people's "원하는 만큼 선택 ›"
 * and pages' "페이지 선택 ›", each the chosen ones once set;
 * any other value's own control in the row.
 */
function PhoneRuleValue({ filter, property, operator, properties, snapshot, onChange, onOptions }: {
  filter: ViewFilter;
  property: DbProperty;
  operator: FilterOperator;
  properties: DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  onChange(value: unknown): void;
  onOptions(): void;
}) {
  const pageNames = usePageNames();
  // Its people are named as their names come.
  usePeopleDirectoryRevision(PEOPLE_TYPES.has(property.type));
  const labels = databaseViewLabels();
  const rowRef = useRef<HTMLDivElement>(null);
  const [editing, setEditing] = useState(false);
  if (OPTION_TYPES.has(property.type)) {
    const chosen = chosenFilterOptionList(property, filter.value);
    return (
      <PhoneSheetRow indent onPress={onOptions} data={{ "data-filter-rule-value": "" }}
        label={chosen.length ? (
          <span className={styles.pills}>{chosen.map((option) => <PhoneOptionPill key={option.id ?? option.name} option={option} />)}</span>
        ) : rulePlaceholder(labels.sheetPickOptions)} />
    );
  }
  if (property.type === "checkbox" && typeof filter.value === "boolean") {
    // A picked state is its box, as a checkbox cell draws it, ticked or not (a 16px box where the row's words
    // start).
    return (
      <PhoneSheetRow indent onPress={onOptions} data={{ "data-filter-rule-value": "", "data-filter-rule-checkbox": String(filter.value) }}
        label={<span className={styles.checkboxValue} role="img" aria-label={filter.value ? labels.checked : labels.unchecked}
          data-checked={filter.value ? "true" : undefined} />} />
    );
  }
  // Chosen pages are their chips, each a link to its page (PhoneRulePagesValue).
  if (property.type === "relation" && chosenPages(filter.value)) {
    return <PhoneRulePagesValue value={filter.value} property={property} snapshot={snapshot} onOptions={onOptions} />;
  }
  if (SCREEN_TYPES.has(property.type)) {
    const chosen = property.type === "checkbox" ? "" : filterValueText(filter.value, property, (id) => {
      const page = snapshot.pagesById[id];
      return page ? pageNames.title(page) : "";
    });
    const pick = property.type === "checkbox" ? labels.sheetPickValue : property.type === "relation" ? labels.sheetPickPage
      : labels.sheetPickPeople;
    return <PhoneSheetRow indent label={chosen || rulePlaceholder(pick)} onPress={onOptions} data={{ "data-filter-rule-value": "" }} />;
  }
  const typed = TEXT_TYPES.has(property.type) || NUMBER_TYPES.has(property.type);
  const value = operator === "relative_to_today" && isDateFilterProperty(property) ? dateFilterRelativeValue(filter) : filter.value;
  const empty = value === undefined || value === null || value === "";
  return (
    <div ref={rowRef} className={`${sheetStyles.row} ${styles.value}`} data-indent="true" data-filter-rule-value="" data-typed={typed ? "true" : undefined}
      onFocus={(event) => { if (event.target instanceof HTMLInputElement) setEditing(true); }}
      onBlur={(event) => { if (event.target instanceof HTMLInputElement) setEditing(false); }}>
      <span className={sheetStyles.rowIcon} aria-hidden="true" />
      <span className={styles.control}>
        {TEXT_TYPES.has(property.type) ? (
          <input type="text" className={styles.typedInput} aria-label={labels.filterValueFor(property.name)} value={value == null ? "" : String(value)} placeholder={labels.sheetValue}
            onChange={(event) => onChange(event.target.value)} />
        ) : NUMBER_TYPES.has(property.type) ? (
          <NumberTextInput className={styles.typedInput} ariaLabel={labels.filterValueFor(property.name)} value={value} placeholder={labels.sheetValue} live onChange={onChange} />
        ) : (
          <DatabaseFilterValueInput prop={property} operator={operator} value={value} databaseProperties={properties} snapshot={snapshot} onChange={onChange} />
        )}
      </span>
      {typed && !editing ? (
        <button type="button" className={styles.edit} data-filter-value-edit onMouseDown={(event) => event.preventDefault()}
          onClick={() => rowRef.current?.querySelector("input")?.focus()}>
          {labels.sheetEditValue}
        </button>
      ) : null}
      {typed && !editing && !empty ? (
        <button type="button" className={styles.clear} aria-label={labels.sheetClearValue} data-filter-value-clear onMouseDown={(event) => event.preventDefault()}
          onClick={() => onChange(undefined)}>
          <XCircleIcon size="regular" aria-hidden="true" />
        </button>
      ) : null}
    </div>
  );
}
