import { type TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import type { TreeState } from "react-stately";
import { CheckIcon } from "@/icons/leafen";
import { activeDateLocale } from "@/lib/i18n";
import { verificationEnd } from "@/lib/verificationEnd";
import { NativeMenuItem } from "@/lib/nativeMenu";
import { NATIVE_ICON_GLYPHS } from "./nativeIconGlyphs";
import styles from "./PageVerification.module.css";

export function formatDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long" }).format(date);
}

/** The instant a verification until a chosen day runs to: as that day begins (verificationEnd). */
export function verifiedUntilDay(day: string) {
  return verificationEnd(day).toISOString();
}

/** The reader's day so many days from today, as a date input writes it. */
export function localDayAfter(days: number) {
  const day = new Date();
  day.setDate(day.getDate() + days);
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${day.getFullYear()}-${pad(day.getMonth() + 1)}-${pad(day.getDate())}`;
}

/** The reader's day an instant falls on, as a date input writes it. */
export function localDayOf(value: string) {
  const day = new Date(value);
  if (Number.isNaN(day.getTime())) return "";
  const pad = (part: number) => String(part).padStart(2, "0");
  return `${day.getFullYear()}-${pad(day.getMonth() + 1)}-${pad(day.getDate())}`;
}

/** An instant as a verification's tip says it, the day with its time ("2026년 12월 30일 오전 12:00"). */
export function formatVerifiedTime(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat(activeDateLocale(), { dateStyle: "long", timeStyle: "short" }).format(date);
}

/**
 * The ready period a verification runs for — 90, 30 or 7 days from
 * today, or none — checked in its "만료일" list.
 */
export function periodOf(expiresAt: string) {
  if (!expiresAt) return "indefinite";
  const day = localDayOf(expiresAt);
  return VERIFY_PERIOD_DAYS.map(String).find((days) => localDayAfter(Number(days)) === day) ?? "";
}

/** A day as the menu names it: month and day, with the year when it isn't this one. */
export function formatMenuDay(day: string) {
  const [year, month, date] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(activeDateLocale(), {
    ...(year === new Date().getFullYear() ? {} : { year: "numeric" }), month: "long", day: "numeric",
  }).format(new Date(year, month - 1, date));
}

// Ready periods from today, then indefinitely
// and a day picked; pressed open, no period lit until the pointer or an arrow comes.
export const VERIFY_PERIOD_DAYS = [90, 30, 7] as const;
export const VERIFY_PERIODS = ["90", "30", "7", "indefinite", "choose"];

/** A period's name, as its row reads it and the keys' typing finds it. */
export function periodText(t: TFunction<"pageHeader">, key: string) {
  return key === "indefinite" ? t("verify.indefinitely")
    : key === "choose" ? t("verify.pickDate") : t("verify.forDays", { count: Number(key), days: Number(key) });
}

export function MenuGlyph({ name }: { name: "alarm" | "infinity" | "calendar" | "calendar-month" }) {
  const glyph = NATIVE_ICON_GLYPHS[name];
  return (
    <svg className={styles.periodGlyph} viewBox="0 0 20 20" aria-hidden="true">
      <path d={glyph?.stroke} fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
      {name === "calendar-month" ? <path d={glyph?.fill} fill="currentColor" /> : null}
    </svg>
  );
}

/**
 * The periods a verification runs for, as the "페이지 인증" menu
 * (VerifyPageList) and the "인증됨" menu's "만료일" list both show them: 90, 30
 * and 7 days, each with the day it ends under it, then 무기한 and 날짜 선택,
 * whose calendar has its days as dots. The one a verification
 * runs for now is checked at the row's end.
 */
export function VerifyPeriodRows<T>({ state, checked, choosing }: { state: TreeState<T>; checked?: string; choosing?: boolean }) {
  const { t } = useTranslation("pageHeader");
  const check = (key: string) => checked === key ? <CheckIcon size="small" className={styles.periodCheck} aria-hidden="true" /> : null;
  return <>
    {VERIFY_PERIOD_DAYS.map((days) => (
      <NativeMenuItem key={days} state={state} itemKey={String(days)} className={styles.periodItem}
        data-verify-period={days} data-verification-choice={days} data-verify-checked={checked === String(days) ? "true" : undefined}>{({ labelProps, descriptionProps }) => <>
        <MenuGlyph name="alarm" />
        <span className={styles.periodText}>
          <span {...labelProps}>{t("verify.forDays", { count: days, days })}</span>
          <span {...descriptionProps} className={styles.periodNote}>{t("verify.verifiedUntil", { date: formatMenuDay(localDayAfter(days)) })}</span>
        </span>
        {check(String(days))}
      </>}</NativeMenuItem>
    ))}
    <NativeMenuItem state={state} itemKey="indefinite" className={styles.periodItem} data-verification-choice="indefinite"
      data-verify-checked={checked === "indefinite" ? "true" : undefined}>
      {({ labelProps }) => <>
      <MenuGlyph name="infinity" />
      <span {...labelProps}>{t("verify.indefinitely")}</span>
      {check("indefinite")}
    </>}</NativeMenuItem>
    <NativeMenuItem state={state} itemKey="choose" className={styles.periodItem} data-verification-choice="pick" aria-expanded={choosing}>
      {({ labelProps }) => <>
      <MenuGlyph name="calendar-month" />
      <span {...labelProps}>{t("verify.pickDate")}</span>
    </>}</NativeMenuItem>
  </>;
}
