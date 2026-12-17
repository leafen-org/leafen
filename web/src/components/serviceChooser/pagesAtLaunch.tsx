import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SettingSwitch } from "@/components/admin/AdministratorSettingRows";
import { pagesAtLaunch, setPagesAtLaunch, takePagesAtLaunch } from "@/lib/desktopBrowserOpen";
import { showWindowForLink } from "@/lib/packagedLinks";

/**
 * Whether the pages open on the web as the app starts, in place of its
 * window's start screen (desktop/pages_at_launch.go): read as the screen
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

// How long the window, hidden as the app starts, waits for the pages to open
// on the web before it shows: what holds them up — changes it still sends, a
// server that doesn't answer — says itself there, with the way to stop.
const SHOW_WINDOW_AFTER_MS = 1500;

/**
 * The pages as the app starts, where the person chose so: the app starts its
 * window hidden (desktop/pages_at_launch.go), and its start screen, as it
 * comes, opens them on the web as its "페이지" card does (`openPages`) —
 * once in the app's run. The window shows where that waits, and where they
 * didn't open.
 */
export function usePagesOpenedAtLaunch(inApp: boolean, openPages: () => Promise<boolean>) {
  const open = useRef(openPages);
  open.current = openPages;
  useEffect(() => {
    if (!inApp) return undefined;
    let live = true;
    void takePagesAtLaunch().then((asked) => {
      if (!asked) return;
      if (!live) {
        void showWindowForLink();
        return;
      }
      const show = window.setTimeout(() => void showWindowForLink(), SHOW_WINDOW_AFTER_MS);
      void open.current().then((opened) => {
        window.clearTimeout(show);
        if (!opened) void showWindowForLink();
      });
    }, () => undefined);
    return () => { live = false; };
  }, [inApp]);
}
