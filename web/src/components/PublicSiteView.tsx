"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { errorReportUrl, type ErrorReportClass } from "@/lib/errorReport";
import { sharedPageHref, siteNavigationToken } from "@/lib/navigation";
import { titleWithClosedMentions } from "@/lib/closedMentions";
import { usePageNames } from "@/lib/pageNames";
import { readPageBodyLead } from "@/components/page/pageBodyLead";
import { PageTitleText } from "@/components/page/TitleWithCustomEmoji";
import { publicContentPageWindow } from "@/lib/publicContentDocument";
import { createPublicSiteContentService } from "@/lib/publicContentService";
import { PublicFileUrlContext, publicFileUrlsFor } from "@/lib/publicFileUrls";
import { PublicPageHrefContext } from "@/lib/publicPageLinks";
import { PublicPageSourceContext, type PublicPageSource } from "@/lib/publicPageSource";
import { useSitePreviewDraft } from "@/lib/sitePreviewFrame";
import { useRouter, useSearchParams } from "@/lib/router";
import {
  publicContentFailurePresentation,
  usePublicContentDocument,
  type PublicContentFailure,
} from "@/lib/usePublicContentDocument";
import type { PublicContentPageSummary, PublicSiteSearchSort } from "@/publicContentWire.generated";
import { contentLanguageOf, contentWordsOf } from "@/lib/contentLanguage";
import { Search } from "./icons";
import { PublicContentPage } from "./page/PublicContentPage";
import { PublicNotFound } from "./PublicNotFound";
import { PublicSiteActions } from "./PublicSiteActions";
import { useTakeAt } from "./take/takeRead";
import { PublicSitePath } from "./PublicSitePath";
import { PublicSiteSearch } from "./PublicSiteSearch";
import { SharedPageLoading } from "./SharedPageLoading";
import styles from "./PublicSiteView.module.css";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";

function reportLink(errorClass: ErrorReportClass, failure: Pick<PublicContentFailure, "reference" | "status">) {
  return errorReportUrl({
    errorClass,
    pathname: typeof window === "undefined" ? "" : window.location.pathname,
    reference: failure.reference,
    status: failure.status,
    userAgent: typeof navigator === "undefined" ? "" : navigator.userAgent,
  });
}

export function PublicSiteView({
  slug,
  onRootSiteNotFound,
}: {
  slug?: string;
  onRootSiteNotFound?: () => void;
}) {
  const pageNames = usePageNames();
  const { t, i18n } = useTranslation(["publicSiteView", "common"]);
  const router = useRouter();
  const searchParams = useSearchParams();
  const requestedPageId = searchParams.get("page") || undefined;
  // In another site's frame (the publish tab's "이 페이지 임베드"), the page
  // alone: no site bar, path or mark, its title only when asked.
  const embedded = searchParams.get("embed") === "1";
  const embeddedTitle = !embedded || searchParams.get("title") !== "0";
  // In the site editor's frame, the site drawn with the settings being edited.
  const previewing = !embedded && searchParams.get("preview") === "1";
  const { draft, pick } = useSitePreviewDraft(previewing);
  const service = useMemo(() => createPublicSiteContentService(slug), [slug]);
  const { state, page, reload } = usePublicContentDocument(service, requestedPageId);
  // "가져오기" where the page shown may be taken to another Leafen.
  const take = useTakeAt(embedded || previewing ? "" : page?.page.id ?? "");
  const [searchOpen, setSearchOpen] = useState(false);
  const menuToggleRef = useRef<HTMLButtonElement>(null);
  const siteRef = useRef<HTMLElement>(null);
  const rootSiteNotFound = !slug && state.status === "error"
    && state.failure.phase === "initial" && state.failure.kind === "not-found";

  useEffect(() => {
    if (rootSiteNotFound) onRootSiteNotFound?.();
  }, [onRootSiteNotFound, rootSiteNotFound]);

  const document = state.status === "ready" ? state.document : undefined;
  // The pages' titles in the bar are in the page's language, the bar's own words in the visitor's (contentLanguage.ts).
  const titlesLanguage = useMemo(() => page ? contentLanguageOf(contentWordsOf(page.page.title, page.graph), i18n.language ?? "") : "",
    [i18n.language, page]) || undefined;
  const sourceRevision = document?.sourceRevision;
  const basePath = slug ? pagesAddress(`/site/${encodeURIComponent(slug)}`) : "/";
  // A page link in an embedded page stays embedded.
  const embedSuffix = [embedded ? `embed=1${embeddedTitle ? "" : "&title=0"}` : "", previewing ? "preview=1" : ""]
    .filter(Boolean).join("&");
  const pageLinkHref = useMemo(() => {
    const navigationToken = siteNavigationToken(basePath);
    return (pageId: string) => {
      const href = sharedPageHref(navigationToken, pageId);
      return embedSuffix ? `${href}${href.includes("?") ? "&" : "?"}${embedSuffix}` : href;
    };
  }, [basePath, embedSuffix]);
  const firstPageId = document?.rootPageId;
  const pageSource = useMemo<PublicPageSource | null>(() => sourceRevision === undefined ? null : {
    site: true,
    firstPageId,
    cards: service.cards,
    follow: service.follow,
    read: (pageId, graphCursor, signal) => service.snapshot(
      { pageId, sourceRevision, ...(graphCursor ? { graphCursor } : {}) }, { signal },
    ).then(publicContentPageWindow),
  }, [firstPageId, service, sourceRevision]);
  // The site's search reads the site as the page shows it (PublicSiteSearch).
  const searchSite = useCallback((query: string, signal: AbortSignal, cursor?: string, sort?: PublicSiteSearchSort) => {
    if (sourceRevision === undefined) return Promise.reject(new Error("The site is not read yet."));
    return service.search({ query, sourceRevision, ...(cursor ? { cursor } : {}), ...(sort && sort !== "best" ? { sort } : {}) }, { signal });
  }, [service, sourceRevision]);
  const readPage = useCallback((pageId: string, signal: AbortSignal) => {
    if (!pageSource) return Promise.reject(new Error("The site is not read yet."));
    return pageSource.read(pageId, undefined, signal);
  }, [pageSource]);
  // The site's bar draws its titles' emoji through the site, as its page does (PublicContentPage).
  const siteSlug = document?.site?.slug;
  const siteFiles = useMemo(() => siteSlug ? publicFileUrlsFor({ kind: "site", key: siteSlug }) : null, [siteSlug]);

  // The page coming is drawn in its shape: the one the address names, or one opened from it.
  const loading = <SharedPageLoading pageId={requestedPageId} read={document} />;
  if (rootSiteNotFound || state.status === "loading" || (state.status === "ready" && !page)) return loading;

  // An address that leads nowhere reads.
  // A page missing from a site it does show keeps the site's branding.
  // The page holding a database published alone, named in the address, is not on the site: the database is, at its
  // first address.
  const heldAlone = state.status === "ready" && requestedPageId === state.document.rootPageId
    && Boolean(state.document.documents[state.document.rootPageId]?.page.databasesAlone?.length);
  if (state.status === "error" && state.failure.kind === "not-found" || heldAlone) {
    return <PublicNotFound branded={state.document?.site?.showBranding ?? true} />;
  }
  if (state.status === "error") {
    const errorClass: ErrorReportClass = `site-${state.failure.kind}`;
    const failure = publicContentFailurePresentation(
      state.failure,
      "publicContent.site",
    );
    return (
      // The server not answering is no fault of the site: the page opens once the connection is back.
      <div className={styles.error} role={state.failure.kind === "offline" ? "status" : "alert"}>
        {state.failure.kind === "offline" ? null : <strong>{t("publicSiteView:unavailable")}</strong>}
        <p>{failure.message}</p>
        <div className={styles.errorActions}>
          <button type="button" onClick={reload}>{t("publicSiteView:tryAgain")}</button>
          <a href={reportLink(errorClass, state.failure)} target="_blank" rel="noopener noreferrer">
            {t("common:actions.reportIssue")}
          </a>
        </div>
      </div>
    );
  }
  if (!page) return loading;

  const saved = state.document.site;
  if (!saved) return loading;
  const site = draft ? {
    ...saved, title: draft.title || saved.title, theme: draft.theme, showBreadcrumbs: draft.showBreadcrumbs,
    showSearch: draft.showSearch, showBranding: draft.showBranding, allowDuplicate: draft.allowDuplicate, showShare: draft.showShare,
    navigationPageIds: draft.navigationPageIds,
  } : saved;
  // Its root page's title, standing for a site's own, as the visitor reads
  // it: its mentions said by the root page's spans (closedMentions.ts).
  const rootPage = state.document.pages.find((candidate) => candidate.id === state.document.rootPageId);
  const siteTitle = titleWithClosedMentions(site.title, rootPage?.title === site.title ? rootPage.titleSpans : undefined);
  // The site's first page is its title, never a shortcut.
  const navigationPages = site.navigationPageIds
    .filter((pageId) => pageId !== state.document.rootPageId)
    .map((pageId) => state.document.pages.find((candidate) => candidate.id === pageId))
    .filter((candidate): candidate is PublicContentPageSummary => Boolean(candidate));
  const navigationToken = siteNavigationToken(basePath);
  const activePageSummary = state.document.pages.find((candidate) => candidate.id === page.page.id);
  // The page shown is named by its own title's spans, as its header draws them, its custom emoji drawn
  // (TitleWithCustomEmoji); the site's title is its root page's while it is that page's own words, and
  // every page the site lists is named so, as the app's lists name them.
  const shownTitle = <PageTitleText page={page.page} />;
  const rootSummary = state.document.pages.find((candidate) => candidate.id === state.document.rootPageId);
  const siteTitleShown = page.page.id === state.document.rootPageId && site.title.trim() === page.page.title.trim() ? shownTitle
    : rootSummary && site.title.trim() === rootSummary.title.trim() ? <PageTitleText page={rootSummary} /> : siteTitle;
  const firstPiece = { page: page.page.id === state.document.rootPageId ? page.page : rootSummary, name: siteTitleShown };
  const shownPiece = activePageSummary ? { page: page.page, name: shownTitle } : firstPiece;
  const pathShown = site.showBreadcrumbs && page.page.id !== state.document.rootPageId;

  const pageAddress = (pageId: string) => {
    const params = new URLSearchParams();
    if (pageId !== state.document.rootPageId) params.set("page", pageId);
    if (embedded) params.set("embed", "1");
    if (!embeddedTitle) params.set("title", "0");
    if (previewing) params.set("preview", "1");
    return params.size ? `${basePath}?${params}` : basePath;
  };
  const openPage = (pageId: string) => router.push(pageAddress(pageId));

  return (
    <PublicFileUrlContext.Provider value={siteFiles}>
    <section
      ref={siteRef}
      className={styles.site}
      data-site-theme={site.theme}
      data-theme={site.theme === "system" ? undefined : site.theme}
      data-site-slug={site.slug}
      data-site-embed={embedded ? (embeddedTitle ? "title" : "plain") : undefined}
    >
      {embedded ? null : <header className={styles.header} data-site-frame data-site-preview={previewing || undefined}
        data-picked={draft?.picked === "header" || undefined}
        onClickCapture={previewing ? (event) => { event.preventDefault(); event.stopPropagation(); pick(); } : undefined}>
        {/* One 44px row, the page's
            path (or its title) on the left, the page shortcuts as plain links
            before the icons on the right. */}
        <PublicSitePath label={t("publicSiteView:breadcrumbs")} language={titlesLanguage} onOpenFirst={() => openPage(state.document.rootPageId)}
          {...(pathShown ? { first: firstPiece, shown: shownPiece } : { first: page.page.id === state.document.rootPageId ? firstPiece : shownPiece })} />
        <nav className={styles.navigation} aria-label={t("publicSiteView:navigation")}>
          {navigationPages.map((candidate) => (
            <button
              key={candidate.id}
              type="button"
              data-active={candidate.id === page.page.id ? "true" : undefined}
              onClick={() => openPage(candidate.id)}
            >
              <span lang={titlesLanguage}><PageTitleText page={candidate} /></span>
            </button>
          ))}
        </nav>
        <div className={styles.tools}>
          {/* Search opens the site's search window (PublicSiteSearch), from the ☰ sheet on a phone. */}
          {site.showSearch && (
            <button type="button" className={styles.searchToggle} aria-label={t("publicSiteView:search")}
              aria-haspopup="dialog" aria-expanded={searchOpen} onClick={() => setSearchOpen(true)}>
              <Search size="regular" aria-hidden="true" />
            </button>
          )}
          <PublicSiteActions title={pageNames.title(activePageSummary) || siteTitle} titleNamed={activePageSummary}
            pictured={{ page: page.page, lead: () => readPageBodyLead(siteRef.current), pages: state.document.pages }}
            share={site.showShare}
            // A database published alone is copied alone, at the page holding it, as its rows are as any page under a site.
            duplicate={site.allowDuplicate && slug ? { slug, pageId: page.page.id } : undefined}
            take={take}
            navigation={navigationPages.map((candidate) => ({
              id: candidate.id, label: pageNames.title(candidate), named: candidate, active: candidate.id === page.page.id,
            }))}
            onOpenPage={openPage}
            onSearch={site.showSearch ? () => setSearchOpen(true) : undefined}
            menuToggleRef={menuToggleRef} />
        </div>
      </header>}
      {searchOpen && site.showSearch && !embedded ? (
        <PublicSiteSearch siteTitle={pageNames.title(rootSummary) || site.title} pages={state.document.pages}
          currentPageId={page.page.id} workspaceId={page.page.workspaceId} search={searchSite} read={readPage}
          href={pageAddress} onOpen={openPage} onStale={reload} onClose={() => setSearchOpen(false)} />
      ) : null}
      <PublicPageHrefContext.Provider value={pageLinkHref}>
        <PublicPageSourceContext.Provider value={pageSource}>
          <PublicContentPage
            document={page}
            sharedToken={navigationToken}
            publicSiteSlug={site.slug}
            faviconHref={site.faviconUrl}
            unbranded={!site.showBranding}
            hideTopBar
            pages={state.document.pages}
            areaClass={styles.content}
          />
        </PublicPageSourceContext.Provider>
      </PublicPageHrefContext.Provider>
      {site.showBranding && !embedded && <footer className={styles.branding} data-site-frame>{t("publicSiteView:madeWithLeafen")}</footer>}
    </section>
    </PublicFileUrlContext.Provider>
  );
}
