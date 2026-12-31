import { Suspense, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { contentLanguageOf, contentWordsOf } from "@/lib/contentLanguage";
import { lazyScreen } from "@/lib/lazyScreen";
import { materializeContentGraph, type ContentGraph, type GraphBlock, type GraphDataSource } from "@/contentGraph";
import { PublicFileUrlContext, publicFileUrlsFor } from "@/lib/publicFileUrls";
import { inlineDatabaseFullPage, inlineDatabasePageView } from "@/lib/inlineDatabaseFullPage";
import { StructuredEditor } from "@/StructuredEditor";
import type { PublicContentPageDocument } from "@/lib/publicContentDocument";
import type { VisitorDiscussions } from "@/lib/visitorDiscussions";
import type { Session } from "@/types";
import { PublicRowPeekContext, usePublicRowPeek } from "@/lib/publicRowPeek";
import type { PublicContentPageSummary } from "@/publicContentWire.generated";
import { LinkMentionIconStyles } from "../editor/LinkMentionIconStyles";
import { PublicMentionIconStyles } from "../editor/PublicMentionIconStyles";
import { PublicMentionPreview } from "../editor/PublicMentionPreview";
import { PageView } from "./PageView";
import { PublicPageArea } from "./PublicPageArea";
import { databasePageSource, wikiPageSource } from "./DatabaseDescription";
import { choosePublicView, usePublicWiki } from "./usePublicWiki";
import { useVisitorDiscussionsHeld } from "./useVisitorDiscussionsHeld";

// A shared database row shows its properties; their cells' code comes only
// for such a page.
const PublicRowPageProperties = lazyScreen(() => import("../database/PublicRowPageProperties")
  .then((module) => ({ default: module.PublicRowPageProperties })));

const ignoreTitle = (_title: string) => {};
const ignorePresentation = () => {};
const ignoreFocus = () => {};
const ignoreAdd = () => {};
const ignoreParagraph = (_block: GraphBlock, _text: string) => {};
const ignoreDatabaseTitle = (_source: GraphDataSource, _title: string) => {};
// A database published alone draws its name, icon and cover as its owner's opened alone does, none of them changed here.
const keepDatabase = { changeTitle: ignoreAdd, changeIcon: ignoreAdd, changeCover: ignoreAdd, setLinkedPresentation: ignoreAdd, setPageNameSpans: ignoreAdd };

/** The database a published page is read as alone — a database published on its own — with what names it, or null. */
function publishedDatabaseAlone(document: PublicContentPageDocument, graph: ContentGraph) {
  const opened = inlineDatabaseFullPage(graph, document.page.databasesAlone?.[0] ?? null);
  return opened ? { opened, page: inlineDatabasePageView(opened, document.page, keepDatabase) } : null;
}

/** A published page's body, read-only. */
export function PublicPageBody({
  document,
  graph,
  staticReadOnlySemantics,
  onlyBlockId,
  discussionsSession,
}: {
  document: PublicContentPageDocument;
  graph: ContentGraph;
  staticReadOnlySemantics: boolean;
  /** A database published alone: its block alone, as the page's body. */
  onlyBlockId?: string;
  /** What the visitor reads the page's discussions by, where they are shown on it (visitorDiscussions.ts). */
  discussionsSession?: Session;
}) {
  const rowPeek = usePublicRowPeek(graph);
  return (
    <PublicRowPeekContext.Provider value={rowPeek}><StructuredEditor
      pageId={document.page.id}
      showPageOutline={document.page.kind !== "database" && document.page.tableOfContentsDisplay !== "off"}
      workspaceId={document.page.workspaceId}
      session={null}
      discussionsSession={discussionsSession}
      collaborationDocument={null}
      graph={graph}
      loading={false}
      readOnly
      fixedBody={document.page.kind === "database" || Boolean(onlyBlockId)}
      onlyBlockId={onlyBlockId ?? null}
      staticReadOnlySemantics={staticReadOnlySemantics}
      onAddParagraph={ignoreAdd}
      onAddDatabase={ignoreAdd}
      onChangeParagraph={ignoreParagraph}
      onChangeDatabaseTitle={ignoreDatabaseTitle}
      onSelectView={choosePublicView}
    /></PublicRowPeekContext.Provider>
  );
}

export function PublicContentPage({
  document,
  sharedToken,
  publicSiteSlug,
  viewLinkFileKey,
  faviconHref,
  unbranded = false,
  hideTopBar = false,
  topBarActions,
  topBarPath,
  pages,
  areaClass,
  discussions,
}: {
  document: PublicContentPageDocument;
  sharedToken?: string;
  publicSiteSlug?: string;
  /** A view link's file key, from its open: its files come through it. */
  viewLinkFileKey?: string;
  /** A published site's own favicon, shown instead of the page icon. */
  faviconHref?: string;
  /** A published site with Leafen's branding off: the window names the page alone. */
  unbranded?: boolean;
  hideTopBar?: boolean;
  topBarActions?: ReactNode;
  /** The page's path in its bar, from the page shared down (PublicTopBarPath); its title alone without. */
  topBarPath?: ReactNode;
  /** The published pages the visitor reads; given, the page draws its mentions' icons and cards. */
  pages?: readonly PublicContentPageSummary[];
  /** Where the page's area stands, in a screen with bars of its own (a site's). */
  areaClass?: string;
  /** The page's discussions, where its visitors read them (a web link's): marked on its words and blocks and beside its text as its people see them. */
  discussions?: VisitorDiscussions;
}) {
  useVisitorDiscussionsHeld(discussions, document);
  const graph = useMemo(() => materializeContentGraph(document.graph), [document.graph]), rowPeek = usePublicRowPeek(graph);
  // The page is in the language of its words, the visitor's buttons around it in theirs (contentLanguage.ts).
  const { i18n } = useTranslation();
  const contentLanguage = useMemo(() => contentLanguageOf(contentWordsOf(document.page.title, document.graph), i18n.language ?? ""),
    [document.graph, document.page.title, i18n.language]);
  // A full-page database is drawn as its own page is for its owner, for a web
  // link's, a site's and a view link's visitor alike: laid on the whole canvas
  // with its table under its title (PageView's databasePage), and headed with
  // its name with its formatting and its description, read in one place
  // (databasePageSource), without its writes.
  const fullPageDatabase = document.page.kind === "database";
  // A database published alone is drawn as its owner's opened alone is: its name heading its views, nothing of its page.
  const alone = useMemo(() => publishedDatabaseAlone(document, graph), [document, graph]);
  const database = fullPageDatabase ? databasePageSource(graph, "database", null)
    : alone ? databasePageSource(graph, document.page.kind, alone.opened) : wikiPageSource(graph, document.page);
  const wiki = usePublicWiki(document.page, graph);
  // Files are read through the site when one is shown, else the share or view link.
  const publicFileUrl = useMemo(() => {
    const source = publicSiteSlug
      ? { kind: "site" as const, key: publicSiteSlug }
      : sharedToken ? { kind: "share" as const, key: sharedToken }
        : viewLinkFileKey ? { kind: "view" as const, key: viewLinkFileKey } : null;
    return source ? publicFileUrlsFor(source) : null;
  }, [publicSiteSlug, sharedToken, viewLinkFileKey]);
  return (
    <PublicFileUrlContext.Provider value={publicFileUrl}>
    <PublicPageArea className={areaClass}><PageView
      page={document.page}
      onTitleChange={ignoreTitle}
      databasePage={fullPageDatabase || Boolean(alone)}
      inlineDatabasePage={alone?.page}
      databaseDescription={database}
      wikiDatabase={wiki?.views((shown) => <PublicPageBody document={document} graph={shown} staticReadOnlySemantics={Boolean(publicSiteSlug)}
        onlyBlockId={shown.blocks[0]?.id} />)}
      onPresentationChange={ignorePresentation}
      onFocusBody={ignoreFocus}
      publicReadOnly viewOnly canComment={false}
      discussionsSession={discussions?.session}
      contentLanguage={contentLanguage}
      sharedToken={sharedToken}
      publicSiteSlug={publicSiteSlug}
      faviconHref={faviconHref}
      unbranded={unbranded}
      hideTopBar={hideTopBar}
      topBarActions={topBarActions}
      topBarPath={topBarPath}
    >
      {graph.rows.some((row) => row.id === document.page.id)
        ? <PublicRowPeekContext.Provider value={rowPeek}><Suspense fallback={null}>
          <PublicRowPageProperties page={document.page} graph={graph} layout={document.pageLayout} />
        </Suspense></PublicRowPeekContext.Provider> : null}
      <PublicPageBody document={document} graph={wiki?.homeGraph ?? graph} staticReadOnlySemantics={Boolean(publicSiteSlug)} onlyBlockId={alone?.opened.block.id}
        discussionsSession={discussions?.session} />
    </PageView></PublicPageArea>
    {pages ? (
      <>
        <LinkMentionIconStyles />
        <PublicMentionIconStyles workspaceId={document.page.workspaceId} listed={pages} />
        <PublicMentionPreview pages={pages} workspaceId={document.page.workspaceId} />
      </>
    ) : null}
    </PublicFileUrlContext.Provider>
  );
}
