import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { desktopUpdater, desktopUpdateSwitchShown, type DesktopUpdaterState } from "../../lib/desktopUpdater";
import { SettingSwitch } from "./AdministratorSettingRows";

/**
 * The desktop app's switch for updating itself, beside the
 * server's own update settings; a company's deployment decides it by the
 * environment and the switch only shows that. Only in the desktop app — the
 * Mac app and the Windows zip — and not in the Microsoft Store's, which the
 * store updates; on Linux, where the app only says a newer version is out, it
 * is the switch for that. `initial` is the state read with the window's other parts
 * (DesktopPreferences); without it the switch reads its own.
 */
export function AppAutoUpdateSetting({ initial }: { initial?: DesktopUpdaterState | null } = {}) {
  const { t } = useTranslation("serverConsole");
  const [state, setState] = useState<DesktopUpdaterState | null>(initial ?? null);
  const shown = desktopUpdateSwitchShown();

  useEffect(() => {
    if (!shown || initial !== undefined) return;
    void desktopUpdater.state().then(setState, () => setState(null));
  }, [initial, shown]);

  if (!shown || !state || state.store) return null;
  return (
    <SettingSwitch title={t(state.byHand ? "updates.appUpdateNotice" : "updates.appAutoUpdate")} on={state.enabled} disabled={state.managed} data-app-auto-update=""
      description={t(state.managed ? "updates.appAutoUpdateManaged" : state.byHand ? "updates.appUpdateNoticeHelp" : "updates.appAutoUpdateHelp")}
      onChange={(enabled) => {
        setState({ ...state, enabled });
        void desktopUpdater.setEnabled(enabled).catch(() => setState({ ...state }));
      }} />
  );
}
