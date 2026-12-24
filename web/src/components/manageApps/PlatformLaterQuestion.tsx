import { useState } from "react";
import { useTranslation } from "react-i18next";
import { answerPlatformLater, SERVER_PLATFORM_APPS as LIST, type PlatformOverview } from "@/components/admin/platformAppsApi";
import { platformRefusalText } from "@/components/admin/platformRefusals";
import { announceAppsChanged, keepAppsList, keptAppsList } from "@/lib/appsChangedEvents";
import type { Session } from "@/types";
import css from "./ManageApps.module.css";

/**
 * Asked once over the installed apps where the server's data came from
 * another server's backup: whether this one does what its apps had planned
 * there, which waits until it is answered (internal/platform/later_admin.go).
 * Told to leave it, a line says how much is on hold and offers to take it up.
 */
export function PlatformLaterQuestion({ session, overview }: { session: Session; overview: PlatformOverview }) {
  const { t } = useTranslation("serverConsole");
  const [pressed, setPressed] = useState<"run" | "leave" | "">("");
  const [error, setError] = useState("");
  const count = overview.laterHeld ?? 0;
  if (!count) return null;

  async function answer(run: boolean) {
    setPressed(run ? "run" : "leave");
    setError("");
    try {
      const now = await answerPlatformLater(session, run);
      const list = keptAppsList<PlatformOverview | null>(session, LIST) ?? overview;
      keepAppsList(session, LIST, { ...list, laterHeld: now.laterHeld, laterStopped: now.laterStopped });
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
        {overview.laterStopped ? null : <strong>{t("apps.platform.laterAskTitle")}</strong>}
        <span>{t(overview.laterStopped ? "apps.platform.laterStoppedNote" : "apps.platform.laterAskNote", { count })}</span>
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
