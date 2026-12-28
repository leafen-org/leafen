import { useTranslation } from "react-i18next";

import { CloudOffIcon } from "@/icons/leafen";
import { useOfflineMarkHost, useOfflinePill } from "@/lib/offlinePill";
import { useModalOverPage } from "@/lib/offlineNoticeRoom";
import { useSidebarLayout, useSidebarRoom } from "@/components/shell/AppShell";

import { styles } from "./sidebarStyles";

/**
 * A struck-out cloud after the workspace's name while the connection
 * is lost, at the sidebar's foot and in a phone's drawer alike, beside the top bar's "오프라인" (offlinePill.ts).
 * Inside the switcher's button the same words are its tip. While a phone's drawer is open it is
 * what says so: the notice at the window's foot steps aside, as it covered
 * the drawer's foot. Under a window opened from it (settings, members) the
 * drawer stays open but says nothing, and the notice stands over the window
 * (2026-12-03 on a phone: settings over the drawer showed neither). A page
 * held for a term the organization blocks lost no connection: no cloud, but
 * its "저장 안 됨" at the window's foot steps aside for the open drawer too,
 * as it would cover the drawer's foot.
 */
export function SidebarOfflineMark() {
  const { t } = useTranslation("syncStatusBadge");
  const { phone } = useSidebarLayout(true), { sidebarOpen } = useSidebarRoom();
  const covered = useModalOverPage();
  const pill = useOfflinePill();
  useOfflineMarkHost(phone && sidebarOpen && !covered);
  if (!pill || pill.held || pill.unsaved) return null;
  // At an address that no longer reaches Leafen, no reconnecting here: the band at the top takes the new one.
  const body = pill.addressGone ? t(pill.readOnly ? "addressGoneReadOnly" : "addressGone")
    : pill.liveLost ? t(pill.readOnly ? "liveLost.tipReadOnly" : "liveLost.tip") : t("offlineMark.body");
  const title = t(pill.liveLost ? "liveLost.label" : "offlineMark.title");
  return (
    <span className={styles.wsOffline} role="img" aria-label={title} data-sidebar-offline
      data-icon-tip={`**${title}**\n${body}`} data-tip-wrap>
      <CloudOffIcon size="regular" aria-hidden="true" />
    </span>
  );
}
