import { relationPickerOffers, type RelationPickerScope } from "./RelationPickerFilter";
import { type KeyboardEvent as ReactKeyboardEvent, type MouseEvent as ReactMouseEvent, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { openRelationPickers, relationPickerKey } from "./otherRowsRead";
import { RelationPickerProperties, RelationPickerValues, relationPickerShownIds } from "./RelationPickerProperties";
import type { PropertyValueReadContext } from "./PropValue";
import { usePageLinkHref } from "@/lib/publicPageLinks";
import { usePageNames } from "@/lib/pageNames";
import type { DbProperty, Page } from "@/lib/types";
import { relatedStillNamed, unreadableRelationIds, unseenRelationPlace, valueAsIds } from "./rollup";
import { abortWhileRunning, capturePropertyCellRequest, type PropertyCellEnvironment, type PropertyCellPresentation } from "./propertyCellTypes";
import { useRelatedPageOpener } from "./relatedPageOpen";
import { PropertyRelationCellView, type PropertyRelationCellViewProps } from "./PropertyRelationCellView";
import { CREATE_CHOICE, type CreateChoice, type RelationChoice } from "./PropertyRelationPicker";
import { useRelationTargetRowName } from "./useRelationTargetRowName";
import { useTranslation } from "react-i18next";
import { restoreFocusUnlessChosen } from "./tableCellKeys";
import { confirmAction } from "../ConfirmActionDialog";
import { ArrowUpRightIcon } from "@/icons/leafen";
import { useRelationPageVisits, useRelationPagesFound, useRelationPagesInOrder } from "./relationPageOrder";
import { useCellReadOnly } from "./cellReadOnly";
import type { RelationNewPage } from "./relationSection";
import { afterNextPaint } from "@/lib/afterPress";
import { usePeopleDirectoryRevision } from "@/lib/workspacePeopleDirectory";
import { namesReadNow } from "@/lib/closedMentions";
import { keyCameLast } from "@/lib/lastPress";
import { inSubitemPair, subitemPairSide } from "@/lib/subitemPairsRead";
import { subitemPickCycle } from "./subitemCycle";

// The picker shows what its database's rows already hold; it asks for nothing more.
const PICKER_SCHEMA_READ_OWNER = Object.freeze({ request: () => false, retire: () => {} });
const NONE_OFFERED: readonly Page[] = [];

export function PropertyRelationCell({ row, prop, onOpenPage, presentation, snapshot, operations, context }: {
  row: Page;
  prop: DbProperty;
  onOpenPage?: (pageId: string) => void;
  presentation?: PropertyCellPresentation;
} & PropertyCellEnvironment) {
  const pageNames = usePageNames();
  const openRelated = useRelatedPageOpener();
  const relatedHref = usePageLinkHref();
  const { t } = useTranslation(["propertyCell", "databaseView"]);
  const [open, setOpen] = useState(false);
  const readOnly = useCellReadOnly();
  // Open, its picker lists the database's pages: the cell is drawn again for any change (otherRowsRead).
  useLayoutEffect(() => {
    if (!open) return;
    const key = relationPickerKey(row.id, prop.id);
    openRelationPickers.add(key);
    return () => { openRelationPickers.delete(key); };
  }, [open, prop.id, row.id]);
  const [queryText, setQueryText] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const popoverRef = useRef<HTMLDivElement>(null);
  const targetDbId = prop.config?.relationDatabaseId ?? prop.databaseId;
  const targetDb = snapshot.pagesById[targetDbId];
  const targetRowsLoaded = snapshot.loadedDataSourceIds.has(targetDbId);
  const targetRowsPage = snapshot.relationPagesByDataSourceId[targetDbId];
  const ordinaryTargetRowsPending = targetDbId !== prop.databaseId
    && !targetRowsLoaded
    && !targetRowsPage?.error;
  const ordinaryTargetRowsFailed = targetDbId !== prop.databaseId
    && !targetRowsLoaded
    && Boolean(targetRowsPage?.error);
  const selectedIds = valueAsIds(row.properties?.[prop.id], snapshot.formulaBounds.rollup);
  const selectedSet = new Set(selectedIds);
  const selectedPages = selectedIds
    .map((id) => snapshot.pagesById[id])
    .filter((page): page is Page => Boolean(page && !page.inTrash));
  const loadedSelectedIds = new Set(selectedPages.map((page) => page.id));
  const unresolvedSelectedIds = relatedStillNamed(selectedIds, snapshot.pagesById).filter((id) => !loadedSelectedIds.has(id));
  const pendingSelectedCount = unresolvedSelectedIds.filter((id) => !snapshot.hydratedRelationTargetIds.has(id)).length;
  const missingSelectedCount = unresolvedSelectedIds.length - pendingSelectedCount;
  const unseenPlace = unseenRelationPlace(selectedIds, unreadableRelationIds(selectedIds, snapshot.pagesById, snapshot.hydratedRelationTargetIds), selectedPages);
  // An archived row keeps its relations but is not offered as a new one until the picker's filter says.
  const [scope, setScope] = useState<RelationPickerScope>("active");
  const targetProperties = (targetDbId ? snapshot.propertiesByDataSourceId?.[targetDbId] : undefined) ?? [];
  const shownIds = relationPickerShownIds(prop);
  const valueContext = useMemo<PropertyValueReadContext>(() => ({
    bounds: snapshot.formulaBounds, contextIdentity: `relation-picker:${prop.id}`, hydratedRelationTargetIds: snapshot.hydratedRelationTargetIds,
    pagesById: snapshot.pagesById, propsByDatabaseId: snapshot.propertiesByDataSourceId, schemaReadOwner: PICKER_SCHEMA_READ_OWNER,
    snapshotIdentity: `relation-picker:${prop.id}`, userId: snapshot.userId ?? undefined,
  }), [prop.id, snapshot.formulaBounds, snapshot.hydratedRelationTargetIds, snapshot.pagesById, snapshot.propertiesByDataSourceId, snapshot.userId]);
  const verificationIds = targetProperties.filter((property) => property.type === "verification").map((property) => property.id);
  // The pages the reader opened on this browser, read once each time the picker opens.
  const visited = useRelationPageVisits(open);
  // The picker's order (relationPagesInOrder), read while the picker is open
  // alone, and again when what it reads changes: a closed cell drew every
  // page the view had read each time it drew.
  const verificationKey = verificationIds.join("\n");
  // Its own row is not offered as its Parent item or one of its Sub-items —
  // the rows above and under it stay — while
  // another relation to its own database offers it.
  const pairedWithSelf = open && inSubitemPair(prop.databaseId, prop.id);
  const offered = useMemo(() => {
    if (!open) return null;
    const verifications = verificationKey ? verificationKey.split("\n") : [];
    // None of a database closed to the reader, though some of its pages name themselves to them (lib/relatedPagesAlone.ts).
    return (page: Page) => page.parentType === "database" && page.parentId === targetDbId && !page.inTrash && !page.namedAlone && relationPickerOffers(scope, page, verifications)
      && !(pairedWithSelf && page.id === row.id);
  }, [open, pairedWithSelf, row.id, scope, targetDbId, verificationKey]);
  // Many put in order in slices, none listed meanwhile (useRelationPagesInOrder).
  const inOrder = useRelationPagesInOrder(snapshot.pagesById, offered, visited);
  const candidates = inOrder ?? NONE_OFFERED, ordering = open && !inOrder;
  const unnamedCandidate = useMemo(() => candidates.some((page) => !page.title), [candidates]);
  const targetRowName = useRelationTargetRowName(targetDbId, prop.databaseId, selectedPages.some((page) => !page.title) || (open && unnamedCandidate));
  // A related page's title naming someone reads them by their name now, drawn again as it changes.
  const peopleNamed = usePeopleDirectoryRevision(open || selectedPages.some((page) => namesReadNow(page.titleSpans)));
  // eslint-disable-next-line react-hooks/exhaustive-deps -- made again as the people's names it reads change
  const titleOf = useCallback((page: Page) => !page.title && targetRowName ? targetRowName : pageNames.title(page), [targetRowName, pageNames, peopleNamed]);
  // Found word by word (relationPagesFound), once for each search, not
  // again as the highlight moves, the pages named once for all the letters
  // typed (useRelationPagesFound); "〈database〉에 새 '〈words〉' 페이지 생성"
  // is offered even where a row bears that name already.
  const filtered = useRelationPagesFound(candidates, queryText, titleOf, open);
  const canCreate = queryText.trim().length > 0 && targetDb?.kind === "database";
  useEffect(() => {
    if (!targetDbId) return;
    const request = capturePropertyCellRequest(context);
    return abortWhileRunning(request, [operations.loadRelation(targetDbId, { rows: open, signal: request.signal }, context)]);
  }, [context, open, operations, prop.databaseId, targetDbId]);

  function commit(ids: string[]) {
    void operations.setRelation(row.id, prop, ids, context);
  }

  // A relation limited to one page takes the page picked in place of its own.
  const single = prop.config?.limit === 1;

  async function link(id: string) {
    // A page whose other side takes one page, already related elsewhere, moves
    // here once asked.
    const dualId = typeof prop.config?.relatedPropertyId === "string" ? prop.config.relatedPropertyId : "";
    const dual = dualId ? targetProperties.find((property) => property.id === dualId) : undefined;
    const elsewhere = dual?.config?.limit === 1
      ? valueAsIds(snapshot.pagesById[id]?.properties?.[dualId], snapshot.formulaBounds.rollup).filter((other) => other !== row.id) : [];
    if (elsewhere.length > 0) {
      // It names the page the link leaves, else, not read here, the database it is in (`database` for the
      // words of languages that still name it so).
      const left = snapshot.pagesById[elsewhere[0]] ?? snapshot.pagesById[prop.databaseId];
      const leaves = left ? pageNames.title(left) : prop.name;
      const asked = await confirmAction({
        icon: <ArrowUpRightIcon size="regular" aria-hidden="true" />,
        message: t("relationMoveHere", { name: pageNames.title(row) }),
        detail: t("relationMoveLeaves", { name: leaves, database: leaves }),
        hint: t("relationMoveHint"), rememberKey: `relation-move:${snapshot.userId ?? ""}`,
        confirmLabel: t("relationMoveContinue"), accent: true, move: true,
      });
      if (!asked) return;
    }
    // A row over or under this one, picked as its Parent item or a Sub-item,
    // would put a row under itself: the window in the middle says why over
    // "확인" and nothing changes, where the server's refusal said to reload
    // the page. Its Parent item's picker closes at the pick, its Sub-items'
    // stays open behind it; a Sub-item related elsewhere is asked to move
    // first.
    const side = subitemPairSide(prop.databaseId, prop.id);
    const cycle = side ? subitemPickCycle(snapshot.pagesById, row.id, id, side) : null;
    if (cycle) {
      if (single) closeMenu(true);
      await confirmAction({ message: t(`subitemCycle.${cycle}`), confirmLabel: t("subitemCycle.ok"), cancelLabel: null });
      return;
    }
    commit(single ? [id] : [...selectedIds, id]);
    // Limited to one page, the picker closes on the page picked, its cell
    // chosen, as a select's does.
    if (single) closeMenu(true);
  }

  // The row made here changes what the cell shows, so what follows it goes
  // by the cell as it is then, not as the row was made from.
  const shown = useRef({ context, selectedIds });
  shown.current = { context, selectedIds };

  // The page a section's "새 페이지 추가하기" made, its own line left out while its title line stands for it.
  const [namingId, setNamingId] = useState<string | null>(null);

  async function createRelatedPage(named?: string, onMade?: (id: string) => void): Promise<string | null> {
    if (!targetDb || targetDb.kind !== "database") return null;
    const request = capturePropertyCellRequest(context);
    try {
      const related = await operations.createRelatedRow(targetDb.id, { signal: request.signal, fromDefault: true }, context);
      if (request.signal.aborted || !related) return null;
      onMade?.(related.id);
      const title = (named ?? queryText).trim();
      if (title) await operations.renameRelatedRow(related.id, title, shown.current.context);
      if (request.signal.aborted) return null;
      const now = shown.current;
      void operations.setRelation(row.id, prop, single ? [related.id] : [...now.selectedIds.filter((id) => id !== related.id), related.id], now.context);
      if (named === undefined) setQueryText("");
      return related.id;
    } finally {
      request.abort();
    }
  }

  // A page section's "새 페이지 추가하기" makes the page at the press, related here,
  // after the frame that draws its title line; left named, it takes the name
  // typed, and left unnamed by Enter or Escape it is taken back — by a press
  // elsewhere it stays, untitled.
  function startRelatedPage(): RelationNewPage {
    let left = false;
    const made = new Promise<string | null>((resolve) => {
      afterNextPaint(() => { createRelatedPage("", setNamingId).then(resolve, () => resolve(null)); });
    });
    const leave = (id: string | null, title: string, keepUnnamed: boolean) => {
      if (!id) return;
      const now = shown.current;
      const done = title ? operations.renameRelatedRow(id, title, now.context) : keepUnnamed ? undefined : Promise.all([
        operations.setRelation(row.id, prop, now.selectedIds.filter((other) => other !== id), now.context),
        operations.discardRelatedRow?.(id, now.context),
      ]);
      void Promise.resolve(done).finally(() => setNamingId((current) => current === id ? null : current));
    };
    return {
      finish(title, keepUnnamed) {
        if (left) return;
        left = true;
        // The line goes with the key's frame; the name or taking it back follows.
        afterNextPaint(() => { void made.then((id) => leave(id, title, keepUnnamed)); });
      },
    };
  }

  function openMenu() {
    if (!readOnly) setOpen(true);
  }

  // The picker opens on an empty search each time.
  function closeMenu(restoreFocus = false) {
    setOpen(false);
    setQueryText("");
    if (restoreFocus) restoreFocusUnlessChosen(triggerRef.current);
  }

  // The chosen pages come first, all of them while a search finds any page, none once it finds none. The chosen ones in the relation's own order, which
  // their handles change.
  // Made again only when the rows or the chosen ones change, so the
  // highlight moves over the same rows.
  const selectedKey = selectedIds.join("\n");
  const createLabel = canCreate && targetDb ? t("newRelation", { title: queryText.trim(), database: pageNames.database(targetDb) }) : "";
  const { chosen, others, choices } = useMemo(() => {
    const ids = selectedKey ? selectedKey.split("\n") : [], picked = new Set(ids);
    // The chosen ones read by their ids among the pages offered, not looked for among them all.
    const chosen = filtered.length && offered ? ids.flatMap((id) => { const page = snapshot.pagesById[id]; return page && offered(page) ? [page] : []; }) : [];
    const others = picked.size ? filtered.filter((page) => !picked.has(page.id)) : filtered;
    // The pages are the rows themselves, each named as its line is read (PickerCollection), not 100,000 of them at once.
    const pages = chosen.length ? [...chosen, ...others] : others;
    const choices: readonly RelationChoice[] = createLabel ? [...pages, { id: CREATE_CHOICE, label: createLabel }] : pages;
    return { chosen, others, choices };
  }, [createLabel, filtered, offered, selectedKey, snapshot.pagesById]);
  // A page already chosen is opened when picked again, never taken off: its
  // "−" alone does that. By a key it opens over the picker, in the middle,
  // the picker and its search left under it; pressed, it opens as the cell's
  // pages do, the picker closed. A new name sharing a word with a
  // chosen page finds that page first, lit, so Enter there once took it off
  // the relation without a word instead of making the page named.
  function openChosen(pageId: string, pressed: boolean) {
    if (!pressed) { setPeekedOver(pageId); openRelated(pageId); return; }
    closeMenu();
    if (onOpenPage) onOpenPage(pageId); else openRelated(pageId);
  }
  // The page a key opened over the picker, which stands unseen under its peek till it goes.
  const [peekedOver, setPeekedOver] = useState<string | null>(null);
  useEffect(() => { if (!open) setPeekedOver(null); }, [open]);

  const picker: PropertyRelationCellViewProps["picker"] = { items: choices, query: queryText, onQuery: setQueryText, open, inputRef, listRef, popoverRef,
    keyOf: item => item.id, textOf: item => item.id === CREATE_CHOICE ? (item as CreateChoice).label : titleOf(item as Page),
    onPick: item => {
      if (item.id === CREATE_CHOICE) void createRelatedPage();
      else if (selectedSet.has(item.id)) openChosen(item.id, false);
      else {
        void link(item.id);
        // A page linked by a press leaves the search: what is typed next goes nowhere. The window keeps the keys,
        // as after "입력 값 지우기" (PropertyRelationCellView).
        if (!keyCameLast()) inputRef.current?.closest<HTMLElement>("[data-relation-panel]")?.focus({ preventScroll: true });
      }
    },
    onClose: () => closeMenu(true), label: t("searchRelatedPages") };

  // A related page is no link: in a table cell pressing it opens the picker,
  // its typing going to the search, or, in one that only shows its value, the
  // page as the view opens its rows; on a row's page it opens the page in a
  // peek (useRelatedPageOpener), ⌘ or Ctrl in a new tab.
  function openPage(pageId: string, event: ReactMouseEvent<HTMLElement> | ReactKeyboardEvent<HTMLElement>) {
    event.stopPropagation();
    event.preventDefault();
    if (!readOnly && !open && event.currentTarget.closest("[data-table-cell]")) {
      openMenu();
      return;
    }
    if (event.metaKey || event.ctrlKey) window.open(relatedHref(pageId), "_blank", "noopener");
    else if (onOpenPage) onOpenPage(pageId);
    else openRelated(pageId);
  }

  return (
    <PropertyRelationCellView
      titleOf={titleOf}
      rowDetail={presentation === "rowDetail"}
      row={row}
      prop={prop}
      targetDb={targetDb}
      selectedIds={selectedIds}
      selectedPages={namingId ? selectedPages.filter((page) => page.id !== namingId) : selectedPages}
      selectedSet={selectedSet}
      pendingSelectedCount={pendingSelectedCount}
      missingSelectedCount={missingSelectedCount}
      unseenPlace={unseenPlace}
      filtered={filtered}
      chosen={chosen}
      others={others}
      ordinaryTargetRowsPending={ordinaryTargetRowsPending || ordering}
      ordinaryTargetRowsFailed={ordinaryTargetRowsFailed}
      canCreate={canCreate}
      open={open && !readOnly}
      query={queryText}
      triggerRef={triggerRef}
      listRef={listRef}
      popoverRef={popoverRef}
      inputRef={inputRef}
      picker={picker}
      scope={scope}
      onScope={setScope}
      properties={targetProperties.length ? <RelationPickerProperties shownIds={shownIds} properties={targetProperties} writable={!operations.relationShownFixed}
        onShown={(ids) => void operations.updateProperty(prop.id, { config: { ...prop.config, relationShownProperties: ids } as DbProperty["config"] }, context)} /> : null}
      values={(page) => <RelationPickerValues page={page} shownIds={shownIds} properties={targetProperties} context={valueContext} />}
      openMenu={openMenu}
      closeMenu={closeMenu}
      openPage={openPage}
      openChosen={(pageId) => openChosen(pageId, true)}
      underPeek={peekedOver}
      onPeekGone={() => setPeekedOver(null)}
      startPage={targetDb?.kind === "database" ? startRelatedPage : undefined}
      removePage={(pageId) => commit(selectedIds.filter((id) => id !== pageId))}
      reorderPage={selectedIds.length > 1 ? (pageId, targetId, side) => {
        const next = relationIdsMoved(selectedIds, pageId, targetId, side);
        if (next) commit(next);
      } : undefined}
      renamePage={(pageId, title) => void operations.renameRelatedRow(pageId, title, context)}
    />
  );
}

/** The relation's pages with one moved before or after another; null when nothing moves. */
export function relationIdsMoved(ids: readonly string[], pageId: string, targetId: string, side: "before" | "after"): string[] | null {
  if (pageId === targetId || !ids.includes(pageId) || !ids.includes(targetId)) return null;
  const rest = ids.filter((id) => id !== pageId);
  const at = rest.indexOf(targetId) + (side === "after" ? 1 : 0);
  const next = [...rest.slice(0, at), pageId, ...rest.slice(at)];
  return next.every((id, index) => id === ids[index]) ? null : next;
}
