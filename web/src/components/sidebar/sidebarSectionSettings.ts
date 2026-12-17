import type { GraphView } from "@/contentGraph";
import { viewShowsPageIcons } from "@/components/database/CardTitleIcon";
import { effectiveOpenPageIn } from "@/components/database/databaseViewShared";
import { keptPageTemplate } from "@/components/database/viewDefaultTemplate";
import { readDatabaseToolbarConfig } from "@/databaseToolbarConfigApi";
import type { Session } from "@/types";
import type { SidebarLayoutView } from "@/workspaceMembershipWire.generated";

export type SectionView = Pick<GraphView, "id" | "type" | "config">;

/**
 * What a section starts with from the view it shows: whether its rows have
 * their icons and where they open, as the view has them — always with icons
 * and beside the page, a section of a view that hides them showed them, and
 * a gallery's opened its pages another way than the gallery. They are the
 * section's own from then on: changing the view's, or the section's view,
 * leaves them.
 */
export function sidebarSectionSettings(view: SectionView): Pick<SidebarLayoutView, "viewId" | "showIcons" | "openIn"> {
  return { viewId: view.id, showIcons: viewShowsPageIcons(view.config ?? {}), openIn: effectiveOpenPageIn(view) };
}

/**
 * The template a section's new rows start from, the view's default as its
 * database keeps it, which "새 페이지" in the view takes too; none told for
 * the empty page, or when the server doesn't say.
 */
export async function sidebarSectionTemplate(session: Session, { pageId, dataSourceId }: Pick<SidebarLayoutView, "pageId" | "dataSourceId">,
  view: SectionView): Promise<Pick<SidebarLayoutView, "templateId">> {
  const templateId = await readDatabaseToolbarConfig(session, pageId, dataSourceId).then((read) => keptPageTemplate(read.templates, view), () => null);
  return templateId ? { templateId } : {};
}
