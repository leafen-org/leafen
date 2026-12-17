import { useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { isServicePlace } from "@/components/auth/commonSignIn";
import { onDesktopSettingsCommand } from "@/lib/desktopMenuCommands";
import type { NativePageMutationBrowser } from "@/lib/nativePageMutationBrowser";
import { useProductToast } from "@/lib/productToast";
import { pushRoute, replaceRoute, usePathname } from "@/lib/router";
import { askPreferencesOnStart, keepWindowPlace, onServiceBar, openServiceFromWindow, tellServiceBar } from "@/lib/serviceWindow";
import type { Session } from "@/types";
import { useOpenOnWeb } from "./useOpenOnWeb";
import { windowStartHolds } from "./windowStartPlace";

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
 * app) whose address it came to is the server's own page, which the window
 * goes to (lib/serviceWindow.ts), its own page left at its start screen to
 * come back to. Where the window is — a place of the pages here, none on the
 * start screen and the server's own screens — the app keeps, and opens the
 * window there as it next starts; the place it opened at is checked as it
 * comes up, the start screen taking its place where it no longer holds
 * (windowStartPlace.ts).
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
  const userId = session.user.id;
  useEffect(() => keepWindowPlace(screen === "pages" ? place : null, userId), [screen, place, userId]);
  const sessionNow = useRef(session);
  sessionNow.current = session;
  useEffect(() => {
    let current = true;
    void windowStartHolds(sessionNow.current, shownPlace()).then((holds) => {
      if (!current) return;
      if (!holds) replaceRoute("/");
      else if (isServicePlace(pathname)) openServiceFromWindow(shownPlace(), true);
    });
    return () => {
      current = false;
    };
  }, [pathname]);
  return null;
}
