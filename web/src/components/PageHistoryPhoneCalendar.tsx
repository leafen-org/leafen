import { useContext, useState } from "react";
import { useTranslation } from "react-i18next";
import { activeDateLocale } from "@/lib/i18n";
import { pageHref } from "@/lib/navigation";
import { useWeekStartDay, weekOrder } from "@/lib/displayPreferences";
import type { DbProperty, Page } from "@/lib/types";
import {
  calendarAnchorMoved, calendarCells, calendarShownMonth, calendarTitle, calendarTodayAnchor, calendarWeekdayName, type CalendarLayout,
} from "./database/calendarViewModel";
import { fullDateLabel, shortDateLabel } from "./database/CalendarWeek";
import { PhoneCalendarMonth } from "./database/PhoneCalendarMonth";
import { phoneCalendarRows } from "./database/phoneCalendarRows";
import { rowTitle, type KindProps } from "./PageHistoryDatabaseKindParts";
import { PageHistoryRowOpen } from "./PageHistoryRowOpen";
import type { PageHistoryDatabaseProperty } from "@/pageHistoryWire.generated";

const WEEKDAYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];

/**
 * A version's calendar on a phone, as the database's own there: the small
 * month of dots with its "‹ 오늘 ›" (PhoneCalendarMonth), a day opening the
 * rows the version had on it, each opening its page (PageHistoryRowOpen).
 * It opens on today and keeps nothing. A full-page database's is today's
 * month alone (`still`).
 */
export function PageHistoryPhoneCalendar({ database, view, rows, date, still }: KindProps & { date: PageHistoryDatabaseProperty; still: boolean }) {
  const { t } = useTranslation(["calendarView", "common"]);
  const openRow = useContext(PageHistoryRowOpen);
  const weekStart = useWeekStartDay();
  const layout: CalendarLayout = view.display?.calendarLayout === "week" ? "week" : "month";
  const weekends = view.display?.showWeekends !== false;
  const [anchor, setAnchor] = useState(() => new Date());
  const cells = calendarCells(anchor, layout, weekStart);
  const weeks = Array.from({ length: cells.length / 7 }, (_, index) => ({
    days: cells.slice(index * 7, index * 7 + 7).filter((day) => weekends || (day.getDay() !== 0 && day.getDay() !== 6)),
  }));
  const properties = database.properties ?? [];
  const dated = rows.map(({ row }) => ({ id: row.id, title: rowTitle(row, properties),
    properties: Object.fromEntries(Object.entries(row.values).map(([id, cell]) => [id, cell?.value])) }) as unknown as Page);
  const { rowsOn, rowDate } = phoneCalendarRows(dated, (row) => row.properties?.[date.id], date as Pick<DbProperty, "config">);
  return (
    <PhoneCalendarMonth title={calendarTitle(anchor, layout, weekStart, weeks[0]?.days ?? [], activeDateLocale())}
      weekdays={weekOrder(WEEKDAYS, weekStart).filter((day) => weekends || (day !== "sun" && day !== "sat"))
        .map((day) => calendarWeekdayName(day, activeDateLocale()))}
      weeks={weeks} month={layout === "month" ? calendarShownMonth(anchor, weekStart).getMonth() : null}
      previousLabel={t(layout === "week" ? "calendarView:toolbar.previousWeek" : "calendarView:toolbar.previousMonth")}
      nextLabel={t(layout === "week" ? "calendarView:toolbar.nextWeek" : "calendarView:toolbar.nextMonth")}
      rowsOn={rowsOn} rowTitle={(row) => row.title || t("common:labels.untitled")} dayLabel={shortDateLabel} fullDayLabel={fullDateLabel}
      rowDate={rowDate}
      onMove={(delta) => setAnchor((current) => calendarAnchorMoved(current, layout, weekStart, delta))}
      onToday={() => setAnchor(calendarTodayAnchor(layout))} onOpenRow={(rowId) => openRow?.(pageHref(rowId), true)} still={still} />
  );
}
