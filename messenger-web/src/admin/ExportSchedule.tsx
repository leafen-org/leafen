// The export page's "내보내기 예약", as Slack's: an export made every week
// or month, its link sent once it is ready. Until the schedule is read the
// choice waits; a read that failed says why, with trying again, rather than
// showing none.
import { useCallback, useEffect, useState } from "react";

import { sayWhy } from "./adminCalls";
import { callMethod } from "./adminCalls";
import { ReadFailed } from "../FailedLine";
import { SelectField } from "../SelectField";
import type { Word } from "../words";
import type { AdminShared } from "./AdminPage";

const EVERY: [string, Word][] = [["none", "exportNever"], ["weekly", "exportWeekly"], ["monthly", "exportMonthly"]];

export function ExportSchedule({ t, say }: AdminShared) {
  const [kept, setKept] = useState("");
  const [every, setEvery] = useState("none");
  const [going, setGoing] = useState(false);
  const [why, setWhy] = useState("");
  const read = useCallback(() => {
    setWhy("");
    void callMethod("admin.export.schedule.get").then((answer) => {
      if (!answer.ok) return setWhy(answer.error || "network");
      setKept(String(answer.frequency));
      setEvery(String(answer.frequency));
    });
  }, []);
  useEffect(read, [read]);
  const save = async () => {
    setGoing(true);
    const answer = await callMethod("admin.export.schedule.set", { frequency: every });
    setGoing(false);
    if (!answer.ok) return sayWhy(answer.error);
    setKept(every);
    say(t("adminSaved"));
  };
  return (
    <section className="m-app-part">
      <h2>{t("exportSchedule")}</h2>
      <p className="m-dim">{t("exportScheduleHelp")}</p>
      <form className="m-admin-bar" onSubmit={(event) => (event.preventDefault(), void save())}>
        <div className="m-admin-field">
          <span>{t("exportFrequency")}</span>
          <SelectField small disabled={!kept} label={t("exportFrequency")} value={kept ? every : ""} onChange={setEvery} options={EVERY.map(([id, word]) => ({ value: id, label: t(word) }))} />
        </div>
        <button type="submit" className="m-green" disabled={going || !kept || every === kept}>{t("save")}</button>
      </form>
      {why && <ReadFailed t={t} why={why} words={t("exportScheduleFailed")} onRetry={read} />}
      <p className="m-dim">{t("exportWhen")}</p>
    </section>
  );
}
