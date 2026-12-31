"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { pageHref, sharedPageHref } from "@/lib/navigation";
import { joinShareLink } from "@/lib/shareLinkJoin";
import { publicContentPageWindow } from "@/lib/publicContentDocument";
import { createSharedPageContentService } from "@/lib/publicContentService";
import { PublicPageHrefContext } from "@/lib/publicPageLinks";
import { PublicPageSourceContext, type PublicPageSource } from "@/lib/publicPageSource";
import { visitorDiscussions } from "@/lib/visitorDiscussions";
import { pushRoute, useSearchParams } from "@/lib/router";
import { isServerUnreachable, retryWhenServerMayAnswer } from "@/lib/serverReach";
import { isUncertainWrite } from "@/lib/uncertainWrites";
import {
  publicContentFailurePresentation,
  usePublicContentDocument,
} from "@/lib/usePublicContentDocument";
import { PublicContentPage } from "./page/PublicContentPage";
import { PublicTopBarPath } from "./page/PublicTopBarPath";
import { TopBar } from "./page/TopBar";
import type { Session } from "@/types";
import { PublicNotFound } from "./PublicNotFound";
import { PublicDiscussionsButton } from "./page/PublicDiscussionsButton";
import { SharedPageLinkAccess } from "./SharedPageLinkAccess";
import { SharedPageMore } from "./SharedPageMore";
import { SharedPageLoading } from "./SharedPageLoading";
import styles from "./page/PageView.module.css";
import scrollers from "./VerticalScroller.module.css";

export function SharedPageView({ token, session = null }: { token: string; session?: Session | null }) {
  const { t } = useTranslation(["sharedPageView", "common"]);
  const searchParams = useSearchParams();
  const requestedPageId = searchParams.get("page") || undefined;
  const peekPageId = searchParams.get("p") || undefined;
  const service = useMemo(() => createSharedPageContentService(token), [token]);
  const discussions = useMemo(() => visitorDiscussions(service.discussions), [service]);
  const { state, page, reload } = usePublicContentDocument(service, requestedPageId, peekPageId);
  const pageLinkHref = useMemo(() => (pageId: string) => sharedPageHref(token, pageId), [token]);
  const sourceRevision = state.status === "ready" ? state.document.sourceRevision : undefined;
  const firstPageId = state.status === "ready" ? state.document.rootPageId : undefined;
  const pageSource = useMemo<PublicPageSource | null>(() => sourceRevision === undefined ? null : {
    site: false,
    firstPageId,
    cards: service.cards,
    follow: service.follow,
    read: (pageId, graphCursor, signal) => service.snapshot(
      { pageId, sourceRevision, ...(graphCursor ? { graphCursor } : {}) }, { signal },
    ).then(publicContentPageWindow),
  }, [firstPageId, service, sourceRevision]);
  // Someone signed in who belongs to the page's organization reads it in the
  // app with the link's role; anyone else reads it here.
  const [joining, setJoining] = useState(Boolean(session));
  useEffect(() => {
    if (!session) {
      setJoining(false);
      return undefined;
    }
    let live = true;
    // The join goes as the link opens, no press of the person's: one the
    // server couldn't be reached for is sent again once it may answer, the
    // page read here meanwhile — not left read as anyone's for good.
    let stopRetry: (() => void) | undefined;
    const join = () => joinShareLink(session, { token, ...(requestedPageId ? { pageId: requestedPageId } : {}) }).then(
      joined => { if (live) pushRoute(pageHref(joined.pageId)); },
      (failure: unknown) => {
        if (!live) return;
        setJoining(false);
        if (isServerUnreachable(failure) || isUncertainWrite(failure)) stopRetry ??= retryWhenServerMayAnswer(() => void join());
        else stopRetry?.();
      },
    );
    void join();
    return () => {
      live = false;
      stopRetry?.();
    };
  }, [session, token, requestedPageId]);

  // The page coming is drawn in its shape: the one the link names, or one opened from it.
  const loading = <SharedPageLoading pageId={requestedPageId} read={state.status === "ready" ? state.document : undefined} />;
  if (joining || state.status === "loading" || (state.status === "ready" && !page)) return loading;

  // An address that leads nowhere reads.
  if (state.status === "error" && state.failure.kind === "not-found") return <PublicNotFound />;
  if (state.status === "error") {
    const failure = publicContentFailurePresentation(
      state.failure,
      "publicContent.sharedPage",
    );
    return (
      <div className={scrollers.windowToEdges}>
        <TopBar title={t("sharedPageView:title")} standalone />
        {/* The server not answering is no fault of the page: it opens once the connection is back. */}
        <div className={styles.missing} role={state.failure.kind === "offline" ? "status" : "alert"}>
          {state.failure.kind === "offline" ? null : <strong>{t("sharedPageView:unavailable")}</strong>}
          <p>{failure.message}</p>
          <div className={styles.missingActions}>
            <button type="button" className={styles.restoreButton} onClick={reload}>
              {t("sharedPageView:tryAgain")}
            </button>
          </div>
        </div>
      </div>
    );
  }
  if (!page) return loading;

  const linkRole = state.status === "ready" ? state.document.linkRole : undefined;
  // The shared page opens at the link's own address, a page under it at the page's.
  const rootPageId = state.document.rootPageId;
  const linkHref = (pageId: string) => sharedPageHref(token, pageId === rootPageId ? null : pageId);
  return (
    <PublicPageHrefContext.Provider value={pageLinkHref}>
      <PublicPageSourceContext.Provider value={pageSource}>
        {linkRole ? <SharedPageLinkAccess token={token} pageId={page.page.id} role={linkRole} session={session} /> : null}
        <PublicContentPage document={page} sharedToken={token} pages={state.document.pages} discussions={discussions}
          topBarPath={<PublicTopBarPath page={page.page} pages={state.document.pages} hrefOf={linkHref} />}
          topBarActions={<><PublicDiscussionsButton pageId={page.page.id} discussions={discussions} />
            {session ? null : <SharedPageMore token={token} pageId={page.page.id} />}</>} />
      </PublicPageSourceContext.Provider>
    </PublicPageHrefContext.Provider>
  );
}
