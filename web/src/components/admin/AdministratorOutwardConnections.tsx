import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "../../api";
import type { AdministratorOutwardConnections as OutwardConnections } from "../../administratorWire.generated";
import { useAppPlatformMissing } from "../../lib/appPlatformAvailability";
import { productErrorMessage } from "../../lib/productErrorPresentation";
import type { Session } from "../../types";
import styles from "./AdministratorSettingsPage.module.css";
import dataStyles from "./AdministratorDataManagement.module.css";
import { SettingSwitch } from "./AdministratorSettingRows";
import { ReadFailed } from "../ReadFailed";

/**
 * The one switch for a closed network (outward_connections.go): on, the
 * server reaches outside its network only for what the self-hosting guide
 * lists; off, nothing past this computer and its network. A choice saves as
 * it is made, as the read log's does; LEAFEN_OUTWARD_CONNECTIONS=off holds it
 * off for the whole deployment.
 */
export function AdministratorOutwardConnections({ session }: { session: Session }) {
  const { t } = useTranslation("serverConsole");
  // A phone's own server keeps to the phone and its network, not a computer's.
  const phone = useAppPlatformMissing() === "phone";
  const [saved, setSaved] = useState<OutwardConnections | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [readTurn, setReadTurn] = useState(0);
  const mounted = useRef(true);

  useEffect(() => {
    mounted.current = true;
    const controller = new AbortController();
    api.outwardConnections(session, controller.signal).then(setSaved).catch((cause) => {
      if (!controller.signal.aborted) setError(productErrorMessage(cause, "administratorOutwardConnections.read"));
    });
    return () => {
      mounted.current = false;
      controller.abort();
    };
  }, [readTurn, session]);

  async function save(enabled: boolean) {
    if (busy || !saved) return;
    setBusy(true);
    setError("");
    // The switch shows the choice at once; a refusal puts it back.
    setSaved({ ...saved, enabled });
    try {
      const next = await api.saveOutwardConnections(session, { enabled });
      if (mounted.current) setSaved(next);
    } catch (cause) {
      if (!mounted.current) return;
      setSaved(saved);
      setError(productErrorMessage(cause, "administratorOutwardConnections.save"));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  return (
    <section className={styles.section} aria-labelledby="administrator-outward-title" data-administrator-outward={saved ? String(saved.enabled && !saved.environmentDisabled) : undefined}>
      <div id="administrator-outward-title" className={styles.sectionTitle}>{t("outward.title")}</div>
      {saved ? (
        <div className={styles.settingRows}>
          <SettingSwitch title={t("outward.switch")} on={saved.enabled && !saved.environmentDisabled} disabled={busy || saved.environmentDisabled}
            description={saved.environmentDisabled ? t("outward.environmentOff") : t(phone ? "outward.helpPhone" : "outward.help")}
            onChange={(enabled) => void save(enabled)} />
        </div>
      ) : null}
      {!saved && error ? <ReadFailed message={error} onRetry={() => { setError(""); setReadTurn((turn) => turn + 1); }} /> : (
        <div className={dataStyles.live} data-error={error ? "true" : undefined} role={error ? "alert" : "status"} aria-live="polite">
          {error}
        </div>
      )}
    </section>
  );
}
