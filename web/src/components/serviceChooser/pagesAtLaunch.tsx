import { useCallback, useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingSwitch } from "@/components/admin/AdministratorSettingRows";
import { pagesAtLaunch, setPagesAtLaunch } from "@/lib/desktopBrowserOpen";

/**
 * Whether the pages open in a tab of the app's window as it starts, in place
 * of its start screen (desktop/pages_at_launch.go): read as the screen
 * opens, and kept as the person changes it. Only the app's window has it
 * (`inApp`); null until read, and where it couldn't be.
 */
export function usePagesAtLaunch(inApp: boolean) {
  const [atLaunch, setAtLaunch] = useState<boolean | null>(null);
  useEffect(() => {
    if (!inApp) return undefined;
    let current = true;
    void pagesAtLaunch().then((read) => { if (current) setAtLaunch(read); }, () => undefined);
    return () => { current = false; };
  }, [inApp]);
  // A choice shows at the press, and goes back if the app refuses it.
  const choose = useCallback((chosen: boolean) => {
    setAtLaunch(chosen);
    void setPagesAtLaunch(chosen).then(setAtLaunch, () => setAtLaunch(!chosen));
  }, []);
  return { atLaunch, choose };
}

/** The switch for the pages as the app starts ("열 때 바로 페이지 열기"), in the app's preferences and its settings. */
export function PagesAtLaunchSetting({ on, onChange }: { on: boolean; onChange(atLaunch: boolean): void }) {
  const { t } = useTranslation("desktopLanding");
  return <SettingSwitch title={t("pagesWindow.atLaunchTitle")} on={on} description={t("pagesWindow.atLaunchHelpHere")}
    onChange={onChange} data-desktop-pages-at-launch={on ? "on" : "off"} />;
}
