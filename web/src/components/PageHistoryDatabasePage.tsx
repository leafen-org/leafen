import { plainTitleOf } from "@/lib/closedMentions";
import { FilterIcon, LightningIcon, Search, SlidersIcon, SortIcon } from "@/icons/leafen";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { PageHistoryDatabaseName, PageHistoryShownTable, PageHistoryViewTabs, severalSources, usePhoneHistory } from "./PageHistoryInlineDatabase";
import { PageHistoryPhoneTools } from "./PageHistoryPhoneViews";
import type { PageHistoryMarks } from "./usePageHistoryMarks";
import styles from "./PageHistoryDatabasePage.module.css";

/**
 * A full-page database's own body in a version's preview: the page's title already names it, so its name isn't said
 * again; its views and its tools stand over the
 * table across the preview's width. Its views choose which of them the
 * version shows by, drawn as an inline database's (PageHistoryShownTable);
 * its tools answer nothing. One of several sources is named under the title
 * by the chosen tab's source, and its tabs choose which source's table then
 * shows.
 */
export function PageHistoryDatabasePage({ database, rowChanges, renamedProperties, changed, colorOf, workspaceId }: {
  database: PageHistoryDatabase;
  rowChanges?: ReadonlyMap<string, readonly PageHistoryRowMark[]>;
  renamedProperties?: ReadonlyMap<string, ReadonlySet<string>>;
  /** The version changed the database itself, whose block is its bar of views: outlined and counted. */
  changed?: boolean;
  colorOf?: PageHistoryMarks["color"];
  workspaceId?: string;
}) {
  const phone = usePhoneHistory();
  return (
    <section className={styles.frame} data-history-database-page={database.blockId} aria-label={plainTitleOf(database)}>
      {severalSources(database) ? <p className={styles.sourceName}><PageHistoryDatabaseName database={database} fallback="" /></p> : null}
      <div className={styles.bar} data-history-changed={changed ? "true" : undefined}
        data-history-database-tabs={database.blockId}>
        <PageHistoryViewTabs database={database} />
        {phone ? <PageHistoryPhoneTools /> : <div className={styles.tools} aria-hidden="true">
          <FilterIcon size="small" />
          <SortIcon size="small" />
          <LightningIcon size="small" />
          <Search size="small" />
          <SlidersIcon size="small" />
        </div>}
      </div>
      <PageHistoryShownTable database={database} asView="page" rowChanges={rowChanges} renamedProperties={renamedProperties} colorOf={colorOf} workspaceId={workspaceId} />
    </section>
  );
}
