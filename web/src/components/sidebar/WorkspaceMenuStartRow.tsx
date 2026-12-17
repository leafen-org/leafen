import { useTranslation } from "react-i18next";
import { MoreAppsIcon } from "@/icons/leafen";
import { appWindowHere } from "@/lib/desktopLanding";
import { NativeActionMenuItem } from "@/lib/nativeActionMenu";
import { chooserAtRoot } from "@/lib/pagesEntrance";
import { pushRoute } from "@/lib/router";
import { useSomeServiceAnswers } from "@/lib/serverServices";
import { showsStartScreenLine, START_SCREEN_PATH } from "../../../../shared-web/src/startScreen";
import { styles } from "./sidebarStyles";

/**
 * The workspace menu's way back to the server's start screen, where its
 * services are chosen, as every service's own menu has
 * (shared-web/src/startScreen.ts): for everyone, in a browser's tab where
 * the root is that screen (not the app's window, whose title bar has its own
 * way back, nor the pages installed as an app), and only while a service
 * beside the pages answers.
 */
export function WorkspaceMenuStartRow({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation("sidebar");
  const others = useSomeServiceAnswers();
  if (!showsStartScreenLine(others) || !chooserAtRoot() || appWindowHere()) return null;
  return (
    <NativeActionMenuItem type="button" className={styles.workspaceMenuItem} data-workspace-menu-item data-workspace-menu-start
      role="menuitem" onClick={() => { onClose(); pushRoute(START_SCREEN_PATH); }}>
      <MoreAppsIcon size="regular" aria-hidden="true" />
      <span>{t("startScreen")}</span>
    </NativeActionMenuItem>
  );
}
