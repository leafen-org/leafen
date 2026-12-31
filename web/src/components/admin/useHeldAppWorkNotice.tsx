import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { announceAppsChanged, onAppsChanged } from "@/lib/appsChangedEvents";
import { retryWhenServerMayAnswer } from "@/lib/serverReach";
import { joinSentences } from "@/lib/sentenceGap";
import { onWindowReturn } from "@/lib/windowReturn";
import type { Session } from "@/types";
import styles from "./BackupFailureNotice.module.css";
import { BandControls, BandWords } from "./BandWords";
import { answerHeldAppWork, readHeldAppWork, type HeldAppWork } from "./heldAppWorkApi";

/**
 * The band for a server's administrators while what its apps do on their own
 * waits for their word, as another server may have the data too — it came from
 * that one's backup, or went on there —: whether this one does it, answered in
 * the band, over the start screen and the pages, where they first come. The
 * question was in Server admin › Apps alone, so a server restored after its
 * computer broke sent no reminder and changed no screen's program, and nobody
 * was told (2026-12-30). Answered either way, here or by another administrator,
 * it is gone for all of them; what was left on hold is taken up at the list of
 * the apps. Nobody else is asked.
 */
export function useHeldAppWorkNotice(session: Session, administrator: boolean): ReactNode {
  const { t } = useTranslation("serverConsole");
  const [held, setHeld] = useState<HeldAppWork | null>(null);
  const [answering, setAnswering] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!administrator) {
      setHeld(null);
      return undefined;
    }
    let live = true, latest = 0;
    let stop = () => {};
    const read = () => {
      const mine = ++latest;
      void readHeldAppWork(session).then((now) => {
        if (!live || mine !== latest) return;
        stop();
        setHeld(now);
      }, () => undefined);
    };
    stop = retryWhenServerMayAnswer(read);
    const stopApps = onAppsChanged(read), stopReturn = onWindowReturn(read);
    read();
    return () => { live = false; stop(); stopApps(); stopReturn(); };
  }, [administrator, session]);
  if (!administrator || !held?.laterHeld || held.laterStopped) return null;

  const answer = (run: boolean) => {
    setAnswering(true);
    setFailed(false);
    void answerHeldAppWork(session, run).then((now) => {
      setHeld(now);
      announceAppsChanged();
    }, () => setFailed(true)).finally(() => setAnswering(false));
  };
  const asked = t("apps.platform.laterBand", { count: held.laterHeld });
  return (
    <div className={styles.suggestion} role="status" data-held-app-work-notice>
      <BandWords text={failed ? joinSentences([asked, t("apps.platform.laterBandFailed")]) : asked} />
      <BandControls>
        <button type="button" className={styles.suggestionAction} disabled={answering} data-held-app-work="leave"
          onClick={() => answer(false)}>{t("apps.platform.laterLeave")}</button>
        <button type="button" className={styles.suggestionAction} disabled={answering} data-held-app-work="run"
          onClick={() => answer(true)}>{t("apps.platform.laterRun")}</button>
      </BandControls>
    </div>
  );
}
