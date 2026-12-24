import { useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ChevronLeft, ChevronRight } from "@/icons/leafen";
import { afterNextPaint } from "@/lib/afterPress";
import { activeDateLocale } from "@/lib/i18n";
import { inlineScrolled } from "@/lib/readingDirection";
import { useTextWidthsVersion } from "@/lib/textWidth";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { Page } from "@/lib/types";
import type { PageHistoryDatabaseProperty } from "@/pageHistoryWire.generated";
import sheet from "./database/databaseSheet";
import { barShowsPageIcon, CardTitleIcon } from "./database/CardTitleIcon";
import { rangeArrow, shownDate, shownEndDate } from "./database/dateUtils";
import { MenuSelect } from "./database/MenuSelect";
import { TimelineDayHeads } from "./database/TimelineDayHeads";
import { TimelineOffRangeMarkers } from "./database/TimelineOffRangeMarkers";
import { endMoment, moment } from "./database/timelineDateValues";
import { scrollInlineTo, useTimelineOwnZoom, useZoomKeepsMiddle } from "./database/timelineHeldPlace";
import { timelineBarNarrow } from "./database/timelineBarFit";
import { timelineNearsEnd, timelineSteppedMiddle } from "./database/timelineShownEdge";
import { useTimelineNow } from "./database/useTimelineNow";
import { firstViewDateSource, viewDateSources } from "./database/viewDateSource";
import { ViewPropertyMissing } from "./database/ViewPropertyMissing";
import {
  projectTimelineRows, TIMELINE_ZOOMS, timelineAnchorFor, timelineColumn, timelineColumnStart, timelineDateText, timelineDayLabel, timelineDayLabelsOnTick,
  timelineGridTemplate, timelineHeadingDay, timelineHeadingLabel, timelineHourHead, timelineHourSpan, timelineLineColumns, timelineRange,
  timelineTimeAt, timelineTopSpans, timelineZoomOf, type TimelineZoom,
} from "./database/timelineViewModel";
import { marked, type PageHistoryPhoneLook, rowPage, rowTitle, type KindProps } from "./PageHistoryDatabaseKindParts";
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
 * judgement (timelineBarNarrow), reckoned again once the fonts load. One of
 * a database with no date says so (ViewPropertyMissing).
 *
 * A phone's of a database in a page is moved as the live one there: its
 * month over it, with its zoom and "‹ 오늘 ›" (TimelineControls), and an
 * arrow at the edge a row's bar lies past (TimelineOffRangeMarkers). The zoom
 * picked is the reader's here alone.
 */
export function PageHistoryDatabaseTimeline({ phone, ...props }: KindProps & { phone: PageHistoryPhoneLook }): ReactNode {
  const { display = {}, id } = props.view;
  const sources = viewDateSources((props.database.properties ?? []).map((property, position) => ({ ...property, position })));
  const start = sources.find((property) => property.id === display.timelineBy) ?? firstViewDateSource(sources);
  if (!start) return <ViewPropertyMissing view="timelineView" />;
  const end = sources.find((property) => property.id === display.timelineEndBy && property.id !== start.id);
  return <DatedTimeline key={id} {...props} start={start} end={end} moves={phone === "inline"} />;
}

function DatedTimeline({ database, view, rows, colorOf, workspaceId, start, end, moves }: KindProps & {
  start: PageHistoryDatabaseProperty; end: PageHistoryDatabaseProperty | undefined; moves: boolean;
}) {
  const { t } = useTranslation("common");
  useTextWidthsVersion();
  const scrollRef = useRef<HTMLDivElement>(null);
  const bars = useRef(new Map<string, HTMLElement>());
  const properties = database.properties ?? [];
  const display = view.display ?? {};
  const locale = activeDateLocale();
  const { zoom, keepOwnZoom } = useTimelineOwnZoom(timelineZoomOf(display), true, view.id ?? "");
  // The time in its middle, around which its window is drawn: now at first.
  const [middle, setMiddle] = useState(() => Date.now());
  const zoomMiddle = useZoomKeepsMiddle(zoom, () => middle, setMiddle);
  const anchor = useMemo(() => timelineAnchorFor(new Date(middle), zoom), [middle, zoom]);
  const range = useMemo(() => timelineRange(anchor, zoom), [anchor, zoom]);
  const step = range.stepMinutes ?? false;
  const [firstDay, setFirstDay] = useState(() => new Date(middle));
  const { column: todayIndex, offset: nowOffset } = useTimelineNow(anchor, range, locale);
  const nowShown = todayIndex >= 0 && todayIndex < range.rangeDays;
  const gridTemplate = timelineGridTemplate(range);
  const valueOf = (mark: PageHistoryRowMark, property: PageHistoryDatabaseProperty) => mark.row.values[property.id]?.value;
  // The hour zooms use clock intervals; the others keep calendar-day spans.
  const hours = (mark: PageHistoryRowMark) => {
    const from = moment(valueOf(mark, start));
    return from ? timelineHourSpan(from, end ? moment(valueOf(mark, end)) : endMoment(valueOf(mark, start)), range.stepMinutes) : null;
  };
  const { items: placed, away } = projectTimelineRows({
    anchor, rangeDays: range.rangeDays, rows, moments: range.hourly,
    column: (date, from) => timelineColumn(date, from, step),
    start: (mark) => range.hourly ? hours(mark)?.start ?? null : shownDate(valueOf(mark, start))?.date ?? null,
    end: (mark) => range.hourly ? hours(mark)?.end ?? null
      : end ? shownDate(valueOf(mark, end))?.date ?? null : shownEndDate(valueOf(mark, start))?.date ?? null,
  });
  // Moved, each dated row keeps its line, one dated past the window its arrow on it.
  const lanes = new Map(moves ? rows.filter((mark) => shownDate(valueOf(mark, start))).map((mark, lane) => [mark, lane]) : []);
  const items = placed.map((item) => ({ ...item, lane: lanes.get(item.row) ?? item.lane }));
  const laneCount = moves ? lanes.size : items.length;
  const firstSaturday = range.hourly ? -1 : range.days.slice(0, 7).findIndex((day) => day.getDay() === 6);
  const weekends = firstSaturday >= 0 ? {
    "--timeline-week": `${7 * range.dayWidth}px`, "--timeline-weekend": `${2 * range.dayWidth}px`,
    "--timeline-weekend-at": `${firstSaturday * range.dayWidth}px`,
  } as CSSProperties : undefined;
  // Its first day shown names its month, and its middle stays there under another zoom.
  const scrolled = (scroller: HTMLElement) => {
    const from = inlineScrolled(scroller) / range.dayWidth;
    const first = range.days[Math.max(0, Math.min(range.days.length - 1, Math.floor(from)))];
    if (first) setFirstDay((shown) => timelineHeadingDay(shown, first, zoom, locale));
    const center = timelineTimeAt(anchor, from + scroller.clientWidth / 2 / range.dayWidth, step);
    zoomMiddle.shown(center);
    return center;
  };
  useLayoutEffect(() => {
    const scroller = scrollRef.current;
    if (!scroller) return;
    const column = timelineColumn(new Date(middle), anchor, step), from = timelineColumnStart(anchor, column, step).getTime();
    const along = column + (middle - from) / (timelineColumnStart(anchor, column + 1, step).getTime() - from);
    scrollInlineTo(scroller, along * range.dayWidth - scroller.clientWidth / 2);
    if (moves) scrolled(scroller);
    // Placed as its window is drawn; the reader scrolls it after.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [anchor, range]);
  const pageIcons = display.showPageIcons !== false;
  const titleOf = (mark: PageHistoryRowMark) => rowTitle(mark.row, properties) || t("labels.untitled");
  const dateText = (date: Date) => timelineDateText(date, range.hourly ? "dateTime" : "date", locale);
  const markOf = (id: string) => rows.find((mark) => mark.row.id === id)!;
  // A row as its arrow reads it (TimelineOffRangeMarkers).
  const lined = <Item extends { row: PageHistoryRowMark }>(item: Item) => ({ ...item, row: { id: item.row.row.id } as Page,
    lane: lanes.get(item.row) ?? 0, depth: 0, hasChildren: false, childCount: 0 });
  return (
    <div className={`${sheet.timeline} ${styles.timeline}`}>
      {moves ? (
        <TimelineControls title={timelineHeadingLabel(firstDay, zoom, locale)} zoom={zoom} onZoom={keepOwnZoom} onToday={() => setMiddle(Date.now())}
          onStep={(direction) => {
            const scroller = scrollRef.current;
            if (scroller) setMiddle(timelineSteppedMiddle(scroller, direction, range.dayWidth, (columns) => timelineTimeAt(anchor, columns, step)));
          }} />
      ) : null}
      <div ref={scrollRef} className={sheet.timelineScroll} onScroll={moves ? (event) => {
        const center = scrolled(event.currentTarget);
        // Near an end of its window it is drawn again around the time in its middle.
        if (timelineNearsEnd(event.currentTarget) && timelineAnchorFor(new Date(center), zoom).getTime() !== anchor.getTime()) setMiddle(center);
      } : undefined}>
        <div className={`${sheet.timelineCanvas} ${styles.timelineCanvas}`} data-weekends={weekends ? "true" : undefined}
          style={{ width: range.windowWidth, minWidth: range.windowWidth, maxWidth: range.windowWidth, overflowX: "clip", ...weekends }}>
          {nowShown ? <div className={sheet.timelineToday} style={{ insetInlineStart: Math.floor(nowOffset) }} /> : null}
          <TimelineDayHeads days={range.days} monthSpans={timelineTopSpans(range.days, zoom, locale)} gridTemplate={gridTemplate}
            dayLabel={(day) => range.hourly ? timelineHourHead(day, locale, range.labelMinutes) : timelineDayLabel(day, zoom, locale)}
            dayLabelOnTick={timelineDayLabelsOnTick(zoom)} lineColumns={timelineLineColumns(zoom)} todayIndex={todayIndex}
            dayWidth={range.dayWidth} nowOffset={nowShown ? nowOffset : undefined} wholeDays={firstSaturday >= 0} />
          <div className={sheet.timelineLanes} style={{ gridTemplateColumns: gridTemplate, minHeight: `calc(${laneCount} * var(--timeline-lane))` }}>
            {moves ? (
              <TimelineOffRangeMarkers scrollRef={scrollRef} barElements={bars} items={items.map(lined)}
                away={away.map(lined)}
                onBringAway={(item, fromMiddle) => setMiddle(timelineTimeAt(anchor,
                  (item.side === "end" ? timelineColumn(item.end, anchor, step) + 1 : timelineColumn(item.start, anchor, step)) - fromMiddle / range.dayWidth, step))}
                layoutKey={`${anchor.getTime()}:${zoom}`} titleOf={(item) => titleOf(markOf(item.row.id))}
                dateOf={(item) => [...new Set([dateText(item.start), dateText(item.end)])].join(` ${rangeArrow()} `)} />
            ) : null}
            {items.map((item) => {
              const { style, ...marks } = marked(item.row, colorOf), id = item.row.row.id;
              const page = rowPage(item.row.row, workspaceId), title = titleOf(item.row), columns = item.last - item.first + 1;
              const narrow = timelineBarNarrow({ title, icon: pageIcons && barShowsPageIcon(page), values: 0, width: columns * range.dayWidth });
              return (
                <div key={id} className={styles.timelineMark} {...marks} style={{ ...style, gridRow: item.lane + 1 }}>
                  <div ref={(element) => { if (element) bars.current.set(id, element); else bars.current.delete(id); }}
                    className={`${sheet.timelineBar} ${styles.timelineBar}`} data-read-only="true" data-narrow={narrow ? "true" : undefined}
                    data-moment={columns < 1 ? "true" : undefined} style={{ gridColumn: `${item.first + 1} / span ${Math.max(1, columns)}` }}>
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

/** The live timeline's row over its days: the month they start in, its zoom, "‹", "오늘" and "›" (TimelineView). */
function TimelineControls({ title, zoom, onZoom, onToday, onStep }: {
  title: string; zoom: TimelineZoom; onZoom(zoom: TimelineZoom): void; onToday(): void; onStep(direction: 1 | -1): void;
}) {
  const { t } = useTranslation("timelineView");
  // The zoom picked shows at once, and its days are drawn past that frame.
  const [picked, setPicked] = useState<TimelineZoom | null>(null);
  const drawing = useRef<() => void>(undefined);
  const pick = (next: TimelineZoom) => {
    setPicked(next);
    drawing.current?.();
    drawing.current = afterNextPaint(() => { setPicked(null); onZoom(next); });
  };
  return (
    <div className={sheet.timelineToolbar} data-history-timeline-controls>
      <div className={sheet.timelineHeading}><div className={sheet.timelineTitle}>{title}</div></div>
      <div className={sheet.timelineControls}>
        <MenuSelect ariaLabel={t("timelineView:zoom.ariaLabel")} className={sheet.timelineZoomSelect} buttonClassName={sheet.timelineZoomButton}
          menuClassName={sheet.timelineZoomMenu} optionClassName={sheet.timelineZoomOption} menuSize={{ width: 180, maxHeight: 300, gap: 8 }}
          showCheck={false} value={picked ?? zoom} options={TIMELINE_ZOOMS.map((value) => ({ value, label: t(`timelineView:zoom.${value}`) }))}
          onChange={(value) => pick(value as TimelineZoom)} />
        <button type="button" aria-label={t("timelineView:toolbar.previousRange")} onClick={() => onStep(-1)}><ChevronLeft size="small" aria-hidden="true" /></button>
        <button type="button" onClick={onToday}>{t("timelineView:toolbar.today")}</button>
        <button type="button" aria-label={t("timelineView:toolbar.nextRange")} onClick={() => onStep(1)}><ChevronRight size="small" aria-hidden="true" /></button>
      </div>
    </div>
  );
}
