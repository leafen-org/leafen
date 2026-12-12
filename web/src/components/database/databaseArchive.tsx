import { createContext, useContext } from "react";
import { useTranslation } from "react-i18next";
import type { GraphBlock, GraphDataSource } from "@/contentGraph";
import { ArrowRight, Trash } from "@/icons/leafen";
import { pageHref } from "@/lib/navigation";
import { databaseBlockMembers } from "@/lib/nativeDataSourceManagement";
import { pushRoute } from "@/lib/router";
import { useLinkedSourceHref } from "./InlineDatabaseLinkedTitle";
import styles from "./DatabaseArchive.module.css";

/**
 * Whether the database shown is archived, as an inline database is
 * from its block menu's "보관": it stays where it is, its rows still open
 * and new ones are still made, all of them dimmed with the archive mark,
 * under a note that it is archived.
 */
export const DatabaseArchivedContext = createContext(false);

export function useDatabaseArchived() {
  return useContext(DatabaseArchivedContext);
}

/** "이 데이터베이스가 보관되었습니다.", between the database's tools and its rows. */
export function DatabaseArchivedBanner() {
  const { t } = useTranslation("databaseView");
  return (
    <div className={styles.banner} role="note" data-database-archived-banner>
      <Trash size="regular" aria-hidden="true" />
      <span>{t("archivedDatabase")}</span>
    </div>
  );
}

/**
 * A note that the source database is in the trash and can't be edited, and
 * "데이터베이스 보기 →", over a database whose source is in the trash where it
 * stands, or with its page: its rows stay, to read only. The database's own
 * page shows no note.
 * "데이터베이스 보기" opens the source's database alone: a database's own source,
 * this database (`ownHref`); a source it links, the database that owns it,
 * as the linked title opens it; a source whose page is in the trash, that
 * page.
 */
export function DatabaseSourceTrashedBanner({ block, source, ownHref }: {
  block: GraphBlock;
  source: GraphDataSource;
  ownHref?: string | null;
}) {
  const { t } = useTranslation("databaseView");
  const linkedHref = useLinkedSourceHref();
  const owner = databaseBlockMembers(block).linked.find(({ dataSourceId }) => dataSourceId === source.id)?.sourceContainerId;
  const href = source.sourcePageInTrash === true && source.pageId ? pageHref(source.pageId)
    : owner ? linkedHref(source, owner) : ownHref;
  return (
    <div className={styles.sourceTrashed} role="note" data-database-source-trashed-banner>
      <span className={styles.sourceTrashedNote}>
        <Trash size="large" aria-hidden="true" />
        <span>{t("sourceInTrash")}</span>
      </span>
      {href ? (
        <button type="button" className={styles.sourceTrashedOpen} onClick={() => pushRoute(href)}>
          {t("viewDatabase")}<ArrowRight size="small" aria-hidden="true" />
        </button>
      ) : null}
    </div>
  );
}
