import { useRef, type ReactNode } from "react";
import { CalendarDate, today, getLocalTimeZone, startOfWeek, endOfWeek, type DateValue } from "@internationalized/date";
import { I18nProvider, useButton, useCalendar, useCalendarCell, useCalendarGrid } from "react-aria";
import { useCalendarState, type CalendarState } from "react-stately";
import { ChevronLeft, ChevronRight } from "@/icons/leafen";
import { i18next } from "@/i18n";
import { activeDateLocale } from "./i18n";
import { weekdayHeads } from "./dateWords";
import { nativeCalendar } from "./nativeDate";
import styles from "./nativeDateCalendar.module.css";

/** `nav` puts "‹ ›" in a box of their own after the month, standing on its line, as a filter's calendar has them. */
type CalendarClasses = { root?: string; head?: string; title?: string; nav?: string; shift?: string; weekdays?: string; grid?: string; day?: string };
/** The day in focus, whose month is the one shown. The caller's own, which it moves as it is told: one given and never
 * moved held the calendar on its month, "‹ ›" and the arrow keys doing nothing. Or the calendar's, from `startsAt`. */
type CalendarFocus =
  | { focusedValue: CalendarDate | null | undefined; onFocusChange(date: CalendarDate): void; startsAt?: undefined }
  | { startsAt: CalendarDate; focusedValue?: undefined; onFocusChange?: undefined };
type NativeCalendarProps = CalendarFocus & {
  value: CalendarDate | null;
  onPick?(date: CalendarDate): void; label: string; previousLabel: string; nextLabel: string; weekStart: 0 | 1;
  classes: CalendarClasses; headerExtra?: ReactNode; previousFirst?: boolean;
  marker?(date: CalendarDate): Record<string, string | undefined>;
  isSelected?(date: CalendarDate): boolean;
  /** The earliest day one can pick; earlier ones stay in the grid, dim. */
  min?: CalendarDate;
  /** Days that stay in the grid and in reach of the keyboard but take no press, marked data-unavailable. */
  isUnavailable?(date: DateValue): boolean;
  /** The focused day takes the focus as the calendar opens, for a picker that opens on its own. */
  autoFocus?: boolean;
};

/** Calendar state owns day/month movement, roving focus and activation.
 * Native date values, formatting, range marks and writes stay with the caller. */
export function NativeDateCalendar(props: NativeCalendarProps) {
  return <I18nProvider locale={activeDateLocale()}><DateCalendar {...props} /></I18nProvider>;
}

function DateCalendar({ value, focusedValue, onFocusChange, startsAt, onPick, label, previousLabel, nextLabel, weekStart,
  classes, headerExtra, previousFirst, marker, isSelected, autoFocus, min, isUnavailable }: NativeCalendarProps) {
  const firstDayOfWeek = weekStart ? "mon" : "sun";
  const props = { value, focusedValue, onFocusChange, defaultFocusedValue: startsAt, onChange: (date: CalendarDate) => onPick?.(date),
    isReadOnly: !onPick, isDateUnavailable: isUnavailable, firstDayOfWeek, weeksInMonth: 6, "aria-label": label, autoFocus,
    minValue: min ?? new CalendarDate(100, 1, 1), maxValue: new CalendarDate(9999, 12, 31) } as const;
  const engine = useCalendarState({ ...props, locale: activeDateLocale(), createCalendar: nativeCalendar });
  // Native six-row pickers admit adjacent-month days and keep Home/End at
  // the chosen week's boundaries. Public state policy methods provide these
  // differences; Aria still dispatches every key, focus and press operation.
  const state: CalendarState = { ...engine,
    // A pick says nothing aloud: a date picker puts no line in a live region
    // when a day is chosen (only the month over the days is polite), and
    // Aria's "Selected Date: …" comes from its own dictionary,
    // English in most of the screen's languages. Its line is made from the
    // value it reads here, so it reads none; the day chosen is told by its
    // cell (isSelected, aria-selected) as before.
    value: null,
    // Native filters select both stored endpoints; their two-step write
    // policy remains with the filter rather than a second range state.
    isSelected: isSelected ?? engine.isSelected,
    isCellDisabled: date => engine.isDisabled || engine.isInvalid(date),
    focusSectionStart: () => engine.setFocusedDate(startOfWeek(engine.focusedDate, "en-US", firstDayOfWeek)),
    focusSectionEnd: () => engine.setFocusedDate(endOfWeek(engine.focusedDate, "en-US", firstDayOfWeek)),
  };
  const { calendarProps, prevButtonProps, nextButtonProps } = useCalendar(props, state);
  const { gridProps, headerProps, weeksInMonth } = useCalendarGrid({ firstDayOfWeek }, state);
  // Its month by the short name with the year, over the days' short heads,
  // in every date picker ("Nov 2026" over "Su Mo Tu We Th Fr Sa", "2026년
  // 11월" over "일 월 화 …", "Nov. 2026" over "So Mo Di …"; dateWords.ts).
  const dateLocale = activeDateLocale();
  const month = new Intl.DateTimeFormat(dateLocale, { year: "numeric", month: "short", timeZone: state.timeZone })
    .format(state.visibleRange.start.toDate(state.timeZone));
  // The heads in the language the month and the days are written in: English
  // where the browser holds no writing for the screen's language and writes
  // its dates in English (activeDateLocale — Chrome's Azerbaijani, Kazakh,
  // Khmer …), rather than the catalog's heads over an English month.
  const language = i18next.resolvedLanguage ?? i18next.language ?? "en";
  const heads = weekdayHeads(dateLocale === "en-US" && !/^en\b/iu.test(language) ? "en" : language);
  const weekDays = weekStart ? [...heads.slice(1), heads[0]] : heads;
  const previous = <CalendarControl props={{ ...prevButtonProps, "aria-label": previousLabel }} className={classes.shift}><ChevronLeft size="small" className={styles.mark} /></CalendarControl>;
  const next = <CalendarControl props={{ ...nextButtonProps, "aria-label": nextLabel }} className={classes.shift}><ChevronRight size="small" className={styles.mark} /></CalendarControl>;
  return <div {...calendarProps} className={classes.root}>
    <div className={classes.head}>
      {previousFirst && previous}<span className={classes.title}>{month}</span>{headerExtra}
      {classes.nav ? <div className={classes.nav}>{!previousFirst && previous}{next}</div> : <>{!previousFirst && previous}{next}</>}
    </div>
    <div {...gridProps}>
      <div {...headerProps}><div role="row" className={classes.weekdays}>
        {weekDays.map((day, index) => <span role="columnheader" key={index}>{day}</span>)}
      </div></div>
      <div role="rowgroup" className={classes.grid}>
        {Array.from({ length: weeksInMonth }, (_, week) => <div role="row" key={week} style={{ display: "contents" }}>
          {state.getDatesInWeek(week).map((date, day) => date ? <DateCell key={date.toString()} date={date} state={state}
            className={classes.day} marker={marker?.(date)} selectable={!!onPick} /> : <div role="gridcell" key={day} />)}
        </div>)}
      </div>
    </div>
  </div>;
}
function CalendarControl({ props, className, children }: { props: Parameters<typeof useButton>[0]; className?: string; children: ReactNode }) {
  const ref = useRef<HTMLButtonElement>(null), { buttonProps } = useButton(props, ref);
  return <button {...buttonProps} ref={ref} type="button" className={className}>{children}</button>;
}
// A day is named by its date alone, written as the month over it is
// (activeDateLocale). Aria's own words around it ("Today, …
// selected", "First available date") come from its dictionary, which lacks most
// of the screen's languages and read them in English around a Vietnamese or
// Hindi date; the chosen day is told by its cell's aria-selected and today by
// aria-current, which a screen reader says in its own language.
const dayNames = new Map<string, Intl.DateTimeFormat>();
function dayName(date: CalendarDate, timeZone: string) {
  const locale = activeDateLocale(), key = `${locale} ${timeZone}`;
  let format = dayNames.get(key);
  if (!format) dayNames.set(key, format = new Intl.DateTimeFormat(locale, { weekday: "long", year: "numeric", month: "long", day: "numeric", timeZone }));
  return format.format(date.toDate(timeZone));
}
function DateCell({ date, state, className, marker, selectable }: {
  date: CalendarDate; state: CalendarState; className?: string; marker?: Record<string, string | undefined>; selectable: boolean;
}) {
  const ref = useRef<HTMLButtonElement>(null);
  const outside = date.month !== state.visibleRange.start.month;
  // Adjacent-month days remain selectable in the native six-row picker.
  const { cellProps, buttonProps, isSelected, isFocused, isUnavailable, formattedDate } = useCalendarCell({ date }, state, ref);
  const isToday = date.compare(today(getLocalTimeZone())) === 0;
  return <div {...cellProps} style={{ display: "contents" }}>
    <button {...buttonProps} ref={ref} type="button" disabled={!selectable} className={className}
      aria-label={dayName(date, state.timeZone)} aria-current={isToday ? "date" : undefined}
      data-date={date.toString()} data-date-day={date.toString()} data-outside={outside ? "true" : undefined}
      data-selected={isSelected ? "true" : undefined} data-focused={isFocused ? "true" : undefined} data-unavailable={isUnavailable ? "true" : undefined}
      data-today={isToday ? "true" : undefined} {...marker}>
      {formattedDate}
    </button>
  </div>;
}
