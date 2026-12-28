import { useContext, useEffect, useRef, useState } from "react";
import { AlarmIcon, CalendarIcon, CheckIcon, InfinityIcon, VerificationExpiredIcon, VerifiedIcon, X } from "@/icons/leafen";
import { useTranslation } from "react-i18next";
import { getLocalTimeZone, today, type CalendarDate } from "@internationalized/date";
import { activeDateLocale } from "@/lib/i18n";
import type { DbProperty } from "@/lib/types";
import { useWeekStartDay } from "@/lib/displayPreferences";
import { NativeDateCalendar } from "@/lib/nativeDateCalendar";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { fieldEnter, fieldEscape } from "@/lib/fieldKeyBoundary";
import { useRedrawAt } from "@/lib/useRedrawAt";
import { verificationDays, verificationEnd, verificationEndIn } from "@/lib/verificationEnd";
import { unverifiedPropertyValue, verificationPropertySummary, verificationPropertyValue, verifiedPropertyValue } from "./structuredPropertyValues";
import { CellMenuPortal, CellPickerHostContext } from "./PropertyCellMenu";
import { parseDateDraftIn } from "./dateUtils";
import { personLabel } from "./people";
import { restoreFocusUnlessChosen } from "./tableCellKeys";
import { readOnlyStop, useCellReadOnly } from "./cellReadOnly";
import { useHoverTip } from "@/components/IconTipButton";
import { verificationValueTip } from "./VerificationValueTip";
import styles from "./databaseSheet";
import editorStyles from "./PropertyDateEditor.module.css";
import menuStyles from "./VerificationCellMenu.module.css";

// A verification property's cell, with its menu's lengths and day picker.

// Longest first, each with the day it ends.
const VERIFICATION_PRESET_DAYS = [90, 30, 7] as const;

export function VerificationCell({ prop, value, currentUserId, onCommit }: {
  prop: DbProperty;
  value: unknown;
  currentUserId?: string | null;
  onCommit: (value: unknown) => void;
}) {
  const { t } = useTranslation(["propertyCell", "tableView", "topBar", "wikiView"]);
  const [open, setOpen] = useState(false);
  const readOnly = useCellReadOnly();
  // Its "날짜 선택" window, what is typed in it and the day its calendar stands on: each opening starts at the list anew,
  // whatever closed it — Escape, a press elsewhere, a choice — and wherever it stood.
  const [picking, setPicking] = useState(false);
  const [typed, setTyped] = useState("");
  const [focusedDay, setFocusedDay] = useState<CalendarDate | null>(null);
  const weekStart = useWeekStartDay();
  usePeopleDirectoryRevision();
  const host = useContext(CellPickerHostContext);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  // A length or day chosen leaves the focus on nothing, the cell unchosen; Escape gives it back to the cell.
  const chose = useRef(false);
  // "날짜 선택" holds the focus in its window, on no field, so a key typed lands nowhere.
  useEffect(() => { if (picking) menuRef.current?.focus({ preventScroll: true }); }, [picking]);
  const labels = {
    verified: t("tableView:verified"),
    expired: t("topBar:expired"),
    verifiedUntil: (date: string) => t("tableView:verifiedUntil", { date }),
    expiredAgo: (ago: string) => t("tableView:verificationExpiredAgo", { ago }),
  };
  // The day a verification for so many days ends: its year only when not this one ("12월 3일", "2027년 2월 1일").
  const endsOn = (days: number) => {
    const end = new Date();
    end.setDate(end.getDate() + days);
    return end.toLocaleDateString(activeDateLocale(), { month: "long", day: "numeric",
      ...(end.getFullYear() !== new Date().getFullYear() ? { year: "numeric" } : {}) });
  };
  const current = verificationPropertyValue(value);
  const currentState = current?.state ?? "unverified";
  useRedrawAt(currentState === "verified" ? current?.date?.end : null);
  // The blue seal of a page verified, a dashed one once that ran out.
  const mark = currentState === "verified" ? <VerifiedIcon size="small" weight="fill" className={styles.verifiedBadge} aria-hidden="true" />
    : currentState === "expired" ? <VerificationExpiredIcon size="small" className={`${styles.verifiedBadge} ${styles.verificationExpired}`} aria-hidden="true" />
    : null;
  // Who verified it and on which day, at the foot of the menu.
  const verifier = typeof current?.verified_by === "string" ? personLabel(current.verified_by, currentUserId ?? undefined, false) : "";
  const verifiedOn = current?.date && typeof current.date === "object" && current.date.start
    ? new Date(current.date.start).toLocaleDateString(activeDateLocale(), { year: "numeric", month: "long", day: "numeric" }) : "";
  // The length it was verified for is ticked: indefinitely, or a preset's days from
  // when it was verified; a day picked is none of them, and one that ran out has none.
  const chosen = (() => {
    if (currentState !== "verified" || !current?.date || typeof current.date !== "object") return null;
    if (!current.date.end) return "indefinite";
    const length = verificationDays(current.date.start, current.date.end);
    return VERIFICATION_PRESET_DAYS.find((days) => days === length) ?? null;
  })();
  const tick = <CheckIcon size="small" className={styles.verificationTick} aria-hidden="true" />;
  // Who verified it and for how long, centred 6px under the value while the pointer rests on it (VerificationValueTip).
  const valueTip = useHoverTip();
  const ariaLabel = t("propertyCell:edit", { name: prop.name });

  function opens() {
    chose.current = false;
    setTyped("");
    setPicking(false);
    setFocusedDay(null);
    setOpen((current) => !current && !readOnly);
  }

  function close() {
    setOpen(false);
    restoreFocusUnlessChosen(triggerRef.current);
  }

  function commit(next: unknown) {
    onCommit(next);
    chose.current = true;
    setOpen(false);
  }

  // Tomorrow is the first day it can end on; today and before can't be picked.
  const firstDay = () => { const day = new Date(); day.setHours(0, 0, 0, 0); day.setDate(day.getDate() + 1); return day; };
  // Until the day chosen begins, as every verification ends (verificationEnd): it reads "… 6일까지".
  function verifyUntilDay(day: Date) {
    verify(verificationEnd(day));
  }

  // A verification runs from now until a time or indefinitely, as a
  // page is verified, the same value its page's "인증됨" menu writes.
  function verify(end: Date | null) {
    commit(verifiedPropertyValue(end, currentUserId));
  }

  function verifyForDays(days: number) {
    verify(verificationEndIn(days));
  }

  return (
    <div className={styles.verificationCell} data-structured-property="verification">
      <button
        ref={triggerRef}
        type="button"
        className={styles.numberDisplay}
        aria-label={ariaLabel}
        aria-haspopup="dialog"
        aria-expanded={open}
        {...readOnlyStop(readOnly)}
        onClick={opens}
        onMouseEnter={(event) => { if (!open) valueTip.enter(event.currentTarget, verificationValueTip(value, verifier)); }}
        onMouseLeave={valueTip.leave}
      >
        {mark}
        {verificationPropertySummary(value, labels)}
      </button>
      {valueTip.tip}
      {open && !readOnly && (
        <CellMenuPortal
          triggerRef={triggerRef}
          onClose={() => setOpen(false)}
          shouldRestoreFocus={() => !chose.current}
          popoverRef={menuRef}
          bareTakesFocus
          ariaLabel={ariaLabel}
          className={picking ? `${styles.selectMenu} ${menuStyles.window}` : `${styles.selectMenu} ${menuStyles.menu} ${menuStyles.window}`}
          // 265px over a narrower column, so "… 까지 인증 유효" stays on one line.
          width={265}
          backdropClassName={styles.menuBackdrop}
          scroll={false}
          // Over its cell, from the cell's top left, as the "페이지 인증" menu and a value's
          // other editors; from the chosen rows' bar, under its button, as a date's window.
          cover={!host}
          under={host !== null}
          rise
          onKeyDown={(event) => {
            if (!fieldEscape(event)) return;
            event.preventDefault();
            close();
          }}
        >
          {picking ? (
            // "날짜 선택": a day from tomorrow on ends it; a day before
            // typed closes it unchanged.
            <div className={styles.verificationPick} data-verification-calendar>
              <input className={styles.verificationDayInput} value={typed} placeholder={t("wikiView:verifyPickDate")}
                aria-label={t("wikiView:verifyPickDate")} onChange={(event) => setTyped(event.currentTarget.value)}
                onKeyDown={(event) => {
                  if (!fieldEnter(event)) return;
                  const day = parseDateDraftIn(typed);
                  if (!day) return;
                  if (day.getTime() >= firstDay().getTime()) verifyUntilDay(day);
                  else close();
                }} />
              <NativeDateCalendar value={null} focusedValue={focusedDay ?? today(getLocalTimeZone())} onFocusChange={setFocusedDay}
                weekStart={weekStart} label={t("wikiView:verifyPickDate")} previousLabel={t("propertyCell:prevMonth")} nextLabel={t("propertyCell:nextMonth")}
                min={today(getLocalTimeZone()).add({ days: 1 })}
                classes={{ head: editorStyles.calendarHead, weekdays: styles.dateWeekdays, grid: styles.dateGrid }}
                onPick={(picked) => verifyUntilDay(new Date(picked.year, picked.month - 1, picked.day))} />
            </div>
          ) : (
          <div className={`${styles.selectList} ${menuStyles.list}`} data-verification-list>
            {currentState !== "unverified" ? (
              <div className={styles.verificationNow} data-verification-now>
                {mark}
                <span>{verificationPropertySummary(value, labels)}</span>
              </div>
            ) : null}
            <div className={`${styles.verificationHead} ${menuStyles.head}`}>{t(currentState === "verified" ? "wikiView:verifyAgain" : "wikiView:verifyPage")}</div>
            {VERIFICATION_PRESET_DAYS.map((days, index) => (
              <button type="button" className={`${styles.summaryMenuItem} ${styles.verificationChoice} ${menuStyles.choice}`} key={days} data-verification-choice={days}
                autoFocus={index === 0} onClick={() => verifyForDays(days)}>
                <AlarmIcon size="small" aria-hidden="true" />
                <span className={styles.verificationChoiceText}>
                  <span>{t("wikiView:verifyForDays", { count: days })}</span>
                  <small>{t("wikiView:verifyEndsOn", { date: endsOn(days) })}</small>
                </span>
                {chosen === days ? tick : null}
              </button>
            ))}
            <button type="button" className={`${styles.summaryMenuItem} ${styles.verificationPlain} ${menuStyles.plain}`} data-verification-choice="indefinite"
              onClick={() => verify(null)}><InfinityIcon size="small" aria-hidden="true" /><span>{t("wikiView:verifyForever")}</span>
              {chosen === "indefinite" ? tick : null}</button>
            <button type="button" className={`${styles.summaryMenuItem} ${styles.verificationPlain} ${menuStyles.plain}`} data-verification-choice="pick"
              onClick={() => setPicking(true)}><CalendarIcon size="small" aria-hidden="true" /><span>{t("wikiView:verifyPickDate")}</span></button>
            {currentState !== "unverified" ? (
              <button type="button" className={`${styles.summaryMenuItem} ${styles.verificationPlain} ${menuStyles.plain} ${styles.verificationRemove}`} data-verification-choice="remove"
                onClick={() => commit(unverifiedPropertyValue())}><X size="small" aria-hidden="true" /><span>{t("wikiView:removeVerification")}</span></button>
            ) : null}
            {currentState !== "unverified" && verifier ? (
              <div className={styles.verificationFoot} data-verification-foot>
                <span>{t("wikiView:lastVerifiedBy", { name: verifier })}</span>
                {verifiedOn ? <span>{verifiedOn}</span> : null}
              </div>
            ) : null}
          </div>
          )}
        </CellMenuPortal>
      )}
    </div>
  );
}
