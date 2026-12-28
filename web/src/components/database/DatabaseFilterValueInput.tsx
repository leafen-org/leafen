import { pageIconSource } from "@/lib/pageNames";
import type { DbProperty, FilterOperator } from "@/lib/types";
import { DateDayFilterField, DateRangeFilterField } from "./DateRangeFilterField";
import { DateFilterDayChoice } from "./DateFilterDayChoice";
import { isRelativeFilterDay } from "@/shared/database/queryRelativeDate.mjs";
import { RelativeDateFilterValueInput } from "./RelativeDateFilterValueInput";
import { NumberTextInput } from "./NumberTextInput";
import { MenuSelect } from "./MenuSelect";
import { OptionFilterRuleValue } from "./DatabaseOptionFilterChoices";
import { NUMERIC_ROLLUP_FUNCTIONS } from "./databaseFilterLabels";
import { databaseViewLabels } from "./databaseViewLabels";
import { filterPropertyForComparison } from "./databaseFilterPolicy";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { relationFilterTarget, useFilterPages, useFilterPeople } from "./filterPickLists";
import { useFilterPageMaker } from "./filterPageMaker";
import { FilterPicksRuleValue } from "./FilterPicksRuleValue";
import styles from "./databaseSheet";

export { filterOperatorsFor } from "./databaseFilterPolicy";

export function DatabaseFilterValueInput({
  prop: sourceProperty,
  operator,
  value,
  databaseProperties,
  snapshot,
  onChange,
  placeholder = databaseViewLabels().value,
  inputClassName,
}: {
  prop: DbProperty;
  operator: FilterOperator;
  value: unknown;
  databaseProperties: readonly DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  onChange: (value: unknown) => void;
  /** A typed value's empty words: "값 입력" in a pill's editor, "값" in an advanced filter's row. */
  placeholder?: string;
  /** A typed value's field's look where its holder draws it bare (a phone's sheet row). */
  inputClassName?: string;
}) {
  const prop = filterPropertyForComparison(sourceProperty, databaseProperties);
  if (prop.type === "checkbox") return <CheckboxFilterValue label={prop.name} value={value} onChange={onChange} />;

  if (prop.type === "select" || prop.type === "status" || prop.type === "multi_select") {
    // As many options as wanted, a rule the API made with several too.
    return <OptionFilterRuleValue property={prop} value={value} onChange={onChange} />;
  }

  if (prop.type === "person" || prop.type === "created_by" || prop.type === "last_edited_by") {
    return (
      <PersonFilterValue
        value={value}
        onChange={onChange}
        label={prop.name}
        snapshot={snapshot}
      />
    );
  }

  if (prop.type === "relation") {
    return <RelationFilterValue prop={prop} value={value} onChange={onChange} snapshot={snapshot} />;
  }

  if (prop.type === "rollup") {
    return (
      <RollupFilterValue
        prop={prop}
        placeholder={placeholder}
        inputClassName={inputClassName}
        value={value}
        onChange={onChange}
        databaseProperties={databaseProperties}
        snapshot={snapshot}
      />
    );
  }

  if (prop.type === "date" || prop.type === "created_time" || prop.type === "last_edited_time") {
    if (operator === "relative_to_today") {
      return <RelativeDateFilterValueInput label={prop.name} value={value} onChange={onChange} />;
    }
    // One "범위 선택 ⌄" field opening the days and a calendar.
    if (operator === "is_between") return <DateRangeFilterField label={prop.name} value={value} onChange={onChange} />;
    // A day of its own or one named from today, the day its own field.
    return (
      <span className={styles.dateDayValue} data-date-day-value="">
        <DateFilterDayChoice label={prop.name} value={value} onChange={onChange} />
        {isRelativeFilterDay(value) ? null : <DateDayFilterField label={prop.name} value={value} onChange={onChange} />}
      </span>
    );
  }

  if (prop.type === "number" || prop.type === "unique_id") {
    return (
      <NumberTextInput
        className={inputClassName}
        ariaLabel={databaseViewLabels().filterValueFor(prop.name)}
        value={value}
        placeholder={placeholder}
        live
        onChange={onChange}
      />
    );
  }

  return (
    <input
      className={inputClassName}
      aria-label={databaseViewLabels().filterValueFor(prop.name)}
      type="text"
      value={value == null ? "" : String(value)}
      onChange={(event) => onChange(event.target.value)}
      placeholder={placeholder}
    />
  );
}

const CLEAR_CHECKBOX = "clear";
const CHECKBOX_MENU = { width: 220, maxHeight: 270, gap: 0 };

/**
 * A checkbox rule's value: a button showing the 16px box as a cell does,
 * ticked blue or ringed, or "값 선택" in gray with none; its 220px list right
 * under it, its first row lit, "체크 표시되지 않음" and "체크 표시됨" with the chosen
 * one ticked, and under a line "지우기" while one is chosen.
 */
function CheckboxFilterValue({ label, value, onChange }: { label: string; value: unknown; onChange: (value: unknown) => void }) {
  const labels = databaseViewLabels();
  const state = value === true || value === "true" ? true : value === false || value === "false" ? false : undefined;
  return (
    <MenuSelect
      ariaLabel={labels.filterValueFor(label)}
      value={state === undefined ? "" : String(state)}
      placeholder={labels.sheetPickValue}
      buttonContent={state === undefined ? undefined : (
        <span className={styles.checkboxFilterValue}>
          <span className={styles.checkboxFilterBox} data-checked={state ? "true" : undefined} role="img"
            aria-label={state ? labels.checked : labels.unchecked}>
          </span>
        </span>
      )}
      options={[
        { value: "false", label: labels.unchecked },
        { value: "true", label: labels.checked },
        ...(state === undefined ? [] : [{ value: CLEAR_CHECKBOX, label: labels.clearValue, divided: true }]),
      ]}
      firstLit menuSize={CHECKBOX_MENU} menuClassName={styles.relativeChoiceMenu}
      optionClassName={`${styles.relativeChoiceOption} ${styles.checkboxFilterOption}`}
      onChange={(next) => onChange(next === "true" ? true : next === "false" ? false : undefined)}
    />
  );
}

function PersonFilterValue({ value, onChange, label, snapshot }: {
  value: unknown; onChange: (value: unknown) => void; label: string; snapshot: DatabaseFilterSnapshot;
}) {
  const { leads, picks, others } = useFilterPeople(snapshot, value);
  return <FilterPicksRuleValue label={label} leads={leads} picks={picks} others={others} value={value} onChange={onChange} />;
}

/** A relation rule's pages; words no page has offer to make one in the related database, a rollup's pages not (`makes`). */
function RelationFilterValue({ prop, value, onChange, snapshot, makes = true }: {
  prop: DbProperty; value: unknown; onChange: (value: unknown) => void; snapshot: DatabaseFilterSnapshot; makes?: boolean;
}) {
  const { leads, picks, others, empty } = useFilterPages(prop, snapshot, value);
  const maker = useFilterPageMaker(makes ? relationFilterTarget(prop) : undefined);
  return <FilterPicksRuleValue label={prop.name} leads={leads} picks={picks} others={others} empty={empty} value={value} pages maker={maker} onChange={onChange} />;
}

export { pageIconSource };

function RollupFilterValue({
  prop,
  placeholder,
  inputClassName,
  value,
  onChange,
  databaseProperties,
  snapshot,
}: {
  prop: DbProperty;
  placeholder: string;
  inputClassName?: string;
  value: unknown;
  onChange: (value: unknown) => void;
  databaseProperties: readonly DbProperty[];
  snapshot: DatabaseFilterSnapshot;
}) {
  const relationProp = databaseProperties.find(
    (candidate) => candidate.type === "relation"
      && candidate.id === prop.config?.rollupRelationPropertyId,
  );
  const firstHopDbId = relationProp?.config?.relationDatabaseId ?? relationProp?.databaseId;
  const firstHopProps = firstHopDbId ? snapshot.propertiesByDatabase[firstHopDbId] ?? [] : [];
  const targetProp = firstHopProps.find(
    (candidate) => candidate.id === prop.config?.rollupTargetPropertyId,
  );
  const rollupFunction = prop.config?.rollupFunction ?? "show_original";

  if (NUMERIC_ROLLUP_FUNCTIONS.has(rollupFunction)) {
    return (
      <NumberTextInput
        className={inputClassName}
        ariaLabel={databaseViewLabels().filterValueFor(prop.name)}
        value={value}
        placeholder={placeholder}
        onChange={onChange}
      />
    );
  }
  const relationTargetDbId = !targetProp
    ? firstHopDbId
    : targetProp.type === "relation"
      ? targetProp.config?.relationDatabaseId ?? targetProp.databaseId
      : undefined;
  if (relationTargetDbId) {
    const relationLikeProp: DbProperty = {
      ...prop,
      type: "relation",
      config: { ...(prop.config ?? {}), relationDatabaseId: relationTargetDbId },
    };
    return (
      <RelationFilterValue
        prop={relationLikeProp}
        value={value}
        onChange={onChange}
        snapshot={snapshot}
        makes={false}
      />
    );
  }

  return (
    <input
      className={inputClassName}
      aria-label={databaseViewLabels().filterValueFor(prop.name)}
      type="text"
      value={value == null ? "" : String(value)}
      onChange={(event) => onChange(event.target.value)}
      placeholder={placeholder}
    />
  );
}
