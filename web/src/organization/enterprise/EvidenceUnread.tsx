import { useTranslation } from "react-i18next";

import chromeStyles from "@/components/WorkspaceSettingsChrome.module.css";
import { styles } from "@/components/settings/workspaceSettingsOverviewStyles";
import type { EvidenceExport } from "./evidenceExport";

/** How many blocks the last file made here hasn't the words of, said until the next is made and not in a notice that goes. */
export function EvidenceUnread({ evidence, from, busy }: { evidence: EvidenceExport; from: string; busy: boolean }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (busy || evidence.unread.from !== from || evidence.unread.blocks === 0) return null;
  return (
    <div className={`${chromeStyles.notice} ${styles.rowNotice}`} data-tone="neutral" role="status" data-discovery-unread>
      {t("enterpriseDiscoveryUnread", { count: evidence.unread.blocks })}
    </div>
  );
}
