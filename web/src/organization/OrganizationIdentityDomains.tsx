import type { OrganizationIdentityDomainsProps } from "@/lib/organizationModule";
import { IdentityServerSignIn } from "./IdentityServerSignIn";
import { IdentityWorkspaceCreation } from "./IdentityWorkspaceCreation";
import { WorkspaceOrganizationDomains } from "./WorkspaceOrganizationDomains";

/**
 * "신원"'s domains: the verified domains of the SSO connections the
 * organization takes the people of, which the server keeps — read here, kept
 * on the server management page (IdentityServerSignIn) —, and who may create
 * workspaces with them.
 */
export function OrganizationIdentityDomains({ organization, disabled, mutate, session }: OrganizationIdentityDomainsProps) {
  return (
    <>
      <WorkspaceOrganizationDomains domains={organization.domains} canManage={false} disabled={disabled} />
      <IdentityServerSignIn session={session} part="domains" />
      <IdentityWorkspaceCreation organization={organization.organization} disabled={disabled} mutate={mutate} />
    </>
  );
}
