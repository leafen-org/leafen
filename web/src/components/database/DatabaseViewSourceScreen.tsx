import { useContext, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import { foundDatabaseSourcePlace } from "@/lib/pagePath";
import { useProductPages } from "@/components/product/productPagesContext";
import { DotsHorizontal } from "@/icons/leafen";
import { DataSourceMark } from "./DataSourceMark";
import { DataSourceListRow } from "./DataSourceListRow";
import { sourceGoesBeside, surfaceOwnSource, type DatabaseDataSourcesSurface } from "./databaseDataSourcesContext";
import { SourceBesideNote } from "./SourceBesideNote";
import { SeparateDashboardChoice } from "./SeparateDashboardChoice";
import styles from "./DatabaseViewSourceScreen.module.css";
import { dataSourceDisplayTitle } from "../editor/databaseTitles";
import { EXISTING_COUNTED, existingSourcesShown, useSourceListLimit } from "./linkableSources";
import { PlaceLine } from "../PlaceLine";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { pagesByIdOf } from "@/lib/pageIndex";
import { PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import { SearchClearButton } from "@/components/PageActionSearch";
import { PhoneSettingsListContext } from "./PropertySettingRow";
import linkStyles from "./DatabaseLinkPhoneSheets.module.css";

/**
 * The view settings' "데이터베이스" screen: a search "데이터 소스 연결" — a new view's, "기존
 * 데이터 소스 연결하기"'s, "연결하기…" — "추천" — the database's other sources, its own and
 * those it links from other databases — then "기존 데이터 소스", each with where it is
 * and its source's mark (DataSourceMark), the view's own source left out. The
 * first five of the hundred it reads count the database's own sources first,
 * the only one or the view's own too though not listed, so "기존 데이터 소스" shows
 * five less them, then "N개 더 보기", which counts the rest of the hundred and
 * shows twenty more a press, a search the first twenty found — the reach kept
 * through searches (useSourceListLimit, existingSourcesShown). Choosing one
 * turns the view to it; a new view goes on to that source's views
 * (`onSwitched`), its "추천" every source of its database, the one it shows too
 * and those it links from other databases. Under each name, the pages it sits
 * under, then its database's name while that holds several, the database's own
 * sources under "추천" too ("… / 사과 DB 및 사과 둘째"). A new view's list, "기존 데이터 소스
 * 연결하기", leaves People out as a source to build on, while a view's own "데이터베이스"
 * turns to it too (SOURCES_TO_BUILD_ON). A database that takes no view of
 * another's says over them where the source goes instead (SourceBesideNote).
 * A reader who may not change the database's sources (sourcesChange) turns it
 * among those it holds alone.
 */
export function DatabaseViewSourceScreen({ surface, viewId, currentSourceId, newView = false, widget = false, onDone, onSwitched, onBeside }: {
  surface: DatabaseDataSourcesSurface;
  viewId: string;
  currentSourceId: string;
  newView?: boolean;
  /** The view is a dashboard's widget: a source its database doesn't take is no choice, a dashboard of its own is (SeparateDashboardChoice). */
  widget?: boolean;
  onDone(): void;
  onSwitched?(candidate: DatabaseContainerSource): void;
  /** The source went beside the database (SourceBesideNote): the settings are done. */
  onBeside?(): void;
}) {
  const { t } = useTranslation(["propertyTypeConfig", "databaseView"]);
  const phone = useContext(PhoneSettingsListContext);
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [candidates, setCandidates] = useState<DatabaseContainerSource[] | null>(null);
  const { limit, more } = useSourceListLimit(query);
  const [busy, setBusy] = useState(false);
  const { loadCandidates } = surface;
  const held = !surface.sourcesChange;
  useEffect(() => {
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void loadCandidates(query.trim(), controller.signal, EXISTING_COUNTED, newView).then(setCandidates).catch(() => {
        if (!controller.signal.aborted) setCandidates([]);
      });
    }, query ? 120 : 0);
    return () => { window.clearTimeout(timer); controller.abort(); };
  }, [loadCandidates, query, newView]);
  const ownIds = new Set(surface.own.map(({ id }) => id));
  // The sources it links from other databases are among its "추천", not again below, while it takes a view of them.
  const linkedMembers = surface.takesLinked ? surface.linked : [];
  const linkedIds = new Set(linkedMembers.map(({ dataSourceId }) => dataSourceId));
  const goesBeside = sourceGoesBeside(surface, "linked"), others = !held && !(widget && goesBeside);
  // The view's own source isn't among the others to turn to; a new view's is, to go on to
  // its views.
  const sources = (candidates ?? []).filter((candidate, index, list) => !ownIds.has(candidate.dataSourceId)
    && !linkedIds.has(candidate.dataSourceId) && (newView || candidate.dataSourceId !== currentSourceId)
    && list.findIndex((other) => other.dataSourceId === candidate.dataSourceId) === index);
  const needle = query.trim().toLocaleLowerCase();
  const pages = useProductPages()?.pages;
  const pagesById = pagesByIdOf(pages ?? []);
  // A source in the trash isn't one to turn to; a database's only source isn't suggested to its
  // new view, which lists "기존 데이터 소스" alone, nor one left alone by the trash, nor counted.
  const several = surface.own.filter((own) => !own.sourceInTrash).length + surface.linked.length > 1;
  const suggested = surface.own.filter((own) => several && !own.sourceInTrash && (newView || own.id !== currentSourceId)
    && (!needle || own.title.toLocaleLowerCase().includes(needle)))
    .map(({ id }) => surfaceOwnSource(surface, id)!)
    .concat(linkedMembers.filter((linked) => (newView || linked.dataSourceId !== currentSourceId)
      && (!needle || linked.title.toLocaleLowerCase().includes(needle)))
      .map((linked): DatabaseContainerSource => (candidates ?? []).find((candidate) => candidate.dataSourceId === linked.dataSourceId)
        ?? { id: linked.sourceContainerId ?? "", pageId: linked.pageId ?? "", pageTitle: "", dataSourceId: linked.dataSourceId,
          viewId: "", viewType: "table", viewName: "", viewConfig: {}, title: linked.title }));
  const members = surface.own.filter((own) => !own.sourceInTrash).length + surface.linked.length;
  // A search reads up to a hundred found, past the hundred listed unsearched, and shows those among the first
  // twenty it found — the database's own, those it links and the view's own count there though listed above or
  // not at all — then "N개 더 보기" for the rest.
  const { shown, hidden: moreCount } = existingSourcesShown((candidates ?? []).map(({ dataSourceId }) => dataSourceId), sources,
    { searched: query.trim() !== "", limit, ahead: members, key: ({ dataSourceId }) => dataSourceId });
  const search = setQuery;
  async function choose(candidate: DatabaseContainerSource) {
    if (candidate.dataSourceId !== currentSourceId) {
      setBusy(true);
      const switched = await surface.switchView(viewId, candidate, newView);
      setBusy(false);
      if (switched === "beside") { (onBeside ?? onDone)(); return; }
      if (!switched) return;
    }
    if (onSwitched) {
      onSwitched(candidate);
      return;
    }
    onDone();
  }
  const noRoomFor = (candidate: DatabaseContainerSource) => goesBeside?.room === false && !ownIds.has(candidate.dataSourceId);
  const row = (candidate: DatabaseContainerSource) => {
    const where = foundDatabaseSourcePlace(candidate, pagesById);
    return (
      <DataSourceListRow key={candidate.dataSourceId} role="option" disabled={busy || noRoomFor(candidate)} source={candidate} place={where}
        name={dataSourceDisplayTitle(candidate, ownIds.has(candidate.dataSourceId) ? surface.naming + surface.linked.length : candidate.sourceTitles?.length ?? 1)}
        aria-selected={candidate.dataSourceId === currentSourceId} data-view-source-candidate={candidate.dataSourceId}
        onClick={() => void choose(candidate)} />
    );
  };
  const noneHeld = suggested.length === 0 ? <p className={phone ? linkStyles.empty : styles.none}>{t("databaseView:noSearchResults")}</p> : null;
  const label = newView ? t("databaseView:startPanel.linkSearch") : t("propertyTypeConfig:connectDataSource");
  if (phone) {
    // A phone's: the search a white round row (DatabaseLinkPhoneSheets' own), taking the keys as the screen
    // opens, the keyboard up; its groups under their grey heads, a source's grey mark, its name and where it
    // is.
    // A source with nowhere to name has no second line, as on a wide screen.
    const placeLine = (place: ReturnType<typeof foundDatabaseSourcePlace>) => place.length ? <PlaceLine place={place} /> : undefined;
    const phoneRow = (candidate: DatabaseContainerSource) => (
      <PhoneSheetRow key={candidate.dataSourceId} icon={<span className={styles.phoneMark}><DataSourceMark source={candidate} size="regular" /></span>} more={false} disabled={busy || noRoomFor(candidate)}
        label={dataSourceDisplayTitle(candidate, ownIds.has(candidate.dataSourceId) ? surface.naming + surface.linked.length : candidate.sourceTitles?.length ?? 1)}
        description={placeLine(foundDatabaseSourcePlace(candidate, pagesById))}
        onPress={() => void choose(candidate)} data={{ "data-view-source-candidate": candidate.dataSourceId }} />
    );
    const none = candidates !== null && sources.length === 0;
    return (
      <div className={styles.phone} data-view-source-screen aria-busy={busy}>
        <label className={linkStyles.search}>
          <input ref={searchRef} autoFocus={newView || fieldFocusOnOpen()} value={query} placeholder={label} aria-label={label}
            onChange={(event) => search(event.currentTarget.value)} />
          <SearchClearButton value={query} inputRef={searchRef} onClear={() => search("")} />
        </label>
        {suggested.length > 0 ? <PhoneSheetGroup label={t("databaseView:suggestedDataSources")}>{suggested.map(phoneRow)}</PhoneSheetGroup> : null}
        {others ? <PhoneSheetGroup label={t("propertyTypeConfig:existingDataSources")} className={none ? linkStyles.bare : undefined}>
          <SourceBesideNote kind="linked" />
          {shown.map(phoneRow)}
          {none ? <p className={linkStyles.empty}>{t("databaseView:noSearchResults")}</p> : null}
          {moreCount > 0 ? <PhoneSheetRow icon={<DotsHorizontal size="regular" />} more={false} muted disabled={busy}
            label={t("databaseView:showMoreDataSources", { count: moreCount })} onPress={more}
            data={{ "data-view-source-more": "" }} /> : null}
        </PhoneSheetGroup> : held ? noneHeld : <SeparateDashboardChoice surface={surface} onDone={onBeside ?? onDone} />}
      </div>
    );
  }
  return (
    <div className={styles.screen} data-view-source-screen aria-busy={busy}>
      <input className={styles.search} autoFocus={fieldFocusOnOpen()} value={query} placeholder={label} aria-label={label}
        onChange={(event) => search(event.currentTarget.value)} />
      {suggested.length > 0 ? <div className={styles.group}>
        <div className={styles.section}>{t("databaseView:suggestedDataSources")}</div>
        <div role="listbox" aria-label={t("databaseView:suggestedDataSources")} data-view-source-suggested>{suggested.map(row)}</div>
      </div> : null}
      {others ? <div className={styles.group}>
      <div className={styles.section}>{t("propertyTypeConfig:existingDataSources")}</div>
      <SourceBesideNote kind="linked" />
      <div role="listbox" aria-label={t("propertyTypeConfig:existingDataSources")}>
        {shown.map(row)}
        {moreCount > 0 ? (
          <button type="button" className={styles.source} data-view-source-more onClick={more}>
            <DotsHorizontal size="regular" aria-hidden="true" />
            <span className={styles.sourceText}><span>{t("databaseView:showMoreDataSources", { count: moreCount })}</span></span>
          </button>
        ) : null}
        {candidates && sources.length === 0 ? <p className={styles.none}>{t("databaseView:noSearchResults")}</p> : null}
      </div>
      </div> : held ? noneHeld : <SeparateDashboardChoice surface={surface} onDone={onBeside ?? onDone} />}
    </div>
  );
}
