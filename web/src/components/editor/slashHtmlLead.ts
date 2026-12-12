import { useProductPagesSelect } from "@/components/product/productPagesStore";

/**
 * Whether "/" and "+" lead "추천" with the HTML embed (slashSuggestions): in a
 * build with the app platform, for a member of the page's workspace, not a
 * guest: a guest's "추천" has no HTML place, with comment access while
 * suggesting and with edit access alike, its "/" menu offering HTML all the
 * same.
 */
export function useSlashHtmlLead(workspaceId: string | undefined, appPlatform: boolean) {
  const guest = useProductPagesSelect((pages) => workspaceId !== undefined
    && pages?.workspaces?.find(({ id }) => id === workspaceId)?.guest === true);
  return appPlatform && !guest;
}
