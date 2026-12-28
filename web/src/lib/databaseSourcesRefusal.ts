import { graphWireErrorCodes } from "@/contentGraphWire.generated";
import { i18next } from "@/i18n";
import { errorField } from "@/lib/errorField";

/**
 * Why a database refused a source, said as what goes where instead: a view of
 * another database's in one that holds several of its own, or another source
 * of its own in one that shows another database's, or once did either (the
 * server's database_source_history.go); or why a new database stayed as it
 * was, its start window's template or link not put in it
 * (database_new_contents.go); or that a dashboard holding widgets keeps its
 * layout (database_dashboard_layout_kept.go), as its settings say. Null for
 * any other refusal's code.
 */
export function databaseSourcesRefusalText(code: unknown): string | null {
  if (code === graphWireErrorCodes.ownSourcesOnly) return i18next.t("databaseView:beside.refusedLinked");
  if (code === graphWireErrorCodes.noMoreOwnSources) return i18next.t("databaseView:beside.refusedOwn");
  if (code === graphWireErrorCodes.databaseFilled) return i18next.t("databaseView:startPanel.filled");
  if (code === graphWireErrorCodes.dashboardLayoutKept) return i18next.t("databaseView:layoutKept");
  return null;
}

export const databaseSourcesRefusalReason = (error: unknown) => databaseSourcesRefusalText(errorField(error, "code"));
