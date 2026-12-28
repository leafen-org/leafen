import { Suspense, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { StarterTemplateIcon } from "./DatabaseStarterPreview";
import { lazyScreen } from "@/lib/lazyScreen";
import { createPortal } from "react-dom";
import { useTranslation } from "react-i18next";
import type { Session } from "@/types";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { databaseStarterLabel as label, databaseStarterMadeAtOnce, suggestedDatabaseStarters, type DatabaseStarterTemplate } from "@/lib/databaseStarterCatalog";
import { readDatabaseStarterUsed } from "@/databaseStarterApi";
import { placeAround, popoverPlacementStyle, popoverRectAt, popoverRectOf, usePopoverPlacement } from "@/lib/popoverPlacement";
import { keepLinkedViewWindowPlace } from "@/lib/linkedViewWindowPlace";
import { linkedInPlaceOfNewDatabase, noteDatabaseStartPanelShown, noteLinkedFromStartPanel, noteLinkedInPlaceOfNew,
  takeStartPanelPageStep } from "@/lib/databaseStartPanel";
import { blockPeekedAlone, shownBlockElement } from "@/lib/shownBlockCopy";
import { Backdrop, keepLayerKeys, useOverlayLayer } from "@/lib/overlayLayer";
import { ArrowUpRightIcon, ImportIcon, Plus, X } from "@/icons/leafen";
import type { EditorDatabaseStartActions } from "@/components/editor/editorRuntimeTypes";
import { DatabaseStarterCustomizer } from "./DatabaseStarterCustomizer";
import { useStarterTip } from "./DatabaseStarterTip";
import { bringNewDatabaseUp } from "./newDatabaseScroll";
import windowStyles from "@/components/sidebar/AddPageWindow.module.css";
import styles from "./DatabaseStartPanel.module.css";
import { useDockedPanelTop } from "./useDockedPanelTop";
import { besideWords } from "./databaseDataSourcesContext";
import { useSourcesBeside } from "./useSourcesBeside";
import type { DatabaseBesidePlacing } from "@/lib/databasePlacedBeside";
import type { GraphBlock } from "@/contentGraph";
import { holdingTyping, requestPageTitleFocus } from "@/lib/pageTitleFocus";
import { focusNextFrame } from "@/components/editor/focus";
import dockColumn from "./dockedPanelColumn.module.css";
import { inlineEndX, readsRightToLeft } from "@/lib/readingDirection";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { PhoneLinkSourceSheet } from "./DatabaseLinkPhoneSheets";
import { StartRowLit, useStartPanelRows } from "./startPanelRows";
import { goOnToFirstRow } from "./startPanelFirstRow";
import { LINK_FIRST_SHOWN, LINK_MOST_SHOWN } from "./linkableSources";
import { SourceList } from "./StartPanelSourceList";
import { ExistingSources, StartSearchFound } from "./StartPanelSources";
import { SearchClearButton } from "@/components/PageActionSearch";
import { requestInlineDatabase } from "@/lib/inlineDatabaseRequests";
import { pointerTakes } from "@/lib/pointerHover";

const CsvImportDialog = lazyScreen(() => import("@/components/import/CsvImportDialog").then((module) => ({ default: module.CsvImportDialog })));

/**
 * The panel by a database just made from "/"
 * : keep it empty, fill it from a CSV, start it from a suggested template,
 * or link an existing data source in its place. Escape, a press elsewhere
 * and "비어 있는 새 데이터 소스" keep the empty database.
 */
export function DatabaseStartPanel({ session, workspaceId, pageId, pageTitle, blockId, dataSourceId, viewId, addedSource,
  link = false, existing, relink = false, sources = false, docked: alone = false, chart = false, slash = false, onBlank, actions, block, placing,
  onClose }: {
  session: Session; workspaceId: string; pageId: string; pageTitle: string; blockId: string; dataSourceId: string;
  /** Opened by a database just made from "/" on the page: put away, the caret goes to the page title's start. */
  slash?: boolean;
  /** The view it opened for: one waiting for its source, or back from its "새 보기", is linked alone (linkViewInPlaceOperations). */
  viewId?: string;
  /**
   * The database is opened alone: on its own page the panel hangs under the
   * toolbar row at the page's right, as its view settings do; in a side peek
   * it floats at the window's top right.
   */
  docked?: boolean;
  /** A new chart lists the sources there are to chart in place of the suggestions. */
  chart?: boolean;
  /** A linked view waiting for its source ("데이터 소스 보기 연결"): the sources first (LinkList). */
  link?: boolean;
  /**
   * Such a view among others: "기존 데이터 소스 연결하기", the sources the
   * block links already first under "추천" (these ids), with no empty
   * source of its own.
   */
  existing?: readonly string[];
  /** A linked view back from its "새 보기": a search over the templates and no empty source or CSV, as it has no source of its own. */
  relink?: boolean;
  /** Its source picked in "기존 데이터 소스 연결하기", it opens on that list, its source first under "추천". */
  sources?: boolean;
  /** "비어 있는 새 데이터 소스" for such a view: it keeps its own empty source, named by a search where one was typed. */
  onBlank?(name?: string): void;
  /** Opened for a source just added ("새 데이터 소스", with a search over the items). */
  addedSource: boolean;
  /** Its database and what puts another beside it: where another database's source goes then, the empty one gone, its database holding several of its own (useSourcesBeside). */
  block?: GraphBlock;
  placing?: Partial<DatabaseBesidePlacing>;
  actions: EditorDatabaseStartActions; onClose(): void;
}) {
  const { t } = useTranslation(["databaseView", "editor", "common", "formView", "sidebar"]);
  const beside = useSourcesBeside({ block, pageId, workspaceId, session, placing, ownPage: alone });
  // Opened alone in a side peek rather than on its own page, it floats
  // instead of hanging at the page's side.
  const [peeked] = useState(() => alone && blockPeekedAlone(blockId));
  const docked = alone && !peeked;
  // A phone links a waiting view's source in a whole sheet (PhoneLinkSourceSheet).
  const phoneLink = useSidebarLayout(true).phone && (link || relink);
  // A linked view waiting for its source offers every source, People too;
  // a database just made, whose place a source takes, those to build on
  // (SOURCES_TO_BUILD_ON), as "/표 보기" and a chart panel do.
  const load = link || relink ? actions.loadDatabaseSources : actions.loadSourcesToBuildOn;
  const [screen, setScreen] = useState<"start" | "link" | "csv">(relink && sources ? "link" : "start");
  // Put away without a source or template — Esc, "×" or a press elsewhere, on its first screen or on "기존 데이터
  // 소스 연결하기" — the panel of a database made from "/" in a page's body leaves the caret at that page title's
  // start; on a database's own page "비어 있는 새 데이터 소스" puts it in the empty database's title and Esc or "×"
  // leaves none. A press on the sidebar is one on the margin: its search, pressed, only puts the panel away, the
  // letter going before the title's first letter. A press whose target still took the focus keeps it. The page
  // stays put (focusTitleStartInPlace).
  const putAway = (blank = false, pressed = false, titleStart = slash) => {
    onClose();
    if (docked) { if (blank) requestPageTitleFocus(pageId); }
    // A frame on, once the panel is gone; a letter typed meanwhile waits for it (focusNextFrame).
    else if (titleStart) focusNextFrame(() => ({ titleStart: pageId }), () => pressed && Boolean(document.activeElement)
      && document.activeElement !== document.body && !holdingTyping());
  };
  const startBlank = () => putAway(true);
  // A database just made that linked a source in its place, back from its "새 보기", starts again from an empty
  // source of its own, the caret at the page title's start, or fills that one from a CSV once it is saved
  // (blankSourceInPlaceOperations); a view waiting for its source has neither.
  const ownAgain = relink && Boolean(actions.blankInPlace) && linkedInPlaceOfNewDatabase(blockId);
  const [csvInto, setCsvInto] = useState<string | null>(null);
  const blankAgain = () => { actions.blankInPlace?.(blockId); putAway(true, false, true); };
  const csvAgain = () => {
    const made = actions.blankInPlace?.(blockId);
    if (!made) return;
    setBusy(true);
    void made.saved.then((saved) => { setBusy(false); if (saved) { setCsvInto(made.dataSourceId); setScreen("csv"); } else setFailed(true); });
  };
  const [template, setTemplate] = useState<DatabaseStarterTemplate | null>(null);
  const [busy, setBusy] = useState(false), [failed, setFailed] = useState(false);
  const [filter, setFilter] = useState(""), filterRef = useRef<HTMLInputElement>(null);
  // A chart just made opens on its rows, unlit until ↓, which go through none
  // past their ends, as the same window's for a waiting view. A new database,
  // inline or opened alone (on its own page or in a side peek), starts with
  // the search "이름을 적거나 데이터 소스 연결…" focused, its
  // rows unlit until ↓ or ↑ moves among them; a name typed lights its new
  // database (StartSearchFound), the row Enter then makes, whatever sources
  // already go by that name, "입력 값 지우기" bringing back the first
  // screen. Back from its "새 보기", a database just made that linked a source in
  // its place shows that first screen again, the same search first.
  const fresh = !addedSource && !relink, searchFirst = (fresh || ownAgain) && !chart && !link;
  const panelRef = useRef<HTMLDivElement>(null), firstRef = useRef<HTMLButtonElement>(null), searchRef = useRef<HTMLInputElement>(null);
  const startListRef = useRef<HTMLDivElement>(null), startRows = useStartPanelRows(startListRef, "throughNone");
  const row = (key: string) => ({ "data-key": key, "data-active": startRows.lit === key ? "true" : undefined });
  const [query, setQuery] = useState(""), named = query.trim();
  const keyed = useRef(false);
  // Enter right after the name, its row lit by the typing alone: the name's writer goes on in the first row, not at the page's title (goOnToFirstRow).
  const byName = useRef(false);
  const makeNamed = () => {
    const goesOn = byName.current && !docked;
    if (ownAgain) actions.blankInPlace?.(blockId, named); else onBlank?.(named);
    if (goesOn) { onClose(); goOnToFirstRow(blockId); }
    else putAway(ownAgain, false, ownAgain || slash);
  };
  const search = (next: string) => {
    setQuery(next);
    startRows.light(next.trim() ? "named" : keyed.current ? "blank" : null);
  };
  const work = useRef<AbortController | null>(null);
  useEffect(() => () => work.current?.abort(), []);
  const shown = (text: string) => !filter.trim() || text.toLocaleLowerCase().includes(filter.trim().toLocaleLowerCase());
  // The suggestions, inline or on a database's own page alike, those the
  // page already shows last (suggestedDatabaseStarters); none until that is
  // read, so the list never changes under the pointer.
  const [used, setUsed] = useState<ReadonlySet<string> | null>(null);
  useEffect(() => {
    if (chart || link) return;
    const controller = new AbortController();
    readDatabaseStarterUsed(session, pageId, controller.signal).then(({ templates }) => setUsed(new Set(templates)))
      .catch(() => { if (!controller.signal.aborted) setUsed(new Set()); });
    return () => controller.abort();
  }, [session, pageId, chart, link]);
  const suggested = used ? suggestedDatabaseStarters(used, (candidate) => shown(label(candidate.name))) : [];
  const starterTip = useStarterTip(); // a suggestion's sketch beside it while pointed at
  const only = addedSource ? dataSourceId : undefined;
  // Opened with its database low in the window, the page first brings it up
  // (bringNewDatabaseUp). Opened again by a linked view's "←", its database
  // already stands where it is seen and the page stays put. Before the panel
  // is first placed, so it never shows where the database stood.
  useLayoutEffect(() => {
    if (docked || relink) return;
    const host = shownBlockElement(blockId);
    return host ? bringNewDatabaseUp(host) : undefined;
    // Once, as it opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const place = usePopoverPlacement(panelRef, phoneLink ? null : (size, viewport) => {
    // Where the new database's view settings open: 3px under its "새로 만들기",
    // from 6px past its toolbar's end, no nearer than 12px to the window's
    // right edge — over neither its toolbar nor its table. By its top right
    // while its toolbar isn't drawn yet, and at the window's top if the
    // database isn't either.
    // Placed again as the block draws what it waits on (its tab row, its toolbar).
    // In a side peek it stands at the window's top right corner, 12px in, over the
    // peek's bar.
    // All of it mirrors where the screen reads from the right: past the
    // toolbar's left, 12px from the window's left. `from` is the panel's
    // left; it starts (placeAround's "start") at its right there.
    const rtl = readsRightToLeft(), from = (left: number) => rtl ? left + size.width : left;
    if (peeked) return placeAround(popoverRectAt({ top: 12, bottom: 12, left: from(rtl ? 12 : viewport.width - 12 - size.width) }), size, viewport,
      { align: "start", gap: 0, margin: 12, whole: true });
    const host = shownBlockElement(blockId), contextElement = host ?? undefined;
    // A view still waiting for its source has its tab row and no toolbar:
    // the panel opens where its settings would, 3px under that row's buttons (28px,
    // 6px down) from 6px past its right end less 8, or 2px over the row where only
    // there it shows whole; with room on neither side, on the roomier one moved into
    // the window, never cut. It keeps its side as a search shortens or lengthens its
    // list, its foot on the row over it or its top under it.
    const pendingTabs = popoverRectOf(host?.querySelector("[data-database-link-pending-tabs]"));
    if (pendingTabs) {
      // Short of room it slides in to 12px from the window's edge, not back over the table.
      const left = rtl ? Math.max(pendingTabs.left + 8 - 6 - size.width, 12) : Math.min(pendingTabs.right - 8 + 6, viewport.width - 12 - size.width);
      return placeAround(popoverRectAt({ top: pendingTabs.top + 1, bottom: pendingTabs.top + 34, left: from(left), contextElement }), size, viewport,
        { align: "start", gap: 3, margin: 12, whole: true, roomier: true, holdSide: true });
    }
    // Never cut: 2px over its toolbar row (its buttons stand 6px down) where
    // only there it shows whole, else moved up into the window whole over
    // it.
    const toolbar = popoverRectOf(host?.querySelector("[data-database-toolbar]"));
    // A narrow column's toolbar folds to its "⚙" alone, which then stands for it, as the view settings'.
    const button = popoverRectOf(host?.querySelector("[data-database-new-row]") ?? host?.querySelector("[data-database-settings-trigger]"));
    if (toolbar && button) {
      const left = rtl ? Math.max(toolbar.left - 6 - size.width, 12) : Math.min(toolbar.right + 6, viewport.width - 12 - size.width);
      return placeAround(popoverRectAt({ top: button.top - 5, bottom: button.bottom, left: from(left), contextElement }), size, viewport,
        { align: "start", gap: 3, margin: 12, whole: true });
    }
    const block = popoverRectOf(host);
    const anchor = block ? popoverRectAt({ top: block.top, bottom: block.top, left: inlineEndX(block, 0, host), contextElement })
      : popoverRectAt({ top: 80, bottom: 80, left: rtl ? 16 : viewport.width - 16 });
    return placeAround(anchor, size, viewport, { align: "end" });
  }, [blockId, screen], undefined, {
    kind: "picker", restoreFocus: false, onEscape: () => { if (!work.current) putAway(); },
    // A press anywhere else keeps the empty database too, inline or on its own
    // page, and does nothing more: while it shows, the page under it takes no
    // pointer (the page shield, as floating menus do), its database's tab row
    // showing no "+" and its blocks no handle under the pointer.
    onOutsidePress: () => { if (!work.current) putAway(false, true); },
    // Its database's "⚙", pressed while it shows, puts it away itself (noteDatabaseStartPanelShown).
    inside: () => [shownBlockElement(blockId)?.querySelector("[data-database-settings-trigger]")],
    initialFocus: screen === "link" || link || searchFirst ? searchRef : fresh ? panelRef : filterRef,
  });
  // Back on its first screen from "기존 데이터 소스 연결하기" by "←" — a database just made that linked a source
  // in its place, back from its "새 보기", too — the field it opened with has the focus again, the same search
  // first; a touch screen's waits for a tap, the panel holding the focus (fieldFocusOnOpen).
  const shownScreen = useRef(screen);
  useEffect(() => {
    const was = shownScreen.current;
    shownScreen.current = screen;
    if (screen !== "start" || was !== "link") return;
    const field = searchFirst ? searchRef.current : fresh ? null : filterRef.current;
    (field && fieldFocusOnOpen() ? field : panelRef.current)?.focus({ preventScroll: true });
    // On the screen's change only.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screen]);
  // Its database's "⚙" stands pressed while it shows, as it is that button's window.
  const closeRef = useRef(onClose); closeRef.current = onClose;
  useLayoutEffect(() => noteDatabaseStartPanelShown(blockId, () => { if (!work.current) closeRef.current(); }), [blockId]);
  // Its linked view's "새 보기" opens where it stands (linkedViewWindowPlace).
  useEffect(() => { if ((link || relink) && !docked) keepLinkedViewWindowPlace(panelRef.current, place); }, [link, relink, docked, place]);
  // A view waiting for its source hangs it under its tab row, which runs to
  // the page column's end.
  const dockRef = useMemo(() => ({
    get current() { return shownBlockElement(blockId)?.querySelector<HTMLElement>("[data-database-toolbar], [data-database-link-pending-tabs]") ?? null; },
  }), [blockId]);
  const dockTop = useDockedPanelTop(dockRef, docked, panelRef);
  async function apply(run: (signal: AbortSignal) => Promise<boolean>) {
    if (work.current) return;
    const controller = new AbortController(); work.current = controller;
    setBusy(true); setFailed(false);
    try { if (await run(controller.signal)) onClose(); else if (!controller.signal.aborted) setFailed(true); }
    catch { if (!controller.signal.aborted) setFailed(true); }
    finally { if (work.current === controller) { work.current = null; setBusy(false); } }
  }
  // A chart just made stays that chart on the source linked in its place and goes on to its settings, asking no
  // "새 보기" (linkSourceInPlaceOperations), once this panel is gone: while it shows, the settings' button puts it
  // away instead.
  const settingsAfter = useRef(false);
  useEffect(() => () => { if (settingsAfter.current) requestInlineDatabase(`settings:${blockId}`, "view"); }, [blockId]);
  const linkSource = async (source: DatabaseContainerSource) => {
    if (only) {
      if (beside?.room) beside.linked(source, undefined, { dataSourceId: only });
      return beside?.room === true;
    }
    const ofNew = !link && (!relink || linkedInPlaceOfNewDatabase(blockId));
    const linked = await actions.linkSource(blockId, source, viewId);
    if (linked) noteLinkedInPlaceOfNew(blockId, ofNew);
    if (linked && chart && !link && !relink) settingsAfter.current = true;
    return linked;
  };
  // A suggestion with nothing to choose is made at once (databaseStarterMadeAtOnce).
  const pick = (candidate: DatabaseStarterTemplate) => {
    const selection = databaseStarterMadeAtOnce(candidate);
    if (selection) void apply((signal) => actions.applyTemplate(blockId, selection, signal, only));
    else setTemplate(candidate);
  };
  if (phoneLink) {
    return <PhoneLinkSourceSheet busy={busy} failed={failed} load={load} own={relink ? "" : dataSourceId} blank={!relink}
      existing={link ? existing : undefined}
      onBlank={(name) => { onBlank?.(name); onClose(); }} onClose={onClose}
      onChoose={(source) => { noteLinkedFromStartPanel(blockId, relink ? "sources" : "start"); void apply(() => linkSource(source)); }} />;
  }
  if (screen === "csv") {
    return <Suspense fallback={null}><CsvImportDialog session={session} workspaceId={workspaceId} page={{ pageId, title: pageTitle }}
      merge mergeDataSourceId={csvInto ?? dataSourceId} onImported={onClose} onClose={onClose} /></Suspense>;
  }
  if (template) {
    return <StarterWindow label={t("sidebar:addWindow.customize", { title: label(template.name) })}
      onClose={() => { if (!work.current) setTemplate(null); }}>
      <DatabaseStarterCustomizer key={template.key} template={template} busy={busy} failed={failed} previewAuthor={actions.previewAuthor} fromPanel
        onCancel={() => { setTemplate(null); setFailed(false); }}
        onApply={(selection) => void apply((signal) => actions.applyTemplate(blockId, selection, signal, only))} />
    </StarterWindow>;
  }
  const heading = addedSource ? t("newDataSource") : t("startPanel.heading");
  const blankLabel = t(addedSource ? "startPanel.blankSource" : "startPanel.blank");
  const existingOnly = link && existing !== undefined;
  const rowsTakeKeys = fresh && !searchFirst && !link && screen === "start"; // ↓ ↑ Enter for its rows, with no search
  return createPortal(<div ref={panelRef} role="dialog" aria-label={screen === "link" || existingOnly ? t("linkExistingDataSource") : heading}
    aria-busy={busy || undefined} className={`${styles.panel} ${docked ? dockColumn.column : ""}`}
    style={docked ? { top: `max(var(--page-panel-top, var(--topbar-height)), ${dockTop ?? 0}px)` } : { position: "fixed", ...popoverPlacementStyle(place) }}
    tabIndex={rowsTakeKeys ? -1 : undefined} data-database-start-panel={screen} data-docked={docked || undefined}
    onKeyDown={(event) => {
      if (screen === "start" && !link && !work.current && takeStartPanelPageStep(event, pageId)) return;
      if (rowsTakeKeys && event.target === event.currentTarget) startRows.onKeyDown(event);
      keepLayerKeys(event);
    }}>
    {existingOnly ? <SourceList searchRef={searchRef} busy={busy} failed={failed} load={load} own={dataSourceId}
      suggest={existing} onClose={() => putAway()}
      onChoose={(source) => { keepLinkedViewWindowPlace(panelRef.current, place); noteLinkedFromStartPanel(blockId, "start"); void apply(() => linkSource(source)); }} />
    : link ? <LinkList searchRef={searchRef} busy={busy} failed={failed} load={load} own={dataSourceId}
      onBlank={(name) => { onBlank?.(name); putAway(); }} onClose={() => putAway()}
      onChoose={(source) => { keepLinkedViewWindowPlace(panelRef.current, place); noteLinkedFromStartPanel(blockId, "start"); void apply(() => linkSource(source)); }} />
    : screen === "start" ? <>
      <header className={styles.head}><strong>{heading}</strong>
        <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={() => putAway()}><X size="tiny" /></button></header>
      {searchFirst ? <span className={styles.searchBox}>
        <input ref={searchRef} className={styles.search} value={query} placeholder={t("startPanel.linkAddOrConnect")} aria-label={t("startPanel.linkAddOrConnect")}
          disabled={busy} data-filled={query ? "" : undefined} onChange={(event) => search(event.target.value)} onKeyDown={(event) => {
            if (event.key === "ArrowDown" || event.key === "ArrowUp") keyed.current = true;
            byName.current = !keyed.current;
            startRows.onKeyDown(event);
            byName.current = false;
          }} />
        <SearchClearButton value={query} inputRef={searchRef} over onClear={() => search("")} /></span>
      : fresh ? null : <input ref={filterRef} className={styles.search} value={filter} placeholder={t(relink ? "startPanel.linkSearch" : "startPanel.search")} aria-label={t(relink ? "startPanel.linkSearch" : "startPanel.search")}
        onKeyDown={startRows.onKeyDown} onChange={(event) => setFilter(event.target.value)} />}
      <div ref={startListRef} className={styles.rows} {...pointerTakes(startRows.onPointerMove)}>
      <StartRowLit.Provider value={startRows}>
      {searchFirst && named ? <StartSearchFound query={query} name={named} busy={busy} failed={failed} load={actions.loadSourcesNamed} own={relink ? "" : dataSourceId}
        lit={startRows.lit}
        onChoose={(source) => { noteLinkedFromStartPanel(blockId, "start"); void apply(() => linkSource(source)); }}
        onNamed={makeNamed} onCsv={() => ownAgain ? csvAgain() : setScreen("csv")} />
      : <>
      {(!relink || ownAgain) && shown(blankLabel) ?
        <button ref={firstRef} type="button" className={`${styles.item} ${styles.start} ${styles.blank}`} {...row("blank")}
          onClick={ownAgain ? blankAgain : startBlank}>
          <span className={styles.mark} aria-hidden="true"><Plus size="regular" /></span>
          {blankLabel}
        </button> :
        null}
      {(!relink || ownAgain) && shown(t("startPanel.csv")) ? <button type="button" className={`${styles.item} ${styles.start}`} {...row("csv")}
        onClick={() => ownAgain ? csvAgain() : setScreen("csv")}><ImportIcon size="regular" aria-hidden="true" />{t("startPanel.csv")}</button> : null}
      {chart ? <ExistingSources query={filter} first={LINK_FIRST_SHOWN} most={LINK_MOST_SHOWN} busy={busy} failed={failed} load={load} own={dataSourceId}
        onChoose={(source) => { noteLinkedFromStartPanel(blockId, "start"); void apply(() => linkSource(source)); }} /> : null}
      {!chart && suggested.length ? <div className={`${styles.heading} ${styles.listHeading}`}>{t("startPanel.suggested")}</div> : null}
      {!chart && suggested.map((candidate) => <button key={candidate.key} type="button" className={`${styles.item} ${styles.start}`} data-starter-template={candidate.key}
        {...row(`template:${candidate.key}`)} {...starterTip.rowProps(candidate)} onClick={() => pick(candidate)}>
        <span className={styles.mark} data-tone={candidate.tone} aria-hidden="true">
        <StarterTemplateIcon icon={candidate.icon} size={16} />
        </span>
        {label(candidate.name)}
      </button>)}
      {starterTip.tip}
      <hr className={styles.rule} />
      <button type="button" className={`${styles.item} ${styles.small} ${styles.start}`} {...row("link")} onClick={() => setScreen("link")}>
        <ArrowUpRightIcon size="regular" aria-hidden="true" />{t("linkExistingDataSource")}</button>
      </>}
      </StartRowLit.Provider>
      </div>
    </> : <SourceList searchRef={searchRef} busy={busy} failed={failed} load={load} own={relink ? "" : dataSourceId}
      ownCounted suggest={relink ? [dataSourceId] : undefined} note={only ? besideWords(beside, "linked").words : undefined}
      onBack={() => { setScreen("start"); setFailed(false); }} onClose={() => putAway()}
      onChoose={(source) => {
        if (relink) keepLinkedViewWindowPlace(panelRef.current, place);
        noteLinkedFromStartPanel(blockId, "sources"); void apply(() => linkSource(source));
      }} />}
  </div>, document.body);
}

/**
 * A waiting linked view's panel: its search "데이터 소스 추가 또는 연결하기…" focused, "+
 * 비어 있는 새 데이터 소스", then "기존 데이터 소스", each by where it sits, three before "자세히
 * 표시", which shows five. Searching, the empty source's row goes and one named
 * by the search follows the sources found, under a rule, alone where none is
 * found. It keeps the database's own empty source, named by the search.
 */
function LinkList({ searchRef, busy, failed, load, own, onBlank, onClose, onChoose }: {
  searchRef: React.RefObject<HTMLInputElement | null>; busy: boolean; failed: boolean; own: string;
  load: EditorDatabaseStartActions["loadDatabaseSources"]; onBlank(name?: string): void; onClose(): void; onChoose(source: DatabaseContainerSource): void;
}) {
  const { t } = useTranslation(["databaseView", "common"]);
  const [query, setQuery] = useState("");
  const name = query.trim();
  // Its rows wait unlit until ↓ (the empty source's first) and go through
  // none past their ends. A search that finds any lights none either, so
  // that Enter makes no second source of a name there is, and ↓ goes to the
  // first found; one that finds none lights the new source it names, once
  // that is known; emptied, the first source as it comes in.
  const listRef = useRef<HTMLDivElement>(null), rows = useStartPanelRows(listRef, "throughNone");
  // The empty source's row is a start row, its "+" in a 32px tile.
  const blank = (label: string, named?: string) => <button type="button" className={`${styles.item} ${styles.start} ${styles.blank}`} disabled={busy} onClick={() => onBlank(named)}
    data-start-link-blank={named === undefined ? "" : "named"} data-key={named === undefined ? "blank" : "named"}
    data-active={rows.lit === (named === undefined ? "blank" : "named") ? "true" : undefined}>
    <span className={styles.mark} aria-hidden="true"><Plus size="small" /></span><span className={styles.blankName}>{label}</span></button>;
  return <>
    <header className={styles.head}>
      <strong>{t("startPanel.heading")}</strong>
      <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={onClose}><X size="tiny" /></button></header>
    <input ref={searchRef} className={styles.search} value={query} placeholder={t("startPanel.linkAddOrConnect")} aria-label={t("startPanel.linkAddOrConnect")}
      disabled={busy} onKeyDown={rows.onKeyDown} onChange={(event) => {
        setQuery(event.target.value);
        rows.light(null);
        rows.ask(event.target.value);
      }} />
    <div ref={listRef} className={styles.rows} {...pointerTakes(rows.onPointerMove)}>
    <StartRowLit.Provider value={rows}>
    {name ? null : <><hr className={styles.rule} />{blank(t("startPanel.blank"))}</>}
    <ExistingSources query={query} first={LINK_FIRST_SHOWN} most={LINK_MOST_SHOWN} busy={busy} failed={failed} load={load} own={own} onChoose={onChoose}
      searched={name !== ""} onShown={(first, read) => rows.answer(read, !read.trim() ? first : first ? null : "named")}
      foot={name ? (found) => <>{found ? <hr className={styles.rule} /> : null}{blank(t("startPanel.blankNamed", { name }), name)}</> : undefined} />
    </StartRowLit.Provider>
    </div>
  </>;
}

/** A suggestion's customize step, in the add window's frame. */
function StarterWindow({ label: ariaLabel, onClose, children }: { label: string; onClose(): void; children: React.ReactNode }) {
  const windowRef = useRef<HTMLElement>(null), overlayRef = useRef<HTMLDivElement>(null);
  const { zIndex } = useOverlayLayer(true, { kind: "dialog", ref: windowRef, modalOwned: () => [overlayRef.current], onEscape: onClose });
  return createPortal(<div ref={overlayRef} className={windowStyles.overlay} style={{ zIndex }} onKeyDown={keepLayerKeys}>
    <Backdrop className={windowStyles.backdrop} onClick={onClose} />
    <section ref={windowRef} role="dialog" aria-modal="true" aria-label={ariaLabel} className={windowStyles.window} data-database-start-template>{children}</section>
  </div>, document.body);
}
