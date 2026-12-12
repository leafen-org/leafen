import { useLayoutEffect, useRef, type CSSProperties, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { activeDateLocale } from "@/lib/i18n";
import { useTextWidthsVersion } from "@/lib/textWidth";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import sheet from "./database/databaseSheet";
import { barShowsPageIcon, CardTitleIcon } from "./database/CardTitleIcon";
import { shownDate, shownEndDate } from "./database/dateUtils";
import { TimelineDayHeads } from "./database/TimelineDayHeads";
import { scrollInlineTo } from "./database/timelineHeldPlace";
import { timelineBarNarrow } from "./database/timelineBarFit";
import { useTimelineNow } from "./database/useTimelineNow";
import { firstViewDateSource, viewDateSources } from "./database/viewDateSource";
import {
  projectTimelineRows, timelineAnchorFor, timelineDayLabel, timelineDayLabelsOnTick, timelineGridTemplate, timelineHourHead,
  timelineLineColumns, timelineRange, timelineTopSpans, timelineZoomOf,
} from "./database/timelineViewModel";
import { marked, rowPage, rowTitle, type KindProps } from "./PageHistoryDatabaseKindParts";
import styles from "./PageHistoryDatabaseKinds.module.css";

/**
 * A timeline as its live one draws its dates and bars (TimelineCanvas), read
 * only and without its heading, controls, table or "+ 새로 만들기": its months
 * and days over the bars' area across the database's row, today's circle
 * and red line, weekends a shade darker, each row's bar on a 36px line of
 * its own, scrolled at first so that now stands in the row's middle, the
 * window around it as wide as the live one's (timelineWindowWidth, 9440 at
 * 1440); a row the version changed marks its whole line, 4px round, on its
 * author's tint. A row dated outside that window isn't drawn, nor counted.
 * A bar too short for its title runs it on past its end, by the live one's
 * judgement (timelineBarNarrow), reckoned again once the fonts load.
 */
export function PageHistoryDatabaseTimeline({ database, view, rows, colorOf, workspaceId }: KindProps): ReactNode {
  const { t } = useTranslation("common");
  useTextWidthsVersion();
  const scrollRef = useRef<HTMLDivElement>(null);
  const properties = database.properties ?? [];
  const display = view.display ?? {};
  const locale = activeDateLocale();
  const zoom = timelineZoomOf(display);
  const sources = viewDateSources(properties.map((property, position) => ({ ...property, position })));
  const start = sources.find((property) => property.id === display.timelineBy) ?? firstViewDateSource(sources);
  const endProperty = sources.find((property) => property.id === display.timelineEndBy);
  const anchorRef = useRef<Date | null>(null);
  anchorRef.current ??= timelineAnchorFor(new Date(), zoom);
  const anchor = anchorRef.current;
  const range = timelineRange(anchor, zoom);
  const { column: todayIndex, offset: nowOffset } = useTimelineNow(anchor, range, locale);
  const nowShown = todayIndex >= 0 && todayIndex < range.rangeDays;
  const gridTemplate = timelineGridTemplate(range);
  const startOf = (mark: PageHistoryRowMark) => start ? shownDate(mark.row.values[start.id]?.value)?.date ?? null : null;
  const endOf = (mark: PageHistoryRowMark) => endProperty ? shownDate(mark.row.values[endProperty.id]?.value)?.date ?? null
    : start ? shownEndDate(mark.row.values[start.id]?.value)?.date ?? null : null;
  const { items } = projectTimelineRows({ anchor, rangeDays: range.rangeDays, rows, start: startOf, end: endOf });
  const firstSaturday = range.hourly ? -1 : range.days.slice(0, 7).findIndex((day) => day.getDay() === 6);
  const weekends = firstSaturday >= 0 ? {
    "--timeline-week": `${7 * range.dayWidth}px`, "--timeline-weekend": `${2 * range.dayWidth}px`,
    "--timeline-weekend-at": `${firstSaturday * range.dayWidth}px`,
  } as CSSProperties : undefined;
  // Now in the row's middle at first, as the live timeline opens.
  useLayoutEffect(() => {
    const scroller = scrollRef.current;
    if (scroller) scrollInlineTo(scroller, nowOffset - scroller.clientWidth / 2);
    // Placed once, when drawn; the reader scrolls it after.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const pageIcons = display.showPageIcons !== false;
  return (
    <div className={`${sheet.timeline} ${styles.timeline}`}>
      <div ref={scrollRef} className={sheet.timelineScroll}>
        <div className={`${sheet.timelineCanvas} ${styles.timelineCanvas}`} data-weekends={weekends ? "true" : undefined}
          style={{ width: range.windowWidth, minWidth: range.windowWidth, maxWidth: range.windowWidth, overflowX: "clip", ...weekends }}>
          {nowShown ? <div className={sheet.timelineToday} style={{ insetInlineStart: Math.floor(nowOffset) }} /> : null}
          <TimelineDayHeads days={range.days} monthSpans={timelineTopSpans(range.days, zoom, locale)} gridTemplate={gridTemplate}
            dayLabel={(day) => range.hourly ? timelineHourHead(day, locale, range.labelMinutes) : timelineDayLabel(day, zoom, locale)}
            dayLabelOnTick={timelineDayLabelsOnTick(zoom)} lineColumns={timelineLineColumns(zoom)} todayIndex={todayIndex}
            dayWidth={range.dayWidth} nowOffset={nowShown ? nowOffset : undefined} wholeDays={firstSaturday >= 0} />
          <div className={sheet.timelineLanes} style={{ gridTemplateColumns: gridTemplate, minHeight: `calc(${items.length} * var(--timeline-lane))` }}>
            {items.map((item) => {
              const { style, ...marks } = marked(item.row, colorOf);
              const page = rowPage(item.row.row, workspaceId), title = rowTitle(item.row.row, properties) || t("labels.untitled");
              const narrow = timelineBarNarrow({ title, icon: pageIcons && barShowsPageIcon(page), values: 0,
                width: (item.last - item.first + 1) * range.dayWidth });
              return (
                <div key={item.row.row.id} className={styles.timelineMark} {...marks} style={{ ...style, gridRow: item.lane + 1 }}>
                  <div className={`${sheet.timelineBar} ${styles.timelineBar}`} data-read-only="true" data-narrow={narrow ? "true" : undefined}
                    style={{ gridColumn: `${item.first + 1} / span ${Math.max(1, item.last - item.first + 1)}` }}>
                    <span className={sheet.timelineBarLabel}>
                      <CardTitleIcon row={page} show={pageIcons} size={14} className={sheet.cardTitleIcon} ownOnly />
                      <span className={sheet.timelineBarTitle}>{title}</span>
                    </span>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}
