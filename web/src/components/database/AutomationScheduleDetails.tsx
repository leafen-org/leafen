import { useRef, useState, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import type { CalendarDate } from "@internationalized/date";
import { CountChevronDown, SidebarChevronDown } from "@/icons/leafen";
import { chosenTimeZone } from "@/lib/dateReminders";
import { useWeekStartDay } from "@/lib/displayPreferences";
import { civilDate, readCivilDate } from "@/lib/nativeDate";
import { NativeDateCalendar } from "@/lib/nativeDateCalendar";
import { databaseAutomationScheduleFrequencies } from "@/databaseAutomationWire.generated";
import { DateEditorChoices } from "./DateEditorChoices";
import { formatTime12 } from "./dateUtils";
import { CellMenuPortal } from "./PropertyCellMenu";
import { ScheduleEndList } from "./AutomationScheduleEndList";
import { ChoiceRowButton, DateZoneRow, type DateEditorChoice } from "./PropertyDateEditorOptions";
import { SCHEDULE_MIDNIGHT, scheduleEnding, scheduleIntervalCount, scheduleIntervalLimit, type ScheduleFrequency,
  type ScheduleTriggerDraft } from "./databaseAutomationPanelModel";
import { nextScheduleRunWhen, SCHEDULE_TIMES, SCHEDULE_WEEK, scheduleDayLabel, scheduleMissingField, scheduleTimeLabel, scheduleWeekdayName,
  scheduleUnitName, withMonthlyChoice, withScheduleUnit } from "./automationScheduleModel";
import cellStyles from "./databaseSheet";
import monthStyles from "./DateFilterEditor.module.css";
import editorStyles from "./PropertyDateEditor.module.css";
import styles from "./AutomationScheduleDetails.module.css";

type Picking = "unit" | "ordinal" | "weekday" | "time" | "start" | "end" | null;

function today() {
  return civilDate(new Date());
}

/**
 * A month to pick a day from, days before the earliest faint: Notion's month of its schedule's start and end, the
 * filter's (DateFilterEditor) — its month 3.5 in over 24px "‹ ›" side by side 4 short of the days' end in a 25 high
 * head, right over the days' heads, the days' 224 in the middle (seen 2026-12-08 in Chrome at 1440, dpr 1, two tabs).
 */
function DayCalendar({ value, min, label, autoFocus = false, onPick }: {
  value: string; min: string; label: string; autoFocus?: boolean; onPick(day: string): void;
}) {
  const { t } = useTranslation("propertyCell");
  const weekStart = useWeekStartDay();
  const chosen = readCivilDate(value);
  const earliest = readCivilDate(min);
  const [focused, setFocused] = useState<CalendarDate>(() => chosen ?? earliest ?? today());
  return (
    <NativeDateCalendar value={chosen} focusedValue={focused} onFocusChange={setFocused} weekStart={weekStart} label={label} autoFocus={autoFocus}
      previousLabel={t("prevMonth")} nextLabel={t("nextMonth")}
      classes={{ root: monthStyles.calendar, head: styles.calendarHead, title: monthStyles.month, nav: monthStyles.calendarNav,
        shift: monthStyles.shift, weekdays: cellStyles.dateWeekdays, grid: cellStyles.dateGrid, day: styles.day }}
      isSelected={(date) => Boolean(chosen && date.compare(chosen) === 0)}
      marker={(date) => ({ "data-past": earliest && date.compare(earliest) < 0 ? "true" : undefined })}
      onPick={(date) => { if (!earliest || date.compare(earliest) >= 0) onPick(date.toString()); }} />
  );
}

/** A month beside its row to pick a day from, 268 wide, the month 22 in all round, as Notion's (seen 2026-12-08 at 1440,
 * dpr 1, two tabs: 268 by 293). */
function DayMenu({ rowRef, value, min, label, onPick, onClose }: {
  rowRef: RefObject<HTMLElement | null>; value: string; min: string; label: string; onPick(day: string): void; onClose(): void;
}) {
  return (
    <CellMenuPortal beside="row" triggerRef={rowRef} onClose={onClose} ariaLabel={label} className={`${editorStyles.choiceMenu} ${styles.calendar}`}
      backdropClassName={cellStyles.menuBackdrop} width={268}>
      <DayCalendar value={value} min={min} label={label} autoFocus onPick={onPick} />
    </CellMenuPortal>
  );
}

/** A short list right under its chip or beside its row's end, the chosen one ticked, as Notion's (seen 2026-12-08 at 1440,
 * dpr 1, two tabs: "일 ⌄", "1일 ⌄" and "일 ⌄"'s lists at their chips' foot). */
function ChoiceMenu({ anchorRef, beside = false, label, choices, selected, width, tall = false, monthDays = false, lightFirst = false, onPick,
  onClose }: {
  anchorRef: RefObject<HTMLElement | null>; beside?: boolean; label: string; choices: DateEditorChoice[]; selected: string; width: number;
  /** A long list, cut at Notion's 250px. */
  tall?: boolean;
  /** A month's days or weeks, cut at Notion's 255px instead. */
  monthDays?: boolean;
  /** Opens with its first row lit, not its chosen one (DateEditorChoices). */
  lightFirst?: boolean;
  onPick(value: string): void; onClose(): void;
}) {
  return (
    <CellMenuPortal beside={beside && "row"} gap={0} triggerRef={anchorRef} onClose={onClose} ariaLabel={label} scroll={!tall}
      className={`${editorStyles.choiceMenu} ${styles.list}${tall ? ` ${styles.tall}` : ""}${monthDays ? ` ${styles.monthDays}` : ""}`}
      backdropClassName={cellStyles.menuBackdrop} width={width}>
      {(placed) => <DateEditorChoices choices={choices} selected={selected} label={label} open={placed} lightFirst={lightFirst}
        onChoose={(value) => { onPick(value); onClose(); }} />}
    </CellMenuPortal>
  );
}

/**
 * A recurring trigger's details on a desktop, as Notion's (seen 2026-10-25
 * at 1280px): a 260px window right under its "주기" chip (seen 2026-12-08 at
 * 1440, dpr 1, two tabs: at the chip's foot) with the schedule's
 * fields, wider for a longer line (widestLine; seen 2026-11-19: 313 and 329
 * for a longer "시작 시간" and time zone). A press on its bare part ("매", "다음 주기:", a line) takes the focus out of
 * its "매" field to the window, and the ending's list's out of its count, as Notion's (seen 2026-12-08); a phone's sheet
 * (PhoneScheduleSheet), holding the same draft, leaves it already.
 */
export function AutomationScheduleDetails({ draft, readOnly, chipRef, onChange, onClose }: {
  draft: ScheduleTriggerDraft;
  readOnly: boolean;
  chipRef: RefObject<HTMLElement | null>;
  onChange(draft: ScheduleTriggerDraft): void;
  onClose(): void;
}) {
  const { t } = useTranslation("databaseView");
  return (
    <CellMenuPortal triggerRef={chipRef} onClose={onClose} ariaLabel={t("databaseView:scheduleFrequency")}
      className={`${editorStyles.choiceMenu} ${styles.details}`} backdropClassName={cellStyles.menuBackdrop} width={260} gap={0} widestLine scroll={false}
      focusFirst={false} bareTakesFocus>
      <ScheduleDetailsFields draft={draft} readOnly={readOnly} onChange={onChange} />
    </CellMenuPortal>
  );
}

/**
 * A desktop schedule's fields, as Notion's: "매 [1] [일 ⌄]", a week's days
 * as circles, a month's "지정 날짜 [1일 ⌄] [일 ⌄]", "시간" with its list
 * beside, a line, "시작 시간" with a month beside, "종료일" (없음, 실행
 * 횟수 [N], 특정 날짜 ›), "시간대", what its owner adds under a line (a
 * template's "반복 취소", seen 2026-10-30), and under a line "다음 주기:" and
 * when — or, when it has no run left, a note in red that it will never
 * run, and while "매" holds no count, "필수 필드 누락" in red. In a window
 * with the class `details`.
 */
export function ScheduleDetailsFields({ draft, readOnly, onChange, children, keepsWidth = false }: {
  draft: ScheduleTriggerDraft;
  readOnly: boolean;
  onChange(draft: ScheduleTriggerDraft): void;
  children?: ReactNode;
  /** Its window keeps its width, so a red note longer than it wraps (a template's "반복 편집"); else the window widens for it. */
  keepsWidth?: boolean;
}) {
  const { t } = useTranslation(["databaseView", "propertyCell"]);
  const [picking, setPicking] = useState<Picking>(null);
  const unitRef = useRef<HTMLButtonElement>(null), ordinalRef = useRef<HTMLButtonElement>(null), weekdayRef = useRef<HTMLButtonElement>(null);
  const timeRef = useRef<HTMLButtonElement>(null), startRef = useRef<HTMLButtonElement>(null), endRef = useRef<HTMLButtonElement>(null);
  const update = (change: Partial<ScheduleTriggerDraft>) => onChange({ ...draft, ...change });
  const close = () => setPicking(null);
  const byWeekday = draft.frequency === "monthly" && draft.monthlyBy === "weekday";
  const toggleDay = (weekday: number) => {
    const chosen = draft.weekdays.includes(weekday);
    // A week runs on one day at least.
    if (chosen && draft.weekdays.length === 1) return;
    update({ weekdays: chosen ? draft.weekdays.filter((day) => day !== weekday) : [...draft.weekdays, weekday].sort((left, right) => left - right) });
  };
  // A unit's thin "⌄" and a month's filled one, each trimmed to its glyph, 14 high, as Notion's (seen 2026-12-08 in Chrome at
  // 1440, dpr 1, two tabs: 8.64 and 8.88 across) and its phone sheet's at 16 (PhoneAutomationSchedule).
  const chip = (ref: RefObject<HTMLButtonElement | null>, key: Exclude<Picking, null>, label: string) => (
    <button ref={ref} type="button" className={styles.chip} disabled={readOnly} aria-haspopup="listbox" aria-expanded={picking === key}
      onClick={() => setPicking(key)} data-schedule-chip={key}>
      {label}{key === "unit" ? <CountChevronDown size="tiny" trim aria-hidden="true" /> : <SidebarChevronDown size="tiny" trim aria-hidden="true" />}
    </button>
  );
  const row = (ref: RefObject<HTMLButtonElement | null>, key: Exclude<Picking, null>, label: string, value: string) => (
    <ChoiceRowButton rowRef={ref} label={label} current={value} open={picking === key} disabled={readOnly}
      onOpen={() => setPicking(key)} data={{ "data-schedule-row": key }} />
  );
  const when = nextScheduleRunWhen(t, draft);
  const ending = scheduleEnding(draft);
  const endLabel = ending === "count" ? t("databaseView:scheduleEndAfterRunsValue", { count: Number(draft.endsAfter) })
    : ending === "date" ? scheduleDayLabel(draft.endsOn) : t("databaseView:scheduleEndNone");
  // "ab", "0" or nothing in "매" stays as typed, red while typed in (blue while empty), and is read as missing, as Notion's
  // (seen 2026-12-08 at 1440 and on the A90, in two tabs each).
  const intervalRefused = draft.interval !== "" && scheduleIntervalCount(draft) === null;
  return (
    <>
      <div className={styles.every} data-schedule-row="every">
        <span>{t("databaseView:scheduleEveryLabel")}</span>
        <span className={styles.controls}>
          {/* A text field, as Notion's (seen 2026-12-08 at 1440 and on the A90): nothing typed refused but past the unit's
              longest count — Notion's two characters for every unit; a day's three, as its 365 still take; left as typed
              (scheduleIntervalCount). */}
          <input className={styles.interval} maxLength={String(scheduleIntervalLimit(draft.frequency)).length} value={draft.interval}
            readOnly={readOnly} data-schedule-interval data-refused-typing aria-invalid={intervalRefused || undefined}
            aria-label={t(`databaseView:scheduleEvery.${draft.frequency}`)}
            onChange={(event) => update({ interval: event.currentTarget.value })} />
          {chip(unitRef, "unit", scheduleUnitName(t, draft.frequency, draft.interval))}
        </span>
      </div>
      {draft.frequency === "weekly" ? (
        <div className={styles.days} role="group" aria-label={t("databaseView:scheduleOnDays")}>
          {SCHEDULE_WEEK.map((weekday) => (
            <button key={weekday} type="button" className={styles.circle} aria-pressed={draft.weekdays.includes(weekday)} disabled={readOnly}
              aria-label={scheduleWeekdayName(weekday, "long")} data-selected={draft.weekdays.includes(weekday) || undefined} data-schedule-day={weekday}
              onClick={() => toggleDay(weekday)}>
              {t(`databaseView:scheduleWeekdayShort.${weekday}`)}
            </button>
          ))}
        </div>
      ) : null}
      {draft.frequency === "monthly" ? (
        <div className={styles.on} data-schedule-row="on">
          <span>{t("databaseView:scheduleMonthlyOnLabel")}</span>
          <span className={styles.controls}>
            {chip(ordinalRef, "ordinal", byWeekday ? t(`databaseView:scheduleWeekOrdinal.${draft.monthWeek || "1"}`)
              : t("databaseView:scheduleMonthDayOrdinal", { day: draft.monthDay || "1" }))}
            {chip(weekdayRef, "weekday", byWeekday ? scheduleWeekdayName(Number(draft.monthWeekday), "long") : t("databaseView:scheduleMonthDayWord"))}
          </span>
        </div>
      ) : null}
      {row(timeRef, "time", t("databaseView:scheduleTime"), scheduleTimeLabel(t, draft.time))}
      <div className={styles.rule} role="separator" />
      {row(startRef, "start", t("databaseView:scheduleStartLabel"), scheduleDayLabel(draft.startsOn))}
      {row(endRef, "end", t("databaseView:scheduleEndsOn"), endLabel)}
      <DateZoneRow zone={draft.timeZone} current={chosenTimeZone()} disabled={readOnly} label={t("databaseView:scheduleTimeZone")} onChoose={(timeZone) => update({ timeZone })} />
      {children ? <><div className={styles.rule} role="separator" />{children}</> : null}
      <div className={styles.rule} role="separator" />
      {/* "매" holding no count: "필수 필드 누락" in red where its next run was, as Notion's (seen 2026-12-08 at 1440: 12px, #e56458). */}
      {scheduleMissingField(draft) ? <p className={styles.never} role="status" data-wraps={keepsWidth || undefined} data-schedule-missing>{t("databaseView:scheduleMissingField")}</p>
        : when ? (
        <p className={styles.next} data-schedule-next>
          <span>{t("databaseView:scheduleNextLabel")}</span>
          <span>{when}</span>
        </p>
      ) : <p className={styles.never} role="status" data-wraps={keepsWidth || undefined} data-schedule-never>{t("databaseView:scheduleNeverRuns")}</p>}
      {picking === "unit" ? (
        <ChoiceMenu anchorRef={unitRef} label={t("databaseView:scheduleFrequency")} width={180} selected={draft.frequency} onClose={close}
          choices={databaseAutomationScheduleFrequencies.map((frequency) => ({ value: frequency, label: scheduleUnitName(t, frequency, draft.interval) }))}
          onPick={(frequency) => onChange(withScheduleUnit(draft, frequency as ScheduleFrequency))} />
      ) : null}
      {picking === "ordinal" ? (
        <ChoiceMenu anchorRef={ordinalRef} label={t("databaseView:scheduleMonthlyOnLabel")} width={180} tall monthDays onClose={close}
          selected={byWeekday ? draft.monthWeek || "1" : draft.monthDay || "1"}
          // The weeks' "마지막" stands under a line of its own, as Notion's (seen 2026-12-08 at 1440, dpr 1: 180 by 160).
          choices={byWeekday ? ["1", "2", "3", "4", "5"].map((week) => ({ value: week, label: t(`databaseView:scheduleWeekOrdinal.${week}`),
            ruleAfter: week === "4" }))
            : Array.from({ length: 31 }, (_, index) => String(index + 1)).map((day) => ({ value: day, label: t("databaseView:scheduleMonthDayOrdinal", { day }) }))}
          onPick={(value) => update(byWeekday ? { monthWeek: value } : { monthDay: value })} />
      ) : null}
      {picking === "weekday" ? (
        <ChoiceMenu anchorRef={weekdayRef} label={t("databaseView:scheduleWeekday")} width={180} tall onClose={close}
          selected={byWeekday ? draft.monthWeekday : "day"}
          choices={[{ value: "day", label: t("databaseView:scheduleMonthDayWord"), ruleAfter: true },
            ...[0, 1, 2, 3, 4, 5, 6].map((weekday) => ({ value: String(weekday), label: scheduleWeekdayName(weekday, "long") }))]}
          onPick={(value) => update(withMonthlyChoice(draft, value))} />
      ) : null}
      {picking === "time" ? (
        <ChoiceMenu anchorRef={timeRef} beside label={t("databaseView:scheduleTime")} width={180} tall lightFirst selected={draft.time} onClose={close}
          choices={[{ value: SCHEDULE_MIDNIGHT, label: t("databaseView:scheduleMidnight"), description: t("databaseView:scheduleMidnightWindow") },
            ...SCHEDULE_TIMES.map((time) => ({ value: time, label: formatTime12(time) }))]}
          onPick={(time) => update({ time })} />
      ) : null}
      {picking === "start" ? (
        <DayMenu rowRef={startRef} value={draft.startsOn} min={today().toString()} label={t("databaseView:scheduleStartLabel")} onClose={close}
          onPick={(startsOn) => { update({ startsOn, endsOn: draft.endsOn && draft.endsOn < startsOn ? "" : draft.endsOn }); close(); }} />
      ) : null}
      {picking === "end" ? (
        <ScheduleEndList draft={draft} triggerRef={endRef} onUpdate={update} onClose={close}
          calendar={ending === "date" ? (
            <DayCalendar value={draft.endsOn} min={today().toString()} label={t("databaseView:scheduleEndOnDate")}
              onPick={(endsOn) => update({ ending: "date", endsOn })} />
          ) : null} />
      ) : null}
    </>
  );
}
