import { useTranslation } from "react-i18next";
import type { GraphBlock, GraphDataSource } from "@/contentGraph";
import { ArrowRight, LockIcon } from "@/icons/leafen";
import { useHeldDatabases } from "@/lib/heldDatabases";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { heldBackReason, usePageBusy } from "@/lib/pageBusy";
import { pushRoute } from "@/lib/router";
import { useLinkedSourceHref } from "./InlineDatabaseLinkedTitle";
import styles from "./DatabaseArchive.module.css";

/**
 * A note that the database shown is being moved back to the page it was on and
 * can only be read till it is, over a view linked to it from a page no move
 * holds: its own page says so in the page's band, with what frees it
 * (components/page/PageHeldBackBand.tsx), where "데이터베이스 보기 →" leads.
 * Whoever opens some of its items alone has no way there.
 */
export function DatabaseHeldBackBanner({ block, source, shown, pageId, principalId }: {
  block: GraphBlock;
  source: GraphDataSource;
  /** The sources the view shows, a dashboard's widgets' too. */
  shown: readonly string[];
  pageId: string;
  principalId: string | undefined;
}) {
  const { t } = useTranslation("databaseView");
  const linkedHref = useLinkedSourceHref();
  const held = useHeldDatabases(principalId, pageId);
  const pageHeld = heldBackReason(usePageBusy(pageId)) !== null;
  if (pageHeld || !shown.some((id) => held.includes(id))) return null;
  const owner = databaseBlockMembers(block).linked.find(({ dataSourceId }) => dataSourceId === source.id)?.sourceContainerId;
  const href = owner && held.includes(source.id) && source.openRowsAlone !== true ? linkedHref(source, owner) : null;
  return (
    <div className={styles.sourceTrashed} role="note" data-database-held-back-banner>
      <span className={styles.sourceTrashedNote}>
        <LockIcon size="regular" aria-hidden="true" />
        <span>{t("sourceHeldBack")}</span>
      </span>
      {href ? (
        <button type="button" className={styles.sourceTrashedOpen} onClick={() => pushRoute(href)}>
          {t("viewDatabase")}<ArrowRight size="small" aria-hidden="true" />
        </button>
      ) : null}
    </div>
  );
}
