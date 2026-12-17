import type { Session } from "@/types";
import { useProductPagesSelect } from "../product/productPagesStore";
import { PageRestoredNotice } from "../product/PageRestoredNotice";
import { PageSplitBand } from "./PageSplitBand";
import { PublishedSiteBanner } from "./PublishedSiteBanner";

/**
 * The bands under a page's top bar, the one place a page and a database's
 * row page — full, side or center — mount them: a restored version's notice,
 * then the bar over a page published as a site (PageSiteBand), then the
 * band of a page a stuck move left split (PageSplitBand). A page in the
 * trash has the site's bar under its trash band
 * instead, which its caller mounts there.
 */
export function PageTopBands({ session, workspaceId, pageId, guest, trashed = false }: {
  session: Session; workspaceId: string; pageId: string; guest?: boolean; trashed?: boolean;
}) {
  return (
    <>
      <PageRestoredNotice pageId={pageId} />
      {trashed ? null : <PageSiteBand session={session} workspaceId={workspaceId} pageId={pageId} guest={guest} />}
      {trashed ? null : <PageSplitBand session={session} pageId={pageId} />}
    </>
  );
}

/**
 * The bar over a page published as a site (PublishedSiteBanner), which a
 * workspace's guest doesn't have; where the caller does not say whether the
 * reader is one, the workspace list does.
 */
export function PageSiteBand({ session, workspaceId, pageId, guest }: {
  session: Session; workspaceId: string; pageId: string; guest?: boolean;
}) {
  const listedGuest = useProductPagesSelect((pages) =>
    pages?.workspaces?.find((workspace) => workspace.id === workspaceId)?.guest === true);
  return <PublishedSiteBanner session={session} workspaceId={workspaceId} pageId={pageId} guest={guest ?? listedGuest} />;
}
