// The line over a day's messages, its name staying at the list's top while the
// day goes by, the line itself going with them; pressed, it leads to another
// day of the conversation. DayRows is a day: its line and what was said in it.
import { useState, type ReactNode } from "react";

import { MonthPicker, startOfDay } from "./Calendar";
import * as I from "./icons";
import { broadcast } from "./liveBus";
import { dayLabel } from "./Message";
import { Under } from "./Under";
import type { Word, Words } from "./words";
import "./days.css";

/** Asks for the conversation at a day: its first message from then on; the
 * newest ones, or its very beginning. */
const to = (at: Date | "newest" | "beginning") => broadcast({ type: "open_day", at: typeof at === "string" ? at : String(at.getTime() / 1000) });

export const DayRows = ({ children }: { children: ReactNode }) => <div className="m-day-rows">{children}</div>;

/** A day's name alone, leading nowhere. */
export const DayName = ({ t, language, at }: { t: Words; language: string; at: Date }) => (
  <>
    <div className="m-day-rule" />
    <div className="m-day m-day-plain"><span>{dayLabel(t, language, at)}</span></div>
  </>
);

/** Where its menu leads beside the usual: yesterday, and the very beginning, unless it is known that there is nothing
 * there or that it is where one is. */
export type DayWays = { yesterday: boolean; beginning: boolean };

export function DayLine({ t, language, at, ways }: { t: Words; language: string; at: Date; ways: DayWays }) {
  const [open, setOpen] = useState<"" | "menu" | "month">("");
  const ago = (days: number, months = 0) => {
    const now = new Date();
    return new Date(now.getFullYear(), now.getMonth() - months, now.getDate() - days);
  };
  const item = (word: Word, run: () => void) => <button type="button" role="menuitem" onClick={() => (setOpen(""), run())}><span>{t(word)}</span></button>;
  return (
    <>
    <div className="m-day-rule" />
    <div className="m-day">
      <span className="m-menu-holder">
        <button type="button" aria-haspopup="menu" aria-expanded={open !== ""} onClick={() => setOpen("menu")}>
          {dayLabel(t, language, at)}
          <I.Caret size={12} />
        </button>
        {open === "menu" && (
          <Under label={t("dayJump")} role="menu" onClose={() => setOpen("")}>
            <div className="m-menu-group">{t("dayJump")}</div>
            {item("dayNewest", () => to("newest"))}
            {ways.yesterday && item("yesterday", () => to(ago(1)))}
            {item("dayLastWeek", () => to(ago(7)))}
            {item("dayLastMonth", () => to(ago(0, 1)))}
            {ways.beginning && item("dayBeginning", () => to("beginning"))}
            <div className="m-menu-line" role="separator" />
            <button type="button" role="menuitem" onClick={() => setOpen("month")}><span>{t("dayPick")}</span></button>
          </Under>
        )}
        {open === "month" && (
          <Under label={t("dayPick")} onClose={() => setOpen("")} plain>
            <MonthPicker t={t} language={language} value={startOfDay(at)} onPick={(day) => (setOpen(""), to(day))} />
          </Under>
        )}
      </span>
    </div>
    </>
  );
}
