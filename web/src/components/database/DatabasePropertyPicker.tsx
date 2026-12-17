import { useRef, useState, type ReactNode } from "react";
import type { DbProperty } from "@/lib/types";
import { propertyPickerOrder } from "./databaseToolbarModel";
import { propertyTypeLabel } from "./propertyTypes";
import { databaseViewLabels } from "./databaseViewLabels";
import { PropertyIcon } from "./PropertyIcon";
import styles from "./DatabasePropertyPicker.module.css";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { CheckIcon, FilterIcon } from "@/icons/leafen";
import { PhoneSheetGroup, PhoneSheetRow, PhoneSheetRowMore, phoneSheetStyles as sheetStyles } from "../shell/PhoneSheet";
import { useEdgeFadeAsSized } from "@/lib/edgeFade";
import { SearchClearButton } from "@/components/PageActionSearch";
import { lettersInOrder } from "@/lib/lettersInOrder";

type PickerProperty = Pick<DbProperty, "id" | "name" | "type" | "config">;

/** A sheet row's state, as the filter list marks a filter it has. */
export type SheetRowMark = { applied?: boolean; unsaved?: boolean; value?: ReactNode };

/**
 * The first screen for a filter, sort or grouping: a focused search
 * ("필터 기준", "정렬 기준"), then the properties as 28px rows of icon and name,
 * and below them an action such as "고급 필터 추가". The arrow keys move through
 * the rows from the search and Enter picks one.
 */
export function DatabasePropertyPicker({ placeholder, properties, keepOrder, leading, footer, sheet, sheetOpensMore = true, leadingApart = true, emptyApart, checked, mark, onPick }: {
  placeholder: string;
  properties: readonly PickerProperty[];
  /**
   * The properties in the order given: a phone's filter list puts those it
   * filters first and then all by name, the name property among them.
   */
  keepOrder?: boolean;
  /** A row before the properties, such as grouping's "없음". */
  leading?: { label: string; icon?: ReactNode; onPick(): void };
  /** An action below the properties, such as "고급 필터 추가", or "고급 필터" with its rules' count grey at its end ("규칙 2개"). */
  footer?: { icon: ReactNode; label: string; sheetLabel?: string; hint?: string; onClick(): void };
  /**
   * In a phone's sheet: the leading row and the footer in groups of their
   * own, the search and the properties in one between, each row opening
   * more ("›").
   */
  sheet?: boolean;
  /** In a sheet, a property opens more ("›"), as a filter's does; a sort's is picked at once. */
  sheetOpensMore?: boolean;
  /**
   * In a sheet, the leading row in a group of its own, as a filter's; a
   * grouping's "없음" heads the properties under the search, its choice or
   * the property chosen checked.
   */
  leadingApart?: boolean;
  /** In a sheet, its "결과 없음" a group's gap under the search rather than just under it, as a dashboard's "속성 필터링", whose search stands apart from its sources' groups. */
  emptyApart?: boolean;
  /** The chosen row in a sheet: a property's ID, or "" for the leading row. */
  checked?: string;
  /** In a sheet, a row's mark: blue for a filter it has, an orange dot while the viewer's own, its value grey at its end. */
  mark?(property: PickerProperty): SheetRowMark | undefined;
  onPick(property: PickerProperty): void;
}) {
  const labels = databaseViewLabels();
  const inputRef = useRef<HTMLInputElement>(null), listRef = useRef<HTMLDivElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  // In a window that lends it its inside, its search and rows scroll in a box of
  // their own, fading 1.7px a pixel scrolled up to 34px (useEdgeFade;
  // DatabasePropertyPicker.module.css `.scroll`).
  const scrollRef = useRef<HTMLDivElement>(null);
  useEdgeFadeAsSized(scrollRef, 1.7);
  const [search, setSearch] = useState("");
  // What is typed finds a row by its letters in order, as typed, in the row's name followed by its type's name
  // ("점수 숫자", lettersInOrder): "숫자" finds a number property, "Prop 1" finds "Prop 01", " sco" finds no "Score".
  // The name property first, then the others by name, as every list of a
  // database's properties — not the table's column order.
  const found = properties.filter((property) => lettersInOrder(`${property.name} ${propertyTypeLabel(property.type)}`, search));
  const matches = keepOrder ? found : propertyPickerOrder(found);
  const rows: Array<{ id: string; label: string; property?: PickerProperty; pick(): void }> = [
    ...(leading && lettersInOrder(leading.label, search) && !sheet ? [{ id: "__leading", label: leading.label, pick: leading.onPick }] : []),
    ...matches.map((property) => ({ id: property.id, label: property.name, property, pick: () => onPick(property) })),
  ];
  const picker = useNativeAutocomplete({ items: rows, query: search, onQuery: setSearch, inputRef, listRef, popoverRef,
    keyOf: row => row.id, textOf: row => row.label, onPick: row => row.pick(),
    label: placeholder, commitTab: false });
  if (sheet) {
    const check = <CheckIcon size="small" className={styles.sheetCheck} aria-hidden="true" />;
    const leadingRow = leading ? <PhoneSheetRow icon={leading.icon} label={leading.label} more={leadingApart}
      value={checked === "" ? check : undefined} onPress={leading.onPick} /> : null;
    const leadingShown = Boolean(leadingRow) && !leadingApart && Boolean(leading && lettersInOrder(leading.label, search));
    return (
      <div ref={popoverRef} className={`${sheetStyles.stack} ${sheetStyles.propertyRows}`} data-property-picker data-property-picker-sheet>
        {leadingApart && leadingRow ? <PhoneSheetGroup>{leadingRow}</PhoneSheetGroup> : null}
        <PhoneSheetGroup>
          {/* A filter's search row carries the filter's grey lines; a sort's starts at its edge. */}
          <label className={`${sheetStyles.row} ${styles.sheetSearchRow} ${sheetOpensMore ? "" : styles.sheetSearchBare}`}>
            {sheetOpensMore ? <span className={`${sheetStyles.rowIcon} ${styles.sheetSearchIcon}`} aria-hidden="true" data-icon-own=""><FilterIcon size="wide" /></span> : null}
            <input {...picker.inputProps} ref={inputRef} className={styles.sheetSearch} placeholder={placeholder} />
            {/* "입력 값 지우기" once it holds words. */}
            <SearchClearButton value={search} inputRef={inputRef} onClear={() => setSearch("")} />
          </label>
          {leadingShown ? leadingRow : null}
          <div {...picker.listBoxProps} ref={listRef}>
            {rows.map(row => {
              const state = row.property ? mark?.(row.property) : undefined;
              return (
              <NativePickerOption key={row.id} itemKey={row.id} state={picker.state} className={sheetStyles.row}
                data-picker-property={row.property?.id} data-applied={state?.applied ? "true" : undefined}>{({ labelProps }) => <>
                {row.property && <span className={`${sheetStyles.rowIcon} ${styles.sheetMarkIcon}`} aria-hidden="true" data-icon-own={sheetOpensMore ? "gray" : ""}>
                  <PropertyIcon property={row.property} size="wide" />
                  {state?.unsaved ? <span className={styles.sheetUnsaved} data-unsaved /> : null}
                </span>}
                <span {...labelProps} className={sheetStyles.rowLabel}>{row.label}</span>
                {state?.value ? <span className={sheetStyles.rowValue}>{state.value}</span> : null}
                {checked !== undefined && checked === row.property?.id ? check : null}
                {sheetOpensMore ? <PhoneSheetRowMore /> : null}
              </>}</NativePickerOption>
              );
            })}
          </div>
        </PhoneSheetGroup>
        {/* Finding none, the search's group holds the search alone and "결과 없음" stands under it in small grey words. */}
        {!rows.length && !leadingShown ? <div className={styles.sheetEmpty} data-picker-empty data-apart={emptyApart ? "true" : undefined}>{labels.noSearchResults}</div> : null}
        {/* Under properties that open more, the footer opens more too ("고급 필터 ›"); under ones picked at once it is an action in
            grey, its hint at its end ("고급 필터 · 규칙 2개"), as the list's own footer. */}
        {footer ? <PhoneSheetGroup className={sheetOpensMore ? undefined : styles.sheetAction}>
          <PhoneSheetRow icon={footer.icon} label={footer.sheetLabel ?? footer.label} value={sheetOpensMore ? undefined : footer.hint}
            more={sheetOpensMore} muted={!sheetOpensMore} onPress={footer.onClick} data={{ "data-picker-footer": "" }} />
        </PhoneSheetGroup> : null}
      </div>
    );
  }
  return (
    <div ref={popoverRef} className={styles.picker} data-property-picker>
      <div ref={scrollRef} className={styles.scroll} data-edge-fade="">
        {/* A touch screen's search waits for a tap, so no keyboard rises over the list. */}
        <input {...picker.inputProps} ref={inputRef} className={styles.search} placeholder={placeholder} autoFocus={fieldFocusOnOpen()} />
        <div {...picker.listBoxProps} ref={listRef} className={styles.list}>
          {rows.map(row => (
            <NativePickerOption key={row.id} itemKey={row.id} state={picker.state} className={styles.option}
              data-picker-property={row.property?.id}>{({ labelProps }) => <>
              {row.property && <span className={styles.icon} aria-hidden="true"><PropertyIcon property={row.property} size="regular" /></span>}
              <span {...labelProps} className={styles.name}>{row.label}</span>
              {/* The chosen one ticked: "없음" while nothing is. */}
              {checked !== undefined && (row.property ? checked === row.property.id : checked === "")
                ? <CheckIcon size="small" className={styles.check} aria-hidden="true" /> : null}
            </>}</NativePickerOption>
          ))}
          {!rows.length && <div className={styles.empty}>{labels.noSearchResults}</div>}
        </div>
      </div>
      {footer && (
        <button type="button" className={styles.footer} onClick={footer.onClick}>
          <span className={styles.footerIcon} aria-hidden="true">{footer.icon}</span>
          <span>{footer.label}</span>
          {footer.hint ? <span className={styles.footerHint}>{footer.hint}</span> : null}
        </button>
      )}
    </div>
  );
}
