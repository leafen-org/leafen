import type { GraphView } from "@/contentGraph";
import { Trash } from "@/icons/leafen";
import { confirmAction, confirmChoice } from "@/components/ConfirmActionDialog";
import type { DatabaseDataSourcesSurface } from "./databaseDataSourcesContext";
import { databaseViewLabels } from "./databaseViewLabels";
import { viewDisplayName } from "./databaseViewShared";

const ofItsSource = (view: GraphView) => ({ id, dataSourceId }: GraphView) => id !== view.id && dataSourceId === view.dataSourceId;

/**
 * Whether a view of a database, one of `tabs`, can go: another shows its
 * source, or, the last of its source, another still shows a source — the
 * database's only view stays. Dashboards and views waiting for their source
 * alone would leave a block that only shows views, holding no source
 * (databaseViewBlock), and the last view's source would be found nowhere.
 * The server says the same to the API and an agent (notion_view_deletion.go).
 */
export function viewDeletable(tabs: readonly GraphView[], view: GraphView) {
  return tabs.some(ofItsSource(view))
    || tabs.some(({ id, type, config }) => id !== view.id && type !== "dashboard" && config.linkPending !== true);
}

/** What goes with a view its reader deletes: the view alone, or its data source too. */
export type ViewDeletion = "view" | "source";

/**
 * Asks before a view goes; null when it stays. The last view of one of the
 * database's own sources asks whether the source goes too: "보기만 삭제",
 * chosen first, leaves it and its pages in the database, listed under
 * "데이터 소스 관리"; the other sends them to the trash. A source with
 * nothing beside it in the database goes with the database alone, as that
 * list has it; one in the trash already, another database's, or one its
 * reader may not take from the page (sourcesChange) stays where it is. A
 * dashboard goes without asking, unless its source is asked about.
 */
export async function askViewDeletion(tabs: readonly GraphView[], view: GraphView, surface: DatabaseDataSourcesSurface | null): Promise<ViewDeletion | null> {
  const labels = databaseViewLabels(), form = view.type === "form";
  const source = surface?.own.find(({ id }) => id === view.dataSourceId);
  if (surface?.sourcesChange && source && !source.sourceInTrash && surface.own.length > 1 && !tabs.some(ofItsSource(view))) {
    const answer = await confirmChoice({
      message: labels.deleteLastViewConfirm, ...(form ? { detail: labels.deleteFormViewDetail } : {}),
      icon: <Trash size="card" aria-hidden="true" />, dangerChoices: true, danger: "filled", confirmLabel: labels.removeView,
      choices: [
        { value: "view", label: labels.deleteLastViewOnly, description: labels.deleteLastViewOnlyDetail },
        { value: "source", label: labels.deleteLastViewAndSource, description: labels.deleteLastViewAndSourceDetail },
      ],
    });
    return answer === "view" || answer === "source" ? answer : null;
  }
  if (view.type === "dashboard") return "view";
  const asked = form
    ? { message: labels.deleteFormViewConfirm(viewDisplayName(view)), detail: labels.deleteFormViewDetail, confirmLabel: labels.deleteFormView, headline: true }
    : { message: labels.deleteViewConfirm, confirmLabel: labels.removeView };
  return await confirmAction({ ...asked, danger: true }) ? "view" : null;
}
