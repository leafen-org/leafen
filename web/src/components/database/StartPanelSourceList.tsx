import { Fragment, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { ChevronLeft, DotsHorizontal, X } from "@/icons/leafen";
import { useProductPages } from "@/components/product/productPagesContext";
import { foundDatabaseSourcePlace } from "@/lib/pagePath";
import type { EditorDatabaseStartActions } from "@/components/editor/editorRuntimeTypes";
import { dataSourceDisplayTitle } from "@/components/editor/databaseTitles";
import styles from "./DatabaseStartPanel.module.css";
import { DataSourceListRow } from "./DataSourceListRow";
import { sourceRowKey, useStartPanelRows } from "./startPanelRows";
import { EXISTING_COUNTED, existingSourcesShown, useLinkableSources, useSourceListLimit } from "./linkableSources";
import { pagesByIdOf } from "@/lib/pageIndex";
import { pointerTakes } from "@/lib/pointerHover";

/**
 * The linked source chooser: a search, then each source by its place, a
 * 20px cylinder for its database as in every list of sources to link, five
 * of the hundred it reads before "N개 더 보기", a search's first twenty, the
 * reach every source window keeps (useSourceListLimit,
 * existingSourcesShown). "기존 데이터 소스" stays when it holds none, "결과 없음"
 * under it, searched in vain or with every source found under "추천", with
 * "추천" or without it — a new database's and a dashboard widget's, which
 * suggest none.
 */
export function SourceList({ searchRef, busy, failed, load, own, ownCounted = false, suggest = [], note, onBack, onClose, onChoose }: {
  searchRef: React.RefObject<HTMLInputElement | null>; busy: boolean; failed: boolean; own: string;
  /**
   * Whether the database's own empty source, not offered, counts first among
   * the five and the hundred: a new database's.
   */
  ownCounted?: boolean;
  /** The sources a linked view shows, first under "추천". */
  suggest?: readonly string[];
  /** Where a source chosen goes, said under the head, where that isn't the database itself (besideWords). */
  note?: string;
  /** "←" back to the panel's first screen, where it was reached from there. */
  onBack?(): void;
  load: EditorDatabaseStartActions["loadDatabaseSources"]; onClose(): void; onChoose(source: DatabaseContainerSource): void;
}) {
  const { t } = useTranslation(["databaseView", "editor", "common", "formView"]);
  // Five, a search's first twenty, twenty more a press, the reach kept through searches (useSourceListLimit).
  const [query, setQuery] = useState(""), { limit, more: showMore } = useSourceListLimit(query);
  const search = setQuery;
  const pages = useProductPages()?.pages;
  const pagesById = pagesByIdOf(pages ?? []);
  // The new database itself isn't offered: it would link to its own empty source. Unsearched, those held in the pages
  // the reader visited lead (databaseContainersApi).
  const { sources, cursor, loading, failed: loadFailed, more, shownFor } = useLinkableSources(load, query, own, EXISTING_COUNTED, suggest, true);
  // Reached from the panel's first screen, it takes the keys at once.
  useEffect(() => { searchRef.current?.focus({ preventScroll: true }); }, [searchRef]);
  // None lit until ↓ or a search, which lights the first found as it comes
  // in; round past its ends, "N개 더 보기"
  // among its rows.
  const listRef = useRef<HTMLDivElement>(null), rows = useStartPanelRows(listRef, "round");
  const suggested = sources.filter((source) => suggest.includes(source.dataSourceId));
  const others = sources.filter((source) => !suggest.includes(source.dataSourceId));
  const ordered = [...suggested, ...others];
  const { shown: visible, hidden } = existingSourcesShown(sources.map(({ dataSourceId }) => dataSourceId), ordered,
    { searched: query.trim() !== "", limit, ahead: ownCounted && own ? 1 : 0, key: ({ dataSourceId }) => dataSourceId });
  // "추천" only when it holds any; "기존 데이터 소스" always, the one that says it found none.
  const groupsShown = [{ heading: t("startPanel.suggested"), items: suggested.filter((source) => visible.includes(source)), existing: false },
    { heading: t("editor:starter.sources"), items: others.filter((source) => visible.includes(source)), existing: true }]
    .filter(({ items, existing }) => existing || items.length > 0);
  const listed = groupsShown.flatMap(({ items }) => items);
  useEffect(() => {
    if (shownFor !== undefined) rows.answer(shownFor, listed[0] ? sourceRowKey(listed[0]) : null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shownFor, sources]);
  useEffect(() => {
    if (loadFailed) rows.unanswered();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loadFailed]);
  return <>
    <header className={styles.head}>
      {onBack ? <button type="button" className={styles.back} aria-label={t("common:actions.back")} onClick={onBack}><ChevronLeft size="small" /></button> : null}
      <strong>{t("linkExistingDataSource")}</strong>
      <button type="button" className={styles.close} aria-label={t("common:actions.close")} onClick={onClose}><X size="tiny" /></button></header>
    {note ? <p className={styles.beside} data-source-beside="linked">{note}</p> : null}
    {/* ↑ ↓ move the lit row and Enter presses it, the keys staying in the search. */}
    <input ref={searchRef} className={styles.search} value={query} placeholder={t("startPanel.linkSearch")} aria-label={t("startPanel.linkSearch")}
      disabled={busy} onChange={(event) => { search(event.target.value); rows.ask(event.target.value); }} onKeyDown={rows.onKeyDown} />
    <div ref={listRef} className={styles.rows} {...pointerTakes(rows.onPointerMove)}>
    {groupsShown.map(({ heading, items, existing }) => <Fragment key={heading}>
        <div className={`${styles.heading} ${styles.listHeading}`}>{heading}</div>
        {/* Under its name, where it sits (DataSourceListRow). */}
        {items.map((source) => <DataSourceListRow key={`${source.id}:${source.dataSourceId}`} className={styles.source}
          disabled={busy} data-start-source={source.dataSourceId} data-key={sourceRowKey(source)}
          data-active={rows.lit === sourceRowKey(source) ? "true" : undefined} onClick={() => onChoose(source)}
          source={source} name={dataSourceDisplayTitle(source, source.sourceTitles?.length ?? 1)} place={foundDatabaseSourcePlace(source, pagesById)} />)}
        {existing && !loading && !others.length ? <p className={styles.none}>{t("noSearchResults")}</p> : null}
      </Fragment>)}
    {hidden > 0 ? <button type="button" className={`${styles.item} ${styles.more}`} disabled={busy}
      data-key="more" data-active={rows.lit === "more" ? "true" : undefined} onClick={showMore}>
      <DotsHorizontal size="regular" aria-hidden="true" />{t("showMoreDataSources", { count: hidden })}</button> : null}
    {loading ? <p className={styles.note} role="status">{t("editor:starter.loading")}</p> : null}
    {loadFailed || failed ? <p className={styles.note} role="alert">{t("editor:starter.loadFailed")}</p> : null}
    {cursor && !loading ? <button type="button" className={`${styles.item} ${styles.small}`} disabled={busy}
      data-key="load-more" data-active={rows.lit === "load-more" ? "true" : undefined} onClick={more}>{t("formView:loadMore")}</button> : null}
    </div>
  </>;
}
