import type { ReactNode } from "react";
import { Trans } from "react-i18next";
import { PersonAvatar } from "@/components/people/PersonAvatar";
import { activeDateLocale } from "@/lib/i18n";
import { verificationPropertyValue } from "./structuredPropertyValues";
import styles from "./VerificationCellMenu.module.css";

// What a verification value's tip says while the pointer rests on it, in a
// table cell and on a row's page alike: who verified it, by their picture and
// name, and for how long — from the day it began to the day and time it ends
// ("12월 10일 → 12월 17일(오전 12:00)"), or, verified with no end, the day it
// was verified with its year. A value not verified says nothing.

/** A day on the reader's calendar, its year only when not this one. */
function shortDay(date: Date) {
  return date.toLocaleDateString(activeDateLocale(), { month: "long", day: "numeric",
    ...(date.getFullYear() !== new Date().getFullYear() ? { year: "numeric" } : {}) });
}

export function verificationValueTip(value: unknown, verifierName: string) {
  const current = verificationPropertyValue(value);
  if (!current || current.state === "unverified" || typeof current.verified_by !== "string" || !current.verified_by) return null;
  const date = current.date && typeof current.date === "object" ? current.date : null;
  const start = date?.start ? new Date(date.start) : null;
  if (!start || Number.isNaN(start.getTime())) return null;
  const person = <TipPerson userId={current.verified_by} />;
  const end = date?.end ? new Date(date.end) : null;
  if (end && !Number.isNaN(end.getTime())) {
    const endTime = end.toLocaleTimeString(activeDateLocale(), { hour: "numeric", minute: "2-digit" });
    return <Trans i18nKey="tableView:verifiedForTip" values={{ name: verifierName, start: shortDay(start), end: shortDay(end), time: endTime }}
      components={{ name: person }} />;
  }
  const day = start.toLocaleDateString(activeDateLocale(), { year: "numeric", month: "long", day: "numeric" });
  return <Trans i18nKey="tableView:verifiedOnTip" values={{ name: verifierName, date: day }} components={{ name: person }} />;
}

/** The one who verified, in the tip: their 16px picture, their name 4px after it (the words in `<name>`), the words after
 *  them 4px on, as Korean writes "님이" right after the name. */
function TipPerson({ userId, children }: { userId: string; children?: ReactNode }) {
  return <span className={styles.tipPerson}><PersonAvatar userId={userId} size={16} />{children}</span>;
}
