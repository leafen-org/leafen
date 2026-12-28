import { Suspense, useContext, useMemo } from "react";
import type { GraphRow } from "@/contentGraph";
import { createPortal } from "react-dom";
import { movePopoverAnchorOf, type MovePopoverAnchor } from "@/components/movePopoverPlacement";
import { useProductPages } from "@/components/product/productPagesContext";
import type { DatabaseRowPageSnapshot } from "@/databaseRowPageWire.generated";
import { createDatabaseRowPageService } from "@/lib/databaseRowPageService";
import { lazyScreen } from "@/lib/lazyScreen";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import type { Page } from "@/types";
import { DatabaseDataSourcesContext } from "./databaseDataSourcesContext";
import { rowPagesMove } from "./rowPagesMove";

const MoveToDialog = lazyScreen(() => (
  import("@/components/MoveToDialog").then(({ MoveToDialog: Dialog }) => ({ default: Dialog }))
), { typedOnOpen: true });

/**
 * A database's page as the move popover takes it, and the data source it is
 * in; the others chosen together with it; and whether its view had it chosen
 * (`chosen`), as "실행 취소" and ⌘Z choose it again.
 */
export type DatabaseRowMoveSubject = {
  page: Page; dataSourceId: string;
  /** Its place among its database's rows, for its way back where no view on the page draws it. */
  position?: string;
  also?: readonly DatabaseRowMoveSubject[]; chosen?: boolean;
};

/** Where a view's rows' pages are: their workspace and the page holding their data source. */
export type DatabaseRowPlace = { workspaceId: string; containerPageId: string };

type MovingRow = Pick<GraphRow, "id" | "dataSourceId" | "position" | "icon" | "iconType" | "createdAt" | "madeAt" | "updatedAt" | "createdBy" | "lastEditedBy">;

function rowMoveSubject(row: MovingRow, place: DatabaseRowPlace, title: string): DatabaseRowMoveSubject {
  return {
    dataSourceId: row.dataSourceId,
    position: row.position,
    page: {
      id: row.id, workspaceId: place.workspaceId, teamspaceId: "", title, content: "", revision: 0, cursor: 0,
      parentId: place.containerPageId, position: 0, isLocked: false, inTrash: false,
      icon: row.icon ?? "", iconType: row.iconType || "none", cover: "", coverPosition: 50,
      kind: "page", createdAt: row.madeAt ?? row.createdAt ?? "", updatedAt: row.updatedAt ?? "", createdBy: row.createdBy ?? "", lastEditedBy: row.lastEditedBy ?? "",
    } as Page,
  };
}

/** The row's page and its data source, read from its snapshot. */
export function databaseRowMoveSubject(snapshot: DatabaseRowPageSnapshot, title: string): DatabaseRowMoveSubject {
  return rowMoveSubject(snapshot.row, { workspaceId: snapshot.workspaceId, containerPageId: snapshot.row.containerPageId }, title);
}

/**
 * The row's page as its view holds it, before the page is read: its move
 * reads the row again itself (databaseRowPageService), so a row's "옮기기"
 * opens the pages' move at once, read or not — on a phone the whole "옮기기"
 * sheet with "완료".
 */
export function databaseViewRowMoveSubject(row: GraphRow, place: DatabaseRowPlace | undefined): DatabaseRowMoveSubject | undefined {
  if (!place) return undefined;
  const title = Object.values(row.values).find((cell) => cell.type === "title")?.value;
  return rowMoveSubject(row, place, typeof title === "string" ? title : "");
}

/**
 * Rows chosen together as their view holds them, by ID: one under another of
 * them goes with it. A place the view doesn't know — a list's row another
 * database lent — is left to the server.
 */
export function databaseViewRowsMoveSubject(rowIds: readonly string[], rowOf: ((rowId: string) => GraphRow | undefined) | undefined,
  placeOf: ((row: GraphRow) => DatabaseRowPlace | undefined) | undefined, workspaceId = ""): DatabaseRowMoveSubject | undefined {
  const chosen = new Set(rowIds);
  const underChosen = (row: GraphRow) => {
    const seen = new Set<string>();
    for (let parent = row.subitemParentId; parent && !seen.has(parent); parent = rowOf?.(parent)?.subitemParentId ?? null) {
      if (chosen.has(parent)) return true;
      seen.add(parent);
    }
    return false;
  };
  const [first, ...also] = rowIds.flatMap((rowId) => {
    const row = rowOf?.(rowId);
    return row && !underChosen(row) ? databaseViewRowMoveSubject(row, placeOf?.(row) ?? { workspaceId, containerPageId: "" }) ?? [] : [];
  });
  return first && { ...first, also, chosen: true };
}

/** The popover's top where the menu's was. */
export function databaseRowMoveAnchor(menu: Element | null): MovePopoverAnchor | null {
  const at = movePopoverAnchorOf(menu);
  return at ? { ...at, top: at.top - 4, bottom: at.top - 4 } : null;
}

/**
 * A database page's "옮기기" from its menus: the pages' move popover where the
 * menu was, its workspace picker included. It moves the row itself and says
 * so, with "실행 취소" back to its data source. It is drawn on the page's body,
 * as the menu is, so the block holding a database rises over nothing for
 * it.
 * The row and its sub-items, or the rows chosen together, leave the open page's
 * databases at the press, and stand in the one they go to where the page
 * draws it, until the server moved them (rowPagesMove.ts); refused or not
 * agreed to, they are back as drawn. Opened beside the page — the sidebar, a
 * peek — it shows so on the open page's graph too (lib/pageGraphStore.ts).
 */
export function DatabaseRowMovePopover({ subject, anchor, anchorGap, onClose, onMoved, onLeave, addTo, onListChanged }: {
  subject: DatabaseRowMoveSubject;
  anchor: MovePopoverAnchor | null;
  /** Hung right under what it opened from, as ⌘⇧P's under the "⋯" (MoveToDialog's). */
  anchorGap?: number;
  onClose: () => void;
  onMoved?: () => void;
  /** Told as the row leaves where it is drawn, at the press, before the popover closes. */
  onLeave?: () => void;
  /** Opened from a just-made row's "추가 대상", as MoveToDialog's. */
  addTo?: boolean;
  /** A list of the row beside the page (a sidebar view's section) reads its rows again once the row moved or came back. */
  onListChanged?: () => void;
}) {
  const productPages = useProductPages();
  const session = productPages?.session;
  const service = useMemo(() => session ? createDatabaseRowPageService(session, () => {}) : null, [session]);
  // The database the menu is in reads its rows again once one leaves or comes back.
  const dataSources = useContext(DatabaseDataSourcesContext);
  const store = useOpenPageGraphStore();
  if (!session || !service || !productPages) return null;
  const { page: rowPage, dataSourceId, also = [], chosen } = subject;
  // The row is where its database is: a teamspace's row is asked about
  // before it goes to the top of private pages, as a page there is.
  const page = rowPage.teamspaceId ? rowPage
    : { ...rowPage, teamspaceId: productPages.pages.find(({ id }) => id === rowPage.parentId)?.teamspaceId ?? "" };
  // Moved already, a read that fails leaves the row as it is shown.
  const reread = async () => {
    onListChanged?.();
    await dataSources?.reread().catch(() => undefined);
  };
  const moved = rowPagesMove({ session, service, store, setData: productPages.setData, reread, choose: chosen,
    rows: [subject, ...also].map((row) => ({ id: row.page.id, dataSourceId: row.dataSourceId, pageId: row.page.parentId, position: row.position })) });
  const leave: typeof moved.leave = (target, again) => {
    if (!again) onLeave?.();
    return moved.leave(target, again);
  };
  return createPortal(
    <Suspense fallback={null}>
      <MoveToDialog pageId={page.id} pages={productPages.pages} session={session} anchor={anchor} anchorGap={anchorGap} addTo={addTo}
        onClose={onClose} onMoved={onMoved ? () => { onMoved(); onClose(); } : undefined} onPageChange={() => {}} onStatus={productPages.onStatus}
        row={{ page, also: also.map((row) => row.page), leave, move: moved.move, undo: dataSourceId ? moved.undo : undefined }} />
    </Suspense>,
    document.body,
  );
}
