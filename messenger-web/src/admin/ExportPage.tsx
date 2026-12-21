// Taking the workspace's public channels away, in the form Slack's exports
// have: of the last day, week or month, of all there is, or of the days
// between two chosen, as Slack's export page asks — nothing until one is
// chosen.
import { useState } from "react";

import { callMethod } from "./adminCalls";
import { DateField, startOfDay } from "../Calendar";
import { whyWords } from "../FailedLine";
import { SelectField } from "../SelectField";
import { AdminHead, type AdminShared } from "./AdminPage";
import { Discovery } from "./Discovery";
import { ExportSchedule } from "./ExportSchedule";
import "./exportRange.css";

const RANGES = [["day", 1], ["week", 7], ["month", 30], ["all", 0], ["some", 0]] as const;
const WORDS = { day: "exportDay", week: "exportWeek", month: "exportMonth", all: "exportAll", some: "exportSome" } as const;
const DAY_SECONDS = 86_400;

export default function ExportPage(props: AdminShared) {
  const { t } = props;
  const [range, setRange] = useState<(typeof RANGES)[number][0] | "">("");
  // The days between, chosen for "특정 기간…": from the first one's start to the last one's end.
  const [first, setFirst] = useState<Date | null>(null);
  const [last, setLast] = useState<Date | null>(null);
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const ready = range !== "" && (range !== "some" || (first !== null && last !== null));
  const start = async () => {
    if (!ready) return;
    setGoing(true);
    setWhy("");
    const days = RANGES.find(([id]) => id === range)![1];
    const seconds = (day: Date) => Math.round(startOfDay(day).getTime() / 1000);
    const asked: Record<string, string> = range === "some" ? { from: String(seconds(first!)), to: String(seconds(last!) + DAY_SECONDS) }
      : days ? { from: String(Math.round(Date.now() / 1000) - days * DAY_SECONDS) } : {};
    const answer = await callMethod("admin.export.link", asked);
    setGoing(false);
    if (answer.ok) window.location.assign(String(answer.download_url));
    else setWhy(answer.error);
  };
  return (
    <>
      <AdminHead title={t("adminExport")} help={t("exportHelp")} />
      <div className="m-admin-two">
        <div><strong>{t("exportHas")}</strong><ul><li>{t("exportHasMessages")}</li><li>{t("exportHasPeople")}</li></ul></div>
        <div><strong>{t("exportHasNot")}</strong><ul><li>{t("exportNotPrivate")}</li><li>{t("exportNotDeleted")}</li></ul></div>
      </div>
      <strong className="m-export-range-label">{t("exportRange")}</strong>
      <div className="m-admin-bar m-export-range">
        <SelectField small label={t("exportRange")} placeholder={t("exportChoose")} value={range} onChange={(next) => setRange(next as typeof range)}
          options={RANGES.map(([id]) => ({ value: id, label: t(WORDS[id]) }))} />
        {range === "some" && (
          <span className="m-export-days">
            <DateField t={t} language={props.language} label={t("exportFirst")} empty={t("exportFirst")} whole value={first} onPick={setFirst} />
            <DateField t={t} language={props.language} label={t("exportLast")} empty={t("exportLast")} whole value={last} min={first ?? undefined} onPick={setLast} />
          </span>
        )}
        <button type="button" className="m-green" disabled={going || !ready} onClick={() => void start()}>{t("exportStart")}</button>
      </div>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <ExportSchedule {...props} />
      <Discovery {...props} />
    </>
  );
}
