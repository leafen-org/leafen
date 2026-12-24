import { useState } from "react";
import { useTranslation } from "react-i18next";
import { AppRowIcon } from "@/components/admin/AppRowIcon";
import { managedByText } from "@/components/admin/PlatformAppManagers";
import { takePlatformManagers, type PlatformLeftManaged } from "@/components/admin/platformManagersApi";
import { platformRefusalText } from "@/components/admin/platformRefusals";
import { confirmAction } from "@/components/ConfirmActionDialog";
import { announceAppsChanged } from "@/lib/appsChangedEvents";
import { ownWords } from "@/lib/textDirection";
import type { Session } from "@/types";
import css from "./ManageApps.module.css";

/**
 * The apps someone else managed that aren't here while some of their files
 * are: their data was deleted and a legal hold or a retention rule keeps the
 * files, or a backup restored hasn't the app and the drive has its files. Those
 * stay out of the administrators' sight till they manage the app again, which
 * is here, as the app has no line of its own any more.
 */
export function ManagedAppsLeft({ session, left, busy }: { session: Session; left: readonly PlatformLeftManaged[]; busy: boolean }) {
  const { t } = useTranslation(["desktopLanding", "serverConsole"]);
  const [taking, setTaking] = useState("");
  const [failed, setFailed] = useState("");
  if (!left.length) return null;
  async function take(app: PlatformLeftManaged) {
    if (!await confirmAction({ message: t("serverConsole:apps.platform.managers.takeConfirm", { name: app.name }), detail: t("serverConsole:apps.platform.managers.takeDetail"),
      confirmLabel: t("serverConsole:apps.platform.managers.take") })) return;
    setTaking(app.id);
    setFailed("");
    try {
      await takePlatformManagers(session, app.id);
      announceAppsChanged();
    } catch (failure) {
      setFailed(platformRefusalText(failure, (key, values) => t(`serverConsole:${key}`, values), t("serverConsole:apps.platform.managers.failed")));
    } finally {
      setTaking("");
    }
  }
  return (
    <section aria-labelledby="managed-apps-left" data-managed-apps-left="">
      <h3 id="managed-apps-left" className={css.heading}>{t("manageApps.leftManaged")}</h3>
      <ul className={css.list}>
        {left.map((app) => (
          <li key={app.id} className={css.row} data-managed-app={app.id} data-off="">
            <span className={css.about}>
              <AppRowIcon className={css.icon} name={app.name} />
              <span className={css.words}>
                <span className={css.name} {...ownWords()}>{app.name}</span>
                <span className={css.facts}>
                  {[t(app.restored ? "manageApps.leftManagedRestored" : "manageApps.leftManagedNote"),
                    managedByText(app.managers, (key, values) => t(`serverConsole:${key}`, values))].join(" · ")}
                </span>
              </span>
            </span>
            <button type="button" className={css.button} disabled={busy || taking !== ""} onClick={() => void take(app)} data-managed-take={app.id}>{t("serverConsole:apps.platform.managers.take")}</button>
          </li>
        ))}
      </ul>
      {failed ? <p className={css.facts} role="alert">{failed}</p> : null}
    </section>
  );
}
