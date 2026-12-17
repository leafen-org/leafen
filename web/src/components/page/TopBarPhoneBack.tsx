import { useTranslation } from "react-i18next";
import { useSidebarLayout, useSidebarRoom } from "@/components/shell/AppShell";
import { ChevronLeft } from "@/icons/leafen";
import { useHistoryReach } from "@/lib/historyReach";
import { stepTakenFromDrawer } from "@/lib/phoneDrawerSteps";
import { styles } from "./topBarStyles";
import css from "./TopBarPhoneBack.module.css";

/**
 * A phone's page bar starts with ‹, as an app's page does: it goes back to
 * the screen shown before. A page opened from the drawer, the first one
 * this tab showed, or the one the service chooser's "페이지" opened, has the
 * drawer behind it — the place an app's home tab would be, which a page in a
 * browser has no tab for — so there ‹ opens the drawer (phoneDrawerSteps.ts),
 * saying whether the drawer is open as the sidebar's own button does.
 */
export function TopBarPhoneBack() {
  const { t } = useTranslation("topBar");
  const reach = useHistoryReach();
  const { toggleSidebarChrome } = useSidebarLayout(true), { sidebarOpen } = useSidebarRoom();
  const toDrawer = !reach.back || stepTakenFromDrawer();
  const label = t(toDrawer ? "openSidebar" : "goBack");
  return (
    <button
      type="button"
      className={`${styles.hamburger} ${css.back}`}
      data-topbar-sidebar-toggle
      data-topbar-phone-back
      onClick={() => {
        if (!reach.back || stepTakenFromDrawer()) toggleSidebarChrome();
        else window.history.back();
      }}
      aria-label={label}
      title={label}
      aria-expanded={toDrawer ? sidebarOpen : undefined}
    >
      <ChevronLeft aria-hidden="true" />
    </button>
  );
}
