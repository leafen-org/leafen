import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { WindowSide } from "@/lib/windowTabs/windowSide";
import css from "./FailedTab.module.css";

/** What a tab shows whose server doesn't answer, in its page's place: it tries again as it is asked, and as the network comes back. */
export function FailedTab({ side }: { side: WindowSide }) {
  const { t } = useTranslation("windowTabs");
  const [trying, setTrying] = useState(false);
  const again = useCallback(() => {
    setTrying(true);
    void side.again().catch(() => setTrying(false));
  }, [side]);
  useEffect(() => {
    window.addEventListener("online", again);
    return () => window.removeEventListener("online", again);
  }, [again]);
  return (
    <main className={css.failed}>
      <p role="status">{t("failed")}</p>
      <button type="button" className={css.again} disabled={trying} onClick={again}>{t("again")}</button>
    </main>
  );
}
