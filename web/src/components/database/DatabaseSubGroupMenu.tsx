import { statusGroupTitle } from "./StatusGroupLabel";
import { SwitchInput } from "@/components/Switch";
import { Fragment, useState } from "react";
import type { GraphProperty, GraphRow, GraphView } from "@/contentGraph";
import { i18next } from "@/i18n";
import { ChevronRight, Trash } from "@/icons/leafen";
import type { DbProperty, Page } from "@/lib/types";
import { useDragReorder } from "@/lib/useDragReorder";
import { DragHandleIcon, EyeIcon, EyeSlashIcon } from "../icons";
import { DatabasePropertyPicker } from "./DatabasePropertyPicker";
import { usePhoneSheetHead } from "../shell/PhoneSheet";
import { MenuSelect } from "./MenuSelect";
import { PhoneMenuChoice } from "./DatabasePhonePickers";
import { isBoardSubGroupProperty, type BoardMainGroupProperty } from "./boardGrouping";
import { offeredGroupProperty } from "./arrangeChoices";
import {
  boardSubgroupConfig, boardSubgroupMode, boardSubgroupOrderType, boardSubgroupSettings, boardSubgroupSort, boardSubgroupsByValueAlone,
  boardSubgroupsDated, boardSubgroupsUnsorted, formulaGives, orderBoardSubgroups, projectBoardSubgroupLanes, viewConfigWithSubgroup,
} from "./boardSubgroupModel";
import { nativeBoardGroupingBounds } from "./boardViewModel";
import { boardValueGroups, isBoardValueGroupProperty } from "./boardValueGrouping";
import { chipStyle } from "./colors";
import { GroupPageGlyph } from "./GroupPageGlyph";
import { databaseViewLabels } from "./databaseViewLabels";
import {
  groupOrderByHand, tableConfigAfterAllGroupsShown, tableConfigAfterGroupEye, tableConfigAfterGroupMoved, tableConfigAfterHideEmptyGroups, tableHidesEmptyGroups,
} from "./tableGroupSettingsModel";
import { boardOptionGroupOrder } from "./optionGroupOrder";
import { useGroupListRows } from "./groupListRows";
import type { DatabaseFilterSnapshot } from "./databaseFilterSnapshot";
import {
  isTextGroupProperty, TABLE_DATE_GROUPINGS, tableDateGrouping, tableGroupSort, tableNumberGrouping, tableTextGrouping,
} from "./tableGrouping";
import { tableGroupPages } from "./tableGroupValues";
import { usePeopleNamesRead } from "./viewPeopleNames";
import { GroupNumberRangeScreen } from "./GroupNumberRangeFields";
import { activeDateLocale } from "@/lib/i18n";
import styles from "./databaseSheet";
import listStyles from "./DatabasePropertyVisibilityList.module.css";
import { useSettingsScreenHead } from "./settingsScreenHead";
import { PanelGuideLink } from "@/components/GuideHelp";

const SUB_GROUP_DRAG = "application/x-leafen-view-sub-group";

/**
 * A board's sub-group: without one, "하위 그룹화 기준" lists "없음" and the
 * properties it can split by; with one, that property, "정렬" (by hand, A to
 * Z or Z to A), "빈 그룹 숨기기" and its groups, each moved by its handle and
 * shown or hidden by its eye with "모두 숨기기", then "그룹화 제거". By a date — a
 * formula's or rollup's dates too — "날짜별" (relative to today, by day, week,
 * month or year), the day weeks start on, and "정렬" oldest or newest first,
 * its groups without handles, as the grouping's. Each type as the
 * grouping's too: a text's — a formula's text too — "텍스트별" and "정렬" by
 * hand, A to Z at first or Z to A; a relation's and a rollup's that "정렬"
 * alone; a number's — a formula's numbers too — "숫자별" and "정렬" up or down,
 * without handles; a person's, who made or last edited a card and a box's
 * no "정렬" (boardSubgroupSort). In a phone's settings sheet (`sheet`) its
 * properties are the sheet's white rows under "하위 그룹화 기준" and a row's
 * choices rise from the bottom, as the grouping's.
 */
export function DatabaseSubGroupMenu({ activeView, properties, rows: viewRows = [], query, subitems, pagesById, propsByDatabaseId, currentUserId, sheet, onUpdateView }: {
  activeView: GraphView;
  properties: readonly GraphProperty[];
  /** The view's rows, whose values make its sub-groups. */
  rows?: readonly GraphRow[];
  /** What the view's filters read: given, its sub-groups are those of the rows its filters and search leave, as its groups' (useGroupListRows). */
  query?: DatabaseFilterSnapshot;
  /** Whether the database's sub-items are on: its sub-groups are then those of the cards its sub-item option shows. */
  subitems?: boolean;
  /** Pages the view holds besides, which name a relation's groups. */
  pagesById?: Readonly<Record<string, Page>>;
  /** The properties of the databases a rollup reads, without which its related values read none. */
  propsByDatabaseId?: Readonly<Record<string, readonly DbProperty[]>>;
  currentUserId?: string;
  /** In a phone's settings sheet: its properties the sheet's white rows under "하위 그룹화 기준", as the grouping's. */
  sheet?: boolean;
  onUpdateView: (view: GraphView) => void;
}) {
  const labels = databaseViewLabels();
  // What a grouping list offers, and the sub-grouping it has (arrangeChoices.ts).
  const choices = properties.filter((property) => isBoardSubGroupProperty(property) && offeredGroupProperty(property, activeView.config.subGroupBy));
  const subGroup = choices.find((property) => property.id === activeView.config.subGroupBy);
  const [picking, setPicking] = useState(!subGroup);
  // Sub-grouping just removed, the screen stays its own, "하위 그룹화 기준 ›" empty.
  const [removed, setRemoved] = useState(false);
  // "숫자별 › 범위" chosen, numbers' ranges set on their own "← 숫자별" screen, as the grouping's (GroupNumberRangeScreen).
  const [ranging, setRanging] = useState(false);
  // On a phone a row's choices rise from the bottom.
  const [phoneChoice, setPhoneChoice] = useState<string | null>(null);
  // Listing the properties, the screen is "하위 그룹화 기준", its "←" back to the sub-grouping while there is one,
  // and "없음" ticked while none is chosen, as the grouping's.
  const listing = picking || (!subGroup && !removed);
  const pickingHead = listing ? { title: labels.subGroupBy, onBack: subGroup || removed ? () => setPicking(false) : undefined } : null;
  useSettingsScreenHead(pickingHead);
  usePhoneSheetHead(sheet ? pickingHead : null);
  const sub = boardSubgroupConfig(activeView.config);
  // Its sub-groups are the rows' its filters and search leave, as the board shows them (useGroupListRows).
  const listedRows = useGroupListRows(activeView, properties, viewRows, query, subitems);
  usePeopleNamesRead(subGroup);
  const lanesOf = (rows: readonly GraphRow[]) => subGroup ? projectBoardSubgroupLanes({
    property: subGroup as unknown as BoardMainGroupProperty, rows, bounds: nativeBoardGroupingBounds, currentUserId,
    emptyLabel: i18next.t("boardView:noValue", { groupName: subGroup.name }),
    values: isBoardValueGroupProperty(subGroup) ? boardValueGroups(subGroup, rows, { config: sub, properties, pagesById, propsByDatabaseId, currentUserId }) : null,
    mode: boardSubgroupMode(sub),
  }) : [];
  const lanes = lanesOf(listedRows);
  const orderType = boardSubgroupOrderType(subGroup, properties, propsByDatabaseId);
  const dated = boardSubgroupsDated(orderType);
  const settings = boardSubgroupSettings(lanes, sub, orderType);
  const status = subGroup?.type === "status";
  const sort = boardSubgroupSort(sub, orderType);
  const byValue = boardSubgroupsByValueAlone(orderType);
  const textual = !!subGroup && (isTextGroupProperty(subGroup) || subGroup.type === "formula" && formulaGives(subGroup, properties) === "text");
  // The list's own order, the hidden ones last; moves keep the sub-groups' order, and they and "모두 숨기기" take
  // every sub-group the rows make, those a search or filter leaves out too.
  const listedKeys = settings.map(({ lane }) => lane.key);
  const keys = orderBoardSubgroups(listedRows.length === viewRows.length ? lanes : lanesOf(viewRows), sub, orderType).map(({ key }) => key);
  const weekday = new Intl.DateTimeFormat(activeDateLocale(), { weekday: "long" });
  // Another property's settings start afresh, its groups being other ones, an
  // option's in its first order as a board's columns.
  const pick = (subGroupBy: string | undefined) => {
    const groupOrder = boardOptionGroupOrder(properties.find((property) => property.id === subGroupBy));
    onUpdateView({ ...activeView, config: { ...activeView.config, subGroupBy, subGroup: groupOrder ? { groupOrder } : undefined } });
  };
  const replace = (next: Record<string, unknown> | null) => {
    if (next) onUpdateView({ ...activeView, config: viewConfigWithSubgroup(activeView.config, next) });
  };
  const reorder = useDragReorder(SUB_GROUP_DRAG, (sourceKey, targetKey, side) => replace(tableConfigAfterGroupMoved(
    { ...sub, groupSort: status ? "manual" : undefined }, keys, sourceKey, targetKey, side)), { live: true });
  if (!picking && !subGroup && removed) {
    return (
      <div className={styles.layoutSettings} data-sub-group-settings>
        <button type="button" className={`${styles.layoutRow} ${styles.layoutChoiceRow}`} data-sub-group-by onClick={() => setPicking(true)}>
          <span>{labels.subGroupBy}</span>
          <span className={styles.layoutChoiceValue}><ChevronRight size="regular" aria-hidden="true" /></span>
        </button>
      </div>
    );
  }
  if (picking || !subGroup) {
    return (
      <DatabasePropertyPicker placeholder={labels.searchProperties} sheet={sheet} sheetOpensMore={false} leadingApart={false} checked={subGroup?.id ?? ""}
        properties={choices.map((property) => ({ ...property, config: property.config as DbProperty["config"] }))}
        leading={{ label: labels.none, onPick: () => pick(undefined) }}
        onPick={(property) => { pick(property.id); setPicking(false); }} />
    );
  }
  if (ranging && subGroup && orderType === "number" && tableNumberGrouping(sub).range) {
    const format = tableGroupPages(properties, viewRows, pagesById, propsByDatabaseId).numberFormat(subGroup);
    return <GroupNumberRangeScreen grouping={tableNumberGrouping(sub)} format={format} sheet={sheet} onBack={() => setRanging(false)}
      onChange={(range) => replace({ ...sub, numberGroupRange: range })} />;
  }
  const anyShown = settings.some(({ shown }) => shown);
  // A row's choices: a phone's rise from the bottom (PhoneMenuChoice), as the grouping's; a computer's drop under it.
  const choice = (key: string, label: string, value: string, options: Array<{ value: string; label: string }>, change: (value: string) => void) => sheet ? (
    <Fragment key={key}>
      <button type="button" className={`${styles.layoutRow} ${styles.layoutChoiceRow}`} aria-label={label} onClick={() => setPhoneChoice(key)}>
        <span>{label}</span>
        <span className={styles.layoutChoiceValue}><span data-sheet-value>{options.find((option) => option.value === value)?.label}</span><ChevronRight size="regular" aria-hidden="true" /></span>
      </button>
      {phoneChoice === key && <PhoneMenuChoice label={label} value={value} options={options} onPick={change} onClose={() => setPhoneChoice(null)} />}
    </Fragment>
  ) : (
    <label key={key} className={`${styles.layoutRow} ${styles.layoutChoiceRow}`}>
      <span>{label}</span>
      <MenuSelect ariaLabel={label} className={styles.layoutChoice} buttonClassName={styles.layoutChoiceButton} rowChoice
        value={value} options={options} onChange={change} />
    </label>
  );
  return (
    <>
      <div className={styles.layoutSettings} data-sub-group-settings>
        <button type="button" className={`${styles.layoutRow} ${styles.layoutChoiceRow}`} data-sub-group-by onClick={() => setPicking(true)}>
          <span>{labels.subGroupBy}</span>
          <span className={styles.layoutChoiceValue}><span data-sheet-value>{subGroup.name}</span><ChevronRight size="regular" aria-hidden="true" /></span>
        </button>
        {status && choice("mode", labels.groupStatusShowBy, boardSubgroupMode(sub),
          [{ value: "group", label: labels.groupStatusByGroup }, { value: "option", label: labels.groupStatusByOption }],
          (value) => replace({ ...sub, groupByMode: value === "group" ? "group" : undefined, groupOrder: undefined }))}
        {dated && <>
          {choice("date", labels.groupDateBy, tableDateGrouping(sub), TABLE_DATE_GROUPINGS.map((grouping) => ({
            value: grouping, label: grouping === "relative" ? labels.groupDateRelative : labels.groupDateUnits[grouping],
          })), (value) => replace({ ...sub, dateGroupBy: value === "relative" ? undefined : value }))}
          {tableDateGrouping(sub) === "week" && choice("week", labels.groupWeekStart, sub.startDayOfWeek === 1 ? "1" : "0",
            [0, 1].map((day) => ({ value: String(day), label: weekday.format(new Date(2024, 0, 7 + day)) })),
            (value) => replace({ ...sub, startDayOfWeek: Number(value) }))}
          {choice("dateSort", labels.groupSort, tableGroupSort(sub, "date"),
            [{ value: "ascending", label: labels.groupDateOldest }, { value: "descending", label: labels.groupDateNewest }],
            (value) => replace({ ...sub, groupSort: value === "descending" ? "descending" : undefined, groupOrder: undefined }))}
        </>}
        {textual && choice("text", labels.groupTextBy, tableTextGrouping(sub),
          [{ value: "exact", label: labels.groupTextExact }, { value: "letter", label: labels.groupTextLetter }],
          (value) => replace({ ...sub, textGroupBy: value === "letter" ? "letter" : undefined }))}
        {orderType === "number" && <>
          {choice("number", labels.groupNumberBy, tableNumberGrouping(sub).range ? "range" : "unique",
            [{ value: "unique", label: labels.groupNumberUnique }, { value: "range", label: labels.groupNumberRange }],
            (value) => { replace({ ...sub, numberGroupBy: value === "range" ? "range" : undefined }); setRanging(value === "range"); })}
          {choice("numberSort", labels.groupSort, sort, [{ value: "ascending", label: labels.ascending }, { value: "descending", label: labels.descending }],
            (value) => replace({ ...sub, groupSort: value === "descending" ? "descending" : undefined, groupOrder: undefined }))}
        </>}
        {/* A box, a person and who made or last edited a card have no sort to set. */}
        {!boardSubgroupsUnsorted(orderType) && !byValue && choice("sort", labels.groupSort, sort,
          [{ value: "manual", label: labels.groupSortManual },
            { value: "ascending", label: status ? labels.ascending : labels.groupSortAscending },
            { value: "descending", label: status ? labels.descending : labels.groupSortDescending }],
          (value) => replace(value === "manual" ? { ...sub, groupSort: status ? "manual" : undefined,
            groupOrder: Array.isArray(sub.groupOrder) ? sub.groupOrder : groupOrderByHand(keys, sort === "descending") }
            : { ...sub, groupSort: value }))}
        <label className={`${styles.layoutRow} ${styles.layoutSwitchRow}`}>
          <span>{labels.hideEmptyGroups}</span>
          <SwitchInput data-sub-group-hide-empty checked={tableHidesEmptyGroups(sub)}
            onChange={(event) => replace(tableConfigAfterHideEmptyGroups(sub, event.currentTarget.checked ? undefined : false, event.currentTarget.checked))} />
        </label>
      </div>
      {settings.length > 0 && (
        <div className={listStyles.list} data-sub-group-list>
          <div className={listStyles.group} role="group" aria-label={labels.groups}>
            <div className={listStyles.groupHead}>
              <span>{labels.groups}</span>
              <button type="button" className={listStyles.groupAction}
                onClick={() => replace(tableConfigAfterAllGroupsShown(sub, keys, !anyShown))}>
                {anyShown ? labels.hideAll : labels.showAll}
              </button>
            </div>
            {settings.map(({ lane, shown }, index) => {
              // Both checkbox groups are named for the property; their box tells them apart.
              const name = lane.checked === undefined ? lane.label
                : `${lane.label} ${i18next.t(lane.checked ? "propValue:checkbox.checked" : "propValue:checkbox.unchecked")}`;
              return (
                <div key={lane.key} className={listStyles.row} data-sub-group-setting={lane.key} data-shown={shown ? "true" : "false"}
                  {...reorder.row(lane.key)}>
                  {!byValue && <button type="button" className={listStyles.handle} aria-label={labels.dragToMoveGroup(name)}
                    {...reorder.handle(lane.key, true, { above: listedKeys[index - 1], below: listedKeys[index + 1] })}>
                    <DragHandleIcon size="small" aria-hidden="true" />
                  </button>}
                  <span className={listStyles.name}>
                    {lane.checked !== undefined ? (
                      <span className={styles.cardCheckbox} data-checked={lane.checked ? "true" : undefined} data-group-checkbox
                        aria-hidden="true">
                      </span>
                    ) : null}
                    <GroupPageGlyph page={lane.page} pixels={18} data-group-page />
                    {statusGroupTitle(lane, lane.label) ?? (lane.color ? <span className={listStyles.chip} style={chipStyle(lane.color)}>{lane.label}</span> : lane.label)}
                  </span>
                  {/* An empty sub-group "빈 그룹 숨기기" leaves out shows by its eye; the first keeps each, and their order by hand, as the list shows them. */}
                  <button type="button" className={listStyles.eye} aria-pressed={shown}
                    aria-label={labels.toggleGroupShown(name)}
                    onClick={() => replace(tableConfigAfterGroupEye(sub, settings.map((item) => ({ key: item.lane.key, shown: item.shown })), lane.key, !shown,
                      sort === "manual" && !byValue && !status))}>
                    {shown ? <EyeIcon size="regular" aria-hidden="true" /> : <EyeSlashIcon size="regular" aria-hidden="true" />}
                  </button>
                </div>
              );
            })}
          </div>
        </div>
      )}
      <button type="button" className={styles.layoutAction} data-remove-sub-grouping
        onClick={() => { pick(undefined); setRemoved(true); setPicking(false); }}>
        <span className={styles.layoutActionIcon} aria-hidden="true"><Trash size="regular" /></span>
        <span>{labels.removeGrouping}</span>
      </button>
      <PanelGuideLink place="grouping" className={styles.layoutAction} iconClassName={styles.layoutActionIcon} />
    </>
  );
}
