import { useState } from "react";
import { Copy, Plus, RepeatIcon, SquareOnSquarePlusIcon, Trash } from "@/icons/leafen";
import type { DbProperty, FilterGroup, FilterOperator, ViewFilter } from "@/lib/types";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetHeadButton, PhoneSheetRow, PhoneSheetTone, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { PhoneChoiceSheet } from "./DatabasePhonePickers";
import { dateFilterLabels, NO_VALUE_FILTERS } from "./databaseFilterLabels";
import {
  dateFilterRelativeValue, defaultOperator, defaultValue, effectiveFilterOperator, filterOperatorLabel, filterPropertyForComparison,
} from "./databaseFilterPolicy";
import { isDateFilterProperty } from "./DateFilterEditor";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import { filterValueText } from "./databaseFilterValueText";
import { groupFilterValues, useFilterPageNames } from "./filterPickLists";
import { databaseViewLabels } from "./databaseViewLabels";
import { ruleAsShown } from "@/shared/database/queryRuleOfType";
import { filterGroupAt, filterRuleCount, updateFilterGroupAt } from "./databaseToolbarModel";
import {
  FILTER_GROUP_MAX_DEPTH, filterGroupDepth,
  withFilterAsGroup, withFilterDuplicated, withFilterRemoved, withGroupAsFilter, withGroupDuplicated, withGroupRemoved,
  withGroupWrapped, withNextFilterAdded, withNextGroupAdded, nestedConjunction,
} from "./filterGroupTerms";
import { shownFilterGroupTerms } from "./rowTimestampFilters";
import { PhoneFilterRuleRows } from "./PhoneFilterRuleRows";
import styles from "./DatabasePhoneAdvancedFilter.module.css";
import windowStyles from "./PhoneAdvancedFilterWindow.module.css";
import { quoted } from "@/lib/sentenceGap";

/** What a page a rule names by its ID is called (useFilterPageNames). */
type PageName = (id: string) => string;

type Picking = { kind: "group"; index: number } | { kind: "conjunction" } | null;

function firstRule(property: DbProperty): ViewFilter {
  return { propertyId: property.id, operator: defaultOperator(property), value: defaultValue(property) };
}

// A text's and an option's value is written in quotes in a group's line, even while it has none ('""').
const QUOTED_TYPES = new Set(["title", "rich_text", "url", "email", "phone", "select", "multi_select", "status"]);

/**
 * A rule's value as its group's line writes it:
 * a text's or an option's in quotes, '""' while it has none ('이름 값을 포함하는 데이터 ""', '상태 값과 동일한 데이터
 * "진행"'); a number, a checkbox's state and people bare, nothing while there is none ('수 = 3', '수 =') but a
 * checkbox's, unticked until picked ('확인 값과 동일한 데이터 체크 표시되지 않음'); a relative date in its words, a count of one left out ('오늘 기준 이번 주', '지난
 * 주', '지난 2 주').
 */
function summaryValue(filter: ViewFilter, property: DbProperty, operator: FilterOperator, pageName: PageName): string {
  if (NO_VALUE_FILTERS.has(operator)) return "";
  if (operator === "relative_to_today" && isDateFilterProperty(property)) {
    return dateFilterLabels().pillRelative(dateFilterRelativeValue(filter));
  }
  // A checkbox's state not yet picked is written as not ticked, as its line reads while its row says "값 선택".
  const text = filterValueText(property.type === "checkbox" ? filter.value ?? false : filter.value, property, pageName);
  return QUOTED_TYPES.has(property.type) ? quoted(text) : text;
}

/** A group's rules in a line ('Name 값을 포함하는 데이터 "ab"'), a group in it in parentheses, each joined by its own word. */
function groupSummary(group: FilterGroup, properties: DbProperty[], words: { and: string; or: string }, pageName: PageName): string {
  return shownFilterGroupTerms(group).map((term) => {
    if (term.kind === "group") return `(${groupSummary(term.group, properties, words, pageName)})`;
    const selected = properties.find(({ id }) => id === term.filter.propertyId);
    if (!selected) return "";
    const property = filterPropertyForComparison(selected, properties);
    const operator = effectiveFilterOperator(property, term.filter.operator);
    return [selected.name, filterOperatorLabel(operator, property), summaryValue(ruleAsShown(term.filter, selected), property, operator, pageName)].filter(Boolean).join(" ");
  }).filter(Boolean).join(` ${group.conjunction === "or" ? words.or : words.and} `);
}

/**
 * A view's advanced filter on a phone: each rule under its grey "필터 1" in a
 * white group — its property ("Aa Name ›", picked on a screen of properties),
 * its condition ("값을 포함하는 데이터 ›", picked in a half sheet), its value (typed
 * in the row with "편집", or "옵션 선택 ›" on a screen of options), red "제거", "복제"
 * and "그룹으로 전환"; each group under "필터 그룹 2" as a line of its rules and their
 * count ("›" opens it on a screen of its own with "뒤로가기"), "제거", "복제", "필터로
 * 전환" for a group of one rule and "상위 그룹 생성"; "및" or "또는" once, after the first of
 * them, in a group of its own, chosen in a half sheet; then "+ 필터 규칙 추가" and "필터 그룹 추가",
 * and on the first screen "필터 제거". A group's rules come before its groups, as
 * the desktop's.
 */
export function PhoneAdvancedFilter({ root, path = [], properties, snapshot, onCommit, onRemoveAll }: {
  root: FilterGroup;
  path?: number[];
  properties: DbProperty[];
  snapshot: DatabaseFilterSnapshot;
  onCommit(next: FilterGroup): void;
  /** "필터 제거", on the first screen only. */
  onRemoveAll?(): void;
}) {
  const labels = databaseViewLabels();
  const [picking, setPicking] = useState<Picking>(null);
  const group = filterGroupAt(root, path);
  const pageName = useFilterPageNames((group?.groups ?? []).flatMap((child) => groupFilterValues(child, properties)), snapshot);
  if (!group) return null;
  const edit = (change: (group: FilterGroup) => FilterGroup) => onCommit(updateFilterGroupAt(root, path, change));
  const first = () => properties[0] ? firstRule(properties[0]) : undefined;
  const groups = group.groups ?? [];
  const conjunction = group.conjunction === "or" ? "or" : "and";
  const joinWord = conjunction === "or" ? labels.sheetOr : labels.sheetAnd;
  const updateRule = (index: number, patch: Partial<ViewFilter>) =>
    edit((current) => ({ ...current, filters: current.filters.map((filter, at) => at === index ? { ...filter, ...patch } : filter) }));
  const close = () => setPicking(null);
  // Groups go two levels under the advanced filter, as on the desktop (FILTER_GROUP_MAX_DEPTH).
  const depth = path.length;

  // Each rule or group is named by where it stands ("필터 그룹 1" then "필터 2").
  const rule = (filter: ViewFilter, index: number, place: number) => (
    <PhoneSheetGroup key={`rule-${index}`} label={labels.sheetFilterNumber(place + 1)}>
      <PhoneFilterRuleRows filter={filter} properties={properties} snapshot={snapshot} onChange={(patch) => updateRule(index, patch)} />
      <PhoneSheetRow icon={<Trash size="regular" />} label={labels.sheetRemove} danger more={false} data={{ "data-filter-rule-remove": "" }}
        onPress={() => edit((current) => withFilterRemoved(current, index))} />
      <PhoneSheetRow icon={<Copy size="regular" />} label={labels.duplicate} more={false} data={{ "data-filter-rule-duplicate": "" }}
        onPress={() => edit((current) => withFilterDuplicated(current, index))} />
      {depth < FILTER_GROUP_MAX_DEPTH ? (
        <PhoneSheetRow icon={<RepeatIcon size="regular" />} label={labels.sheetTurnIntoGroup} more={false} data={{ "data-filter-rule-to-group": "" }}
          onPress={() => edit((current) => withFilterAsGroup(current, index, nestedConjunction(current)))} />
      ) : null}
    </PhoneSheetGroup>
  );

  const subgroup = (child: FilterGroup, index: number, place: number) => {
    const single = child.filters.length === 1 && !(child.groups ?? []).length;
    return (
      <PhoneSheetGroup key={`group-${index}`} label={labels.sheetFilterGroupNumber(place + 1)}>
        <PhoneSheetRow label={groupSummary(child, properties, { and: labels.sheetAnd, or: labels.sheetOr }, pageName)}
          value={<span className={styles.count}>{filterRuleCount(child)}</span>} onPress={() => setPicking({ kind: "group", index })}
          data={{ "data-filter-group-open": String(index) }} />
        <PhoneSheetRow icon={<Trash size="regular" />} label={labels.sheetRemove} danger more={false} data={{ "data-filter-group-remove": "" }}
          onPress={() => edit((current) => withGroupRemoved(current, index))} />
        <PhoneSheetRow icon={<Copy size="regular" />} label={labels.duplicate} more={false} data={{ "data-filter-group-duplicate": "" }}
          onPress={() => edit((current) => withGroupDuplicated(current, index))} />
        {single ? (
          <PhoneSheetRow icon={<RepeatIcon size="regular" />} label={labels.sheetTurnIntoFilter} more={false} data={{ "data-filter-group-to-rule": "" }}
            onPress={() => edit((current) => withGroupAsFilter(current, index))} />
        ) : null}
        {depth + 2 + filterGroupDepth(child) <= FILTER_GROUP_MAX_DEPTH ? (
          <PhoneSheetRow icon={<RepeatIcon size="regular" />} label={labels.sheetWrapInGroup} description={labels.sheetWrapInGroupHint} more={false}
            data={{ "data-filter-group-wrap": "" }}
            onPress={() => edit((current) => withGroupWrapped(current, index, nestedConjunction(current)))} />
        ) : null}
      </PhoneSheetGroup>
    );
  };

  const ordered = shownFilterGroupTerms(group);
  const terms = ordered.map((term, place) => term.kind === "filter" ? rule(term.filter, term.index, place) : subgroup(term.group, term.index, place));
  const picked = picking?.kind === "group" ? picking : null;
  // Drawn in a rule's tone, its "›" in the second grey where the filter sheet's are in the third (PhoneSheetTone).
  return (
    <PhoneSheetTone tone="rules">
      {/* In a wider touch screen's middle window its rules are laid out as a menu's blocks (PhoneAdvancedFilterWindow.module.css). */}
      <div className={`${sheetStyles.stack} ${windowStyles.filter}`} data-phone-advanced-filter={path.join(".")}>
        {/* The group's one way of joining is chosen once, on its own row after the first rule or group; those after it go without one. */}
        {terms.flatMap((term, at) => at === 1 ? [
          <PhoneSheetGroup key="join">
            <PhoneSheetRow indent label={joinWord} onPress={() => setPicking({ kind: "conjunction" })} data={{ "data-filter-conjunction": conjunction }} />
          </PhoneSheetGroup>,
          term,
        ] : [term])}
        <PhoneSheetGroup>
          {/* A new rule or group starts from a copy of the group's last rule, a new group joining the other way, as the desktop's. */}
          <PhoneSheetRow icon={<Plus size="regular" />} label={labels.sheetAddFilterRule} more={false} data={{ "data-filter-add-rule": "" }}
            onPress={() => edit((current) => withNextFilterAdded(current, first))} />
          {depth < FILTER_GROUP_MAX_DEPTH ? (
            <PhoneSheetRow icon={<SquareOnSquarePlusIcon size="regular" />} label={labels.addFilterGroup} description={labels.sheetFilterGroupHint} more={false}
              data={{ "data-filter-add-group": "" }}
              onPress={() => edit((current) => withNextGroupAdded(current, first))} />
          ) : null}
        </PhoneSheetGroup>
        {onRemoveAll ? (
          <PhoneSheetGroup className={windowStyles.removeAll}>
            <PhoneSheetRow icon={<Trash size="regular" />} label={labels.removeFilter} more={false} onPress={onRemoveAll} data={{ "data-filter-remove-all": "" }} />
          </PhoneSheetGroup>
        ) : null}
        {picking?.kind === "conjunction" ? (
          <PhoneChoiceSheet title={labels.sheetConjunction} onClose={close} data={{ "data-filter-conjunctions": "" }}
            choices={[{ key: "and", label: labels.sheetAnd, description: labels.sheetAndHint }, { key: "or", label: labels.sheetOr, description: labels.sheetOrHint }]}
            onPick={(key) => edit((current) => ({ ...current, conjunction: key }))} />
        ) : null}
        {picked && groups[picked.index] ? (
          <PhoneSheet size="screen" title={labels.sheetFilterGroupNumber(ordered.findIndex((term) => term.kind === "group" && term.index === picked.index) + 1)} onClose={close}
            start={<PhoneSheetHeadButton label={labels.sheetBack} onPress={close} />} data={{ "data-filter-group-screen": "" }}>
            <PhoneAdvancedFilter root={root} path={[...path, picked.index]} properties={properties} snapshot={snapshot} onCommit={onCommit} />
          </PhoneSheet>
        ) : null}
      </div>
    </PhoneSheetTone>
  );
}
