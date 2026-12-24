// The organization's huddles: how many people joined one, and on how many they
// were a week; how many each held and how long they went on. One alone in a
// huddle isn't counted, nor one there for less than five seconds.
import { useState } from "react";

import { formatNumber, type Words } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";
import { Bars, Chart, DataLine, NumberCard, useAnalytics } from "./Analytics";
import { PeriodField, usePeriod } from "./Period";

type Huddles = { date: string; updated: number; days: { date: string; people: number }[]; total: number; people: number; weekly_people: number; sizes: number[]; lengths: number[] };

const SIZES = ["2", "3–5", "6–10", "11–25", "26+"];
const lengths = (t: Words) => [t("anUnderMinute"), ...["1–14", "15–29", "30–59", "60+"].map((minutes) => t("anMinutes", { minutes }))];

export default function OrgHuddles(props: AdminShared) {
  const { t, language } = props;
  const [period, setPeriod] = usePeriod();
  const [tab, setTab] = useState<"sizes" | "lengths">("sizes");
  const { read, why } = useAnalytics<Huddles>(t, "analytics.organization.huddles", period);
  const most = (counts: number[], names: string[]) => (read?.total ? names[counts.indexOf(Math.max(...counts))]! : "–");
  const share = (count: number) => (read?.total ? `${formatNumber(Math.round((100 * count) / read.total))}%` : "–");
  return (
    <div className="m-analytics">
      <AdminHead title={t("anHuddlesTitle")}>
        <span className="m-analytics-tools"><PeriodField t={t} language={language} days={28} value={period} onChange={setPeriod} /></span>
      </AdminHead>
      {why && <p className="m-field-error" role="alert">{why}</p>}
      {!read && !why && <div aria-busy="true" />}
      {read && !why && (
        <>
          <DataLine t={t} language={language} date={read.date} updated={read.updated} />
          <h2>{t("anHighlights")}</h2>
          <div className="m-analytics-cards">
            <NumberCard value={formatNumber(read.people)} name={t("anHuddlePeople")} about={t("anHuddlePeopleAbout")} />
            <NumberCard value={most(read.lengths, lengths(t))} name={t("anHuddleLength")} />
            <NumberCard value={most(read.sizes, SIZES)} name={t("anHuddleSize")} />
          </div>
          <h2>{t("anHuddleUse")}</h2>
          <p className="m-dim">{t("anHuddleUseHelp")}</p>
          <div className="m-analytics-cards"><NumberCard value={formatNumber(read.weekly_people)} name={t("anHuddleWeekly")} about={t("anHuddlePeopleAbout")} /></div>
          <Chart language={language} days={read.days.map((one) => one.date)} series={[{ name: t("anHuddlePeople"), color: "var(--m-link)", values: read.days.map((one) => one.people) }]} />
          <h2>{t("anHuddleShape")}</h2>
          <p className="m-dim">{t("anHuddleShapeHelp")}</p>
          <div className="m-tabs m-analytics-tabs" role="tablist">
            {([["sizes", "anHuddleSizes"], ["lengths", "anHuddleLengths"]] as const).map(([id, word]) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}>{t(word)}</button>
            ))}
          </div>
          <div className="m-analytics-cards">
            {tab === "sizes" ? <NumberCard value={share(read.sizes[0]!)} name={t("anHuddleTwo")} /> : <NumberCard value={share(read.lengths[0]! + read.lengths[1]! + read.lengths[2]!)} name={t("anHuddleShort")} />}
          </div>
          <Bars groups={read[tab].map((value, at) => ({ name: (tab === "sizes" ? SIZES : lengths(t))[at]!, value }))} />
        </>
      )}
    </div>
  );
}
