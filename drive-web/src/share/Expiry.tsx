// When someone's access ends, or an approval is due: a day and a time on it,
// picked from a month — or first its year, the month's head turning to a list
// of years — within a year from now.
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { sidesOf } from "@leafen/shared-web/readingSides";
import { language, t } from "../i18n";
import { Icon } from "../icons";
import { useKeyboardBack } from "../shell/keyboardPlace";
import { useEscape } from "./parts";

const DAY = 86400000;
/** The day's last minute, which an end is set at until a time is picked. */
const END = 23 * 60 + 59;
/** The end of the day thirty days from now, as access is first given an end. */
export function inThirtyDays(): string {
  const when = new Date(Date.now() + 30 * DAY);
  return new Date(when.getFullYear(), when.getMonth(), when.getDate(), 23, 59).toISOString();
}

/** An end as it is written: its date in figures, then its time. */
export function writtenEnd(value: string): string {
  const when = new Date(value);
  const date = when.toLocaleDateString(language(), { year: "numeric", month: "numeric", day: "numeric" });
  return `${date}, ${when.toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" })}`;
}

export function ExpiryButton({ value, onPick, held }: {
  value: string; /** Told "" when the end is taken away. */ onPick: (when: string) => void;
  /** Given the button, for a menu's line that opens the same calendar by pressing it. */ held?: (button: HTMLButtonElement | null) => void;
}) {
  const button = useRef<HTMLButtonElement>(null);
  const [from, setFrom] = useState<DOMRect | null>(null);
  return (
    <>
      <button
        ref={(node) => ((button.current = node), held?.(node))} type="button" className="icon-button small" aria-label={t("share.changeExpiration")}
        onClick={() => setFrom(button.current?.getBoundingClientRect() ?? null)}
      >
        <Icon name="edit" size={18} />
      </button>
      {from && <Calendar from={from} value={new Date(value)} onClose={() => setFrom(null)} onPick={(when) => (setFrom(null), onPick(when))} />}
    </>
  );
}

const day = (when: Date) => new Date(when.getFullYear(), when.getMonth(), when.getDate());
const monthOf = (when: Date) => new Date(when.getFullYear(), when.getMonth(), 1);

/** `due` is an approval's: named in its head, from today on, put on by OK; an end is put on by Done, or taken away. */
export function Calendar({ from, value, due = false, onPick, onClose }: { from: DOMRect; value: Date; due?: boolean; onPick: (when: string) => void; onClose: () => void }) {
  const [view, setView] = useState<"days" | "years">("days");
  const [listing, setListing] = useState(false);
  useEscape(() => (listing ? setListing(false) : onClose()));
  useKeyboardBack();
  const box = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState({ insetInlineStart: sidesOf(from).start, top: from.bottom });
  const [picked, setPicked] = useState(day(value));
  const [minutes, setMinutes] = useState(value.getHours() * 60 + value.getMinutes());
  const [month, setMonth] = useState(monthOf(value));
  const hours = useRef<HTMLDivElement>(null);
  // The list opens on the time picked, else its first: that one lit and holding the keys.
  useEffect(() => {
    if (!listing) return;
    const list = hours.current;
    (list?.querySelector<HTMLButtonElement>("[aria-selected=true]") ?? list?.querySelector<HTMLButtonElement>("button"))?.focus();
  }, [listing]);
  // Placed once: under the pencil, else over it, else on the screen's middle — and kept there as its view changes.
  useLayoutEffect(() => {
    const size = box.current?.getBoundingClientRect();
    if (!size) return;
    const top = from.bottom + size.height <= window.innerHeight - 8 ? from.bottom
      : from.top - size.height >= 8 ? from.top - size.height : Math.max(8, (window.innerHeight - size.height) / 2);
    setAt({ insetInlineStart: Math.max(8, Math.min(sidesOf(from).start, window.innerWidth - size.width - 8)), top });
  }, [from]);
  const first = day(new Date(Date.now() + (due ? 0 : DAY)));
  const last = day(new Date(Date.now() + 365 * DAY));
  const start = new Date(month.getFullYear(), month.getMonth(), 1 - month.getDay());
  const weeks = due ? Math.ceil((month.getDay() + new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate()) / 7) : 6;
  const days = Array.from({ length: weeks * 7 }, (_, index) => new Date(start.getFullYear(), start.getMonth(), start.getDate() + index));
  // On the hour; a time already set off the hour is kept among them.
  const times = Array.from({ length: 24 }, (_, index) => index * 60);
  if (minutes !== END && !times.includes(minutes)) times.push(minutes);
  const written = (at: number) => new Date(2000, 0, 1, 0, at).toLocaleTimeString(language(), { hour: "numeric", minute: "2-digit" });
  const move = (by: number) => setMonth(new Date(month.getFullYear(), month.getMonth() + by, 1));
  const now = new Date().getFullYear();
  const years = Array.from({ length: 8 }, (_, index) => now - 3 + index);
  const pickYear = (year: number) => {
    const wanted = new Date(year, month.getMonth(), 1);
    setMonth(wanted < monthOf(first) ? monthOf(first) : wanted > monthOf(last) ? monthOf(last) : wanted);
    setView("days");
  };
  const when = new Date(picked.getFullYear(), picked.getMonth(), picked.getDate(), 0, minutes);
  const unset = !due && minutes === END;
  return (
    <div className="scrim clear" onMouseDown={(event) => event.target === event.currentTarget && onClose()}>
      <div ref={box} className={due ? "expiry due" : "expiry"} role="dialog" aria-label={t(due ? "approval.dueTitle" : "share.changeExpiration")} style={at}>
        {due && <h3 className="expiry-title">{t("approval.dueTitle")}</h3>}
        {view === "years" ? (
          <Years years={years} shown={month.getFullYear()} first={first} last={last} onPick={pickYear} />
        ) : (
          <>
            <div className="expiry-head">
              <button type="button" className="expiry-month" aria-label={t("share.pickYear")} onClick={() => setView("years")}>
                {month.toLocaleDateString(language(), { year: "numeric", month: "long" })}
                <span className="pick-caret" aria-hidden />
              </button>
              <span className="grow" />
              <button type="button" className="icon-button small" aria-label={t("share.monthBefore")} disabled={month <= monthOf(first)} onClick={() => move(-1)}>
                <Icon name="left" size={18} />
              </button>
              <button type="button" className="icon-button small" aria-label={t("share.monthAfter")} disabled={month >= monthOf(last)} onClick={() => move(1)}>
                <Icon name="right" size={18} />
              </button>
            </div>
            <div className="expiry-days">
              {days.slice(0, 7).map((each) => (
                <span key={each.getDay()} className="expiry-weekday">{each.toLocaleDateString(language(), { weekday: "narrow" })}</span>
              ))}
              {days.map((each) =>
                each.getMonth() === month.getMonth() ? (
                  <button
                    key={each.getTime()} type="button" className="expiry-day" aria-pressed={each.getTime() === picked.getTime()}
                    disabled={each < first || each > last} onClick={() => setPicked(each)}
                  >
                    {each.getDate()}
                  </button>
                ) : (
                  <span key={each.getTime()} />
                ),
              )}
            </div>
          </>
        )}
        <div className="expiry-time">
          <Icon name="clock" size={20} />
          <div className="expiry-field">
            <button type="button" className={`expiry-select${unset ? " unset" : ""}`} aria-haspopup="listbox" aria-expanded={listing} onClick={() => setListing(!listing)}>
              <span className="grow">{unset ? t("share.pickTime") : written(minutes)}</span>
              <span className="pick-caret" aria-hidden />
            </button>
            {listing && (
              <div ref={hours} className="expiry-times" role="listbox" aria-label={t("share.pickTime")}>
                {times.sort((one, other) => one - other).map((each) => (
                  <button key={each} type="button" role="option" aria-selected={each === minutes} onClick={() => (setMinutes(each), setListing(false))}>
                    {written(each)}
                  </button>
                ))}
              </div>
            )}
          </div>
        </div>
        <div className="expiry-foot">
          <button type="button" className="text-button" onClick={() => (due ? onClose() : onPick(""))}>
            {t(due ? "dialog.cancel" : "share.removeExpiration")}
          </button>
          <button type="button" className="text-button" disabled={when.getTime() <= Date.now()} onClick={() => onPick(when.toISOString())}>
            {t(due ? "dialog.ok" : "share.done")}
          </button>
        </div>
      </div>
    </div>
  );
}

/** The years around this one, the month's shown larger, those with no day to end on greyed. */
function Years({ years, shown, first, last, onPick }: { years: number[]; shown: number; first: Date; last: Date; onPick: (year: number) => void }) {
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => list.current?.querySelector<HTMLButtonElement>("[aria-pressed=true]")?.focus({ preventScroll: true }), []);
  return (
    <div ref={list} className="expiry-years">
      {years.map((year) => (
        <button key={year} type="button" aria-pressed={year === shown} disabled={year < first.getFullYear() || year > last.getFullYear()} onClick={() => onPick(year)}>
          {year}
        </button>
      ))}
    </div>
  );
}
