import { useContext, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { SearchClearButton } from "@/components/PageActionSearch";
import { DotsHorizontal } from "@/icons/leafen";
import type { DatabaseContainerSource } from "@/lib/databaseContainerPicker";
import type { Place } from "@/lib/pagePath";
import { fieldFocusOnOpen } from "@/lib/screenKind";
import { PlaceLine } from "../PlaceLine";
import { PhoneSheetGroup, PhoneSheetRow } from "../shell/PhoneSheet";
import styles from "./DatabaseDataSourcesPanel.module.css";
import linkStyles from "./DatabaseLinkPhoneSheets.module.css";
import sourceStyles from "./DatabaseViewSourceScreen.module.css";
import { DataSourceListRow } from "./DataSourceListRow";
import { DataSourceMark } from "./DataSourceMark";
import { databaseViewLabels } from "./databaseViewLabels";
import { EXISTING_COUNTED, existingSourcesShown, useSourceListLimit } from "./linkableSources";
import { PhoneSettingsListContext } from "./PropertySettingRow";
import { SourceBesideNote } from "./SourceBesideNote";

/**
 * "기존 데이터 소스 연결" in "데이터 소스 관리": the sources to link where no
 * new view can ask for one, or where the database takes none and one goes
 * beside it, said over them (SourceBesideNote). They are counted as every
 * source window counts them — the hundred read, searched or not, and the
 * reach kept through searches (useSourceListLimit, existingSourcesShown) —
 * its rows as every list of them has (DataSourceListRow), a phone's as its
 * sheets' (DatabaseViewSourceScreen).
 */
export function DataSourceCandidateSearch({ placeholder, load, choose, describe, ahead }: {
  placeholder: string;
  /** Sources to build on, People left out (SOURCES_TO_BUILD_ON). */
  load(query: string, signal: AbortSignal, upTo?: number, toBuildOn?: boolean): Promise<DatabaseContainerSource[]>;
  choose(candidate: DatabaseContainerSource): void;
  describe(candidates: DatabaseContainerSource[]): { key: string; title: string; place: Place; candidate: DatabaseContainerSource }[];
  /** The database's own sources and those it links, not listed but counted first. */
  ahead: number;
}) {
  const labels = databaseViewLabels();
  const { t } = useTranslation("databaseView");
  const phone = useContext(PhoneSettingsListContext), searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [candidates, setCandidates] = useState<DatabaseContainerSource[]>([]);
  const { limit, more } = useSourceListLimit(query);
  useEffect(() => {
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      void load(query.trim(), controller.signal, EXISTING_COUNTED, true).then(setCandidates).catch(() => {
        if (!controller.signal.aborted) setCandidates([]);
      });
    }, query ? 120 : 0);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [load, query]);
  const results = describe(candidates);
  const { shown, hidden } = existingSourcesShown(candidates.map(({ dataSourceId }) => dataSourceId), results,
    { searched: query.trim() !== "", limit, ahead, key: ({ candidate }) => candidate.dataSourceId });
  const showMore = t("showMoreDataSources", { count: hidden });
  if (phone) {
    return <div className={sourceStyles.phone}>
      <label className={linkStyles.search}>
        <input ref={searchRef} autoFocus={fieldFocusOnOpen()} value={query} placeholder={placeholder} aria-label={placeholder}
          onChange={(event) => setQuery(event.currentTarget.value)} />
        <SearchClearButton value={query} inputRef={searchRef} onClear={() => setQuery("")} />
      </label>
      <SourceBesideNote kind="linked" />
      <PhoneSheetGroup className={results.length === 0 ? linkStyles.bare : undefined}>
        {results.length === 0 ? <p className={linkStyles.empty}>{labels.noDataSourceResults}</p> : shown.map(({ key, title, place, candidate }) => (
          <PhoneSheetRow key={key} icon={<span className={sourceStyles.phoneMark}><DataSourceMark source={candidate} size="regular" /></span>} more={false}
            label={title} description={place.length ? <PlaceLine place={place} /> : undefined}
            onPress={() => choose(candidate)} data={{ "data-data-source-candidate": candidate.dataSourceId }} />
        ))}
        {hidden > 0 ? <PhoneSheetRow icon={<DotsHorizontal size="regular" />} more={false} muted label={showMore} onPress={more}
          data={{ "data-data-source-candidate-more": "" }} /> : null}
      </PhoneSheetGroup>
    </div>;
  }
  return <>
    <SourceBesideNote kind="linked" />
    <div className={styles.search}>
      <input autoFocus={fieldFocusOnOpen()} value={query} placeholder={placeholder} aria-label={placeholder}
        onChange={(event) => setQuery(event.currentTarget.value)} />
      <div className={styles.found} role="listbox" aria-label={placeholder}>
        {results.length === 0 ? <p className={styles.empty}>{labels.noDataSourceResults}</p> : shown.map(({ key, title, place, candidate }) => (
          <DataSourceListRow key={key} role="option" aria-selected="false" source={candidate} name={title} place={place}
            data-data-source-candidate={candidate.dataSourceId} onClick={() => choose(candidate)} />
        ))}
        {hidden > 0 ? (
          <button type="button" className={sourceStyles.source} data-data-source-candidate-more onClick={more}>
            <DotsHorizontal size="regular" aria-hidden="true" /><span className={sourceStyles.sourceText}><span>{showMore}</span></span>
          </button>
        ) : null}
      </div>
    </div>
  </>;
}
