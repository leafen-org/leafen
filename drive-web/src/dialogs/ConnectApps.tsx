// Connect more apps, as the original's window from Open with and New ›
// More: there it is Google's marketplace; here the server's administrator
// installs apps, so the window lists those installed that the person may use
// and hasn't connected — for a file, those that open it. Connect opens the
// app, where the server asks the person to let it use the drive.
import type { DriveFile } from "../api";
import { appIcon, connectApp, opensFile, useInstalledApps } from "../files/apps";
import { t } from "../i18n";
import { Icon } from "../icons";
import { useDrive } from "../state";
import { Dialog } from "./Dialog";

export function ConnectApps({ file }: { file?: Pick<DriveFile, "name" | "mimeType" | "driveId"> }) {
  const { closeDialog } = useDrive();
  const apps = useInstalledApps();
  const offered = apps.filter((app) => !app.authorized && (!file || opensFile(app, file)));
  return (
    <Dialog
      title={t("apps.connectMoreMenu")}
      wide
      actions={
        <button className="text-button" onClick={closeDialog}>
          {t("dialog.close")}
        </button>
      }
    >
      {offered.length ? (
        <ul className="connect-apps" aria-label={t("apps.connectMoreMenu")}>
          {offered.map((app) => (
            <li key={app.id}>
              {appIcon(app) ? <img src={appIcon(app)} alt="" width={32} height={32} /> : <Icon name="grid" size={32} />}
              <span className="grow file-name">{app.name}</span>
              <button className="outline-button" onClick={() => (connectApp(app), closeDialog())}>
                {t("apps.connect")}
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="settings-said">{t(file ? "apps.noneForFile" : "apps.none")}</p>
      )}
      <p className="settings-said">{t("apps.installedBy")}</p>
    </Dialog>
  );
}
