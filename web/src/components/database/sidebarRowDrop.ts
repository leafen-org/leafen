import { compareGraphOrder, type ContentGraph } from "@/contentGraph";
import { writeDatabaseRowPageValues } from "@/databaseRowPageApi";
import type { DatabaseRowPageValue } from "@/databaseRowPageWire.generated";
import { startNativeEditorCommand } from "@/components/editor/nativeEditorCommandSteps";
import { asPartOfStep } from "@/components/editor/pageUndo";
import { appendMovePosition } from "@/components/pageMoveDialogModel";
import { movePagesIntoDatabaseShown, withPagesUnder } from "@/components/pagesIntoDatabase";
import type { ProductPages } from "@/components/product/productPagesContext";
import { putPageBackShown } from "@/components/useDatabasePageMove";
import { i18next } from "@/i18n";
import { graphPositionBetween } from "@/lib/graphPosition";
import { newId } from "@/lib/ids";
import { parentChain } from "@/lib/parentChain";
import { moveRefusalWords } from "@/lib/moveRefusalWords";
import type { PageGraphStore } from "@/lib/pageGraphStore";
import { placesById, replaceItems } from "@/lib/rowsReplaced";
import { holdRowsShown } from "@/lib/rowsShownAtPress";
import { lockedForMeHere } from "@/lib/pageUnlockSession";
import type { Page } from "@/types";
import { boardGroupMode, boardGroupReplacementValue, isBoardMainGroupProperty } from "./boardGrouping";
import { nativeBoardGroupingBounds, nativeBoardQueryBounds } from "./boardViewModel";
import type { DatabaseViewSnapshot } from "./DatabaseView";
import { galleryPresentationProperty } from "./galleryViewModel";
import { graphViewFilterSeeds } from "./graphViewFilterSeeds";
import type { RowLanding } from "./sidebarRowLanding";
import { tableGroupSeedValue } from "./tableGrouping";
import { VIEW_CHOICE_ROOT, VIEW_TAB_CHOOSE, type ViewTabChoose } from "./viewChoiceSteps";
import { boardGroupPropertyId } from "./viewLayoutDefaults";
import { viewKeepsOwnRowOrder, viewRowOrderPlacing } from "./viewRowOrder";

/**
 * The page a sidebar drag carries, where this database may take it as a row:
 * a page, not the one holding the database or one above it, nor already one
 * of its rows, which the reader may move in (`movesIn`: its full access, and
 * leave to take it out of the page it is in, as the server asks of every
 * move of a page, into a database of its own place too).
 */
export function sidebarRowPage(products: ProductPages | null, snapshot: DatabaseViewSnapshot, pageId: string, movesIn: (id: string) => boolean): Page | null {
  const page = products?.pages.find((candidate) => candidate.id === pageId);
  if (!products?.session || !page || snapshot.readOnly || page.kind === "database" || lockedForMeHere(page) || !movesIn(pageId)) return null;
  for (const from of [snapshot.holderPageId, snapshot.dataSource.pageId]) {
    const climb = parentChain<string>();
    for (let at = from; at && climb(at); at = products.pages.find((candidate) => candidate.id === at)?.parentId ?? "") if (at === pageId) return null;
  }
  return snapshot.rows.some((row) => row.id === pageId) ? null : page;
}

/** What a row put where it landed is given: what the view's filters ask for, and its group's value. */
function landingValues(products: ProductPages, snapshot: DatabaseViewSnapshot, landing: RowLanding) {
  const view = snapshot.activeView;
  const groupId = view.type === "board" ? boardGroupPropertyId(view.config, snapshot.properties) : view.config.groupBy;
  const groupProperty = snapshot.properties.find((property) => property.id === groupId);
  const title = snapshot.properties.find((property) => property.type === "title");
  const seeds = graphViewFilterSeeds(snapshot.properties, view, { currentUserId: products.session!.user.id, currentPageId: snapshot.holderPageId,
    omitPropertyIds: [title?.id ?? "", groupProperty?.id ?? ""] }, nativeBoardQueryBounds);
  if (title) delete seeds[title.id];
  if (groupProperty && landing.groupKey !== undefined) {
    const shown = view.type === "board" ? galleryPresentationProperty(groupProperty, snapshot.properties.indexOf(groupProperty)) : undefined;
    const value = shown && isBoardMainGroupProperty(shown)
      ? boardGroupReplacementValue(shown, landing.groupKey === "__none" ? null : landing.groupKey, nativeBoardGroupingBounds,
        boardGroupMode(view.config, shown, nativeBoardGroupingBounds))
      : tableGroupSeedValue(groupProperty, landing.groupKey, view.config);
    if (value !== undefined && value !== null) seeds[groupProperty.id] = value;
  }
  return Object.fromEntries(Object.entries(seeds).flatMap(([id, value]) => {
    const property = snapshot.properties.find((candidate) => candidate.id === id);
    return property ? [[id, { type: property.type, value } as DatabaseRowPageValue]] : [];
  }));
}

/** The row's place among the source's rows beside the one it landed by; none, last, as a view's sorts place it anyway. */
function landingPosition(snapshot: DatabaseViewSnapshot, landing: RowLanding) {
  const sorts = snapshot.activeView.config.sorts;
  if (!landing.rowId || viewKeepsOwnRowOrder(snapshot.activeView.config) || Array.isArray(sorts) && sorts.length > 0) return undefined;
  const rows = snapshot.rows.filter((row) => row.dataSourceId === snapshot.dataSource.id).sort(compareGraphOrder);
  const at = rows.findIndex((row) => row.id === landing.rowId);
  if (at < 0) return undefined;
  const [before, after] = landing.side === "before" ? [rows[at - 1], rows[at]] : [rows[at], rows[at + 1]];
  return graphPositionBetween(before?.position, after?.position);
}

/** The graph with a row's page shown holding something, its icon lined, or nothing. */
function withRowContent(rowId: string, hasContent: boolean) {
  return (graph: ContentGraph): ContentGraph => {
    const at = placesById(graph.rows, ({ id }) => id).get(rowId);
    if (at === undefined || graph.rows[at].hasContent === hasContent) return graph;
    return { ...graph, rows: replaceItems(graph.rows, new Map([[at, { ...graph.rows[at], hasContent }]])) };
  };
}

/** The row dropped chosen in its view once drawn. */
function chooseRow(body: HTMLElement, rowId: string, tries = 120) {
  const root = body.querySelector(`[${VIEW_CHOICE_ROOT}]`);
  if (root && !root.dispatchEvent(new CustomEvent<ViewTabChoose>(VIEW_TAB_CHOOSE, { cancelable: true, detail: { at: rowId } }))) return;
  if (tries > 0) requestAnimationFrame(() => chooseRow(body, rowId, tries - 1));
}

type Drop = {
  products: ProductPages;
  store: PageGraphStore | null;
  snapshot: DatabaseViewSnapshot;
  /** The view keeps its own rows' order: places the new row in it. */
  placeInView(rowOrder: unknown): void;
  body: HTMLElement;
  page: Page;
  landing: RowLanding;
};

/**
 * A sidebar page dropped on a database's view in a page's body: it becomes a
 * row where it was dropped, with the values the view's filters and the group
 * ask for, chosen — or, onto a row's middle, that row's sub-page — and the
 * page's ⌘Z puts it back where it was, ⌘⇧Z there again. Shown at the press;
 * refused, it goes back and says why.
 */
export function dropSidebarPageInRows({ products, store, snapshot, placeInView, body, page, landing }: Drop) {
  const session = products.session!, menu = products.pageMenu;
  const listed = [...withPagesUnder(products.pages, [page.id])].flatMap((id) => products.pages.find((one) => one.id === id) ?? []);
  const values = landing.into ? {} : landingValues(products, snapshot, landing);
  const position = landing.into ? undefined : landingPosition(snapshot, landing);
  const back = { parentId: page.parentId ?? "", teamspaceId: page.teamspaceId ?? "", position: page.position };
  // A row whose page held nothing holds nothing again once this page is taken
  // back out of it (a sub-page of its own listed keeps it holding something).
  const emptiedBack = landing.into && snapshot.rows.find((row) => row.id === landing.rowId)?.hasContent === false
    && !products.pages.some((one) => one.parentId === landing.rowId);
  let moved = page;
  const refused = (error: unknown) => {
    products.onStatus?.(moveRefusalWords(error, i18next.t("pageTreeItem:couldntMovePage")), "error");
    return false;
  };
  const there = async () => {
    if (landing.into) {
      if (!menu || !landing.rowId) return false;
      const pages = Object.fromEntries(products.pages.map((one) => [one.id, one]));
      const into = { parentId: landing.rowId, position: appendMovePosition(pages, landing.rowId, page.id) };
      const answer = await asPartOfStep(() => menu.onPageMetadataChange(moved, into, new AbortController().signal));
      if (typeof answer === "object") moved = answer;
      return answer !== false;
    }
    if (viewKeepsOwnRowOrder(snapshot.activeView.config) && landing.rowId) {
      placeInView(viewRowOrderPlacing(snapshot.activeView.config, snapshot.rows.map((row) => row.id), [page.id],
        { id: landing.rowId, side: landing.side ?? "after" }));
    }
    try {
      await movePagesIntoDatabaseShown({ session, pageIds: [page.id], pages: products.pages, source: snapshot.dataSource.id, store,
        setData: products.setData, ...(position ? { position } : {}) });
      if (Object.keys(values).length) await writeDatabaseRowPageValues(session, page.id, { values, mutationId: newId() });
    } catch (error) {
      return refused(error);
    }
    chooseRow(body, page.id);
    return true;
  };
  const takeBack = async () => {
    if (landing.into) {
      // The row's icon shows it empty again at the press, over the graphs read
      // until the server answers; refused, it shows the page in it again.
      const release = emptiedBack ? holdRowsShown(store, withRowContent(landing.rowId!, false), withRowContent(landing.rowId!, true)) : undefined;
      let answer: boolean | Page | void = false;
      try {
        answer = await asPartOfStep(() => menu!.onPageMetadataChange(moved, back, new AbortController().signal));
      } finally {
        release?.(answer === false);
      }
      if (typeof answer === "object") moved = answer;
      return answer !== false;
    }
    try {
      await putPageBackShown({ session, before: page, listed, store, setData: products.setData });
    } catch (error) {
      return refused(error);
    }
    return true;
  };
  const step = async (forward: boolean) => {
    const done = await (forward ? there() : takeBack());
    await products.refreshPages?.();
    return done;
  };
  const holder = snapshot.holderPageId ?? "";
  const workspaceId = products.pages.find((one) => one.id === holder)?.workspaceId ?? page.workspaceId;
  const command = startNativeEditorCommand(`${workspaceId}/${holder}/${session.user.id}`, `sidebar-row-drop:${page.id}:${Date.now()}`);
  void step(true).then((done) => done ? command.land(step) : command.fail(), () => command.fail());
}
