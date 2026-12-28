import { useContext, useEffect, useLayoutEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import type { EditorDatabaseStartActions } from "@/components/editor/editorRuntimeTypes";
import { dataSourceDisplayTitle } from "@/components/editor/databaseTitles";
import { useProductPages } from "@/components/product/productPagesContext";
import { foundDatabaseSourcePlace } from "@/lib/pagePath";
import { pagesByIdOf } from "@/lib/pageIndex";
import { DotsHorizontal, ImportIcon, Plus } from "@/icons/leafen";
import { DataSourceListRow } from "./DataSourceListRow";
import { LINK_FIRST_SHOWN, LINK_MOST_SHOWN, useLinkableSources } from "./linkableSources";
import { StartRowLit, sourceRowKey } from "./startPanelRows";
import styles from "./DatabaseStartPanel.module.css";

/**
 * "기존 데이터 소스", each by its mark and where it sits (DataSourceListRow), a few before "자세히 표시",
 * which shows `most` and stops there, searched or not — a waiting view's "새 데이터베이스" and a new
 * chart's alike.
 */
export function ExistingSources({ query, first, most, busy, failed, load, own, searched = false, foot, onChoose, onShown }: {
  query: string; first: number; busy: boolean; failed: boolean; own: string;
  /** All "자세히 표시" shows (LINK_MOST_SHOWN). */
  most: number;
  load: EditorDatabaseStartActions["loadDatabaseSources"]; onChoose(source: DatabaseContainerSource): void;
  /** Searched, finding none shows no heading. */
  searched?: boolean;
  /** Drawn after them, told whether a search found any. */
  foot?(found: boolean): React.ReactNode;
  /** Told the key of the first source shown (`sourceRowKey`) as a search's sources come in, and that search. */
  onShown?(first: string | null, query: string): void;
}) {
  const { t } = useTranslation(["databaseView", "editor", "propertyTypeConfig"]);
  const { sources, loading, failed: loadFailed, shownFor } = useLinkableSources(load, query, own, most);
  const { lit, check, unanswered } = useContext(StartRowLit);
  useLayoutEffect(check);
  useEffect(() => {
    if (shownFor !== undefined) onShown?.(sources[0] ? sourceRowKey(sources[0]) : null, shownFor);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shownFor, sources]);
  useEffect(() => {
    if (loadFailed) unanswered();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loadFailed]);
  const [all, setAll] = useState(false);
  const pages = useProductPages()?.pages;
  const pagesById = pagesByIdOf(pages ?? []);
  // Searched, it still shows three, then five.
  const shown = all ? sources : sources.slice(0, first);
  const more = shown.length < sources.length;
  const found = sources.length > 0;
  return <>
    {found || !searched ? <div className={`${styles.heading} ${styles.listHeading}`}>{t("propertyTypeConfig:existingDataSources")}</div> : null}
    {shown.map((source) => <DataSourceListRow key={`${source.id}:${source.dataSourceId}`} className={styles.source}
      disabled={busy} data-start-source={source.dataSourceId} data-key={sourceRowKey(source)}
      data-active={lit === sourceRowKey(source) ? "true" : undefined} onClick={() => onChoose(source)}
      source={source} name={dataSourceDisplayTitle(source, source.sourceTitles?.length ?? 1)} place={foundDatabaseSourcePlace(source, pagesById)} />)}
    {loading ? <p className={styles.note} role="status">{t("editor:starter.loading")}</p> : null}
    {loadFailed || failed ? <p className={styles.note} role="alert">{t("editor:starter.loadFailed")}</p> : null}
    {more && !loading ? <button type="button" className={`${styles.item} ${styles.more}`} disabled={busy}
      data-key="more" data-active={lit === "more" ? "true" : undefined} onClick={() => setAll(true)}>
      <DotsHorizontal size="regular" aria-hidden="true" />{t("startPanel.showMore")}</button> : null}
    {foot?.(found)}
  </>;
}

/**
 * What a new database's search shows, the name typed in it first: "+ 새
 * '〈search〉' 데이터베이스" where "빈 데이터베이스로 시작" stood and "CSV 가져오기"
 * under it, neither moved by what is read after them, then the "기존 데이터 소스"
 * already of that name (`load`), three before "자세히 표시", no heading where
 * there is none.
 */
export function StartSearchFound({ query, name, busy, failed, load, own, lit, onChoose, onNamed, onCsv }: {
  query: string; name: string; busy: boolean; failed: boolean; own: string;
  load: EditorDatabaseStartActions["loadDatabaseSources"];
  /** The row its list lights (`useStartPanelRows`). */
  lit: string | null;
  onChoose(source: DatabaseContainerSource): void; onNamed(): void; onCsv(): void;
}) {
  const { t } = useTranslation("databaseView");
  const row = (key: string) => ({ "data-key": key, "data-active": lit === key ? "true" : undefined });
  return <>
    <button type="button" className={`${styles.item} ${styles.start} ${styles.blank}`} disabled={busy} data-start-blank-named="" {...row("named")} onClick={onNamed}>
      <span className={styles.mark} aria-hidden="true"><Plus size="regular" /></span><span className={styles.blankName}>{t("startPanel.blankNamed", { name })}</span></button>
    <button type="button" className={`${styles.item} ${styles.start}`} disabled={busy} {...row("csv")} onClick={onCsv}>
      <ImportIcon size="regular" aria-hidden="true" />{t("startPanel.csv")}</button>
    {/* Read after the rows over it show: a window with no room under them keeps them where they stand (popoverSteady.ts). */}
    <div className={styles.rows} data-popover-fills-later="">
      <ExistingSources query={query} first={LINK_FIRST_SHOWN} most={LINK_MOST_SHOWN} busy={busy} failed={failed} load={load} own={own}
        searched onChoose={onChoose} /></div>
  </>;
}
