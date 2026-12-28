import { useTranslation } from "react-i18next";

import { useOfflinePill, useOfflineMarkHost } from "@/lib/offlinePill";

import styles from "./TopBarChrome.module.css";
import { TopBarUnsaved } from "./TopBarUnsaved";

/**
 * "오프라인" at the head of the bar's right side while the connection is lost:
 * 14px words in the secondary color in a 24px box with a faint 1px line,
 * round 4, 6px in, the next of the bar 28px after it; its tip says what
 * waits to be sent. Pressing it tries to connect again at once, which the
 * notice it replaced offered as "다시 시도", saying
 * "확인하는 중…" in its place meanwhile, as that button did. A phone's bar
 * has none: its drawer's struck-out cloud says it (SidebarOfflineMark), and
 * the notice at the foot.
 * With only the page's live connection lost, the server answering the rest,
 * it says that instead of "오프라인", and its tip what may stop one.
 * At an address that no longer reaches Leafen the tip says so, as the band
 * at the top does. A page whose text waits for a term the organization
 * blocks has its connection: the bar says it isn't saved, the tip why and in
 * which line, as its notice does, and pressing says that notice again.
 * Changes the server hasn't taken, the rest of it answering, are said in
 * the same place (TopBarUnsaved).
 */
export function TopBarOffline({ active }: { active: boolean }) {
  const { t } = useTranslation("syncStatusBadge");
  useOfflineMarkHost(active);
  const pill = useOfflinePill();
  if (!active || !pill) return null;
  if (pill.unsaved) return <TopBarUnsaved pill={{ ...pill, unsaved: pill.unsaved }} />;
  // At an address that no longer reaches Leafen it never syncs "once back online": the words are the
  // notice's that point to the band at the top (SyncStatusBadge).
  const tip = pill.held ? (pill.held.line ? t("dlpRefusedEditsInLine", { line: pill.held.line }) : t("dlpRefusedEdits"))
    : pill.addressGone ? t(pill.readOnly ? "addressGoneReadOnly" : "addressGone")
    : pill.liveLost ? t(pill.readOnly ? "liveLost.tipReadOnly" : "liveLost.tip")
    : pill.readOnly ? t("offlinePill.tipReadOnly")
    : pill.pending > 0 ? t("offlinePill.tipPending", { count: pill.pending })
    : t("offlinePill.tip");
  return (
    <button type="button" className={styles.offlinePill} data-topbar-offline data-icon-tip={tip}
      data-tip-wrap data-tip-keys={t(pill.held ? "offlinePill.heldHint" : "offlinePill.retryHint")} aria-busy={pill.retrying || undefined}
      data-topbar-held={pill.held ? "" : undefined} data-topbar-live-lost={pill.liveLost ? "" : undefined} disabled={pill.retrying} onClick={pill.retry}>
      {t(pill.retrying ? "retrying" : pill.held ? "offlinePill.heldLabel" : pill.liveLost ? "liveLost.label" : "offlinePill.label")}
    </button>
  );
}
