import { createContext, useContext, type ReactNode } from "react";
import { loadSession } from "@/lib/authSessionStore";
import { useProductPagesSelect } from "@/components/product/productPagesStore";
import { teamspaceIdAt } from "@/components/page/TopBarTeamspaceCrumb";
import { useKeptTeamspaces } from "@/lib/workspaceTeamspaces";

const ArchivedTeamspaceRowsContext = createContext(false);

/** Whether the rows a table lists went to the archive with their teamspace: each title is faint, with the archive mark after it. */
export const useArchivedTeamspaceRows = () => useContext(ArchivedTeamspaceRowsContext);

/**
 * A table's rows are in the teamspace of the page that holds their source,
 * wherever the view stands: one linked from a page elsewhere has them faint
 * too. The archived teamspaces are those the sidebar last read, whose pages
 * the reader still opens; one restored takes the marks off.
 */
export function ArchivedTeamspaceRows({ workspaceId, pageId, children }: { workspaceId: string; pageId: string; children: ReactNode }) {
  const archived = useKeptTeamspaces(loadSession()?.user.id ?? "", workspaceId)?.archived;
  const inArchived = useProductPagesSelect((listed) => {
    if (!archived?.length || !listed) return false;
    const pageOf = (id: string) => listed.pages.find((page) => page.id === id);
    const page = pageOf(pageId), teamspaceId = page ? teamspaceIdAt(page, pageOf) : "";
    return Boolean(teamspaceId) && archived.some((place) => place.id === teamspaceId);
  });
  return <ArchivedTeamspaceRowsContext.Provider value={inArchived}>{children}</ArchivedTeamspaceRowsContext.Provider>;
}
