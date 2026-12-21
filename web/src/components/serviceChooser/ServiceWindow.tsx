import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { isServicePlace } from "@/components/auth/commonSignIn";
import { onDesktopSettingsCommand } from "@/lib/desktopMenuCommands";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { useProductToast } from "@/lib/productToast";
import { pushRoute, replaceRoute, usePathname } from "@/lib/router";
import { askPreferencesOnStart, onServiceBar, openServiceFromWindow, tellServiceBar } from "@/lib/serviceWindow";
import { inTab, openInTab, underTabs } from "@/lib/windowTab";
import type { Session } from "@/types";
import { useOpenOnWeb } from "./useOpenOnWeb";

/** Which of the server's screens the window shows: a service's, or "chooser" for the start screen. */
export type WindowScreen = "pages" | "chooser" | "server" | "account" | "signOut";

const shownPlace = () => `${window.location.pathname}${window.location.search}${window.location.hash}`;

/**
 * The Mac and Windows app's window showing the server's services in itself
 * (desktop/service_window.go), for the screen it shows now: its title bar
 * names the service, with the way back to the start screen and the place
 * shown opened on the web (useOpenOnWeb.ts) beside it, and nothing of that
 * is drawn inside the screen. Opened on the web, the window stays where it
 * was. A service beside the pages (the messenger, the drive, an installed
 * app) whose address it came to is the server's own page, which a tab opens
 * (lib/serviceWindow.ts), this one back at its start screen.
 */
export function ServiceWindow({ session, outbox, screen }: {
  session: Session;
  outbox: Pick<NativePageMutationBrowser<unknown>, "readPendingCount" | "replay">;
  screen: WindowScreen;
}) {
  const { t } = useTranslation(["desktopLanding", "workspaceSettingsDialog"]);
  const { notify } = useProductToast();
  const name = screen === "pages" ? t("pages") : screen === "server" ? t("serverTitle")
    : screen === "account" ? t("workspaceSettingsDialog:navAccountGroup") : "";
  const start = t("startScreen");
  const services = t("switchService");
  const onWeb = t("openOnWeb");
  useEffect(() => tellServiceBar(name ? { name, start, services, onWeb } : null), [name, start, onWeb, services]);
  useEffect(() => () => tellServiceBar(null), []);

  const openOnWeb = useOpenOnWeb(session, outbox);
  const pressed = useRef(() => undefined as void);
  pressed.current = () => {
    void openOnWeb(shownPlace).then((opened) => {
      if (opened === false) notify(t("openFailed"), "error");
    });
  };
  useEffect(() => onServiceBar(() => pushRoute("/"), () => pressed.current()), []);

  // The pages open the app's preferences in their settings, and the start
  // screen over itself; from another screen they open over the start screen.
  useEffect(() => (screen === "server" || screen === "account" ? onDesktopSettingsCommand(() => {
    askPreferencesOnStart();
    pushRoute("/");
  }) : undefined), [screen]);

  const pathname = usePathname();
  const place = shownPlace();
  // With tabs, a place of the pages the page under their row came to — a link, a sign-in's end — opens in one, and the
  // start screen a page in a tab came to is the window's.
  useEffect(() => {
    const apart = underTabs() ? screen === "pages" : inTab() && screen === "chooser";
    if (!apart) return;
    void openInTab(underTabs() ? place : "/").catch(() => undefined);
    if (underTabs()) replaceRoute("/");
    else window.history.back();
  }, [screen, place]);
  useEffect(() => {
    if (isServicePlace(pathname)) openServiceFromWindow(shownPlace(), true);
  }, [pathname]);
  return null;
}
