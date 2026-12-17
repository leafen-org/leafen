// The days a search keeps to, picked on a calendar: one day, those before or
// after one, or from one to another.
import { useState } from "react";

import { DateField } from "../Calendar";
import { Over } from "../Confirm";
import * as I from "../icons";
import type { Word, Words } from "../words";
import { dayOf } from "./query";

export type DaysKind = "on" | "before" | "after" | "between";
export const DAYS_WORDS: Record<DaysKind, Word> = { on: "searchDay", before: "searchDayBefore", after: "searchDayAfter", between: "searchDaysBetween" };

export function DaysWindow({ t, language, kind, onClose, onSave }: { t: Words; language: string; kind: DaysKind; onClose: () => void; onSave: (days: string) => void }) {
  const [first, setFirst] = useState(() => new Date());
  const [last, setLast] = useState(() => new Date());
  // A modifier leaves out the day it names, and these two days are kept.
  const beside = (day: Date, by: number) => dayOf(new Date(day.getFullYear(), day.getMonth(), day.getDate() + by));
  const save = () => onSave(kind === "between" ? `after:${beside(first, -1)} before:${beside(last < first ? first : last, 1)}` : `${kind}:${dayOf(first)}`);
  return (
    <Over onClose={onClose}>
      <div className="m-modal m-search-days-window" role="dialog" aria-label={t(DAYS_WORDS[kind])} onClick={(event) => event.stopPropagation()} onKeyDown={(event) => event.key === "Escape" && onClose()}>
        <div className="m-dialog-head">
          <h2>{t(DAYS_WORDS[kind])}</h2>
          <button type="button" className="m-icon-button" aria-label={t("close")} onClick={onClose}><I.Close size={18} /></button>
        </div>
        <div className="m-search-days-fields">
          <div>
            {kind === "between" && <span>{t("searchFirstDay")}</span>}
            <DateField t={t} language={language} label={t(kind === "between" ? "searchFirstDay" : "date")} value={first} onPick={setFirst} />
          </div>
          {kind === "between" && (
            <div>
              <span>{t("searchLastDay")}</span>
              <DateField t={t} language={language} label={t("searchLastDay")} value={last < first ? first : last} min={first} onPick={setLast} />
            </div>
          )}
        </div>
        <div className="m-modal-buttons">
          <button type="button" className="m-outline" onClick={onClose}>{t("cancel")}</button>
          <button type="button" className="m-green" onClick={save}>{t("save")}</button>
        </div>
      </div>
    </Over>
  );
}
