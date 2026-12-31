// The organization features' screens are a module kept apart from the core
// (web/src/organization), under the same AGPL-3.0-only license and free like the
// rest. The core never imports them: the release build puts the module's
// entry before the app's, and the module attaches what it adds here. Without
// it the core shows no organization screens.

import type { ComponentType, ReactNode } from "react";
import type { GraphProperty } from "@/contentGraph";
import type { OrganizationAuditExport, OrganizationAuditExportCreateInput } from "@/organizationAuditWire.generated";
import type {
  OrganizationAdminRole,
  OrganizationSettingsAdminGroup,
  OrganizationSettingsGroup,
  OrganizationSettingsMember,
  OrganizationSettingsMutationResponse,
  OrganizationSettingsSnapshot,
} from "@/organizationWire.generated";
import type { Session } from "@/types";
import type {
  EnterpriseCurrentContext,
  EnterpriseModuleService,
  EnterpriseModuleSnapshot,
  EnterpriseOperationContext,
  EnterpriseSettingsService,
  EnterpriseSettingsSnapshot,
} from "./enterpriseSettingsAdapter";
import type { EnterpriseAreas } from "./organizationSpecialistRolePolicy";
import type { WorkspaceEnterpriseReadContext } from "./workspaceEnterpriseSettings";
import type { OrganizationSettingsMutation } from "./workspaceOrganizationSettings";

export type OrganizationAdminRolesProps = {
  /** The members in hand: all of them where `membersWhole`, else the settings' first window. */
  members: OrganizationSettingsMember[];
  membersWhole: boolean;
  /** Everyone the owner gave an admin role themselves. */
  holders: OrganizationSettingsMember[];
  /** The company groups whose people hold one, a row for each role. */
  groups: OrganizationSettingsAdminGroup[];
  /** The company groups a role can be given to. */
  companyGroups: readonly Pick<OrganizationSettingsGroup, "id" | "name">[];
  /**
   * Finds members an admin role can be given to whose name or email holds
   * the words, where those in hand aren't all of them: up to `limit`, in the
   * members table's order, leaving out the accounts `exclude` names.
   */
  findMembers: (role: OrganizationAdminRole, words: string, limit: number, exclude: readonly string[], signal: AbortSignal) => Promise<OrganizationSettingsMember[]>;
  userId: string;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
};

/**
 * A change of the organization's settings, with what the server answered it;
 * null where it wasn't made. A failure is said in a notice, or given to
 * `onRefused` to say where the change was asked (a window's field).
 */
export type OrganizationSettingsMutate = (
  mutation: OrganizationSettingsMutation,
  options?: {
    onRefused?: (reason: string) => void;
    /** The member the change is of, as their row showed them, where the settings' first window may not hold them. */
    member?: OrganizationSettingsMember;
  },
) => Promise<OrganizationSettingsMutationResponse | null>;

export type OrganizationIdentityDomainsProps = {
  organization: OrganizationSettingsSnapshot;
  disabled: boolean;
  mutate: OrganizationSettingsMutate;
  /** Who reads it: the server's sign-in leads on from here for its administrators. */
  session?: Session;
};

export type OrganizationEnterprisePanelProps = {
  /** The areas the person's admin roles cover; the others aren't shown. */
  areas: EnterpriseAreas;
  isCurrent: (context: EnterpriseOperationContext) => boolean;
  /** The organization's Admin API tokens, which are the core's. */
  adminPanel: ReactNode;
  organizationId: string;
  requestGeneration: number;
  service: EnterpriseSettingsService;
  sessionIdentity: string;
  signal: AbortSignal;
  snapshot: EnterpriseSettingsSnapshot;
  view?: "identity" | "governance";
  /** Opens the organization's audit log, where its records are exported. */
  onOpenAuditLog?(): void;
  /** Who reads it: the server's sign-in leads on from "신원" for its administrators. */
  session?: Session;
};

/** The server management page's single sign-on section (ServerSSOSection). */
export type ServerSSOSectionProps = {
  session: Session;
  /** Opens a connection's managed people on the page. */
  onOpenManagedPeople?(connectionId: string): void;
};

export type OrganizationManagedUsersProps = {
  session: Session;
  organizationId: string;
  place?: "identity" | "server";
  /** The account whose profile it opens at, on the server management page. */
  account?: string;
  /** Opens the server management page's managed users at an account, or at their list. */
  openOnServer?: (userId?: string) => void;
};

/** The organization module's part of the settings' enterprise controls. */
export type OrganizationEnterpriseModule = {
  loadSnapshot(session: Session, context: WorkspaceEnterpriseReadContext): Promise<EnterpriseModuleSnapshot>;
  createService(session: Session, isCurrent: EnterpriseCurrentContext): EnterpriseModuleService;
  Panel: ComponentType<OrganizationEnterprisePanelProps>;
};

export type OrganizationModule = {
  name: string;
  /** The organization settings' "관리자 역할 관리". */
  AdminRoles?: ComponentType<OrganizationAdminRolesProps>;
  /** The settings' "신원" domains and who may create workspaces with them. */
  IdentityDomains?: ComponentType<OrganizationIdentityDomainsProps>;
  /** The server's single sign-on, on the server management page. */
  ServerSSO?: ComponentType<ServerSSOSectionProps>;
  /** Whether the person keeps any of the server's single sign-on: its administrator's, or an SSO connection's; read `again` past the answer kept. */
  serverSignInReach?(session: Session, again?: boolean): Promise<boolean>;
  /**
   * The managed users: on the server management page (`place` "server") the
   * dashboard and the actions on an account, opening at `account`; in the
   * settings' "신원" the dashboard and their policies, whose account actions
   * lead to that page (`openOnServer`, for one who sees it there).
   */
  ManagedUsers?: ComponentType<OrganizationManagedUsersProps>;
  /** The settings' "보안": which workspaces require their guests to use 2-step verification. */
  GuestMFA?: ComponentType<{ session: Session; organizationId: string }>;
  /** The settings' "보안": whether members sign in with a password and 2-step verification rather than a device code. */
  SignInPolicy?: ComponentType<{ session: Session; organizationId: string }>;
  /** The settings' "보안" offer blocking sharing outside the organization. */
  sharingBlocks?: boolean;
  /** The role menu's "제한된 멤버" (a restricted member): makes a workspace member one, or a member again. */
  restrictMember?: (session: Session, workspaceId: string, userId: string, restricted: boolean, signal?: AbortSignal) => Promise<void>;
  /** The settings' enterprise controls: single sign-on, SCIM, DLP, legal holds, audit and discovery. */
  enterprise?: OrganizationEnterpriseModule;
  /** The audit log's "내보내기": the log as it is filtered, as a file (the module's export routes). */
  exportAuditLog?: (session: Session, organizationId: string, input: OrganizationAuditExportCreateInput,
    signal?: AbortSignal) => Promise<OrganizationAuditLogFile>;
  /** A database column's "속성 사용 권한": who may see and change the property (propertyAccess.ts). */
  PropertyAccessDialog?: ComponentType<PropertyAccessDialogProps>;
  /** A database page's share "고급" › "속성 사용 권한": its rules, and "새 규칙 추가". */
  PropertyAccessShareRules?: ComponentType<PropertyAccessShareRulesProps>;
  /** How many property rules one of a page's databases has, for its own share window's "고급" count. */
  propertyRuleCount?: (session: Session, pageId: string, databaseId: string, signal?: AbortSignal) => Promise<number>;
};

/** An exported audit log, checked against its receipt. */
export type OrganizationAuditLogFile = {
  record: OrganizationAuditExport;
  filename: string;
  content: string;
  contentType: string;
};

/** A property as the rule window names it. */
export type PropertyAccessDialogProperty = Pick<GraphProperty, "id" | "name" | "type"> & Partial<Pick<GraphProperty, "config">>;

export type PropertyAccessDialogProps = {
  session: Session;
  workspaceId: string;
  dataSourceId: string;
  /** The data source's properties that take a rule, the open one among them. */
  properties: readonly PropertyAccessDialogProperty[];
  /** Its person properties, which exceptions may name. */
  personProperties: readonly PropertyAccessDialogProperty[];
  propertyId: string;
  /** The database reads its properties and rows again under the saved rule. */
  onSaved?: () => void;
  onClose: () => void;
};

export type PropertyAccessShareRulesProps = {
  session: Session;
  workspaceId: string;
  pageId: string;
  /** One of the page's databases opened on its own, whose rules alone are read; none for the page's own. */
  databaseId?: string;
  disabled: boolean;
  /** The rules changed by this many, for "고급"'s count. */
  onCountChange: (delta: number) => void;
};

let attached: OrganizationModule | null = null;

export function attachOrganizationModule(module: OrganizationModule) {
  attached = module;
}

/** The attached organization module, or null in a core-only build. */
export function organizationModule(): OrganizationModule | null {
  return attached;
}
