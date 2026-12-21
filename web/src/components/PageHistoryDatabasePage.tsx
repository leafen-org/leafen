import { plainTitleOf } from "@/lib/closedMentions";
import { FilterIcon, LightningIcon, Search, SlidersIcon, SortIcon } from "@/icons/leafen";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import type { ViewType } from "@/lib/types";
import type { PageHistoryDatabase } from "@/pageHistoryWire.generated";
import { ViewTypeIcon, viewDisplayName } from "./database/databaseViewShared";
import { PageHistoryDatabaseName, PageHistoryShownTable, PageHistorySourceTabs, severalSources } from "./PageHistoryInlineDatabase";
import type { PageHistoryMarks } from "./usePageHistoryMarks";
import styles from "./PageHistoryDatabasePage.module.css";

/**
 * A full-page database's own body in a version's preview: the page's title already names it, so its name isn't said
 * again; its view tabs, the first one open, and its tools stand over the
 * table across the preview's width. Nothing in it can be pressed. One of
 * several sources is named under the title by the chosen tab's source, and
 * its tabs choose which source's table then shows.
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
  return (
    <section className={styles.frame} data-history-database-page={database.blockId} aria-label={plainTitleOf(database)}>
      {severalSources(database) ? <p className={styles.sourceName}><PageHistoryDatabaseName database={database} fallback="" /></p> : null}
      <div className={styles.bar} data-history-changed={changed ? "true" : undefined}
        data-history-database-tabs={severalSources(database) ? database.blockId : undefined}>
        {severalSources(database) ? <PageHistorySourceTabs database={database} /> : <div className={styles.tabs}>
          {(database.views ?? []).map((view, index) => (
            <span key={index} className={styles.tab} data-open={index === 0 ? "true" : undefined}>
              <ViewTypeIcon type={view.type as ViewType} size="small" />
              <span className={styles.tabName}>{viewDisplayName(view)}</span>
            </span>
          ))}
        </div>}
        <div className={styles.tools} aria-hidden="true">
          <FilterIcon size="small" />
          <SortIcon size="small" />
          <LightningIcon size="small" />
          <Search size="small" />
          <SlidersIcon size="small" />
        </div>
      </div>
      <PageHistoryShownTable database={database} rowChanges={rowChanges} renamedProperties={renamedProperties} colorOf={colorOf} workspaceId={workspaceId} />
    </section>
  );
}
