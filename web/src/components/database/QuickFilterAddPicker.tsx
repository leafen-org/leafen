import type { ComponentProps, KeyboardEvent, Ref } from "react";
import type { DbProperty } from "@/lib/types";
import { PhoneSheet } from "@/components/shell/PhoneSheet";
import { DatabasePropertyPicker } from "./DatabasePropertyPicker";
import { DashboardFilterPropertyPicker } from "./DashboardFilterPropertyPicker";
import { dashboardFilterProperties, groupedSources, useDashboardFilterSources } from "./dashboardFilterSources";
import { databaseViewLabels } from "./databaseViewLabels";

// A bar's pill, which on a dashboard of several widget sources may name a property of each (DashboardMultiSourcePill).
export { FilterBarPill } from "./DashboardMultiSourcePill";

type AddPickerFooter = ComponentProps<typeof DatabasePropertyPicker>["footer"];

/**
 * The filter bar's "+ 필터" list, the toolbar's "필터" picker: the properties
 * not yet filtered and "고급 필터 추가". A dashboard's has no advanced filter,
 * and one whose widgets show more than one source lists each source's
 * properties apart under its name, ending in "⚙ 다중 출처 필터링", as its
 * toolbar's does (DatabaseFilterMenu). In a sheet (`sheet`) the same as a
 * sheet's white groups: a bare "필터 기준" search over the properties, none
 * opening more, and the advanced filter's row in a group of its own in grey.
 */
export function QuickFilterAddPicker({ properties, footer, sheet = false, onPick }: {
  /** The properties it offers, those already filtered left out. */
  properties: DbProperty[];
  footer?: AddPickerFooter;
  sheet?: boolean;
  onPick(property: DbProperty): void;
}) {
  const labels = databaseViewLabels();
  const dashboard = useDashboardFilterSources(), grouped = groupedSources(dashboard);
  if (grouped) {
    const offered = new Set(properties.map(({ id }) => id));
    return <DashboardFilterPropertyPicker sources={grouped} sheet={sheet} multiSource exclude={dashboardFilterProperties(grouped).flatMap(({ id }) => offered.has(id) ? [] : [id])}
      onPick={(id) => { const property = properties.find((candidate) => candidate.id === id); if (property) onPick(property); }} />;
  }
  return <DatabasePropertyPicker placeholder={labels.filterBy} properties={properties} footer={dashboard ? undefined : footer}
    sheet={sheet} sheetOpensMore={false} keepOrder={sheet} onPick={onPick} />;
}

/**
 * The bar's "+ 필터" on a touch screen wider than a phone: a half sheet
 * rising from the screen's foot, 640 across in its middle, headed "필터 추가"
 * over its list (QuickFilterAddPicker `sheet`). A property picked closes it
 * and its new pill's value opens, in the window in the screen's middle.
 */
export function QuickFilterAddSheet({ properties, footer, sheetRef, zIndex, onKeyDown, onPick, onClose }: {
  properties: DbProperty[];
  footer?: AddPickerFooter;
  sheetRef: Ref<HTMLDivElement>;
  zIndex?: number;
  onKeyDown?(event: KeyboardEvent<HTMLDivElement>): void;
  onPick(property: DbProperty): void;
  onClose(): void;
}) {
  const labels = databaseViewLabels();
  return (
    <PhoneSheet size="half" title={labels.addFilter} sheetRef={sheetRef} zIndex={zIndex} onKeyDown={onKeyDown} onClose={onClose}
      data={{ "data-quick-filter-add-sheet": "" }}>
      <QuickFilterAddPicker sheet properties={properties} footer={footer} onPick={onPick} />
    </PhoneSheet>
  );
}
