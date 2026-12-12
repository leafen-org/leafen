import type { CSSProperties, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { activeOwnDigitsLocale } from "@/lib/i18n";
import { useWeekStartDay } from "@/lib/displayPreferences";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import sheet from "./database/databaseSheet";
import { calendarCells, calendarShownMonth, layoutCalendarWeek } from "./database/calendarViewModel";
import { CardTitleIcon } from "./database/CardTitleIcon";
import { dateKey, shownDateKey, shownEndDate } from "./database/dateUtils";
import { dateInShape } from "./database/dateShapes";
import { firstViewDateSource, viewDateSources } from "./database/viewDateSource";
import { marked, rowPage, rowTitle, shownProperties, Value, type KindProps } from "./PageHistoryDatabaseKindParts";
import styles from "./PageHistoryDatabaseKinds.module.css";

// A line of cards: a 28px card and the 6px under it, as the live calendar's (CalendarWeek).
const CARD_LINE = 28, CARD_GAP = 6, META_LINE = 24;

/**
 * A calendar's month as its live calendar opens on it (calendarCells: the
 * month today's week ends in, from the week holding its 1st), read only and
 * with no month row, arrows or weekdays over it; each
 * card in its week's lines as the live calendar lays them out
 * (layoutCalendarWeek), one the version added on its author's tint 6px past
 * its sides and 3px over and under it, rounded 4px; one over two weeks
 * both its pieces so, counted once, as its first. A row dated outside these weeks isn't drawn,
 * nor counted among the changes.
 */
export function PageHistoryDatabaseCalendar({ database, view, rows, colorOf, workspaceId }: KindProps): ReactNode {
  const { t } = useTranslation("common");
  const weekStart = useWeekStartDay();
  const properties = database.properties ?? [];
  const display = view.display ?? {};
  const sources = viewDateSources(properties.map((property, position) => ({ ...property, position })));
  const date = sources.find((property) => property.id === display.calendarBy) ?? firstViewDateSource(sources);
  const today = new Date();
  const days = calendarCells(today, "month", weekStart);
  const month = calendarShownMonth(today, weekStart), todayKey = dateKey(today);
  const weekends = display.showWeekends !== false;
  const meta = shownProperties(properties, view).filter((property) => property.type !== "title");
  const pageIcons = display.showPageIcons !== false;
  const valueOf = (mark: PageHistoryRowMark) => date ? mark.row.values[date.id]?.value : undefined;
  const adapters = {
    dateKey: (mark: PageHistoryRowMark) => shownDateKey(valueOf(mark)),
    endKey: (mark: PageHistoryRowMark) => { const end = shownEndDate(valueOf(mark)); return end ? dateKey(end.date) : ""; },
    time: () => "",
    title: (mark: PageHistoryRowMark) => rowTitle(mark.row, properties),
  };
  const line = CARD_LINE + meta.length * META_LINE;
  // A card over two weeks is two pieces, each on the tint, the first of them its change (counted and outlined).
  const marksDrawn = new Set<string>();
  const weeks = Array.from({ length: days.length / 7 }, (_, index) => days.slice(index * 7, index * 7 + 7));
  return (
    <div className={`${sheet.calendar} ${styles.calendar}`} data-wrap-titles={display.calendarWrapTitles === true ? "true" : undefined}>
      <div className={sheet.calendarGrid} data-weekends={weekends ? undefined : "hidden"} role="grid">
        {weeks.map((week) => {
          const shown = weekends ? week : week.filter((day) => day.getDay() !== 0 && day.getDay() !== 6);
          const cards = date ? layoutCalendarWeek(shown.map(dateKey), rows, adapters) : [];
          const lanes = cards.reduce((count, card) => Math.max(count, card.lane + 1), 1);
          return (
            <div key={dateKey(week[0])} className={sheet.calendarGridWeek} role="row">
              {shown.map((day, at) => {
                const key = dateKey(day);
                return (
                  <div key={key} className={sheet.calendarCell} role="gridcell"
                    data-outside={`${day.getFullYear()}-${day.getMonth()}` !== `${month.getFullYear()}-${month.getMonth()}` ? "true" : undefined}
                    data-today={key === todayKey ? "true" : undefined}
                    data-weekend={day.getDay() === 0 || day.getDay() === 6 ? "true" : undefined}>
                    <div className={sheet.calendarDayHead}>
                      {day.getDate() === 1 ? <span data-month-start>{`${dateInShape(day, "shortDay", activeOwnDigitsLocale())} `}</span> : <span>{day.getDate()}</span>}
                    </div>
                    <div className={sheet.calendarCards} style={{ height: lanes * (line + CARD_GAP) }}>
                      {cards.filter((card) => card.start === at).map(({ row: mark, span, lane, continuesBefore, continuesAfter }) => {
                        const { style, ...marks } = marked(mark, colorOf);
                        const piece = marksDrawn.has(mark.row.id) ? { "data-history-row-change": undefined, "data-history-row-piece": mark.change } : {};
                        marksDrawn.add(mark.row.id);
                        return (
                          <div key={mark.row.id} className={styles.calendarMark} {...marks} {...piece}
                            data-continues-before={continuesBefore ? "true" : undefined} data-continues-after={continuesAfter ? "true" : undefined}
                            style={{ ...style, top: lane * (line + CARD_GAP) - 3, "--calendar-span": span } as CSSProperties}>
                            <div className={`${sheet.calendarCard} ${styles.calendarCard}`}
                              data-continues-before={continuesBefore ? "true" : undefined} data-continues-after={continuesAfter ? "true" : undefined}>
                              <span className={sheet.calendarCardHead}>
                                <span className={sheet.calendarCardTitle}>
                                  <CardTitleIcon row={rowPage(mark.row, workspaceId)} show={pageIcons} size={14} className={sheet.cardTitleIcon} />
                                  {rowTitle(mark.row, properties) || t("labels.untitled")}
                                </span>
                              </span>
                              {meta.length ? (
                                <span className={sheet.calendarCardMeta} style={{ "--calendar-meta-lines": meta.length } as CSSProperties}>
                                  {meta.map((property) => (
                                    <span key={property.id} className={sheet.calendarCardProp} data-prop-type={property.type}
                                      data-history-cell-changed={mark.changed?.has(property.id) ? "true" : undefined}>
                                      <Value property={property} mark={mark} properties={properties} look="calendar" />
                                    </span>
                                  ))}
                                </span>
                              ) : null}
                            </div>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          );
        })}
      </div>
    </div>
  );
}
