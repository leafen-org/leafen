// Settings › Manage apps: Connect more apps over the apps connected to the
// person's drive — here, the apps installed on the server that they let use it
// —, each with its name and what it does, 'Use by default' where it opens
// files, and Options › View product page and Disconnect from Drive. What an app
// may keep hidden by the Drive API (its app data folder) has no place here.
import { useState } from "react";
import { fromStart, sidesOf } from "@leafen/shared-web/readingSides";
import { appIcon, connectApp, disconnectApp, useInstalledApps, type InstalledApp } from "../files/apps";
import { t } from "../i18n";
import { Icon } from "../icons";
import { Menu } from "../Menu";
import { useActions } from "../files/actions";
import { guideUrl } from "../shell/guide";
import { useDrive } from "../state";

/** How wide an app's Options menu is (styles-settings.css). */
const appsMenuWidth = 320;

export function ManageApps() {
  const { settings, saveSettings, notify, fail } = useDrive();
  const actions = useActions();
  const apps = useInstalledApps().filter((app) => app.authorized);
  const [menu, setMenu] = useState<{ app: InstalledApp; x: number; y: number } | null>(null);
  const defaults = settings.defaultApps ?? [];
  const setDefault = (app: InstalledApp, on: boolean) =>
    void saveSettings({ defaultApps: on ? [...defaults, app.id] : defaults.filter((id) => id !== app.id) });
  const disconnect = (app: InstalledApp) =>
    void disconnectApp(app).then(() => notify(t("apps.disconnected", { name: app.name })), fail);
  return (
    <section className="settings-section settings-apps" aria-label={t("apps.manageTitle")}>
      <h2>{t("apps.manageTitle")}</h2>
      <div className="settings-apps-head">
        <button className="outline-button settings-button" onClick={() => actions.connectApps()}>
          {t("apps.connectMore")}
        </button>
        {/* The way to more on apps, beside it. */}
        <a href={guideUrl("settings")} target="_blank" rel="noreferrer">{t("share.learnMore")}</a>
      </div>
      {apps.length ? (
        <ul className="settings-app-list">
          {apps.map((app) => (
            <li key={app.id}>
              {appIcon(app) ? <img src={appIcon(app)} alt="" width={32} height={32} /> : <Icon name="grid" size={32} />}
              <span className="grow settings-app-name">
                <span className="file-name">{app.name}</span>
                {app.shortDescription && <span className="settings-said">{app.shortDescription}</span>}
              </span>
              {app.openUrlTemplate && (
                <label className="choice">
                  <input
                    type="checkbox"
                    checked={defaults.includes(app.id)}
                    aria-label={t("apps.useByDefaultFor", { name: app.name })}
                    onChange={(event) => setDefault(app, event.target.checked)}
                  />
                  {t("apps.useByDefault")}
                </label>
              )}
              <button
                className="outline-button"
                aria-haspopup="menu"
                aria-label={t("apps.optionsFor", { name: app.name })}
                onClick={(event) => {
                  // Right under the button, its right edge at the button's.
                  const box = event.currentTarget.getBoundingClientRect();
                  setMenu({ app, x: fromStart(sidesOf(box).end - appsMenuWidth), y: box.bottom });
                }}
              >
                {t("apps.options")}
                <Icon name="down" size={16} />
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="settings-said">{t("apps.noneConnected")}</p>
      )}
      {menu && (
        <Menu
          className="apps-menu"
          items={[
            { label: t("apps.productPage"), onSelect: () => connectApp(menu.app) },
            { label: t("apps.disconnect"), onSelect: () => disconnect(menu.app) },
          ]}
          x={menu.x}
          y={menu.y}
          onClose={() => setMenu(null)}
        />
      )}
    </section>
  );
}
