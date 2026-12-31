import { useState } from "react";
import { useTranslation } from "react-i18next";
import { answerHeldAppWork } from "@/components/admin/heldAppWorkApi";
import { SERVER_PLATFORM_APPS as LIST, type PlatformOverview } from "@/components/admin/platformAppsApi";
import { platformRefusalText } from "@/components/admin/platformRefusals";
import { announceAppsChanged, keepAppsList, keptAppsList } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import css from "./ManageApps.module.css";

/**
 * Asked once over the installed apps where another server may have the data
 * too — it came from that one's backup, or went on there —: whether this one
 * does what its apps do on their own, which waits until it is answered
 * (internal/platform/later_admin.go). Told to leave it, a line says how much is
 * on hold and offers to take it up. A server whose data came before what apps
 * do at set times waited too has only what they had planned on hold, and is
 * told of that alone. The band over the start screen and the pages asks the
 * same till it is answered (useHeldAppWorkNotice.tsx).
 */
export function PlatformLaterQuestion({ session, overview }: { session: Session; overview: PlatformOverview }) {
  const { t } = useTranslation("serverConsole");
  const [pressed, setPressed] = useState<"run" | "leave" | "">("");
  const [error, setError] = useState("");
  const count = overview.laterHeld ?? 0;
  if (!count) return null;
  const words = overview.workHeld ? "work" : "later";

  async function answer(run: boolean) {
    setPressed(run ? "run" : "leave");
    setError("");
    try {
      const now = await answerHeldAppWork(session, run);
      const list = keptAppsList<PlatformOverview | null>(session, LIST) ?? overview;
      keepAppsList(session, LIST, { ...list, laterHeld: now.laterHeld, workHeld: now.workHeld, laterStopped: now.laterStopped });
      announceAppsChanged();
    } catch (failure) {
      setError(platformRefusalText(failure, t, t("apps.changeFailed")));
    } finally {
      setPressed("");
    }
  }

  return (
    <div className={css.asked} data-platform-later-question={overview.laterStopped ? "stopped" : "asked"}>
      <span className={css.askedWords}>
        {overview.laterStopped ? null : <strong>{t(`apps.platform.${words}AskTitle`)}</strong>}
        <span>{t(`apps.platform.${words}${overview.laterStopped ? "StoppedNote" : "AskNote"}`, { count })}</span>
        {error ? <span className={css.said} data-error="" role="alert">{error}</span> : null}
      </span>
      {overview.laterStopped ? null : (
        <button type="button" className={css.button} disabled={pressed !== ""} data-platform-later="leave" onClick={() => void answer(false)}>{t("apps.platform.laterLeave")}</button>
      )}
      <button type="button" className={overview.laterStopped ? css.button : css.primary} disabled={pressed !== ""} data-platform-later="run"
        onClick={() => void answer(true)}>{t("apps.platform.laterRun")}</button>
    </div>
  );
}
