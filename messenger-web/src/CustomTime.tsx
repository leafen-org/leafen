// The window for a time of one's own: a day to type or pick from a month and a
// clock from a list of quarter hours, ✕ at its corner — for scheduling a
// message (its time zone said under the title, the day and the clock side by
// side, within how far ahead it may be, maxDays), a reminder's ("When" and
// "Time" one under the other, side by side for one on a day in a canvas) or a
// to-do's. A time it can't take says why.
import { useState } from "react";

import { joinSentences } from "@leafen/shared-web/sentenceGap";
import { DateField, startOfDay, TimeField } from "./Calendar";
import { Over } from "./Confirm";
import { whyWords } from "./FailedLine";
import * as I from "./icons";
import type { Words } from "./words";
import { reminderClock } from "./myPrefs";
import { zonePlace } from "@leafen/shared-web/zoneNames";
import { useZoneCities } from "./zoneList";

// The first time either list offers: the next quarter of an hour at least about
// four minutes off — at 09:33 it is 09:45, at 09:55:43 10:00, at 09:43:29 and
// 09:57:41 the quarter after, at 10:11:37 10:30.
const QUARTER_MS = 15 * 60000;
const LEAD_MS = 4 * 60000;
function firstQuarter(now = Date.now()): Date {
  return new Date(Math.ceil((now + LEAD_MS) / QUARTER_MS) * QUARTER_MS);
}

// A message is scheduled for today at the first whole hour the list offers
// (at 03:05 for 04:00, at 05:27 for 06:00); a reminder for its first quarter;
// a to-do's for tomorrow at 9.
function startAt(kind: "message" | "reminder" | "todo"): Date {
  const first = firstQuarter();
  if (kind === "reminder") return first;
  if (kind === "message") return new Date(Math.ceil(first.getTime() / 3600000) * 3600000);
  const tomorrow = new Date(Date.now() + 86400000);
  return new Date(tomorrow.getFullYear(), tomorrow.getMonth(), tomorrow.getDate(), 9);
}

export function CustomTime({
  t,
  language,
  title,
  yes,
  maxDays,
  reminder,
  side,
  start,
  day: on,
  onClose,
  onPick,
}: {
  t: Words;
  language: string;
  title?: string;
  // What its button says, where not that it is kept.
  yes?: string;
  maxDays?: number;
  // The time it opens at, where one was set before (a scheduled message's own, to schedule anew).
  start?: Date;
  // A reminder's: "When" for the day, "Time" under it, today at the first
  // quarter of an hour far enough off to start from.
  reminder?: boolean;
  // A reminder's on a day in a canvas: "When" and "Time" side by side, that day
  // at the reader's time for reminders to start from.
  side?: boolean;
  day?: Date;
  onClose: () => void;
  onPick: (at: Date) => void;
}) {
  const kind = reminder ? "reminder" : title ? "todo" : "message";
  // The place the reader's clock is named for ("서울", "Seoul").
  const cities = useZoneCities(language);
  const [at, setAt] = useState(() => {
    if (start || !on) return start ?? startAt(kind);
    const then = new Date(on.getFullYear(), on.getMonth(), on.getDate(), ...reminderClock());
    return then.getTime() > Date.now() ? then : startAt("reminder");
  });
  const first = firstQuarter();
  const latest = maxDays ? new Date(Date.now() + maxDays * 86400000) : undefined;
  // The clock's list starts at the first quarter today; another day's is the whole day.
  const today = at.toDateString() === new Date().toDateString();
  const onDay = (day: Date) => {
    const next = new Date(day.getFullYear(), day.getMonth(), day.getDate(), at.getHours(), at.getMinutes());
    setAt(next < first ? first : next);
  };
  const why = at.getTime() <= Date.now() ? t("timePast") : latest && at > latest ? whyWords(t, "time_too_far") : "";
  const heading = title ?? t("scheduleMessage");
  const day = <DateField t={t} language={language} label={reminder || side ? t("whenWord") : t("date")} value={at} min={new Date()} max={latest} typed onPick={onDay} />;
  const clock = (
    <TimeField t={t} language={language} label={kind === "message" ? joinSentences([t("scheduleMessage"), t("time")]) : t("time")} value={at}
      min={today ? first : startOfDay(at)} step={15} onPick={setAt} />
  );
  return (
    <Over onClose={onClose}>
      <div className={`m-modal m-edit-dialog m-custom-time-dialog${kind === "message" ? " m-custom-time-message" : side ? " m-custom-time-beside" : ""}`} role="dialog" aria-label={heading} onClick={(event) => event.stopPropagation()}>
        <div className="m-dialog-head">
          <h2>{heading}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        {kind === "message" ? (
          <>
            <p className="m-dialog-sub-small m-custom-time-zone">{t("timeZoneIs", { zone: zonePlace(Intl.DateTimeFormat().resolvedOptions().timeZone, cities) })}</p>
            <div className="m-custom-time">{day}{clock}</div>
          </>
        ) : side ? (
          <div className="m-custom-time m-custom-time-side">
            <span><strong>{t("whenWord")}</strong>{day}</span>
            <span><strong>{t("time")}</strong>{clock}</span>
          </div>
        ) : (
          <div className="m-pause-until m-custom-time-lines">
            <p className="m-field-label">{reminder ? t("whenWord") : t("date")}</p>
            {day}
            <p className="m-field-label">{t("time")}</p>
            {clock}
          </div>
        )}
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" disabled={Boolean(why)} onClick={() => onPick(at)}>
            {yes ?? (kind === "message" ? t("scheduleMessageButton") : t(side ? "doneWord" : "save"))}
          </button>
        </div>
      </div>
    </Over>
  );
}
