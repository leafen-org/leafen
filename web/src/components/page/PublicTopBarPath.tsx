import { useMemo } from "react";
import { useSidebarLayout } from "@/components/shell/AppShell";
import { publicPagesById } from "@/components/editor/publicMentionCards";
import type { PublicContentPageSummary } from "@/publicContentWire.generated";
import type { Page } from "@/types";
import { TopBarBreadcrumbs } from "./TopBarBreadcrumbs";

/**
 * A web link's visitor's path in the bar: the shared page down to the
 * one open, each page above it pressed opening it at the link's own address,
 * the shared page alone where it is the one open. The pages above the shared
 * one are not the visitor's and are not named. A phone names the page alone,
 * its press opening its path as a sheet, as a member's bar does.
 */
export function PublicTopBarPath({ page, pages, hrefOf }: {
  page: Page;
  /** The shared pages the visitor reads. */
  pages: readonly PublicContentPageSummary[];
  /** Each page's address through the link. */
  hrefOf: (pageId: string) => string;
}) {
  const { phone } = useSidebarLayout(true);
  const listed = useMemo(() => Object.values(publicPagesById(pages, page.workspaceId)), [pages, page.workspaceId]);
  return <TopBarBreadcrumbs page={page} pages={listed} known currentOnly={phone} hrefOf={hrefOf} />;
}
