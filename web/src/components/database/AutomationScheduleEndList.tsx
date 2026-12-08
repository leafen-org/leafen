import { useEffect, useId, useRef, useState, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode,
  type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { CheckIcon, ChevronDown, ChevronRight } from "@/icons/leafen";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { isTypedLetter } from "@/lib/menuKeyboard";
import { civilDate } from "@/lib/nativeDate";
import { databaseAutomationBounds } from "@/databaseAutomationWire.generated";
import { CellMenuPortal } from "./PropertyCellMenu";
import { scheduleCount, scheduleEnding, type ScheduleTriggerDraft } from "./databaseAutomationPanelModel";
import { scheduleDayLabel } from "./automationScheduleModel";
import cellStyles from "./databaseSheet";
import editorStyles from "./PropertyDateEditor.module.css";
import styles from "./AutomationScheduleDetails.module.css";

type Ending = "none" | "count" | "date";
const ENDINGS: readonly Ending[] = ["none", "count", "date"];

/**
 * "실행 횟수"'s field in the ending's list: what is typed stays as typed, its count kept only while it is one from 1
 * to 999 (scheduleCount), ringed red while typed in holding another; the list closed and opened again shows the kept
 * count, as Notion's (seen 2026-12-08 at 1440 and on the A90, in two tabs each). A press in it is its own, not its row's.
 */
function RunsField({ runs, label, onRuns }: { runs: string; label: string; onRuns(runs: string): void }) {
  const [text, setText] = useState(runs);
  const refused = text !== "" && scheduleCount(text, databaseAutomationBounds.scheduleMaxRuns) === null;
  return (
    <input className={styles.interval} maxLength={3} value={text} data-schedule-runs aria-label={label} aria-invalid={refused || undefined}
      data-refused-typing onClick={(event) => event.stopPropagation()}
      onChange={(event) => {
        const typed = event.currentTarget.value, count = scheduleCount(typed, databaseAutomationBounds.scheduleMaxRuns);
        setText(typed);
        if (count !== null) onRuns(String(count));
      }} />
  );
}

/**
 * A schedule's ending, its list beside its "종료일" row: 없음, 실행 횟수 [N] and 특정 날짜 ›, a line between every two,
 * the day's month under them while it is the ending (`calendar`). Every pick leaves the list open, as Notion's (seen
 * 2026-12-08 in Chrome at 1440, two tabs): it closes on a press outside.
 *
 * Its keys are Notion's (seen 2026-12-08 in Chrome at 1440, dpr 1, in two tabs at different times, judged by the screen
 * after each key with no script before it): the list holds the focus as it opens and as a press on its bare part takes
 * it out of the count, its chosen row lit; a letter rings the lit row; ↓ and ↑ light the next and the one before, round
 * from the last to the first, "특정 날짜" lit grey with no ring; Enter picks the lit row; Tab and Shift+Tab go round
 * the list itself, the count while it shows, and "특정 날짜" — the one row that takes the focus, ringed there — the lit
 * row then grey alone. The pointer moving onto a row lights it, ringed while the keys led last; a press lets the ring go.
 */
export function ScheduleEndList({ draft, triggerRef, calendar, onUpdate, onClose }: {
  draft: ScheduleTriggerDraft;
  triggerRef: RefObject<HTMLElement | null>;
  /** The chosen day's month, while the ending is a day. */
  calendar: ReactNode;
  onUpdate(change: Partial<ScheduleTriggerDraft>): void;
  onClose(): void;
}) {
  const { t } = useTranslation("databaseView");
  const ending = scheduleEnding(draft);
  const menuRef = useRef<HTMLDivElement>(null);
  const [lit, setLit] = useState<Ending>(ending);
  const [ringed, setRinged] = useState(false);
  const [holds, setHolds] = useState(false);
  const pointerRow = useRef<Ending | null>(null);
  const ids = useId();
  const pick = (key: Ending) => {
    if (key === "none") onUpdate({ ending: "none", endsOn: "" });
    // "실행 횟수" counts from 1, as Notion's; its count stays for it again, the day goes (scheduleEnding).
    else if (key === "count") onUpdate({ ending: "count", endsOn: "", endsAfter: draft.endsAfter || "1" });
    // The day is a week from today at first, set at once, with its month under it, as Notion's (seen 2026-10-30).
    else onUpdate({ ending: "date", endsOn: ending === "date" ? draft.endsOn : civilDate(new Date()).add({ days: 7 }).toString() });
  };
  const onKeyDown = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    if (event.target !== menuRef.current || event.altKey || event.ctrlKey || event.metaKey) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const at = ENDINGS.indexOf(lit);
      setLit(ENDINGS[(at + (event.key === "ArrowDown" ? 1 : ENDINGS.length - 1)) % ENDINGS.length]);
      setRinged(true);
    } else if (fieldEnter(event)) {
      event.preventDefault();
      pick(lit);
    } else if (event.key === " ") {
      event.preventDefault();
    } else if (isTypedLetter(event) || event.key === "Backspace" || event.key === "Delete") {
      setRinged(true);
    }
  };
  // Tab goes round the list's own stops, before the window's focus scope sees it.
  const onKeyDownCapture = (event: ReactKeyboardEvent<HTMLDivElement>) => {
    const menu = menuRef.current;
    if (event.key !== "Tab" || event.altKey || event.ctrlKey || event.metaKey || !menu) return;
    const stops = [menu, ...menu.querySelectorAll<HTMLElement>("[data-schedule-runs], [data-schedule-end='date']")];
    const at = stops.indexOf(event.target as HTMLElement);
    if (at < 0) return;
    event.preventDefault();
    event.stopPropagation();
    const next = stops[(at + (event.shiftKey ? stops.length - 1 : 1)) % stops.length];
    next.focus({ preventScroll: true });
    // The count comes with what it holds chosen, as a field the browser's own Tab reaches.
    if (next instanceof HTMLInputElement) next.select();
  };
  const row = (key: Ending, label: string) => {
    const props = {
      id: `${ids}-${key}`, role: "menuitemradio", "aria-checked": ending === key, className: styles.endRow, "data-schedule-end": key,
      "data-focused": lit === key ? "true" : undefined, "data-focus-visible": ringed && holds && lit === key && key !== "date" ? "true" : undefined,
      // The pointer moving onto a row lights it, a ring staying where the keys gave one; moving within the row it is
      // on leaves a light the keys moved away where they put it.
      onPointerMove: (event: ReactPointerEvent) => {
        if (!event.movementX && !event.movementY || pointerRow.current === key) return;
        pointerRow.current = key;
        setLit(key);
      },
      onPointerLeave: () => { pointerRow.current = null; },
      onClick: () => { setLit(key); pick(key); },
    } as const;
    const content = <>
      <span className={styles.endLabel}>{label}</span>
      {key === "count" && ending === "count" && draft.endsAfter ? (
        <RunsField runs={draft.endsAfter} label={t("scheduleEndAfterRuns")} onRuns={(endsAfter) => onUpdate({ endsAfter })} />
      ) : null}
      {key === "date" && ending === "date" ? <span className={styles.endValue}>{scheduleDayLabel(draft.endsOn)}</span> : null}
      {key !== "date" ? ending === key ? <CheckIcon size="small" aria-hidden="true" /> : null
        : ending === "date" ? <ChevronDown size="tiny" className={editorStyles.choiceChevron} aria-hidden="true" />
          : <ChevronRight size="tiny" className={editorStyles.choiceChevron} aria-hidden="true" />}
    </>;
    // "특정 날짜" is a button of its own, the others the list's rows, which a press leaves the focus on the list.
    return key === "date" ? <button type="button" {...props}>{content}</button> : <div {...props}>{content}</div>;
  };
  return (
    <CellMenuPortal beside="row" triggerRef={triggerRef} onClose={onClose} ariaLabel={t("scheduleEndsOn")}
      className={`${editorStyles.choiceMenu} ${styles.endWindow}`} backdropClassName={cellStyles.menuBackdrop} width={255} bareTakesFocus
      focusFirst={false}>
      {(placed) => <>
        <FocusOnPlaced placed={placed} target={menuRef} />
        {/* 255 wide, its rows 247, and a line between every two of its rows, 37 apart, as Notion's (seen 2026-12-08 in
            Chrome at 1440, dpr 1, two tabs: rows at 4, 41 and 78 in a 255 by 110 window, lines 12px in from its sides). */}
        <div ref={menuRef} role="menu" tabIndex={-1} aria-label={t("scheduleEndsOn")} className={styles.endMenu} data-native-menu
          aria-activedescendant={holds ? `${ids}-${lit}` : undefined} onKeyDown={onKeyDown} onKeyDownCapture={onKeyDownCapture}
          onPointerDown={() => setRinged(false)}
          onFocus={(event) => setHolds(event.target === menuRef.current)}
          onBlur={(event) => { if (event.target === menuRef.current) setHolds(false); }}>
          {row("none", t("scheduleEndNone"))}
          <div className={styles.rule} role="separator" />
          {row("count", t("scheduleEndAfterRuns"))}
          <div className={styles.rule} role="separator" />
          {row("date", t("scheduleEndOnDate"))}
        </div>
        {calendar ? <div className={styles.calendar}>{calendar}</div> : null}
      </>}
    </CellMenuPortal>
  );
}

/** The list takes the focus once its window is placed, as Notion's holds it as it opens. */
function FocusOnPlaced({ placed, target }: { placed: boolean; target: RefObject<HTMLElement | null> }) {
  const done = useRef(false);
  useEffect(() => {
    if (!placed || done.current) return;
    done.current = true;
    target.current?.focus({ preventScroll: true });
  }, [placed, target]);
  return null;
}
