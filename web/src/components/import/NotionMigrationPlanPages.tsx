import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import type { Session } from "@/types";
import { ownWords } from "@/lib/textDirection";
import type { NativeNotionMigration, NativeNotionMigrationPage, NativeNotionMigrationPlan } from "../../notionImportWire.generated";
import { untitledPageDisplayTitle } from "../../lib/pageTitle";
import styles from "./NotionMigrationWindow.module.css";

/**
 * The pages a plan moves, by name: the first the scan answers with and how
 * many more. A plan without a database has them open, as they are all there
 * is of it to look at.
 */
export function NotionMigrationPlanPages({ migration, plan, session, workspaceId }: {
  migration: NativeNotionMigration;
  plan: NativeNotionMigrationPlan;
  session: Session;
  workspaceId: string;
}) {
  const { t } = useTranslation("importDialog");
  const [pages, setPages] = useState<readonly NativeNotionMigrationPage[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    api.notionMigrationScanItems(session, workspaceId, migration.id, "pages", "", { signal: controller.signal })
      .then((read) => setPages(read.pages ?? []))
      // The plan's other lines stand without them.
      .catch(() => undefined);
    return () => controller.abort();
  // eslint-disable-next-line react-hooks/exhaustive-deps -- the session's token may change under an open plan
  }, [migration.id, session.user.id, workspaceId]);
  const planned = new Map(plan.pages.map((page) => [page.sourceId, page]));
  const skipped = plan.pages.filter((page) => page.action === "skip").length;
  const moved = pages.filter((page) => planned.get(page.id)?.action !== "skip");
  if (!moved.length) return null;
  const total = Math.max(moved.length, migration.counts.pages - skipped);
  return (
    <details className={styles.planDatabase} open={!plan.databases.length} data-notion-migration-plan-pages={total}>
      <summary>{t("job.pages", { count: total })}</summary>
      <ul className={styles.planPages}>
        {moved.map((page) => (
          <li key={page.id} {...ownWords()}>{planned.get(page.id)?.title || page.title || untitledPageDisplayTitle("page")}</li>
        ))}
        {total > moved.length ? <li>{t("blockIssues.notWhole.morePages", { count: total - moved.length })}</li> : null}
      </ul>
    </details>
  );
}
