// The days an analytics page is of: its usual ones, last month where the page
// offers it, or days chosen by their first and last.
import { useState } from "react";

import { SelectField } from "../SelectField";
import type { Words } from "../words";

export type PeriodState = { period: string; from: string; to: string };

/** What a page asks of the server for a period: nothing for its usual days. */
export function periodArgs({ period, from, to }: PeriodState): Record<string, string> {
  if (period === "month") {
    const now = new Date();
    const first = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
    const last = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), 0));
    return { from: first.toISOString().slice(0, 10), to: last.toISOString().slice(0, 10) };
  }
  return period === "range" && from && to ? { from, to } : {};
}

export const usePeriod = () => useState<PeriodState>({ period: "", from: "", to: "" });

/** The select, and beside it the two days while days are chosen. */
export function PeriodField({ t, language, days, month, value, onChange }: { t: Words; language: string; days: 28 | 30; month?: boolean; value: PeriodState; onChange: (value: PeriodState) => void }) {
  const lastMonth = new Intl.DateTimeFormat(language, { month: "long", timeZone: "UTC" }).format(new Date(Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth() - 1, 1)));
  return (
    <>
      <SelectField small label={t("anPeriod")} value={value.period} onChange={(period) => onChange({ ...value, period })} options={[
        { value: "", label: t(days === 28 ? "anLast28" : "anLast30") },
        ...(month ? [{ value: "month", label: t("anLastMonth", { month: lastMonth }) }] : []),
        { value: "range", label: t("anRange") },
      ]} />
      {value.period === "range" && (
        <>
          <input type="date" aria-label={t("anFrom")} value={value.from} onChange={(event) => onChange({ ...value, from: event.target.value })} />
          <input type="date" aria-label={t("anTo")} value={value.to} onChange={(event) => onChange({ ...value, to: event.target.value })} />
        </>
      )}
    </>
  );
}
