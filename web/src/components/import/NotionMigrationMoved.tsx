import { useTranslation } from "react-i18next";
import { countText } from "@/lib/i18n";
import type { NativeNotionImportJob, NativeNotionMigrationRunReport } from "../../notionImportWire.generated";
import { joinSentences } from "@/lib/sentenceGap";

/**
 * What a finished move moved, as its report counts it and an agent's status
 * carries it (the run's report, runReport.moved — as Notion counts them: the
 * page Leafen makes to hold a full-page database is no page of Notion's);
 * where that differs from what the plan brought, the plan's counts beside it
 * and why, as the report says (2026-12-09: the window said the plan's 75
 * pages and 35 databases as moved where the run made 69 and 32, so three
 * databases that never came looked moved). A run that ended before the run
 * kept its counts says its tally's, counted the same way.
 */
export function NotionMigrationMoved({ report, job, source }: {
  report: NativeNotionMigrationRunReport;
  job: NativeNotionImportJob;
  /** Another tool's move, whose plan Notion's reasons don't speak for. */
  source: string;
}) {
  const { t } = useTranslation("importDialog");
  const moved = report.moved ?? notionMigrationTallyMoved(report) ?? job.report;
  const counts = (of: { pages: number; databases: number; rows: number }) =>
    ({ pages: countText(of.pages), databases: countText(of.databases), rows: countText(of.rows) });
  const planned = report.moved?.planned ?? null;
  const fewer = planned ? moved.pages < planned.pages || moved.databases < planned.databases || moved.rows < planned.rows : false;
  const more = planned ? moved.pages > planned.pages || moved.databases > planned.databases || moved.rows > planned.rows : false;
  return (
    <>
      <small data-notion-migration-moved>{t("migration.moved", counts(moved))}</small>
      {planned ? (
        <small data-notion-migration-moved-planned={fewer ? (more ? "both" : "fewer") : "more"}>
          {joinSentences([t("migration.movedPlanned", counts(planned)),
            !source && fewer && t("migration.movedFewer"), !source && more && t("migration.movedMore")])}
        </small>
      ) : null}
    </>
  );
}

/** All a run's tally counted, made new, changed and left as it was. */
function notionMigrationTallyMoved(report: NativeNotionMigrationRunReport) {
  const tally = report.tally;
  if (!tally) return null;
  const sum = (key: "pages" | "databases" | "rows") => tally.made[key] + tally.changed[key] + tally.kept[key];
  return { pages: sum("pages"), databases: sum("databases"), rows: sum("rows") };
}
