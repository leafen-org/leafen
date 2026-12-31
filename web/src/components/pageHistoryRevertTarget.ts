import type { PageHistoryChange, PageHistorySnapshotResponse } from "@/pageHistoryWire.generated";
import type { PageHistoryRowMark } from "@/lib/pageHistoryChanges";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import type { PageHistoryProperty } from "./PageHistoryProperties";
import { rowTitle } from "./PageHistoryDatabaseKindParts";
import { blockPreviewText } from "./pageHistoryPreviewText";

/** One change of a version as a revert names it (the request's items), and what it is called in the revert's window. */
export type PageHistoryRevertTarget = {
  kind: "title" | "value" | "row" | "block" | "removed";
  items: string[];
  name: string;
  /** Where a preview of the version shows it. */
  at: string;
  /** A changed row's values, each undone apart. */
  cells?: { item: string; name: string }[];
};

type Shown = {
  preview: PageHistorySnapshotResponse | null;
  properties?: readonly PageHistoryProperty[];
  rowChanges?: ReadonlyMap<string, readonly PageHistoryRowMark[]>;
};

function rowTarget(rowId: string, { preview, rowChanges }: Shown): PageHistoryRevertTarget {
  const tables = (preview?.databases ?? []).flatMap((database) => [database, ...(database.sources ?? [])]);
  const properties = tables.flatMap((table) => table.properties ?? []);
  const mark = [...rowChanges?.values() ?? []].flat().find(({ row }) => row.id === rowId);
  return {
    kind: "row", items: [rowId], name: mark ? rowTitle(mark.row, properties) : "", at: `[data-history-row="${CSS.escape(rowId)}"]`,
    cells: mark?.change === "changed" ? [...mark.changed ?? []].map((id) => ({
      item: `${rowId}/values.${id}`, name: titleWithClosedMentions(properties.find((property) => property.id === id)?.name ?? "").trim(),
    })) : undefined,
  };
}

function blockTarget(blockId: string, { preview }: Shown): PageHistoryRevertTarget {
  const block = preview?.blocks.find(({ id }) => id === blockId);
  return { kind: "block", items: [blockId], name: block ? titleWithClosedMentions(blockPreviewText(block)) : "", at: `[data-history-block="${CSS.escape(blockId)}"]` };
}

/**
 * The change a version's preview is on (PageHistoryChangeNav), or the one
 * chosen in its list of changes where the preview can't show it (`unshown`);
 * null where neither names one thing, as with a version whose changes are
 * all of the page's other fields.
 */
export function pageHistoryRevertTarget(canvas: HTMLElement | null, unshown: PageHistoryChange | null, shown: Shown): PageHistoryRevertTarget | null {
  if (unshown) {
    if (unshown.itemId && (unshown.kind === "rowAdded" || unshown.kind === "rowEdited" || unshown.kind === "rowRemoved")) return rowTarget(unshown.itemId, shown);
    return unshown.blockId && !unshown.itself ? blockTarget(unshown.blockId, shown) : null;
  }
  const change = canvas?.querySelector<HTMLElement>("[data-history-current-change]");
  if (!change) return null;
  const { historyRow, historyProperty, historyMovedFrom, historyRemovedBlocks } = change.dataset;
  if (historyRow) return rowTarget(historyRow, shown);
  if (historyProperty) {
    const name = shown.properties?.find(({ id }) => id === historyProperty)?.name ?? "";
    return { kind: "value", items: [`values.${historyProperty}`], name: titleWithClosedMentions(name).trim(), at: `[data-history-property="${CSS.escape(historyProperty)}"]` };
  }
  if (historyRemovedBlocks) return { kind: "removed", items: historyRemovedBlocks.split(" "), name: "", at: `[data-history-removed-blocks="${CSS.escape(historyRemovedBlocks)}"]` };
  if (historyMovedFrom) return blockTarget(historyMovedFrom, shown);
  if (change.tagName === "H1") {
    // A database page's name is its title property's value.
    const title = shown.properties?.find(({ type }) => type === "title");
    return { kind: "title", items: ["title", ...(title ? [`values.${title.id}`] : [])], name: "", at: "h1" };
  }
  const blockId = change.dataset.historyBlock ?? change.dataset.historyDatabaseTabs
    ?? change.querySelector<HTMLElement>("[data-history-block]")?.dataset.historyBlock;
  return blockId ? blockTarget(blockId, shown) : null;
}
