// Said once, by the filter, the first time something is cleared from the
// activity: where it is found again. It goes by itself, or as it is pressed.
import { useEffect } from "react";

import { keep, kept } from "./kept";
import type { Words } from "./words";
import "./clearedTip.css";

const TOLD = "activity-cleared-told";

/** Whether where cleared items are is still to be said; noted as said from then on. */
export function tellsCleared(): boolean {
  if (kept(TOLD)) return false;
  keep(TOLD, "yes");
  return true;
}

export function ClearedTip({ t, onGone }: { t: Words; onGone: () => void }) {
  useEffect(() => {
    const timer = window.setTimeout(onGone, 8000);
    return () => window.clearTimeout(timer);
  }, []);
  return <button type="button" className="m-cleared-tip" role="status" onClick={onGone}>{t("clearedAreHere")}</button>;
}
