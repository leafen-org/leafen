// ⇧Esc: everything read, after a window that asks — unless the reader asked not
// to be asked again (환경설정 › 읽음으로 표시, on every device of theirs).
import { Fragment, useState, type ReactNode } from "react";

import { Confirm } from "./Confirm";
import { prefNow, setMyPref } from "./myPrefs";
import type { Words } from "./words";

export function useAllRead(t: Words, all: () => void): { ask: () => void; window: ReactNode } {
  const [asking, setAsking] = useState(false);
  const [quiet, setQuiet] = useState(false);
  const ask = () => (prefNow("confirm_all_read") === "false" ? all() : setAsking(true));
  const window = asking ? (
    <Confirm
      t={t}
      title={t("allReadTitle")}
      yes={t("allReadYes")}
      onClose={() => (setAsking(false), setQuiet(false))}
      onYes={() => {
        if (quiet) void setMyPref("confirm_all_read", "false");
        setAsking(false);
        setQuiet(false);
        all();
      }}
    >
      <p>{t("allReadHelp").split("Shift+Esc").map((words, at) => <Fragment key={at}>{at > 0 && <strong>Shift+Esc</strong>}{words}</Fragment>)}</p>
      <label className="m-unsend-quiet">
        <input type="checkbox" checked={quiet} onChange={(event) => setQuiet(event.target.checked)} />
        {t("allReadDontAsk")}
      </label>
    </Confirm>
  ) : null;
  return { ask, window };
}
