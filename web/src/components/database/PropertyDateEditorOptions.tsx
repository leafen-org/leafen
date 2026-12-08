import { SwitchInput } from "@/components/Switch";
import { type ReactNode, useEffect, useId, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ChevronRight, SheetChevronRight } from "@/icons/leafen";
import {
  allTimeZones, loadZoneCities, offsetShortName, readTimeZoneNamesAhead, recentTimeZones, timeZoneGroups, timeZoneRow, timeZoneShortName,
  type ZoneCities,
} from "./dateTimeZones";
import { shortTimeCounts24Hours } from "@/lib/dateWords";
import { DateEditorChoices, DateZoneChoices } from "./DateEditorChoices";
import { DateDraftTip, useRefusedText } from "./DateDraftTip";
import { CellMenuPortal } from "./PropertyCellMenu";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { PhoneSheet, PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import { PhoneSheetTick } from "./TablePropertyPhoneSheet";
import cellStyles from "./databaseSheet";
import styles from "./PropertyDateEditor.module.css";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";

export type DateEditorChoice = {
  value: string;
  label: string;
  /** Its words on the row once chosen, where they are shorter than the list's ("당일" for "당일 (오전 9:00)"). */
  current?: string;
  /** A second, grey line ("자정~오전 3시"). */
  description?: string;
  /** A line after it, as Notion parts "일" from the weekdays. */
  ruleAfter?: boolean;
};

/** The date property's formats, in the order Notion's date editor lists them (seen 2026-09-30). */
export const DATE_FORMATS = ["full", "short", "month_day_year", "day_month_year", "year_month_day", "relative"] as const;
export const TIME_FORMATS = ["hidden", "12", "24"] as const;

/**
 * The time format a date's row names: the one kept, or with none kept the one
 * its times show in — the language's short time, "24" where it counts 24 hours
 * ("17:00" in Japanese or German), else "12". Notion's row says 12 hours for
 * none in every language and shows no row in German, French and Hebrew; here
 * the row stays and names what the cells show, its choices the same.
 */
export function shownTimeFormat(timeFormat: string | undefined): string {
  return timeFormat || (shortTimeCounts24Hours() ? "24" : "12");
}

/**
 * A row of a desktop window that opens a list beside it: its label, its value
 * in grey and "›"; on a touch screen's date sheet the sheets' 18px "›"
 * (DateEditorSheet.module.css sets it 16 after the value).
 */
export function ChoiceRowButton({ rowRef, label, current, open, disabled, onOpen, data }: {
  rowRef: React.RefObject<HTMLButtonElement | null>;
  label: string;
  current: ReactNode;
  open: boolean;
  disabled?: boolean;
  onOpen: () => void;
  data?: Record<`data-${string}`, string>;
}) {
  const { touch } = useSidebarLayout(true);
  return (
    <button ref={rowRef} type="button" className={styles.choiceRow} disabled={disabled}
      aria-haspopup="listbox" aria-expanded={open} onClick={onOpen} {...data}>
      <span className={styles.choiceLabel}>{label}</span>
      <span className={styles.choiceValue}>{current}</span>
      {touch ? <SheetChevronRight size="page" className={styles.choiceChevron} aria-hidden="true" />
        : <ChevronRight size="tiny" className={styles.choiceChevron} />}
    </button>
  );
}

/**
 * A row of the date editor that opens a list of choices, as in Notion: its
 * label, its choice and a chevron.
 */
export function DateChoiceRow({ label, choices, selected, disabled, onChoose, data, width = 180 }: {
  label: string;
  /** Its list's width: Notion's formats 180, its reminders 250 (seen 2026-11-05). */
  width?: number;
  choices: readonly DateEditorChoice[];
  selected: string;
  disabled?: boolean;
  onChoose: (value: string) => void;
  data?: Record<`data-${string}`, string>;
}) {
  const [open, setOpen] = useState(false);
  const { touch } = useSidebarLayout(true);
  const rowRef = useRef<HTMLButtonElement>(null);
  const close = () => setOpen(false);
  const chosen = choices.find((choice) => choice.value === selected);
  const current = chosen?.current ?? chosen?.label ?? "";
  return (
    <>
      <ChoiceRowButton rowRef={rowRef} label={label} current={current} open={open} disabled={disabled}
        onOpen={() => setOpen(true)} data={data} />
      {/* A touch screen's list is a half sheet named for the row, the chosen one ticked, as Notion's phone
          sheets of choices (seen 2026-11-15 at 402pt). */}
      {open && touch ? (
        <PhoneSheet size="half" title={label} onClose={close} data={{ "data-date-choices": "" }}>
          <PhoneSheetGroup>
            {choices.map((choice) => (
              <PhoneSheetRow key={choice.value} label={choice.label} description={choice.description} more={false}
                value={choice.value === selected ? <PhoneSheetTick /> : undefined}
                onPress={() => { onChoose(choice.value); close(); }} data={{ "data-phone-choice": choice.value }} />
            ))}
          </PhoneSheetGroup>
        </PhoneSheet>
      ) : open && (
        <CellMenuPortal beside="row" triggerRef={rowRef} onClose={close} ariaLabel={label} className={styles.choiceMenu}
          backdropClassName={cellStyles.menuBackdrop} width={width}>
          {placed => <DateEditorChoices choices={choices} selected={selected} label={label} open={placed}
            onChoose={value => { onChoose(value); close(); }} />}
        </CellMenuPortal>
      )}
    </>
  );
}

/**
 * The date editor's time zone row: the zone's short name as it is now, and a
 * list to search by city, name or offset, as in Notion. Its name is today's,
 * whatever day the date is on, as Notion's row (seen 2026-11-29, today in
 * winter for New York: "EST" for 9:00 on July 15 in New York, "GMT+11" for
 * July 15 in Sydney, "GMT" for July 15 in London — the zone list's names too).
 */
export function DateZoneRow({ zone, offset = "", current, disabled, label: ownLabel, onChoose }: {
  /** The zone the date keeps its time in. */
  zone: string;
  /** The offset a time is written with instead of a zone, as ":00.000-04:00". */
  offset?: string;
  /** The reader's own zone. */
  current: string;
  disabled?: boolean;
  /** Its name where a screen names it otherwise, as an automation's schedule ("Timezone", Notion's). */
  label?: string;
  onChoose: (zone: string) => void;
}) {
  const { t, i18n } = useTranslation("propertyCell");
  const label = ownLabel ?? t("timeZone.label");
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const rowRef = useRef<HTMLButtonElement>(null);
  // The cities in the reader's language load with the editor, before the
  // list opens.
  const language = i18n.resolvedLanguage ?? i18n.language;
  const [cities, setCities] = useState<ZoneCities>({});
  useEffect(() => {
    let current = true;
    void loadZoneCities(language).then((loaded) => { if (current) setCities(loaded); });
    return () => { current = false; };
  }, [language]);
  // The zones' names are read past the row's first frame, so the list opens drawing from them.
  useEffect(() => readTimeZoneNamesAhead(), []);
  const rows = useMemo(() => {
    if (!open) return [];
    const now = new Date();
    return allTimeZones().map((candidate) => timeZoneRow(candidate, now, cities));
  }, [cities, open]);
  const groups = useMemo(() => open ? timeZoneGroups(rows, query, current, recentTimeZones(), cities) : [],
    [cities, current, open, query, rows]);
  const close = () => setOpen(false);
  return (
    <>
      <ChoiceRowButton rowRef={rowRef} label={label} current={offset ? offsetShortName(offset) : timeZoneShortName(zone)} open={open}
        disabled={disabled} onOpen={() => { setQuery(""); setOpen(true); }} data={{ "data-date-time-zone": zone }} />
      {open && (
        <CellMenuPortal beside="row" triggerRef={rowRef} onClose={close} ariaLabel={label} className={`${styles.choiceMenu} ${styles.zoneMenu}`}
          backdropClassName={cellStyles.menuBackdrop} width={342}>
          {placed => <DateZoneChoices groups={groups} zone={zone} offset={offset} query={query} onQuery={setQuery}
            open={placed} label={label} searchLabel={t("timeZone.search")}
            groupLabel={key => t(`timeZone.${key}`)} noneLabel={t("timeZone.none")}
            onChoose={value => { onChoose(value); close(); }} />}
        </CellMenuPortal>
      )}
    </>
  );
}

/**
 * A row of the date editor with a switch, as Notion's end date and include
 * time rows. The row and its switch are each a stop of the keys, as Notion's
 * (seen 2026-12-02 twice in a table cell's date window and once in a date
 * mention's: Tab goes onto the row, lit and ringed, then onto its switch,
 * ringed on its own track; Enter or Space on either turns it). The row's
 * press is a button holding its words, laid over the whole row
 * (switchRowPress), beside the switch and not around it, so neither control
 * holds the other; a press anywhere on the row turns it, as Notion's.
 */
export function DateSwitchRow({ label, checked, disabled, onChange }: {
  label: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div className={styles.switchRow} data-disabled={disabled ? "true" : undefined} data-date-switch-row="">
      <button type="button" className={styles.switchRowPress} aria-pressed={checked} disabled={disabled}
        onClick={() => onChange(!checked)}>
        <span className={styles.choiceLabel}>{label}</span>
      </button>
      <SwitchInput checked={checked} disabled={disabled} aria-label={label}
        onChange={(event) => onChange(event.target.checked)}
        onKeyDown={(event) => {
          if (!fieldEnter(event)) return;
          event.preventDefault();
          onChange(!checked);
        }} />
    </div>
  );
}

/**
 * One of the date editor's inputs for a day or a time: Enter or leaving it
 * takes what was typed, Escape puts back the date as it is. Text its commit
 * refuses (answers false) stays as typed, red with a tip by it (DateDraftTip).
 */
export function DateDraftInput({ label, value, iso, placeholder, autoFocus, data, active, onChange, onCommit, onReset }: {
  label: string;
  value: string;
  /** The day ("2026-11-15") or time ("14:30") a touch screen's own picker field shows. */
  iso?: string;
  placeholder?: string;
  autoFocus?: boolean;
  data: string;
  /** The end of a range being set, ringed. */
  active?: boolean;
  onChange: (next: string) => void;
  /** Takes the input's text: on Enter, as asked; on leaving it, as left; or the picked day or time given.
   *  False when the text reads as no day or time. */
  onCommit: (asked: boolean, picked?: string) => boolean | void;
  onReset: () => void;
}) {
  // Opened, its text is chosen to type over, as Notion's (seen 2026-11-02).
  const ref = useRef<HTMLInputElement>(null);
  const { touch } = useSidebarLayout(true);
  const refused = useRefusedText(value), tipId = useId();
  const commit = (asked: boolean) => refused.settle(onCommit(asked) !== false, value);
  useEffect(() => { if (autoFocus && !touch) ref.current?.select(); }, [autoFocus, touch]);
  // On a touch screen the field is the system's own date or time field: a press opens the phone's picker,
  // no keyboard, and a pick is written at once, as Notion's phone sheet "날짜" (seen 2026-11-15 on a Galaxy A90).
  if (touch && iso !== undefined) {
    return <input ref={ref} className={styles.input} type={data.endsWith("time") ? "time" : "date"} aria-label={label}
      value={iso} data-date-input={data} data-native-date="" data-active={active ? "true" : undefined}
      onChange={(event) => { if (event.target.value) onCommit(true, event.target.value); }} />;
  }
  return (
    <>
      <input ref={ref} className={styles.input} type="text" aria-label={label} autoFocus={autoFocus}
        placeholder={placeholder} value={value} data-date-input={data} data-active={active ? "true" : undefined}
        aria-invalid={refused.invalid || undefined} aria-describedby={refused.invalid ? tipId : undefined}
        onChange={(event) => { refused.typed(event.target.value); onChange(event.target.value); }} onBlur={() => commit(false)}
        onKeyDown={(event) => {
          if (imeComposing(event)) return;
          if (fieldEnter(event)) {
            event.preventDefault();
            commit(true);
          } else if (event.key === "Escape") {
            onReset();
          }
        }} />
      {refused.invalid ? <DateDraftTip id={tipId} field={ref} time={data.endsWith("time")} /> : null}
    </>
  );
}
