// Taking the workspace's public channels away, in the form Slack's exports
// have.
import { useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import { AdminHead, type AdminShared } from "./AdminPage";
import { Discovery } from "./Discovery";
import { ExportSchedule } from "./ExportSchedule";

const RANGES = [["all", 0], ["day", 1], ["week", 7], ["month", 30], ["year", 365]] as const;
const WORDS = { all: "exportAll", day: "exportDay", week: "exportWeek", month: "exportMonth", year: "exportYear" } as const;

export default function ExportPage(props: AdminShared) {
  const { t } = props;
  const [range, setRange] = useState<(typeof RANGES)[number][0]>("all");
  const [why, setWhy] = useState("");
  const [going, setGoing] = useState(false);
  const start = async () => {
    setGoing(true);
    setWhy("");
    const days = RANGES.find(([id]) => id === range)![1];
    const answer = await callMethod("admin.export.link", days ? { from: String(Math.round(Date.now() / 1000) - days * 86_400) } : {});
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
      <div className="m-admin-bar">
        <select aria-label={t("exportRange")} value={range} onChange={(event) => setRange(event.target.value as typeof range)}>
          {RANGES.map(([id]) => <option key={id} value={id}>{t(WORDS[id])}</option>)}
        </select>
        <button type="button" className="m-green" disabled={going} onClick={() => void start()}>{t("exportStart")}</button>
      </div>
      {why && <p className="m-kit-wrong" role="alert">{whyWords(t, why)}</p>}
      <ExportSchedule {...props} />
      <Discovery {...props} />
    </>
  );
}
