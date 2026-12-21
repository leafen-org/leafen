// As the messenger opens with its reader set away by hand, Slack's question:
// "대화 가능 상태로 설정하시겠어요?" — back to active, or not; and not asked
// again when they say so (환경설정 › 고급, on as it comes).
import { useEffect, useState } from "react";

import { callMethod } from "./api";
import { Confirm } from "./Confirm";
import { prefNow, setMyPref } from "./myPrefs";
import { setPresence } from "./useProfile";
import type { Words } from "./words";

export function AwayAsk({ t, me }: { t: Words; me: string }) {
  const [asking, setAsking] = useState(false);
  const [quiet, setQuiet] = useState(false);
  useEffect(() => {
    if (!me) return;
    // quiet: an ask it can do without, made only when known.
    void callMethod("users.getPresence", { user: me }).then((answer) => answer.ok && answer.manual_away === true && prefNow("away_ask") !== "false" && setAsking(true));
  }, [me]);
  if (!asking) return null;
  const done = (active: boolean) => {
    setAsking(false);
    if (quiet) void setMyPref("away_ask", "false");
    if (active) void setPresence(false);
  };
  return (
    <Confirm t={t} title={t("awayAskTitle")} help={t("awayAskHelp")} yes={t("awayAskYes")} no={t("awayAskNo")} onClose={() => done(false)} onYes={() => done(true)}>
      <label className="m-unsend-quiet">
        <input type="checkbox" checked={quiet} onChange={(event) => setQuiet(event.target.checked)} />
        {t("awayAskQuiet")}
      </label>
    </Confirm>
  );
}
