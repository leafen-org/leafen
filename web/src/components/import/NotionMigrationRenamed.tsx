import { useTranslation } from "react-i18next";
import { rangeArrow } from "@/components/database/dateShapes";
import { pageHref } from "@/lib/navigation";
import { ownWords } from "@/lib/textDirection";
import type { NativeNotionMigrationRunReport } from "@/notionImportWire.generated";
import styles from "./ImportLeftOutKinds.module.css";

/** How many pairs the window lists; the report lists more. */
const SHOWN = 5;

/**
 * The pages a run again brought that look like ones it brought before by
 * another name or in another place: a tool that keeps notes as files tells a
 * renamed one as a new one, and the old one stays with what was added to it.
 * Both are here, each a link, as the report has them
 * (notion_migration_renamed_pages.go).
 */
export function NotionMigrationRenamed({ report }: { report: NativeNotionMigrationRunReport }) {
  const { t } = useTranslation("importDialog");
  const pages = report.renamed ?? [], count = report.renamedCount ?? pages.length;
  if (!pages.length) return null;
  const shown = pages.slice(0, SHOWN), rest = count - shown.length;
  return (
    <div data-notion-migration-renamed={count}>
      <p className={styles.line}>{t("tools.renamed", { count })}</p>
      <ul className={styles.places}>
        {shown.map((page) => (
          <li key={page.pageId}>
            <RenamedPage id={page.pageId} title={page.title} folder={page.folder} />{` ${rangeArrow()} `}
            <RenamedPage id={page.newPageId} title={page.newTitle} folder={page.newFolder} />
          </li>
        ))}
        {rest > 0 ? <li>{t("blockIssues.notWhole.morePages", { count: rest })}</li> : null}
      </ul>
    </div>
  );
}

/** One of the two, with the page it is under where both have one name. */
function RenamedPage({ id, title, folder }: { id: string; title: string; folder?: string }) {
  const { t } = useTranslation("common");
  return (
    <>
      <a className={styles.page} href={pageHref(id)} {...ownWords()}>{title.trim() || t("labels.untitled")}</a>
      {folder ? <> (<span {...ownWords()}>{folder}</span>)</> : null}
    </>
  );
}
