import { useRef, useState } from "react";
import type { useTranslation } from "react-i18next";
import type { ProductStatusSink } from "@/lib/productStatus";
import { pushRoute } from "@/lib/router";
import { serverUrl } from "@/lib/serverOrigin";
import { publicMutationBounds, type PublicMutationInput, type PublicMutationState } from "@/publicMutationWire.generated";
import type { Session } from "@/types";
import type { ShareFieldErrors, ShareSiteField } from "./ShareErrorLine";
import { SiteStyleEditor } from "./SiteStyleEditor";
import { TopBarSharePublishInTrash, TopBarSharePublishNeedsAccess, TopBarShareSitePanel } from "./TopBarShareSitePanel";
import { editedOver, newSiteValues, siteValuesOf, type ShareSiteValues } from "./shareSiteValues";
import { shareDatabaseOf } from "./useShareRules";
import {
  defaultSiteSlug, shareChangeTook, siteNavigationCandidates, typedSiteSlug, type ShareMutationOutcome, type SharePage,
} from "./topBarShareModel";
import { pagesAddress } from "@/lib/pagesAddressSpace.mjs";
import { publishingOffIn } from "@/lib/pageTurnedOff";

/**
 * What the "게시" tab publishes: the page, or its database opened on its own,
 * which is published alone (database_share_publish.go) —
 * named by its own name, its site first addressed by its own ID, with no
 * pages under it to list as shortcuts.
 */
function publishedSharePage(page: SharePage): SharePage {
  const database = shareDatabaseOf(page);
  return database ? { ...page, title: page.shareTitle ?? "", titleSpans: undefined, icon: undefined, iconType: undefined,
    kind: "database", siteAddressId: database } : page;
}

/**
 * The site as the "게시" tab is editing it: what the server last said, or a
 * new site's defaults, until a publish sends it. While the site editor is
 * open, what was changed in it stays as the site is heard of again — a
 * publish that didn't take, a change made elsewhere — and the rest follows
 * the site (editedOver).
 */
export function useShareSiteDraft(sharePage: SharePage, untitled: string, onStatus: ProductStatusSink, t: ReturnType<typeof useTranslation>["t"]) {
  const page = publishedSharePage(sharePage);
  const [values, setValues] = useState(() => newSiteValues(defaultSiteSlug(page, untitled)));
  // What is edited, what the site had when last heard of, and whether the
  // site editor is open, as they are now: a read lands, and an image is
  // uploaded, long after the render that began them.
  const now = useRef({ values, heard: values, styling: false });
  // The site editor, open over everything from "사이트 스타일 사용자 지정".
  const [styling, setStylingShown] = useState(false);
  // Why the last change refused what the site's fields hold — an address
  // another site has, or one the site can't have, an Analytics ID, an image,
  // a link title or description — each said under its own field
  // (shareFieldErrors).
  const [fieldErrors, setFieldErrors] = useState<ShareFieldErrors>({});

  function hold(next: ShareSiteValues) {
    now.current.values = next;
    setValues(next);
  }

  /** The site as the server says it now, in step with the revision a publish names. */
  function hear(state: PublicMutationState) {
    const next = siteValuesOf(state, defaultSiteSlug(page, untitled)), { values: held, heard } = now.current;
    now.current.heard = next;
    hold(now.current.styling ? editedOver(held, heard, next) : next);
  }

  function edit(change: Partial<ShareSiteValues>) {
    hold({ ...now.current.values, ...change });
  }

  /** Opens the site editor, or closes it, which puts away what was changed in it and not published. */
  function setStyling(open: boolean) {
    now.current.styling = open;
    setStylingShown(open);
    if (!open) hold(now.current.heard);
  }

  function toggleNavigationPage(pageId: string) {
    const current = now.current.values.navigationPageIds;
    if (current.includes(pageId)) edit({ navigationPageIds: current.filter((candidate) => candidate !== pageId) });
    else if (current.length >= publicMutationBounds.navigationPages) onStatus(t("siteBuilder:navigationLimit"), "error");
    else edit({ navigationPageIds: [...current, pageId] });
  }

  return { values, latest: () => now.current.values, hear, edit, toggleNavigationPage, styling, setStyling, fieldErrors, setFieldErrors };
}

export type ShareSiteDraft = ReturnType<typeof useShareSiteDraft>;

function publishedSiteHref(state: PublicMutationState | null) {
  if (!state?.site?.published) return "";
  return serverUrl(pagesAddress(`/site/${encodeURIComponent(state.site.slug)}`));
}

/** The page whose tab it is, on the web by the site of the page above it that `page` is (TopBarSiteFromAbove). */
export type SiteFromAbove = {
  page: SharePage;
  /** The page published, or the database published alone, by name. */
  title: string; database: boolean;
  /** This page's own address at the site, "" where the page published is closed to the reader. */
  link: string;
  /** Whether what is the whole site's is changed here too. */
  changes: boolean;
  onLeave(): void;
};

/**
 * The share window's "게시" tab: the page in the trash, a reader's note, or
 * the site's panel and its style editor. A page in the trash that was never
 * published says it can't be, with "복원"; one
 * whose site is published keeps the published tab as it is, with no
 * restore there — only the page's trash band restores it.
 */
export function TopBarSharePublishTab({ held, site, state, session, page: sharePage, pages, untitled, busy, controlsDisabled, copied, errorCode, setErrorCode,
  onCopy, runMutation, onRestore, inTrash, close, closeNow, above, t }: {
  /** What holds the page for now, closing it to its owner too; empty if nothing. */
  held: string;
  site: ShareSiteDraft; state: PublicMutationState | null; session: Session; page: SharePage; pages: SharePage[]; untitled: string;
  busy: boolean; controlsDisabled: boolean; copied: boolean; errorCode: string; setErrorCode(next: string): void;
  onCopy(siteLink: string): void;
  runMutation(input: Omit<PublicMutationInput, "requestId" | "expectedRevision">, successMessage?: string,
    change?: { address?: boolean }): Promise<ShareMutationOutcome>;
  /** "복원" for a page in the trash, where the window can restore it. */
  onRestore?: () => void; inTrash: boolean;
  close(): void; closeNow(): void;
  above?: SiteFromAbove;
  t: ReturnType<typeof useTranslation>["t"];
}) {
  const page = above ? sharePage : publishedSharePage(sharePage);
  const siteLink = typeof window === "undefined" ? "" : publishedSiteHref(state);
  // Where the published panel's last change was made: a refusal of the
  // address row says why under it, any other at the end of the screen it
  // was made on (ShareErrorLine).
  const [changedAddress, setChangedAddress] = useState(false);
  // A field typed or chosen again puts away why it was refused, and the
  // window's line that said it.
  const fieldChanged = (...fields: ShareSiteField[]) => {
    if (!fields.some((field) => site.fieldErrors[field])) return;
    site.setFieldErrors(Object.fromEntries(Object.entries(site.fieldErrors).filter(([field]) => !fields.includes(field as ShareSiteField))));
    setErrorCode("");
  };
  const navigationCandidates = page.siteAddressId ? [] : siteNavigationCandidates(
    page,
    pages,
    publicMutationBounds.navigationPages,
  );
  // Publishing or updating the site as it is edited, with a change of one
  // row's: the address as the site will have it, from either place it is
  // typed, or the link title and description "검색 엔진 인덱싱" saves.
  const publishSite = (change: Partial<ShareSiteValues> = {},
    message = t(state?.site?.published ? "siteBuilder:updated" : "siteBuilder:published"), address = false) => {
    setChangedAddress(address);
    const values = { ...site.latest(), ...change };
    return runMutation({ action: "publish_site", ...values, slug: typedSiteSlug(values.slug) || values.slug, title: values.title.trim() },
      message, { address });
  };

  return <>
    {inTrash && !state?.site?.published ? <TopBarSharePublishInTrash onRestore={onRestore} /> : state?.canManage === false && !above ? <TopBarSharePublishNeedsAccess held={held} /> : <TopBarShareSitePanel
      busy={busy}
      controlsDisabled={controlsDisabled}
      copied={copied}
      errorCode={errorCode}
      pages={pages}
      above={above}
      onCopy={() => onCopy(above?.link ?? siteLink)}
      // The page's path edited in the address row.
      onAddressChange={async (slug) => {
        fieldChanged("slug");
        return shareChangeTook(await publishSite({ slug }, t("siteBuilder:addressUpdated"), true));
      }}
      // Left as it was, the address says no more of the path that didn't take.
      onAddressLeft={() => {
        if (!changedAddress) return;
        fieldChanged("slug");
        setErrorCode("");
      }}
      addressError={changedAddress && !site.styling ? errorCode : ""}
      // A link title or description the site can't have says so under its
      // field on the indexing screen, and not again at its end.
      searchErrors={site.styling ? {} : { title: site.fieldErrors.title, description: site.fieldErrors.description }}
      failure={changedAddress || site.styling || site.fieldErrors.title || site.fieldErrors.description ? "" : errorCode}
      onScreenChange={() => { setErrorCode(""); site.setFieldErrors({}); }}
      // The tab turning to the published site's rows says it, with no toast.
      onPublish={() => void publishSite({}, "")}
      onIndexingChange={(allowIndexing) => {
        site.edit({ allowIndexing });
        void publishSite();
      }}
      onSearchDetailsSave={async (title, description) => shareChangeTook(await publishSite({ title, description }))}
      onSearchTyped={(field) => fieldChanged(field)}
      onDuplicateChange={(allowDuplicate) => {
        site.edit({ allowDuplicate });
        void publishSite();
      }}
      onManageSites={() => {
        close();
        pushRoute(`/settings?section=public-pages&from=${encodeURIComponent(`${window.location.pathname}${window.location.search}`)}`);
      }}
      onStyle={() => { setErrorCode(""); site.setStyling(true); }}
      // The tab turning back to "웹에 게시" says it, with no toast.
      onUnpublish={() => { setChangedAddress(false); if (above) above.onLeave(); else void runMutation({ action: "unpublish_site" }); }}
      page={page}
      publishingOff={publishingOffIn(state)} onLeaveWindow={close}
      mayLetTake={!inTrash && state?.canManage !== false && (state?.publishingAllowed ?? true)}
      published={Boolean(above) || (state?.site?.published ?? false)}
      session={session}
      siteLink={siteLink}
      sitePreview={site.values}
      siteTitle={site.values.title} siteDescription={site.values.description} siteDefaultDescription={state?.site?.defaultDescription ?? ""}
      untitled={untitled}
    />}
    {/* "취소" leaves what was published and "변경 사항 게시" publishes;
        either closes the editor and the share menu with it. */}
    {site.styling && state?.site?.published ? <SiteStyleEditor
      session={session} page={page} untitled={untitled} siteLink={siteLink} busy={busy} disabled={controlsDisabled}
      publishingOff={publishingOffIn(state)} errorCode={errorCode} navigationCandidates={navigationCandidates}
      fieldErrors={site.fieldErrors}
      siteTitle={site.values.title} siteSlug={site.values.slug} siteTheme={site.values.theme}
      siteBreadcrumbs={site.values.showBreadcrumbs} siteSearch={site.values.showSearch} siteBranding={site.values.showBranding}
      siteNavigationPageIds={site.values.navigationPageIds} navigationLeftOut={state.site.navigationLeftOut ?? []} sitePreview={site.values}
      onSlugChange={(slug) => { site.edit({ slug }); fieldChanged("slug"); }}
      onThemeChange={(theme) => site.edit({ theme })} onBreadcrumbsChange={(showBreadcrumbs) => site.edit({ showBreadcrumbs })}
      onSearchChange={(showSearch) => site.edit({ showSearch })} onBrandingChange={(showBranding) => site.edit({ showBranding })}
      onToggleNavigation={site.toggleNavigationPage} onNavigationOrderChange={(navigationPageIds) => site.edit({ navigationPageIds })}
      onSitePreviewChange={(change) => {
        site.edit(change);
        fieldChanged(...(["googleAnalyticsId", "previewImageFileId", "faviconFileId"] as const).filter((key) => key in change));
      }}
      onCancel={() => { setErrorCode(""); site.setFieldErrors({}); site.setStyling(false); closeNow(); }}
      onPublish={() => void publishSite({}, t("siteBuilder:changesPublished")).then((outcome) => {
        if (shareChangeTook(outcome)) { site.setStyling(false); closeNow(); }
      })}
    /> : null}
  </>;
}
