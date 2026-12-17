import { useState } from "react";
import { useTranslation } from "react-i18next";
import { writeUncertainMark } from "@/lib/settingsErrors";
import styles from "./AdministratorSettingsPage.module.css";
import { SettingSwitch } from "./AdministratorSettingRows";

/**
 * The official phone apps' push relay, on unless turned off here for the
 * whole server (push_relay.go): off, the server takes no phone app's push
 * subscription and sends the relay nothing, and the subscriptions it keeps
 * go on once it is back on. Browsers' push doesn't change. The switch saves
 * as it is turned, with the rest of the settings as saved.
 */
export function AdministratorPushRelay({ on, busy, error, onSave }: {
  on: boolean;
  busy: boolean;
  /** The settings' last refusal, said under the switch. */
  error: string;
  onSave(enabled: boolean): Promise<void>;
}) {
  const { t } = useTranslation("serverConsole");
  // The switch shows the choice at once; a refusal puts it back.
  const [shown, setShown] = useState<boolean | null>(null);

  async function turn(enabled: boolean) {
    setShown(enabled);
    try {
      await onSave(enabled);
    } finally {
      setShown(null);
    }
  }

  return (
    <section className={styles.section} aria-labelledby="administrator-push-relay-title" data-administrator-push-relay={String(on)}>
      <div id="administrator-push-relay-title" className={styles.sectionTitle}>{t("pushRelay.title")}</div>
      <div className={styles.settingRows}>
        <SettingSwitch title={t("pushRelay.switch")} description={t("pushRelay.help")} on={shown ?? on} disabled={busy || shown !== null}
          onChange={(enabled) => void turn(enabled)} />
        {error ? <p className={styles.settingNote} role="alert" {...writeUncertainMark(error)}>{error}</p> : null}
      </div>
    </section>
  );
}
