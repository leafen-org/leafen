import { tellPageEditedHere } from "@/lib/pageEditedHere";
import type { PublicMutationInput, PublicMutationPrincipalType, PublicMutationShareInheritanceInput,
  PublicMutationState } from "@/publicMutationWire.generated";

// The sharing changes that edit their page, as the server notes them
// (public_mutation_last_edit.go): a share with someone — a person, an
// address, a group — given, its role changed or taken away, one the pages
// above give lowered or taken away here too; not the share with everyone in
// the workspace, an agent's connection, the web link or the site.
const PAGE_EDITING_SHARE_CHANGES: ReadonlySet<string> = new Set(["grant_permission", "update_permission", "remove_permission"]);
const SOMEONE: ReadonlySet<PublicMutationPrincipalType> = new Set(["user", "email", "group"]);

/**
 * Shows a page whose shares this person just changed from its share window
 * as edited now, by them, wherever its edit time shows (lib/pageEditedHere.ts)
 * — its top bar's "지금 편집", its ⋯ menu's foot, a section in last-edit
 * order; `before` is the
 * window's sharing as it stood, which names the share a role change or a
 * removal touched.
 */
export function tellShareEditedPage(pageId: string, change: object, before: PublicMutationState, userId: string) {
  let principal: PublicMutationPrincipalType | undefined;
  if ("inheritance" in change) {
    const inherited = change.inheritance as Pick<PublicMutationShareInheritanceInput, "action" | "principalType">;
    if (inherited.action === "unlink") principal = inherited.principalType;
  } else if ("action" in change) {
    const input = change as Pick<PublicMutationInput, "action" | "principalType" | "permissionId">;
    if (!PAGE_EDITING_SHARE_CHANGES.has(input.action)) return;
    principal = input.action === "grant_permission" ? input.principalType
      : before.permissions.find((permission) => permission.id === input.permissionId)?.principalType;
  }
  if (!principal || !SOMEONE.has(principal)) return;
  tellPageEditedHere({ id: pageId, updatedAt: new Date().toISOString(), lastEditedBy: userId });
}
