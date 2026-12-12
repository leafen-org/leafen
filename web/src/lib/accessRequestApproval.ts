import type { AccessRequest } from "@/accessRequestWire.generated";
import { publicMutationRoles, type PublicMutationRole } from "@/publicMutationWire.generated";

/**
 * The role approving a page's request starts at, wherever it is decided — its
 * inbox row and Settings › Requests alike, so one request never gives two
 * roles by where it was approved: "Can edit", the role most requests are
 * for, unless full access was asked for.
 * The one deciding may choose another before approving.
 */
export function accessRequestApprovalRole(request: Pick<AccessRequest, "role">): PublicMutationRole {
  return request.role === publicMutationRoles.fullAccess ? publicMutationRoles.fullAccess : publicMutationRoles.edit;
}
