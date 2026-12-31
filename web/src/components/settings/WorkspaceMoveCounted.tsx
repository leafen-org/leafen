import { useTranslation } from "react-i18next";
import { countText } from "@/lib/i18n";
import { labelled } from "@/lib/sentenceGap";
import type { WorkspaceMoveCounts, WorkspaceMoveReport } from "@/workspaceMoveApi";

const COUNTS = ["pages", "rows", "files", "comments"] as const;

/**
 * What a move carried, as both servers counted it (workspace_move_compared.go).
 * "All there" is said only of counts both servers made; without them it says
 * the counts couldn't be compared. A move that stopped because less arrived
 * shows the same lines, with what was short.
 */
export function WorkspaceMoveCounted({ report }: { report?: WorkspaceMoveReport }) {
  const { t } = useTranslation("workspaceSettingsDialog");
  if (!report) return <p data-workspace-move-not-compared>{t("move.notCompared")}</p>;
  const { here, there, compared } = report;
  const says = (now: number, was: number) => (!compared && now >= was ? t("move.countNotCompared", { there: countText(now), here: countText(was) })
    : now < was ? t("move.countDiffers", { there: countText(now), here: countText(was) })
    : t(now === 0 ? "move.countNone" : "move.countSame", { count: now }));
  const line = (key: string, now: number | undefined, was: number | undefined) => (now === undefined || was === undefined ? null : (
    <li key={key} data-workspace-move-count={key}>{labelled(t(`move.count.${key}`), says(now, was))}</li>
  ));
  const bodies = (counts: WorkspaceMoveCounts) => counts.bodies;
  return (
    <>
      <ul data-workspace-move-counts={compared ? "compared" : "not-compared"}>
        {COUNTS.map((key) => line(key, there[key], here[key]))}
        {line("blocks", bodies(there)?.blocks, bodies(here)?.blocks)}
        {line("texts", bodies(there)?.pages, bodies(here)?.pages)}
      </ul>
      {compared || there.bodies ? null : <p data-workspace-move-not-compared>{t("move.notCompared")}</p>}
      {report.stays || (!compared && !there.bodies && there.pages < here.pages) ? <p>{t("move.pagesLeft")}</p> : null}
      {report.filesOut ? <p>{t("move.filesOut", { count: report.filesOut })}</p> : null}
      {report.leftOut ? <p>{t("move.leftOut", { count: report.leftOut })}</p> : null}
    </>
  );
}
