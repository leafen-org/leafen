import type { ReactNode } from "react";
import { styles } from "./notionTokenGuideStyles";
import { nameInitial } from "@/lib/nameInitial";

/** The words drawn in the Notion token guide's screens (notionTokenGuide:screen). */
export type NotionTokenGuideWords = Record<string, string> & {
  topTabs: string[];
  listColumns: string[];
  pageTabs: string[];
  pickerGroups: string[];
  pageNames: string[];
};

/** Notion's app around its developer tools: its sidebar, and the top bar's path to the page. */
export function NotionShell({ M, connection = false, children }: { M: NotionTokenGuideWords; connection?: boolean; children: ReactNode }) {
  return (
    <div className={styles.notionShell}>
      <div className={styles.notionSidebar} aria-hidden="true">
        <span className={styles.sideSearch} />
        <span className={styles.sideRow} style={{ width: "62%" }} />
        <span className={styles.sideRow} style={{ width: "78%" }} />
        <span className={styles.sideRow} style={{ width: "54%" }} />
        <span className={styles.sideRow} style={{ width: "70%" }} />
        <span className={styles.sideWorkspace}>
          <i>{nameInitial(M.workspaceName, { asWritten: true })}</i>
          <span className={styles.cellText}>{M.workspaceName}</span>
        </span>
      </div>
      <div className={styles.notionMain}>
        <div className={styles.notionTopbar}>
          <span className={styles.crumbGlyph} aria-hidden="true">{"{ }"}</span>
          <span className={styles.cellText}>{M.devTools}</span>
          <span className={styles.crumbSep} aria-hidden="true">/</span>
          <span className={styles.crumbGlyph} aria-hidden="true">⊞</span>
          <span className={styles.cellText}>{M.devConnections}</span>
          {connection ? (
            <>
              <span className={styles.crumbSep} aria-hidden="true">/</span>
              <span className={styles.cellText}>{M.integrationName}</span>
            </>
          ) : null}
        </div>
        <div className={styles.notionPage}>{children}</div>
      </div>
    </div>
  );
}

/** The connection's page: its name and its tabs, `active` the one shown. */
export function ConnectionHead({ M, active }: { M: NotionTokenGuideWords; active: number }) {
  return (
    <>
      <strong className={styles.pageTitle}>{M.integrationName}</strong>
      <div className={styles.pillTabs}>
        {M.pageTabs.map((tab, index) => (
          <span key={tab} data-active={index === active ? "true" : undefined}>
            {tab}
          </span>
        ))}
      </div>
    </>
  );
}

/** The small "New" mark Notion puts beside a field it added lately. */
export function NewBadge({ M }: { M: NotionTokenGuideWords }) {
  return <em className={styles.navBadge}>{M.newBadge}</em>;
}
