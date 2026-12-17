// The export page's "내보내기 예약", as Slack's: an export made every week
// or month, its link sent once it is ready.
import { useEffect, useState } from "react";

import { callMethod } from "../api";
import { whyWords } from "../FailedLine";
import type { Word } from "../words";
import type { AdminShared } from "./AdminPage";

const EVERY: [string, Word][] = [["none", "exportNever"], ["weekly", "exportWeekly"], ["monthly", "exportMonthly"]];

export function ExportSchedule({ t, say }: AdminShared) {
  const [kept, setKept] = useState("");
  const [every, setEvery] = useState("none");
  const [going, setGoing] = useState(false);
  useEffect(() => {
    void callMethod("admin.export.schedule.get").then((answer) => {
      if (!answer.ok) return;
      setKept(String(answer.frequency));
      setEvery(String(answer.frequency));
    });
  }, []);
  const save = async () => {
    setGoing(true);
    const answer = await callMethod("admin.export.schedule.set", { frequency: every });
    setGoing(false);
    if (!answer.ok) return say(whyWords(t, answer.error));
    setKept(every);
    say(t("adminSaved"));
  };
  return (
    <section className="m-app-part">
      <h2>{t("exportSchedule")}</h2>
      <p className="m-dim">{t("exportScheduleHelp")}</p>
      <form className="m-admin-bar" onSubmit={(event) => (event.preventDefault(), void save())}>
        <label className="m-admin-field">
          <span>{t("exportFrequency")}</span>
          <select value={every} onChange={(event) => setEvery(event.target.value)}>
            {EVERY.map(([id, word]) => <option key={id} value={id}>{t(word)}</option>)}
          </select>
        </label>
        <button type="submit" className="m-green" disabled={going || !kept || every === kept}>{t("save")}</button>
      </form>
      <p className="m-dim">{t("exportWhen")}</p>
    </section>
  );
}
