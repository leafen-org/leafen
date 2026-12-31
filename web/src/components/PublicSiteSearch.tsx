import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { HighlightPaneIcon, Search } from "@/icons/leafen";
import { Backdrop, useOverlayLayer } from "@/lib/overlayLayer";
import { NativePickerOption, useNativeAutocomplete } from "@/lib/nativeAutocomplete";
import { offeredFor } from "../../../shared-web/src/foundFor";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { activeDateLocale } from "@/lib/i18n";
import { detectKeyboardShortcutPlatform } from "@/lib/keyboardShortcuts";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { pagePlace, placeText } from "@/lib/pagePath";
import { usePageNames } from "@/lib/pageNames";
import { publicSummariesWithEmoji, type PublicContentPageDocument } from "@/lib/publicContentDocument";
import {
  publicContentFailure, publicContentFailurePresentation, type PublicContentFailure,
} from "@/lib/usePublicContentDocument";
import { PageNameVerifiedMark } from "@/components/page/PageNameVerifiedMark";
import { PageTitleText, PlaceWithCustomEmoji, useCustomEmojiTitles } from "@/components/page/TitleWithCustomEmoji";
import { publicPagesById } from "@/components/editor/publicMentionCards";
import { HighlightedText, READ_ON_DISTANCE } from "@/components/search/SearchResults";
import { SearchHitIcon } from "@/components/search/SearchHitIcon";
import { SearchRowEnter } from "@/components/search/SearchRowEnter";
import { SearchSkeletonRows } from "@/components/search/SearchSkeleton";
import { SearchSortMenu } from "@/components/search/SearchSortMenu";
import { useSearchHighlightsShown } from "@/components/search/SearchHighlightPanel";
import { searchEditedTime, searchLineQuery, searchPreviewLine } from "@/components/search/searchResultDetails";
import { searchTitleTypedStart } from "@/components/search/searchMarks";
import { REMOTE_SEARCH_DEBOUNCE_MS, SEARCH_COUNT_LIMIT } from "@/components/search/searchModel";
import type { SearchFilters } from "@/components/search/searchFilterModel";
import type { PublicContentPageSummary, PublicContentSearchHit, PublicContentSearchResult } from "@/publicContentWire.generated";
import styles from "@/components/search/SearchDialog.module.css";
import phoneStyles from "@/components/search/SearchDialogPhone.module.css";
import controls from "@/components/search/SearchControls.module.css";
import { PublicSiteSearchPreview } from "./PublicSiteSearchPreview";

// "⌘↵" on a Mac; elsewhere the keys as words, as the app's search foot (SearchFooter).
const newTabKeys = detectKeyboardShortcutPlatform() === "mac" ? ["⌘", "↵"] : menuKeyHint("⌘↵").split("+");
// The site's pages listed before anything is typed.
const LISTED_PAGES = 12;
// A site's phone bar is its narrow window's (PublicSiteView.module.css).
const PHONE_WIDTH = "(max-width: 760px)";

type Sort = SearchFilters["sort"];
type Found = { query: string; sort: Sort; results: PublicContentPageSummary[]; hits: ReadonlyMap<string, PublicContentSearchHit>; nextCursor: string | null };

/** A window of the results as the search lists them in its sort, its next one's cursor while more are left. */
function foundWindow(query: string, sort: Sort, result: PublicContentSearchResult): Found {
  return {
    query, sort, results: publicSummariesWithEmoji(result.searchResults, result.customEmoji),
    hits: new Map((result.hits ?? []).map((hit) => [hit.pageId, hit])), nextCursor: result.hasMore ? result.nextCursor ?? null : null,
  };
}

/**
 * A published site's search: the app's search window over the
 * site (SearchDialog) — "〈site〉에서 검색", the site's pages under "페이지"
 * before anything is typed, the page open marked "현재 페이지" and each
 * other "— its place"; then "검색 결과(N개)" with its sort, each result its
 * title with the words marked, its place, who last edited it and when, and
 * its line holding the words; the preview of the chosen one beside them;
 * "⌘↵ 새 탭에서 열기" at its foot. Enter or a press opens the chosen page,
 * ⌘↵ in a new tab; Escape or a press beside it closes it. On a phone it is
 * the app's search sheet (SearchDialogPhone.module.css).
 */
export function PublicSiteSearch({ siteTitle, pages, currentPageId, workspaceId, search, read, href, onOpen, onStale, onClose }: {
  siteTitle: string;
  /** The site's pages the visitor has read, the root first. */
  pages: readonly PublicContentPageSummary[];
  currentPageId: string;
  workspaceId: string;
  /** A window of the results in the sort, from the cursor the one before gave. */
  search: (query: string, signal: AbortSignal, cursor?: string, sort?: Sort) => Promise<PublicContentSearchResult>;
  read: (pageId: string, signal: AbortSignal) => Promise<PublicContentPageDocument>;
  href: (pageId: string) => string;
  onOpen: (pageId: string) => void;
  /** The site changed under the search: it is read again. */
  onStale: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation(["searchDialog", "common"]);
  const pageNames = usePageNames();
  const dialogRef = useRef<HTMLDivElement>(null), inputRef = useRef<HTMLInputElement>(null), resultsRef = useRef<HTMLDivElement>(null);
  const newTab = useRef(false);
  // A window read on past the first, while it is out (readOn).
  const more = useRef<AbortController | null>(null);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Found | null>(null);
  const [failure, setFailure] = useState<PublicContentFailure>();
  const [sort, setSort] = useState<Sort>("best");
  // The words last asked: a new sort of them is asked at once, new words once typing pauses.
  const asked = useRef("");
  const [previewShown, setPreviewShown] = useSearchHighlightsShown();
  const [phone, setPhone] = useState(() => typeof window !== "undefined" && window.matchMedia(PHONE_WIDTH).matches);
  useEffect(() => {
    const media = window.matchMedia(PHONE_WIDTH);
    const change = () => setPhone(media.matches);
    media.addEventListener("change", change);
    return () => media.removeEventListener("change", change);
  }, []);
  const { zIndex } = useOverlayLayer(true, {
    kind: "dialog", ref: dialogRef, modalOwned: () => [dialogRef.current?.parentElement], restoreFocus: true, onEscape: onClose,
    initialFocus: inputRef, typesOnPhone: true,
  });

  const trimmed = query.trim();
  useEffect(() => {
    if (!trimmed) { setFailure(undefined); return; }
    const controller = new AbortController();
    const timer = window.setTimeout(() => {
      asked.current = trimmed;
      search(trimmed, controller.signal, undefined, sort).then((result) => {
        setFound(foundWindow(trimmed, sort, result));
        setFailure(undefined);
      }).catch((error) => {
        if (controller.signal.aborted) return;
        const failed = publicContentFailure(error, "search");
        if (failed.status === 409) onStale();
        else setFailure(failed);
      });
    }, asked.current === trimmed ? 0 : REMOTE_SEARCH_DEBOUNCE_MS);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
      more.current?.abort();
    };
  }, [onStale, search, sort, trimmed]);

  // The answer for the words typed, or the one before while it is read.
  const answer = trimmed && found ? found : null;
  const searching = Boolean(trimmed) && found?.query !== trimmed && !failure;

  // Past its first window the search reads on until its head can count it,
  // then as the list nears its end, as the app's search window does, in
  // whichever sort: the server sorts, each window going on where the one
  // before ended. One read that fails leaves those read, and the list's end
  // tries it again.
  const [readingOn, setReadingOn] = useState(false);
  const readOn = useCallback(() => {
    const shown = found;
    if (!shown?.nextCursor || shown.query !== trimmed || shown.sort !== sort || more.current) return;
    const controller = new AbortController();
    more.current = controller;
    setReadingOn(true);
    search(shown.query, controller.signal, shown.nextCursor, shown.sort).then((result) => {
      const next = foundWindow(shown.query, shown.sort, result);
      setFound((current) => current?.query !== shown.query || current.sort !== shown.sort || current.nextCursor !== shown.nextCursor ? current : {
        ...next, results: [...new Map([...current.results, ...next.results].map((page) => [page.id, page])).values()],
        hits: new Map([...current.hits, ...next.hits]),
      });
    }).catch((error) => {
      if (!controller.signal.aborted && publicContentFailure(error, "search").status === 409) onStale();
    }).finally(() => {
      if (more.current !== controller) return;
      more.current = null;
      setReadingOn(false);
    });
  }, [found, onStale, search, sort, trimmed]);
  const count = answer?.results.length ?? 0, nextCursor = answer?.query === trimmed && answer.sort === sort ? answer.nextCursor : null;
  const readOnFrom = useRef<string | null>(null);
  useEffect(() => {
    if (!nextCursor || readingOn || count > SEARCH_COUNT_LIMIT || readOnFrom.current === nextCursor) return;
    readOnFrom.current = nextCursor;
    readOn();
  }, [count, nextCursor, readOn, readingOn]);
  const countedPast = count > SEARCH_COUNT_LIMIT || (count === SEARCH_COUNT_LIMIT && Boolean(nextCursor));
  const counted = !searching && (!nextCursor || countedPast);
  // Of the answer to the words before, only what says the words typed now: Enter opens the first.
  const held = useMemo(() => offeredFor(answer && { words: answer.query, all: answer.results }, trimmed,
    (page) => [pageNames.title(page), answer?.hits.get(page.id)?.preview]), [answer, pageNames, trimmed]);
  const listed = useMemo(() => trimmed
    ? sortedResults(held ?? [], answer?.hits ?? new Map(), answer?.sort === sort ? "best" : sort)
    : treeOrder(pages).slice(0, LISTED_PAGES), [answer, held, pages, sort, trimmed]);
  const pagesById = useMemo(() => publicPagesById([...pages, ...(answer?.results ?? [])], workspaceId), [answer, pages, workspaceId]);
  const emojiTitles = useCustomEmojiTitles(useMemo(() => [...pages, ...(answer?.results ?? [])], [answer, pages]));

  function choose(page: PublicContentPageSummary) {
    if (newTab.current) {
      newTab.current = false;
      window.open(href(page.id), "_blank", "noopener");
      return;
    }
    onClose();
    onOpen(page.id);
  }
  const placeholder = t("searchDialog:searchPlaceholder", { workspace: siteTitle });
  const picker = useNativeAutocomplete({ items: listed, query, onQuery: setQuery, inputRef, listRef: resultsRef, popoverRef: dialogRef,
    label: placeholder, commitTab: false, keyOf: (page) => page.id, textOf: (page) => pageNames.title(page), onPick: choose, wrap: "stop" });
  const focused = listed.find((page) => page.id === picker.activeKey) ?? null;
  const now = Date.now();

  const heading = !trimmed ? t("searchDialog:sections.pages") : !counted ? t("searchDialog:resultsHead")
    : countedPast ? t("searchDialog:resultsCountMore", { count: SEARCH_COUNT_LIMIT }) : t("searchDialog:resultsCount", { count });
  return (
    <div className={styles.overlay} style={{ zIndex }} data-site-search data-phone={phone ? "true" : undefined}>
      <Backdrop className={`${styles.backdrop} ${phoneStyles.shade}`} onClick={onClose} />
      <div ref={dialogRef} className={`${styles.dialog} ${phoneStyles.dialog}`} role="dialog" aria-modal="true" aria-label={placeholder}
        data-highlights={previewShown && !phone ? "shown" : undefined}
        onPointerDownCapture={(event) => { newTab.current = event.metaKey || event.ctrlKey; }}
        onKeyDownCapture={(event) => {
          newTab.current = event.metaKey || event.ctrlKey;
          // ⌘↵ opens the chosen page in a new tab, the window staying.
          if (fieldEnter(event) && newTab.current && focused) {
            event.preventDefault();
            event.stopPropagation();
            choose(focused);
          }
        }}>
        <div className={`${styles.searchRow} ${phoneStyles.row}`}>
          <div className={phoneStyles.field}>
            <Search size="wide" aria-hidden="true" />
            <input {...picker.inputProps} ref={inputRef} placeholder={placeholder} />
            {phone ? null : (
              <button type="button" className={styles.highlightToggle} aria-pressed={previewShown} data-search-highlights-toggle
                aria-label={t(previewShown ? "searchDialog:highlights.hide" : "searchDialog:highlights.show")}
                onClick={() => setPreviewShown(!previewShown)}>
                <HighlightPaneIcon size="regular" aria-hidden="true" />
              </button>
            )}
          </div>
          <button type="button" className={phoneStyles.close} onClick={onClose}>{t("searchDialog:phoneCancel")}</button>
        </div>
        <div className={styles.resultsArea}>
          <div className={styles.listbox}>
            <div {...picker.listBoxProps} className={styles.results} ref={resultsRef} onScroll={(event) => {
              picker.listBoxProps.onScroll?.(event);
              const list = event.currentTarget;
              if (trimmed && list.scrollHeight - list.scrollTop - list.clientHeight < READ_ON_DISTANCE) readOn();
            }}>
              {listed.length ? (
                <section className={styles.section}>
                  <div className={styles.groupLabel} data-search-group={trimmed ? "results" : "visits"}>
                    {heading}
                    {trimmed && !phone ? <SearchSortMenu sort={sort} onChange={setSort} /> : null}
                  </div>
                  {listed.map((page) => {
                    const named = pagesById[page.id];
                    const place = named ? pagePlace(named, pagesById) : [];
                    const current = page.id === currentPageId
                      ? <span className={styles.resultBadge} data-search-current-page>{t("searchDialog:currentPage")}</span> : null;
                    const icon = <span className={styles.pageIcon}>{named ? <SearchHitIcon page={named} /> : null}</span>;
                    if (!trimmed) {
                      return (
                        <NativePickerOption state={picker.state} itemKey={page.id} key={page.id}
                          className={`${styles.result} ${styles.resultCompact}`} data-kind="visit">
                          {({ labelProps }) => <>
                            {icon}
                            <span className={styles.compactLine}>
                              <span {...labelProps} className={styles.compactTitle}><PageTitleText page={page} /></span>
                              <PageNameVerifiedMark page={page} />
                              {current}
                              {place.length ? <>
                                <span className={styles.compactDash} aria-hidden="true">—</span>
                                <PlaceWithCustomEmoji place={place} titles={emojiTitles} className={styles.compactPlace} />
                              </> : null}
                            </span>
                            {phone ? null : <SearchRowEnter />}
                          </>}
                        </NativePickerOption>
                      );
                    }
                    const hit = answer?.hits.get(page.id);
                    const edited = hit?.editedAt ? searchEditedTime(hit.editedAt, now, (key, options) => String(t(key, options)), activeDateLocale()) : "";
                    const line = searchPreviewLine(hit?.preview ?? "", trimmed);
                    const lineMarks = line ? searchLineQuery(trimmed, line, page.title, placeText(place)) : null;
                    return (
                      <NativePickerOption state={picker.state} itemKey={page.id} key={page.id} className={styles.result} data-kind="title">
                        {({ labelProps, descriptionProps }) => <>
                          {icon}
                          <span className={styles.resultText}>
                            <span {...labelProps} className={styles.resultTitle}>
                              <span className={styles.resultTitleText}><PageTitleText page={page} drawText={(text) =>
                                <HighlightedText text={text} query={trimmed} strong starts={{ typedStart: searchTitleTypedStart(trimmed, text) }} />} /></span>
                              <PageNameVerifiedMark page={page} />
                              {current}
                            </span>
                            <span {...descriptionProps} className={styles.resultMeta}>
                              {place.length ? <PlaceWithCustomEmoji place={place} titles={emojiTitles} className={styles.resultPath}
                                drawText={(text) => <HighlightedText text={text} query={trimmed} />} /> : null}
                              {hit?.editor ? <span className={styles.resultEditor} data-search-editor>{hit.editor}</span> : null}
                              {edited ? <span className={styles.resultTime}>{edited}</span> : null}
                            </span>
                            {line && lineMarks ? (
                              <span className={styles.resultPreview}>
                                <HighlightedText text={line} query={lineMarks.query} starts={{ typedStart: lineMarks.typedStart, typedAfter: lineMarks.typedAfter }} />
                              </span>
                            ) : null}
                          </span>
                          {phone ? null : <SearchRowEnter />}
                        </>}
                      </NativePickerOption>
                    );
                  })}
                </section>
              ) : failure ? (
                <div className={styles.empty} role="alert">{publicContentFailurePresentation(failure, "publicContent.search").message}</div>
              ) : searching ? (
                <SearchSkeletonRows label={t("searchDialog:searchingPageContent")} />
              ) : trimmed ? (
                <div className={controls.noResults} role="status" data-search-no-results>
                  <strong>{t("searchDialog:noResults.title")}</strong>
                </div>
              ) : null}
            </div>
          </div>
          {previewShown && !phone && (listed.length || searching) ? (
            <PublicSiteSearchPreview page={focused ? pagesById[focused.id] ?? null : null}
              place={focused && pagesById[focused.id] ? pagePlace(pagesById[focused.id]!, pagesById) : []}
              query={trimmed} emojiTitles={emojiTitles} workspaceId={workspaceId} read={read} href={href}
              onOpen={(pageId) => { onClose(); onOpen(pageId); }} />
          ) : null}
        </div>
        <div className={controls.footer} data-search-footer>
          <span className={controls.footerHints}>
            <span className={controls.footerHint} aria-hidden="true">{newTabKeys.map((key) => <kbd key={key}
              data-reading-turn={key === "↵" || undefined}>{key}</kbd>)} {t("searchDialog:footer.openInNewTab")}</span>
          </span>
        </div>
      </div>
    </div>
  );
}

/** The site's pages in its tree's order, each page's own under it in the order the site lists them. */
function treeOrder(pages: readonly PublicContentPageSummary[]) {
  const listed = new Set(pages.map((page) => page.id));
  const under = new Map<string, PublicContentPageSummary[]>();
  const tops: PublicContentPageSummary[] = [];
  for (const page of pages) {
    if (page.parentId && page.parentId !== page.id && listed.has(page.parentId)) under.set(page.parentId, [...(under.get(page.parentId) ?? []), page]);
    else tops.push(page);
  }
  const ordered: PublicContentPageSummary[] = [], seen = new Set<string>();
  const visit = (page: PublicContentPageSummary) => {
    if (seen.has(page.id)) return;
    seen.add(page.id);
    ordered.push(page);
    for (const child of under.get(page.id) ?? []) visit(child);
  };
  for (const page of tops) visit(page);
  return ordered;
}

/**
 * The results in the server's order, or, as another sort by time is chosen,
 * those read sorted so at the press — by when they were edited or made, then
 * by page as the server sorts them — till the server answers in that sort.
 */
function sortedResults(results: readonly PublicContentPageSummary[], hits: ReadonlyMap<string, PublicContentSearchHit>, sort: Sort) {
  if (sort === "best") return [...results];
  const field = sort.startsWith("edited") ? "editedAt" : "createdAt";
  const direction = sort.endsWith("desc") ? -1 : 1;
  const time = (page: PublicContentPageSummary) => Date.parse(hits.get(page.id)?.[field] ?? "") || 0;
  return [...results].sort((left, right) => direction * (time(left) - time(right)) || (left.id < right.id ? -1 : left.id > right.id ? 1 : 0));
}
