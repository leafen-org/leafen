import { useTranslation } from "react-i18next";
import { useSidebarLayout, useSidebarRoom } from "@/components/shell/AppShell";
import { HamburgerIcon as List, MenuIcon as SidebarPanel } from "@/icons/leafen";
import { useDocumentUnread } from "@/lib/documentChrome";
import { styles } from "./topBarStyles";
import { TopBarHistoryArrows } from "./TopBarHistoryArrows";
import badge from "../CountBadge.module.css";
import { cappedCount } from "@/lib/countCap";
import { shortcutCompactLabel } from "@/lib/keyboardShortcuts";
import { endSidebarPeek, holdSidebarPeek, releaseSidebarPeekFromButton } from "@/components/sidebar/sidebarPeek";
import { TopBarPhoneBack } from "./TopBarPhoneBack";
import { phoneBarTopRef } from "./TopBarPhoneTitle";

/**
 * The bar's ☰, which opens and closes the sidebar, with the inbox's unread
 * count over it. Every bar in the app's frame
 * draws it in the same place — a page's, a database row opened as its own
 * page, an app's — and it shows while the sidebar is
 * folded or on a phone. A screen outside the frame (a published page, a
 * share or view link) has no sidebar to open. A touch screen wider than a phone's draws the
 * sidebar's own panel mark there with no count, and after it the ← and → of the
 * tab's way back and forward (TopBarHistoryArrows). A page's bar on a phone
 * (`phoneBack`), a database row's page opened as its own page too, has its ‹
 * in this place instead (TopBarPhoneBack). On a
 * phone the ☰ marks its bar while the page beside it is at its top
 * (phoneBarTopRef), a page's bar by its title (usePhoneTitleAway).
 */
export function TopBarSidebarToggle({ phoneBack = false }: { phoneBack?: boolean }) {
  const { t } = useTranslation("topBar");
  const unread = useDocumentUnread();
  const { frame, phone, touch, toggleSidebarChrome } = useSidebarLayout(true), { sidebarCollapsed, sidebarOpen } = useSidebarRoom();
  if (!frame) return null;
  if (phone && phoneBack) return <TopBarPhoneBack />;
  const panel = touch && !phone;
  const label = t(sidebarCollapsed || !sidebarOpen ? "openSidebar" : "closeSidebar");
  // Named in a tip with its keys beside it, as the sidebar's own ⊟ is (SidebarTopActions).
  // The pointer on it floats the folded sidebar out over the page (sidebarPeek.ts).
  const peeks = sidebarCollapsed && !touch && !phone;
  return (
    <>
      <button
        type="button"
        ref={phone ? phoneBarTopRef : undefined}
        className={styles.hamburger}
        data-topbar-sidebar-toggle
        data-desktop-visible={sidebarCollapsed ? "true" : undefined}
        data-panel-mark={panel ? "true" : undefined}
        onClick={() => { endSidebarPeek(); toggleSidebarChrome(); }}
        onPointerEnter={peeks ? holdSidebarPeek : undefined}
        onPointerLeave={peeks ? releaseSidebarPeekFromButton : undefined}
        aria-label={label}
        title={label}
        data-tip-keys={shortcutCompactLabel("toggleSidebar")}
        data-tip-side="end-level"
        aria-expanded={sidebarCollapsed ? false : sidebarOpen}
      >
        {panel ? <SidebarPanel size="regular" aria-hidden="true" /> : <List size="regular" aria-hidden="true" />}
        {unread > 0 && !panel ? (
          <span className={styles.hamburgerBadge} data-topbar-unread aria-hidden="true">
            <span className={badge.digits}>{cappedCount(unread)}</span>
          </span>
        ) : null}
      </button>
      {panel ? <TopBarHistoryArrows /> : null}
    </>
  );
}
