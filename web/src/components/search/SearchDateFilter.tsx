import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { CalendarDate } from "@internationalized/date";
import { ChevronDown } from "@/icons/leafen";
import { NativeMenuItem, useNativeMenu } from "@/lib/nativeMenu";
import { useOverlayLayer } from "@/lib/overlayLayer";
import { usePopoverAppear } from "@/lib/popoverAppear";
import { DateFilterCalendar, useRangePick } from "../database/DateFilterEditor";
import { dateKey } from "../database/dateUtils";
import { SEARCH_DATE_PRESETS, searchDateDays, type SearchDateField, type SearchFilters } from "./searchFilterModel";
import styles from "./SearchFilterMenu.module.css";

const DATE_FIELDS: SearchDateField[] = ["created", "edited"];

/** The days a date filter's calendar marks: a preset's as the days it covers, picked days as the ends picked so far. */
function calendarRange(date: SearchFilters["date"]): { start?: string; end?: string } {
  if (date.preset === "custom") return { start: date.from, end: date.to };
  const days = searchDateDays(date, new Date());
  return days ? { start: dateKey(days.from), end: dateKey(days.to) } : {};
}

/**
 * The search window's date filter, as Notion's (seen 2026-10-12): the time it
 * bounds ("최종 편집 ⌄" — 생성일 or 최종 편집) and "초기화" at its head, then
 * "오늘", "지난 7일" and "지난 30일", and a month of days.
 *
 * As Notion's (seen 2026-12-08 in two tabs at different times): a preset sets
 * its days and closes the menu, and none is ever ticked — opened again, its
 * days are a range on the calendar, its first day's month shown. The calendar
 * picks a range's ends in turn as a database's "범위 내" filter does
 * (useRangePick): the start as the menu opens, whatever the filter holds, then
 * the end; a day before the start, or after the end, is not taken while the
 * other end is due. So a first pick sets the start alone, the chip waiting at
 * "날짜" for the end, and a day picked in a range the menu opened on moves its
 * start (1~8 → 3~8), the days after its end dim meanwhile.
 *
 * Its frame, as Notion's (seen 2026-12-08 in two tabs at different times, 1440
 * dark): 248 wide, the head's words 12 in, the presets' 28px rows 1 apart over
 * a line across the menu, the month 12 in, and "제거하기" under a line 12 in
 * from either side, which takes the filter off the row as the teamspace's does.
 * The month the person left the calendar at — moved by "‹ ›" or a day picked
 * in it (`month`) — is shown again when the menu opens, through "초기화" and a
 * preset too, until the filter leaves the row or the window closes; till then
 * the month of its first day, or today's (Notion's, seen 2026-12-08 in three
 * tabs at different times: a day picked in November, then "초기화", stayed on
 * November; a preset left untouched, then "초기화", went to today's month).
 *
 * "최종 편집 ⌄" lists 생성일 and 최종 편집 under itself, as Notion's (seen
 * 2026-12-08 in two tabs at different times, 1440 dark, dpr 2 and 1): 190 wide
 * at the button's foot, its start at the button's; 28px rows 1 apart, 4 in,
 * with no ✓ — the keys and the light start at the field it bounds, the
 * pointer lights the row it comes onto, ↑ ↓ move, Enter or a press chooses.
 * A choice or Escape closes the list alone and gives the focus back to its
 * button, which rings at the next key.
 */
export function SearchDateFilter({ date, month, onChange, onClose, onRemove }: {
  date: SearchFilters["date"];
  /** The month the person left its calendar at while the filter stands on the row, and each move. */
  month: { moved: CalendarDate | null; onMove(date: CalendarDate): void };
  onChange(next: SearchFilters["date"]): void;
  /** Closes the menu, as a preset does. */
  onClose(): void;
  /** "제거하기": the filter off the row. */
  onRemove(): void;
}) {
  const { t } = useTranslation("searchDialog");
  const [fields, setFields] = useState(false);
  const field = date.field ?? "edited";
  const fieldRef = useRef<HTMLButtonElement>(null), fieldsRef = useRef<HTMLDivElement>(null);
  usePopoverAppear(fields, fieldsRef);
  const fieldsLayer = useOverlayLayer(fields, { kind: "menu", ref: fieldsRef, inside: () => [fieldRef.current], restoreFocus: true,
    returnFocusRef: fieldRef, onEscape: () => setFields(false), onOutsidePress: () => setFields(false) });
  const fieldMenu = useNativeMenu({ items: DATE_FIELDS, open: fields, menuRef: fieldsRef, label: t("filters.date"), firstKey: field,
    keyOf: (choice) => choice, textOf: (choice) => t(`date.fields.${choice}`),
    onAction: (choice) => { onChange({ ...date, field: choice }); setFields(false); } });
  const range = calendarRange(date);
  const { due, pick } = useRangePick(range, (next) => onChange({ preset: "custom", field, from: next.start, to: next.end }));
  return (
    <div className={styles.dateFilter} data-search-date-filter>
      <div className={styles.dateFilterHead}>
        <span className={styles.dateFilterFieldPlace}>
          <button ref={fieldRef} type="button" className={styles.dateFilterField} aria-haspopup="menu" aria-expanded={fields}
            data-search-date-field={field} onClick={() => setFields((open) => !open)}>
            {t(`date.fields.${field}`)}<ChevronDown size="tiny" aria-hidden="true" />
          </button>
          {fields ? (
            <div {...fieldMenu.menuProps} ref={fieldsRef} className={styles.dateFilterFields} style={{ zIndex: fieldsLayer.zIndex }}
              onKeyDown={(event) => { fieldMenu.menuProps.onKeyDown?.(event); fieldsLayer.onKeyDown(event); }}>
              {DATE_FIELDS.map((choice) => (
                <NativeMenuItem key={choice} state={fieldMenu.state} itemKey={choice} role="menuitemradio" aria-checked={choice === field}
                  className={styles.filterMenuItem} data-search-date-field-choice={choice}>
                  {({ labelProps }) => <span {...labelProps} className={styles.filterMenuLabel}>{t(`date.fields.${choice}`)}</span>}
                </NativeMenuItem>
              ))}
            </div>
          ) : null}
        </span>
        <button type="button" className={styles.dateFilterReset} data-search-date-reset
          onClick={() => onChange({ preset: "any", field })}>{t("date.reset")}</button>
      </div>
      <div className={styles.dateFilterPresets}>
        {SEARCH_DATE_PRESETS.map((preset) => (
          <button key={preset} type="button" role="menuitem" className={styles.filterMenuItem} data-search-date-preset={preset}
            onClick={() => { onChange({ preset, field }); onClose(); }}>
            <span className={styles.filterMenuLabel}>{t(`date.${preset}`)}</span>
          </button>
        ))}
      </div>
      <div className={styles.dateFilterMonth}>
        <DateFilterCalendar start={range.start} end={range.end} due={due} onPick={pick} month={month} />
      </div>
      <div className={styles.dateFilterRemove}>
        <button type="button" role="menuitem" className={styles.filterMenuItem} data-search-filter-remove="date" onClick={onRemove}>
          <span className={styles.filterMenuLabel}>{t("filters.remove")}</span>
        </button>
      </div>
    </div>
  );
}
