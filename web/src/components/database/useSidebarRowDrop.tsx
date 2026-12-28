import { useEffect, useRef, useState, type ReactNode } from "react";
import { holderStyle, indicatorStyle } from "@/components/editor/editorDropTarget";
import { FixedMark } from "@/components/editor/FixedMark";
import editorStyles from "@/components/editor/editorStyles.generated.module.css";
import { useProductPagesNow } from "@/components/product/productPagesStore";
import { treePageDragId } from "@/components/sidebar/pageTreeModel";
import { movesPage } from "@/components/sidebar/sidebarDragAccess";
import { dragCopies } from "@/lib/dragCopyKey";
import { useOptionalPageActionAccessReader } from "@/lib/pageActionAccessContext";
import { useOpenPageGraphStore } from "@/lib/pageGraphStore";
import { dropTargetByPointer, type ElementDropTargetEventBasePayload } from "@/lib/pointerDrag";
import type { DatabaseViewOperations, DatabaseViewSnapshot } from "./DatabaseView";
import { dropSidebarPageInRows, sidebarRowPage } from "./sidebarRowDrop";
import { sidebarRowLanding, type RowLanding } from "./sidebarRowLanding";

type Args = Pick<ElementDropTargetEventBasePayload, "source"> & { input: { clientX: number; clientY: number; altKey: boolean } };

/**
 * A database's view, in a page's body or on its own page, takes a page
 * dragged from the sidebar as a row (sidebarRowDrop.ts), showing where it
 * goes (sidebarRowLanding.ts); the page around it takes what this leaves, as
 * its own blocks' drops — a drag that copies (dragCopyKey.ts) among them, so
 * Option copies the page there rather than moving it into the rows. The
 * view's element takes `ref`; `line` is what shows where it goes.
 */
export function useSidebarRowDrop(snapshot: DatabaseViewSnapshot, operations: DatabaseViewOperations): {
  ref: (element: HTMLElement | null) => void; line: ReactNode;
} {
  const [view, setView] = useState<HTMLElement | null>(null);
  const [shown, setShown] = useState<RowLanding | null>(null);
  const products = useProductPagesNow(), store = useOpenPageGraphStore(), access = useOptionalPageActionAccessReader();
  const latest = useRef({ snapshot, operations, products, store, access });
  latest.current = { snapshot, operations, products, store, access };

  useEffect(() => {
    if (!view) return;
    const plan = ({ source, input }: Args) => {
      const pageId = treePageDragId(source.data);
      if (!pageId || dragCopies(input)) return null;
      const { snapshot, products, access } = latest.current, pages = products();
      // The view's body takes it; its title and toolbar are the database's own block in the page.
      const body = view.querySelector<HTMLElement>(":scope > [data-view-type]");
      const box = body?.getBoundingClientRect();
      if (!body || !box || input.clientY < box.top || input.clientY >= box.bottom) return null;
      const dragged = pages?.pages.find((page) => page.id === pageId);
      if (access) for (const id of [pageId, dragged?.parentId]) if (id) void access.read(id).catch(() => undefined);
      // A page the reader may not move — without its full access, or under a page above not theirs to edit — lights
      // nothing here, as its "옮기기" is dimmed (movesPage), in the database's place too.
      const page = sidebarRowPage(pages, snapshot, pageId, (id) => access ? movesPage(access, id) : true);
      if (!page) return null;
      const landing = sidebarRowLanding(body, snapshot.activeView.type, input.clientX, input.clientY);
      return landing ? { pages: pages!, page, landing, body } : null;
    };
    const follow = ({ source, location }: Pick<ElementDropTargetEventBasePayload, "source" | "location">) =>
      setShown(location.current.dropTargets[0]?.element === view ? plan({ source, input: location.current.input })?.landing ?? null : null);
    return dropTargetByPointer({
      element: view,
      canDrop: ({ source, input }) => plan({ source, input }) !== null,
      getDropEffect: () => "move",
      onDragEnter: follow,
      onDrag: follow,
      onDragLeave: () => setShown(null),
      onDrop: ({ source, location }) => {
        setShown(null);
        if (location.current.dropTargets[0]?.element !== view) return;
        const found = plan({ source, input: location.current.input });
        if (!found) return;
        const { snapshot, operations, store } = latest.current;
        dropSidebarPageInRows({ products: found.pages, store, snapshot, body: found.body, page: found.page, landing: found.landing,
          placeInView: (rowOrder) => void operations.updateViews([{ ...snapshot.activeView, config: { ...snapshot.activeView.config, rowOrder } }], {
            contextIdentity: snapshot.contextIdentity, dataSourceId: snapshot.dataSource.id, requestGeneration: snapshot.requestGeneration,
            requestKey: `row-order:${snapshot.activeView.id}`, signal: new AbortController().signal,
            snapshotIdentity: snapshot.snapshotIdentity, viewId: snapshot.activeView.id,
          }, false) });
      },
    });
  }, [view]);

  const line = !shown ? null : shown.line.mode === "inside"
    ? <FixedMark data-sidebar-row-drop="into" style={holderStyle(shown.line.rect)} />
    : <FixedMark data-sidebar-row-drop={shown.line.mode} className={editorStyles.editorFileDropIndicator}
      style={indicatorStyle({ id: shown.rowId ?? "", mode: shown.line.mode, rect: shown.line.rect })} />;
  return { ref: setView, line };
}
