// A time of one's own, as Slack's dialog: a date and a time — for
// scheduling a message (within how far ahead it may be, maxDays) or a
// reminder (any time to come). A time it can't take says why.
import { useState } from "react";

import { whyWords } from "./FailedLine";
import type { Words } from "./words";

// A day as a date field takes it, in the reader's own time zone.
function day(at: Date): string {
  return `${at.getFullYear()}-${String(at.getMonth() + 1).padStart(2, "0")}-${String(at.getDate()).padStart(2, "0")}`;
}

// Slack's reminder starts at the next quarter of an hour at least about four
// minutes off: at 09:33 it starts at 09:45, at 09:55:43 at 10:00, at
// 09:43:29 and 09:57:41 at the quarter after, at 10:11:37 at 10:30.
const QUARTER_MS = 15 * 60000;
const LEAD_MS = 4 * 60000;
function firstQuarter(now = Date.now()): Date {
  return new Date(Math.ceil((now + LEAD_MS) / QUARTER_MS) * QUARTER_MS);
}

export function CustomTime({
  t,
  title,
  maxDays,
  reminder,
  onClose,
  onPick,
}: {
  t: Words;
  title?: string;
  maxDays?: number;
  // A reminder's, as Slack's: "When" for the date, today at the first
  // quarter of an hour far enough off to start from.
  reminder?: boolean;
  onClose: () => void;
  onPick: (at: Date) => void;
}) {
  const first = firstQuarter();
  const [date, setDate] = useState(() => day(reminder ? first : new Date(Date.now() + 86400000)));
  const [time, setTime] = useState(() => (reminder ? `${String(first.getHours()).padStart(2, "0")}:${String(first.getMinutes()).padStart(2, "0")}` : "09:00"));
  const picked = new Date(`${date}T${time}`).getTime();
  const latest = maxDays ? Date.now() + maxDays * 86400000 : Infinity;
  const why = !date || !time || Number.isNaN(picked) ? "" : picked <= Date.now() ? t("timePast") : picked > latest ? whyWords(t, "time_too_far") : "";
  return (
    <div className="m-modal-back" role="presentation" onClick={onClose}>
      <div className="m-modal" role="dialog" aria-label={title ?? t("scheduleMessage")} onClick={(event) => event.stopPropagation()}>
        <h2>{title ?? t("scheduleMessage")}</h2>
        <div className="m-custom-time">
          <label>
            {reminder ? t("whenWord") : t("date")}
            <input
              type="date"
              value={date}
              min={day(new Date())}
              max={maxDays ? day(new Date(latest)) : undefined}
              onChange={(event) => setDate(event.target.value)}
            />
          </label>
          <label>
            {t("time")}
            <input type="time" value={time} onChange={(event) => setTime(event.target.value)} />
          </label>
        </div>
        {why && <p className="m-start-error" role="alert">{why}</p>}
        <div className="m-modal-buttons">
          <button type="button" className="m-plain" onClick={onClose}>{t("cancel")}</button>
          <button
            type="button"
            className="m-green"
            disabled={!date || !time || Number.isNaN(picked) || Boolean(why)}
            onClick={() => onPick(new Date(picked))}
          >
            {title ? t("save") : t("scheduleMessage")}
          </button>
        </div>
      </div>
    </div>
  );
}
