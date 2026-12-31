import { useEffect, useSyncExternalStore } from "react";
import { useTranslation } from "react-i18next";
import { CheckCircleFillIcon, X } from "@/icons/leafen";
import { untitledPageDisplayTitle } from "@/lib/pageTitle";
import styles from "./PageRestoredNotice.module.css";
import { joinSentences, together } from "@/lib/sentenceGap";

// The page a version was just restored on, wherever its history window
// opened, with the names of the databases the restore left as they are and
// what else it left, as the page and a touch screen both say it.
type RestoredPage = { pageId: string; kept: readonly string[]; left: string };
let restoredPage: RestoredPage | null = null;
const listeners = new Set<() => void>();

function setRestoredPage(next: RestoredPage | null) {
  if (restoredPage === next) return;
  restoredPage = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

/**
 * Says a version of the page was restored, and which databases it left as
 * they are now: each belongs to another database since. The band says it
 * alone, with no window waiting for a press.
 */
export function announcePageRestored(pageId: string, kept: readonly string[] = [], left = "") {
  setRestoredPage({ pageId, kept, left });
}

/**
 * The band under a page's top bar after a restore: blue words on a blue wash with a filled check, across the page
 * or its peek, until it is closed or another page is opened.
 */
export function PageRestoredNotice({ pageId }: { pageId: string }) {
  const { t } = useTranslation(["updatesPanel", "common"]);
  const restored = useSyncExternalStore(subscribe, () => restoredPage);
  useEffect(() => {
    if (restoredPage !== null && restoredPage.pageId !== pageId) setRestoredPage(null);
  }, [pageId]);
  if (restored?.pageId !== pageId) return null;
  const kept = restored.kept.map((name) => name || untitledPageDisplayTitle("database"));
  return (
    <div className={styles.notice} role="status" data-page-restored-notice>
      <CheckCircleFillIcon size="small" className={styles.icon} aria-hidden="true" />
      <span className={styles.text}>{kept.length > 0 ? <>
        {t("updatesPanel:versions.restoredKeptDatabases", { count: kept.length, names: together(kept) })}
        {/* Under the names, which end their line. */}
        {restored.left ? <><br />{restored.left}</> : null}
      </> : joinSentences([t("updatesPanel:versions.restoredPrevious"), restored.left])}</span>
      <button type="button" className={styles.close} onClick={() => setRestoredPage(null)}
        aria-label={t("common:actions.close")}>
        <X size="tiny" aria-hidden="true" />
      </button>
    </div>
  );
}
