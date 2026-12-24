import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { firstRunStepsSkipped, reopenFirstRun, type FirstRunStep } from "@/lib/firstRunSteps";
import { onServerSettingsChanged } from "@/lib/serverSettingsEvents";
import { userErrorText, writeUncertainMark } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { styles } from "./accountSettingsStyles";
import { listed } from "@/lib/sentenceGap";

/**
 * "설치 때 건너뛴 것 마저 하기": the first run's steps left for later — the
 * outside address and outside agents — brought back from
 * Settings, in the app and in a browser alike; Settings closes and the steps
 * show (useFirstRun). One done elsewhere meanwhile — the outside address an
 * agent turned on — leaves the list as the server's settings change, not at
 * the next reload. Bringing them back needs the server — the
 * steps are done there — so a press it doesn't answer leaves the section as
 * it was and says so, as the window's other changes do (2026-12-02: with the
 * connection lost the section went and nothing came back, unsaid).
 */
export function FirstRunSkipped({ session }: { session: Session }) {
  const { t } = useTranslation("desktopBackground");
  const [skipped, setSkipped] = useState<readonly FirstRunStep[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    let current = true;
    const read = (anew: boolean) => void firstRunStepsSkipped(session, anew)
      .then((steps) => { if (current) setSkipped(steps); }, () => undefined);
    read(false);
    const stop = onServerSettingsChanged(() => read(true));
    return () => { current = false; stop(); };
  }, [session]);
  if (skipped.length === 0) return null;
  // A section of its own, as the rows above: what was left and the way back
  // to it, not a button hanging under the last row.
  return (
    <section className={styles.section} role="region" aria-label={t("finishSkippedSection")}>
      <div className={styles.sectionTitle}>{t("finishSkippedSection")}</div>
      <div className={styles.securityRow}>
        <div className={styles.securityInstruction}>
          <strong>{t("finishSkipped")}</strong>
          <span>{t("finishSkippedSteps", { steps: listed(skipped.map((step) => t(`finishSkippedStep.${step}`))) })}</span>
        </div>
        <button type="button" className={styles.secondaryButton} data-first-run-finish-skipped
          onClick={() => {
            const before = skipped;
            setSkipped([]);
            setError("");
            void reopenFirstRun(session).catch((caught: unknown) => {
              setSkipped(before);
              setError(userErrorText(caught, "", true));
            });
          }}>
          {t("finishSkippedButton")}
        </button>
      </div>
      {error ? <div className={styles.notice} role="alert" {...writeUncertainMark(error)}>{error}</div> : null}
    </section>
  );
}
