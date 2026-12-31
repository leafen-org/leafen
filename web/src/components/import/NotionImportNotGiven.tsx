import { useTranslation } from "react-i18next";

import { pageHref } from "@/lib/navigation";
import { ownWords } from "@/lib/textDirection";
import {
  nativeNotionImportBlockIssueReasons as reasons,
  type NativeNotionImportJob,
  type NativeNotionImportNotWhole,
  type NativeNotionImportNotWholePage,
  type NativeNotionMigrationIssue,
} from "@/notionImportWire.generated";
import { listedPageNameKind, untitledPageDisplayTitle } from "../../lib/pageTitle";
import styles from "./ImportDialog.module.css";
import own from "./NotionImportNotWhole.module.css";

// What Notion didn't give the connection, said before anything else that
// didn't come: each with the page it was in, its name — one Notion never named
// is a page or database, by the text that mentions it — and its address in
// Notion, where the person adds the connection. The report, the agent's status
// and the notice count and name the same (notion_import_not_given_words.go).

type Unit = "page" | "page_or_database" | "moved" | "database" | "linked_database" | "synced_block" | "page_link" | "database_template" | "row";

/** What an item of the tally counts, as the report says it. */
function unitOf(reason: string): Unit {
  switch (reason) {
    case reasons.contentNotGiven: return "page";
    case reasons.movedNotGiven: return "moved";
    case reasons.databaseUnavailable: return "database";
    case reasons.linkedSourceUnavailable: return "linked_database";
    case reasons.syncedNotGiven: return "synced_block";
    case reasons.linkNotGiven: return "page_link";
    case reasons.templateNotGiven: return "database_template";
    case reasons.rowNotGiven: return "row";
  }
  return "page_or_database";
}

/** The way to one in Notion, in a tab of its own. */
function OpenInNotion({ address }: { address?: string }) {
  const { t } = useTranslation("importDialog");
  return address ? <>
    {" — "}
    <a href={address} target="_blank" rel="noopener noreferrer" className={own.open} data-notion-not-given-open>{t("blockIssues.openInNotion")}</a>
  </> : null;
}

/** One of them: the page it was in, linked, its name and its address. */
function NotGivenPlace({ item, page }: { item: NativeNotionImportNotWhole; page: NativeNotionImportNotWholePage }) {
  const { t } = useTranslation("importDialog");
  const title = page.template
    ? (page.pageTitle.trim() ? t("blockIssues.notWhole.template", { name: page.pageTitle }) : t("blockIssues.notWhole.templateUnnamed"))
    : page.pageTitle || untitledPageDisplayTitle(listedPageNameKind(page));
  const unit = unitOf(item.reason);
  // A row left empty is said by its own page.
  const what = page.subject
    ? (item.reason === reasons.pageNotGiven ? t("blockIssues.mentionedIn", { line: page.subject }) : page.subject)
    : unit === "page" || unit === "moved" ? "" : t(`blockIssues.notWhole.what.${unit}`);
  return (
    <li>
      {page.pageId ? <a href={pageHref(page.pageId)} {...ownWords()}>{title}</a> : <bdi>{title}</bdi>}
      {what ? <>{" › "}<bdi>{what}</bdi></> : null}
      <OpenInNotion address={page.address} />
    </li>
  );
}

/** A finished move's, over the rest of what didn't come whole and what to do with Notion next. */
export function NotionImportNotGiven({ job }: { job: NativeNotionImportJob }) {
  const { t } = useTranslation("importDialog");
  const items = (job.report.notWhole ?? []).filter((item) => item.kind === "not_given");
  const total = job.report.notGivenIssues ?? 0;
  if (total === 0) return null;
  return (
    <div className={styles.omissionNotice} data-notion-not-given={total}>
      <strong>{t("blockIssues.notGiven", { count: total })}</strong>
      <p className={styles.omissionHint}>{t("blockIssues.notGivenHint")}</p>
      <ul className={own.items}>
        {items.map((item) => {
          const pages = item.pages ?? [];
          const rest = Math.max(0, (item.pagesTotal || pages.length) - pages.length);
          return (
            <li key={item.reason} data-notion-not-given-reason={item.reason}>
              {t(`blockIssues.notWhole.${unitOf(item.reason)}`, {
                count: item.count, why: t(`blockIssues.notWhole.why.${item.reason}`, { defaultValue: item.reason }),
              })}
              <ul className={own.places}>
                {pages.map((page, index) => <NotGivenPlace key={`${index}\u0000${page.address}`} item={item} page={page} />)}
                {rest > 0 ? <li>{t("blockIssues.notWhole.morePages", { count: rest })}</li> : null}
              </ul>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** What the scan found so, to add to the connection before the move: those with an address in Notion. */
export function notionMigrationNotGiven(issues: readonly NativeNotionMigrationIssue[]) {
  return issues.filter((issue) => issue.address);
}

function planUnitOf(code: string) {
  if (code === "page_unavailable") return "page";
  if (code === "blocks_unavailable") return "block";
  const unit = unitOf(code);
  return unit === "moved" ? "page_or_database" : unit;
}

/** A draft's, over the rest of what can't move as it is. */
export function NotionMigrationNotGiven({ issues }: { issues: readonly NativeNotionMigrationIssue[] }) {
  const { t } = useTranslation(["importDialog", "common"]);
  if (!issues.length) return null;
  return (
    <div className={styles.omissionNotice} data-notion-migration-not-given={issues.length}>
      <strong>{t("importDialog:migration.notGiven", { count: issues.length })}</strong>
      <p className={styles.omissionHint}>{t("importDialog:migration.notGivenHint")}</p>
      <ul className={`${own.items} ${own.planPlaces}`}>
        {issues.map((issue) => (
          <li key={issue.sourceId} data-notion-migration-issue={issue.code}>
            {issue.parentId ? <><bdi>{issue.parentTitle || t("common:labels.untitled")}</bdi>{" › "}</> : null}
            <bdi>{issue.sourceTitle || t(`importDialog:blockIssues.notWhole.what.${planUnitOf(issue.code)}`)}</bdi>
            <OpenInNotion address={issue.address} />
          </li>
        ))}
      </ul>
    </div>
  );
}
