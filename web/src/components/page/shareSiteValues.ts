import type { PublicMutationState } from "@/publicMutationWire.generated";
import type { SitePreviewSettings } from "./TopBarShareSitePreview";

/** What a site is published with, as the share window's "게시" tab and its style editor edit it. */
export type ShareSiteValues = SitePreviewSettings & {
  slug: string;
  /** Empty, it follows the page's name as it changes. */
  title: string;
  description: string;
  theme: "system" | "light" | "dark";
  showBreadcrumbs: boolean;
  showSearch: boolean;
  showBranding: boolean;
  navigationPageIds: string[];
};

/** A new site's, at the page's first path; it has no page shortcuts. */
export function newSiteValues(slug: string): ShareSiteValues {
  return {
    slug, title: "", description: "", theme: "system", showBreadcrumbs: true, showSearch: true, showBranding: true, navigationPageIds: [],
    previewImageFileId: "", faviconFileId: "", googleAnalyticsId: "", allowIndexing: false, allowDuplicate: true, showShare: true,
  };
}

/** The site's as the server says them; taken down, it is published anew at its first path. */
export function siteValuesOf(state: PublicMutationState, firstSlug: string): ShareSiteValues {
  const site = state.site;
  if (!site) return newSiteValues(firstSlug);
  return {
    slug: site.published ? site.slug : firstSlug, title: site.title, description: site.description, theme: site.theme,
    showBreadcrumbs: site.showBreadcrumbs, showSearch: site.showSearch, showBranding: site.showBranding, navigationPageIds: site.navigationPageIds,
    previewImageFileId: site.previewImageFileId, faviconFileId: site.faviconFileId, googleAnalyticsId: site.googleAnalyticsId,
    allowIndexing: site.allowIndexing, allowDuplicate: site.allowDuplicate, showShare: site.showShare,
  };
}

const same = (one: unknown, other: unknown) => one === other || JSON.stringify(one) === JSON.stringify(other);

/**
 * What the style editor holds once the site is heard of again while it is
 * open: what was changed in it stays, and all else is what the site has now.
 * A publish sends every value there is, so one left as it was when the editor
 * opened would put back what someone else changed meanwhile.
 */
export function editedOver(held: ShareSiteValues, heard: ShareSiteValues, next: ShareSiteValues): ShareSiteValues {
  const edited = (Object.keys(next) as (keyof ShareSiteValues)[]).filter((name) => !same(held[name], heard[name]));
  return { ...next, ...Object.fromEntries(edited.map((name) => [name, held[name]])) };
}
