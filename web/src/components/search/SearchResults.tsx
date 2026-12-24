import { shownFileName } from "../../../../shared-web/src/fileNames";
import { FileText } from "@/icons/leafen";
import { DataSourceMark } from "@/components/database/DataSourceMark";
import { dataSourceDisplayTitle, untitledDatabaseSourcesName } from "@/components/editor/databaseTitles";
import { SearchHitIcon } from "./SearchHitIcon";
import { teamspaceIdAt } from "@/components/page/TopBarTeamspaceCrumb";
import { PageTitleText, PlaceWithCustomEmoji, useCustomEmojiTitles } from "@/components/page/TitleWithCustomEmoji";
import { PageNameVerifiedMark } from "@/components/page/PageNameVerifiedMark";
import { databasePagePlace, pagePlace, placeText, type Place } from "@/lib/pagePath";
import { inlineDatabaseOpenedAlone } from "@/lib/inlineDatabaseFullPage";
import { pathLeavesOwnPages } from "@/lib/pagePathPieces";
import { usePagePathsAbove } from "@/lib/usePagePathsAbove";
import { useProductPages } from "@/components/product/productPagesContext";
import { type HTMLAttributes, type ReactNode, type RefObject, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { activeDateLocale } from "@/lib/i18n";
import type { Page } from "../../types";
import type { SessionUser } from "@/authWire.generated";
import type { WorkspaceSearchActor } from "@/workspaceSearchWire.generated";
import type { SearchHit, SearchSection } from "./searchModel";
import { searchMarkRuns, searchTitleTypedStart, type SearchMarkStarts } from "./searchMarks";
import { searchFormRanges, type SearchForms } from "./searchForms";
import { searchEditedTime, searchEditorName, searchLineInFile, searchLineQuery, searchPreviewLine } from "./searchResultDetails";
import { NativePickerOption } from "@/lib/nativeAutocomplete";
import { SearchSkeletonRows } from "./SearchSkeleton";
import { SearchArchivedMark } from "./SearchArchivedMark";
import { SearchRowEnter } from "./SearchRowEnter";
import { SearchWorkspacePlace } from "./SearchWorkspacePlace";
import { searchRowTitled } from "./searchRowTitle";
import type { ListState } from "react-stately";
import controls from "./SearchControls.module.css";
import styles from "./SearchDialog.module.css";
import { ownWords } from "@/lib/textDirection";

// How near the list's end, in pixels, its scrolling reads the next results.
export const READ_ON_DISTANCE = 240;

export function searchHitKey(hit: SearchHit) {
  return `${hit.match}:${hit.page.id}${hit.source ? `:${hit.source.dataSourceId}` : ""}`;
}

/**
 * One of a database's several sources' rows: the database's name — its own, else its sources' listed
 * ("A 및 B") — a gray "/", the gray source icon and the source's name, all
 * in 14px of the title's full color, no word marked and no "데이터베이스" after.
 */
function SearchSourceTitle({ hit, source }: { hit: SearchHit; source: NonNullable<SearchHit["source"]> }) {
  const sources = hit.database?.sources ?? [];
  return (
    <span className={styles.resultSourceTitle} data-search-database-source={source.dataSourceId}>
      <span className={styles.resultTitleText} {...ownWords()}>
        {hit.database?.named ? <PageTitleText page={hit.page} />
          : untitledDatabaseSourcesName(sources.map(({ title, linked }) => linked ? { title, linked } : title))}
      </span>
      <span className={styles.resultSourceSlash} aria-hidden="true">/</span>
      <DataSourceMark source={source} />
      <span className={styles.resultTitleText} {...ownWords()}>{dataSourceDisplayTitle(source, sources.length)}</span>
    </span>
  );
}

/** Each word of the query found on its own ("paste line one
    paste line two" for "paste line two"), a quoted phrase's
    words too, each a whole word, and the
    whole query standing in its order as one (searchMarkRuns), and a word by its start where `starts` says. */
function keywordRanges(text: string, query: string, starts?: SearchMarkStarts, forms?: SearchForms) {
  const found = [...searchMarkRuns(text, query, starts), ...searchFormRanges(text, query, forms)]
    .sort((a, b) => a.start - b.start || b.end - a.end);
  const ranges: typeof found = [];
  for (const range of found) {
    const previous = ranges.at(-1);
    if (previous && range.start <= previous.end) previous.end = Math.max(previous.end, range.end);
    else ranges.push({ ...range });
  }
  return ranges;
}

/**
 * Text with the keywords marked: bold in a
 * title, blue elsewhere; a word of Korean by its morphemes too, where `forms`
 * says (searchForms.ts).
 */
export function HighlightedText({ text, query, strong = false, starts, forms }: {
  text: string; query: string; strong?: boolean; starts?: SearchMarkStarts; forms?: SearchForms;
}) {
  const ranges = keywordRanges(text, query, starts, forms);
  if (!ranges.length) return <>{text}</>;
  const parts: Array<{ text: string; match: boolean }> = [];
  let cursor = 0;
  for (const range of ranges) {
    if (range.start > cursor) parts.push({ text: text.slice(cursor, range.start), match: false });
    parts.push({ text: text.slice(range.start, range.end), match: true });
    cursor = range.end;
  }
  if (cursor < text.length) parts.push({ text: text.slice(cursor), match: false });
  return (
    <>
      {parts.map((part, index) => part.match ? (
        <mark key={`${part.text}-${index}`} className={strong ? styles.matchTitle : styles.match}>{part.text}</mark>
      ) : part.text)}
    </>
  );
}

/** A row of the results: a found page. */
export type SearchChoice = { key: string; label: string; hit?: SearchHit };

type Props = {
  actors: ReadonlyMap<string, WorkspaceSearchActor>;
  currentPageId?: string;
  reader: SessionUser;
  state: ListState<SearchChoice>;
  listBoxProps: HTMLAttributes<HTMLElement>;
  query: string;
  /** The words its rows mark: the query's, none for a link to a page (searchPageLink.ts). */
  words: string;
  /** The workspace's pages by id, read through as they are (withHitPages). */
  pagesById: Record<string, Page>;
  /** Titles holding custom emoji, by the text a path shows (useCustomEmojiTitles). */
  emojiTitles: ReturnType<typeof useCustomEmojiTitles>;
  /** The rows come the frame after the window (SearchDialog): nothing stands in for them meanwhile. */
  rowsComing?: boolean;
  sections: SearchSection[];
  hits: SearchHit[];
  /** Teamspace names by id, the place of a page directly in a teamspace. */
  teamspaceNames?: Record<string, string>;
  /** Archived teamspaces whose pages the reader still opens, each such page's title marked. */
  archivedTeamspaceIds?: ReadonlySet<string>;
  /** The names of the workspaces other than the one open, which lead their rows' places (searchScope.ts). */
  workspaceNames?: ReadonlyMap<string, string>;
  /** Results of words or filters, not the recent pages, whose databases say nothing after their name. */
  resultsShown?: boolean;
  searching: boolean;
  /** Results past those read, and whether they are being read. */
  continuation: { loading: boolean } | null;
  resultsRef: RefObject<HTMLDivElement | null>;
  /** Beside the first group's name, as the results' sort. */
  sectionAction?: ReactNode;
  /** Reads the next results, as the list nears its end. */
  onLoadMore: () => void;
  /** Searches the trash for what found nothing. */
  onSearchTrash?: (query: string) => void;
  /** A phone draws each row as a card (SearchDialog.module.css). */
  phone?: boolean;
  /** A wider touch screen's rows are cards too, keeping the window's lines under their names (searchWideSheet.ts). */
  cards?: boolean;
};

export function SearchResults({
  actors,
  currentPageId,
  reader,
  state,
  listBoxProps,
  query,
  words,
  pagesById: workspacePagesById,
  emojiTitles,
  rowsComing = false,
  sections,
  hits,
  teamspaceNames = {},
  archivedTeamspaceIds,
  workspaceNames,
  resultsShown = true,
  searching,
  continuation,
  resultsRef,
  sectionAction,
  onLoadMore,
  onSearchTrash,
  phone = false,
  cards = false,
}: Props) {
  const { t } = useTranslation(["searchDialog", "common", "sidebar"]);
  const now = Date.now();
  const trimmedQuery = query.trim();
  const pagesById = useMemo(() => withHitPages(workspacePagesById, hits), [hits, workspacePagesById]);
  // A phone names the place of a page heading the sidebar's shared section by that section, as a teamspace's top page by its teamspace.
  const sharedPageIds = useProductPages()?.sharedPageIds;
  const shared = useMemo(() => new Set(phone ? sharedPageIds ?? [] : []), [phone, sharedPageIds]);
  const sharedHead = (page: Page) => shared.has(page.id) && (!page.parentId || !pagesById[page.parentId]);
  // A database opened alone is the page on screen, not the page holding it.
  const shownPageId = inlineDatabaseOpenedAlone() ?? currentPageId;
  // A database's page, and a page under one, is placed by the path the
  // server names.
  usePagePathsAbove(hits.flatMap((hit) => hit.row || pathLeavesOwnPages(hit.page, (id) => pagesById[id]) ? [hit.page] : []));

  // A phone's row is a card inside the row, the chosen row's ground around it;
  // a wider screen's row keeps the room of an Enter sign at its end (SearchRowEnter).
  const card = (content: ReactNode) => phone || cards ? <span className={styles.resultCard} data-search-card>{content}</span> : <>{content}<SearchRowEnter /></>;
  // A phone names a row's place in brackets under its name (SearchPhoneApp.tsx),
  // plain: the words searched for stand out in its name and passage only. A
  // wider screen marks them in the place too.
  const bracketed = (place: ReactNode) => phone ? <span data-search-phone-place>({place})</span> : place;
  const drawPlace = phone ? undefined : (text: string) => <HighlightedText text={text} query={words} />;

  // Rows past those read come as it nears its end.
  const readOnNearEnd = (list: HTMLElement) => {
    if (continuation && !continuation.loading && list.scrollHeight - list.scrollTop - list.clientHeight < READ_ON_DISTANCE) onLoadMore();
  };

  return (
    <div className={styles.listbox}>
      <div {...listBoxProps} className={styles.results} ref={resultsRef}
        onScroll={(event) => { listBoxProps.onScroll?.(event); readOnNearEnd(event.currentTarget); }}>
        {rowsComing ? null : <>
        {/* The section holding the sort stays as its head counts the results again: its open menu stays with it. */}
        {sections.map((section, sectionIndex) => (
          <section key={sectionIndex === 0 && sectionAction ? "sorted" : section.label} className={styles.section}>
            <div className={styles.groupLabel} data-search-group={section.compact ? "visits" : "results"}>
              {section.label}
              {section.detail && <span>{section.detail}</span>}
              {sectionIndex === 0 ? sectionAction : null}
            </div>
            {section.hits.map((hit) => {
              const found: Place = hit.row ? databasePagePlace(hit.row.containerPageId, pagesById, hit.row, hit.page.id) : pagePlace(hit.page, pagesById);
              const teamspace = hit.page.teamspaceId ? teamspaceNames[hit.page.teamspaceId] : undefined;
              const place: Place = found.length ? found : teamspace ? [teamspace] : !hit.row && sharedHead(hit.page) ? [t("sidebar:shared")] : [];
              const archived = !!archivedTeamspaceIds?.size && archivedTeamspaceIds.has(teamspaceIdAt(hit.page, (id) => pagesById[id]));
              const elsewhere = workspaceNames?.get(hit.page.workspaceId);
              if (section.compact) {
                // One line: the icon, the title, the box of a page archived or of an archived teamspace's, a
                // verified page's seal and "— its place"; the "—" stands between the two on
                // its own, so they give way by their own widths alone (SearchDialog.module.css).
                return (
                  <NativePickerOption state={state} itemKey={searchHitKey(hit)} key={searchHitKey(hit)}
                    className={`${styles.result} ${styles.resultCompact}`} data-kind="visit">
                    {({ labelProps }) => card(<>
                      <span className={styles.pageIcon}><SearchHitIcon page={hit.page} row={hit.row} /></span>
                      <span className={styles.compactLine} data-search-compact-line>
                        <span {...labelProps} className={styles.compactTitle} data-search-compact-title {...ownWords()}><PageTitleText page={hit.page} /></span>
                        {archived || hit.page.archivedAt ? <SearchArchivedMark /> : null}
                        <PageNameVerifiedMark page={hit.page} />
                        {place.length || elsewhere ? <>
                          <span className={styles.compactDash} aria-hidden="true" data-search-compact-dash>—</span>
                          {bracketed(<SearchWorkspacePlace workspace={elsewhere} className={styles.compactPlace}>{place.length
                            ? <PlaceWithCustomEmoji place={place} titles={emojiTitles} className={styles.compactPlace} /> : null}</SearchWorkspacePlace>)}
                        </> : null}
                      </span>
                    </>)}
                  </NativePickerOption>
                );
              }
              // The place, who last edited the page and
              // when, then the line of its body holding the keywords.
              const editor = searchEditorName(hit.page, actors, reader);
              const edited = searchEditedTime(hit.page.updatedAt, now, (key, options) => String(t(key, options)), activeDateLocale());
              // A page leading the results shows no line, its title marking the words it answered by (searchLead.ts);
              // another's marks the letters the last of several words typed starts a word with, beside another held whole (searchTitleTypedStart).
              const titleMarks = (text: string): SearchMarkStarts => hit.lead ? { lead: true } : { typedStart: searchTitleTypedStart(words, text) };
              // A phone's name is drawn whole in its full color, the words it was found by no different from the rest
              // (SearchPhoneApp.module.css); a wider screen's sets them in that color, the rest a step back.
              const drawTitle = phone ? undefined
                : (text: string) => <HighlightedText text={text} query={words} strong starts={titleMarks(text)} forms={hit.forms} />;
              const line = hit.lead ? "" : searchPreviewLine(hit.preview, words);
              const lineMarks = line ? searchLineQuery(words, line, hit.page.title, placeText(place)) : null;
              // A page found by a file block's name shows the name as its line; the file is named apart only
              // for words found inside it.
              const inFile = searchLineInFile(hit, line);
              return (
                <NativePickerOption state={state} itemKey={searchHitKey(hit)} key={searchHitKey(hit)}
                  className={styles.result} data-kind={hit.match}>
                  {({ labelProps, descriptionProps }) => card(<>
                  <span className={styles.pageIcon}><SearchHitIcon page={hit.page} row={hit.row} /></span>
                  <span className={styles.resultText}>
                    <span {...labelProps} className={styles.resultTitle} data-search-title>
                      {hit.source ? <SearchSourceTitle hit={hit} source={hit.source} /> : <span className={styles.resultTitleText} {...ownWords()}>
                        <PageTitleText page={searchRowTitled(hit.page)} drawText={drawTitle} /></span>}
                      {archived ? <SearchArchivedMark /> : null}
                      {/* A favorite has no mark of its own here;
                          a verified page has the blue seal, 16px. */}
                      <PageNameVerifiedMark page={hit.page} />
                      {/* A database, full-page or in a page's body — a wiki among them — and a database
                          template say so after their name. */}
                      {resultsShown && (hit.page.kind === "database" || (hit.page.isWiki && hit.page.wikiDataSourceId)) && !hit.row && !hit.source && (
                        <span className={styles.resultBadge} data-search-database>{t("searchDialog:databaseBadge")}</span>
                      )}
                      {hit.row?.template && (
                        <span className={styles.resultBadge} data-search-template>{t("searchDialog:templateBadge")}</span>
                      )}
                      {/* A source's row has no mark after it, the current page's either; a phone marks no current page. */}
                      {hit.page.id === shownPageId && !hit.source && !phone && (
                        <span className={styles.resultBadge} data-search-current-page>{t("searchDialog:currentPage")}</span>
                      )}
                    </span>
                    <span {...descriptionProps} className={styles.resultMeta} data-search-meta>
                      {place.length || elsewhere ? bracketed(<SearchWorkspacePlace workspace={elsewhere} className={styles.resultPath}>{place.length ? (
                        <PlaceWithCustomEmoji place={place} titles={emojiTitles} className={styles.resultPath} drawText={drawPlace} />
                      ) : null}</SearchWorkspacePlace>) : null}
                      {editor && !phone ? <span className={styles.resultEditor} data-search-editor>{editor}</span> : null}
                      {edited && !phone ? <span className={styles.resultTime}>{edited}</span> : null}
                    </span>
                    {/* A line found in a document's words names its file, and how many more of the
                        page's files hold the words, whose lines the preview shows under their own names. */}
                    {inFile && hit.file ? (
                      <span className={styles.resultFile} data-search-file>
                        <FileText size="small" aria-hidden="true" /><span {...ownWords()}>{shownFileName(hit.file.name)}</span>
                        {hit.file.others ? <span className={styles.resultFileMore} data-search-file-more>
                          {t("searchDialog:moreFiles", { count: hit.file.others })}</span> : null}
                      </span>
                    ) : null}
                    {line && lineMarks ? (
                      <span className={styles.resultPreview} data-search-line>
                        <HighlightedText text={line} query={lineMarks.query} starts={{ typedStart: lineMarks.typedStart, typedAfter: lineMarks.typedAfter }}
                          forms={hit.forms} />
                      </span>
                    ) : null}
                    {/* A page whose documents search reads only in part says so. */}
                    {hit.partial ? <span className={styles.resultPartial} data-search-partial>{t("searchDialog:partial")}</span> : null}
                  </span>
                  </>)}
                </NativePickerOption>
              );
            })}
          </section>
        ))}

        {/* No earlier searches stand under the visited pages: the last words are kept in
            the field instead. */}
        {hits.length === 0 && !continuation && (
          // While a search reads with nothing to hold, its gray rows.
          searching ? <SearchSkeletonRows label={t("searchDialog:searchingPageContent")} /> : !trimmedQuery ? (
            <div className={styles.empty} role="status">{t("searchDialog:noPagesFound")}</div>
          ) : (
            // Nothing found, and the deleted pages to look in.
            <div className={controls.noResults} role="status" data-search-no-results>
              <strong>{t("searchDialog:noResults.title")}</strong>
              <span>{t("searchDialog:noResults.inTrash")}</span>
              {onSearchTrash ? (
                <button type="button" className={controls.trashLink} data-search-trash onClick={() => onSearchTrash(trimmedQuery)}>
                  {t("searchDialog:noResults.searchTrash")}
                </button>
              ) : null}
            </div>
          )
        )}
        </>}
      </div>
    </div>
  );
}

/**
 * The pages by id, the results' own over the workspace's (a server's answer
 * brings its own copies): the workspace's are read through, not copied —
 * copying 44,000 of them took 70 ms of the press that opened search on a
 * device half as fast. Read by id only.
 */
function withHitPages(pagesById: Record<string, Page>, hits: readonly SearchHit[]): Record<string, Page> {
  if (hits.every((hit) => pagesById[hit.page.id] === hit.page)) return pagesById;
  const own = Object.create(pagesById) as Record<string, Page>;
  for (const hit of hits) own[hit.page.id] = hit.page;
  return own;
}
