import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { AppPersonLocation, AppPersonLocationList } from "@/appPlatformWire.generated";
import { appText } from "@/components/admin/administratorAppsApi";
import { PendingCheckbox } from "@/components/PendingCheckbox";
import { keptAppsList, useAppsListReading } from "@/lib/appsChangedEvents";
import { settingsErrorMessage } from "@/lib/settingsErrors";
import type { Session } from "@/types";
import { readPersonLocations, setPersonLocation } from "./personAppsApi";
import { appLocationSaid } from "./useAppLocation";
import adminStyles from "@/components/admin/AdministratorApps.module.css";
import styles from "./PersonAppsPage.module.css";

/**
 * The page plugins the person uses that ask where they are, each let know it
 * or not: what they said as it asked them (useAppLocation.ts), changed here.
 */
export function PersonAppLocations({ session }: { session: Session }) {
  const { t, i18n } = useTranslation("common");
  // The list read last in this tab shows at once, the server's answer replacing it.
  const [apps, setApps] = useState<AppPersonLocation[]>(() => keptAppsList<AppPersonLocationList>(session, "locations")?.apps ?? []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Read again when an app is installed, removed or given to the person.
  const adopt = useAppsListReading(session, "locations", readPersonLocations, (list) => setApps(list.apps));

  async function change(app: AppPersonLocation, on: boolean) {
    setBusy(true);
    setError("");
    try {
      const changed = await setPersonLocation(session, app.installId, on);
      adopt({ apps: apps.map((each) => (each.installId === changed.installId ? changed : each)) });
      appLocationSaid(app.installId);
    } catch (failure) {
      setError(settingsErrorMessage(failure, t("appPeople.locations.failed")));
    } finally {
      setBusy(false);
    }
  }

  if (!apps.length && !error) return null;
  return (
    <section className={styles.credentials} data-person-app-locations>
      <h2 className={styles.heading}>{t("appPeople.locations.title")}</h2>
      <p className={styles.note}>{t("appPeople.locations.note")}</p>
      {error ? <div className={adminStyles.error} role="alert">{error}</div> : null}
      <ul className={styles.credentialList}>
        {apps.map((app) => (
          <li key={app.installId} className={styles.credential}>
            <label className={styles.credentialText}>
              <span className={styles.credentialName}>
                <PendingCheckbox checked={app.let === "yes"} busy={busy} data-person-app-location={app.installId}
                  onChange={(on) => void change(app, on)} />{" "}{appText(app.appName, i18n.language)}
              </span>
            </label>
          </li>
        ))}
      </ul>
    </section>
  );
}
