import { triggerBrowserFileDownload } from "./browserFileDownload";
import type {
  AuditRetentionPolicy,
  AuditRetentionUpdateInput,
} from "@/enterpriseAuditRetentionWire.generated";
import type {
  DLPPolicy,
  DLPPolicyInput,
} from "@/enterpriseDLPWire.generated";
import type {
  LegalHold,
  LegalHoldCreateInput,
  LegalHoldDetail,
  LegalHoldScopeChangeInput,
} from "@/enterpriseLegalHoldWire.generated";
import type {
  MCPGovernanceApprovedClientInput,
  MCPGovernancePolicy,
  MCPGovernancePolicyInput,
  MCPGovernanceRenameClientInput,
} from "@/enterpriseMCPGovernanceWire.generated";
import type {
  SAMLConfigurationInput,
  SAMLDomain,
  SAMLProvider,
} from "@/enterpriseSAMLWire.generated";
import type {
  SCIMConfiguration,
  SCIMConfigurationInput,
  SCIMTokenCreateInput,
  SCIMTokenCreation,
} from "@/enterpriseSCIMWire.generated";
import type {
  OrganizationAuditExport,
  OrganizationAuditExportCreateInput,
} from "@/organizationAuditWire.generated";
import type {
  OrganizationDiscoveryExport,
  OrganizationDiscoveryExportCreateInput,
} from "@/organizationDiscoveryWire.generated";
import type {
  OrganizationSharingSecurityPolicy,
  OrganizationSharingSecurityPolicyUpdateInput,
} from "@/organizationWire.generated";

export interface EnterpriseWorkspaceOption {
  id: string;
  name: string;
}

/**
 * An SSO connection's SAML sign-in, as the server's single sign-on section
 * shows it: its provider and the domains it signs in.
 */
export type SAMLManagementSnapshot = {
  provider: SAMLProvider | null;
  domains: SAMLDomain[];
};

/** What an SSO connection's SAML and SCIM settings show (ConnectionSAMLLogin, EnterpriseScimProvisioning). */
export interface EnterpriseIdentitySnapshot {
  snapshotIdentity: string;
  saml: SAMLManagementSnapshot;
  scim: SCIMConfiguration;
}

/** The SAML and SCIM settings of an SSO connection, the context's organizationId naming the connection. */
export interface EnterpriseIdentityService {
  /** Saves what the change names; what it leaves out stays as the login has it. */
  updateSAML(
    context: EnterpriseOperationContext,
    input: Partial<SAMLConfigurationInput>,
  ): Promise<SAMLManagementSnapshot>;
  /** After the server's address changed, says the identity provider has the new values, or takes it back. */
  setSAMLServiceReturn(
    context: EnterpriseOperationContext,
    added: boolean,
  ): Promise<SAMLManagementSnapshot>;
  updateSCIM(
    context: EnterpriseOperationContext,
    input: SCIMConfigurationInput,
  ): Promise<SCIMConfiguration>;
  createSCIMToken(
    context: EnterpriseOperationContext,
    input: SCIMTokenCreateInput,
  ): Promise<{ configuration: SCIMConfiguration; token: SCIMTokenCreation }>;
  revokeSCIMToken(
    context: EnterpriseOperationContext,
    tokenId: string,
  ): Promise<SCIMConfiguration>;
}

export interface EnterpriseSettingsSnapshot {
  snapshotIdentity: string;
  dlp: DLPPolicy;
  mcpPolicies: Readonly<Record<string, MCPGovernancePolicy | undefined>>;
  auditRetention: AuditRetentionPolicy;
  legalHolds: readonly LegalHold[];
  sharingSecurity: OrganizationSharingSecurityPolicy;
  auditExports: readonly OrganizationAuditExport[];
  discoveryExports: readonly OrganizationDiscoveryExport[];
  workspaces: readonly EnterpriseWorkspaceOption[];
  /** The workspace whose settings are open, which "현재" marks. */
  currentWorkspaceId: string;
  memberUserIds: readonly string[];
}

/**
 * The organization module's part of the snapshot, with what tells one read
 * of it from another.
 */
export type EnterpriseModuleSnapshot = Omit<EnterpriseSettingsSnapshot, "snapshotIdentity" | "sharingSecurity" | "workspaces" | "currentWorkspaceId" | "memberUserIds"> & {
  identity: unknown;
};

export interface EnterpriseOperationContext {
  sessionIdentity: string;
  organizationId: string;
  requestGeneration: number;
  snapshotIdentity: string;
  signal: AbortSignal;
}

export type EnterpriseCurrentContext = (
  context: EnterpriseOperationContext,
) => boolean;

export interface EnterpriseDownload<T> {
  record: T;
  filename: string;
  content: string;
  contentType: string;
}

/**
 * An evidence export's archive, a document to read and the people's names
 * beside the items: how many items it has, and how many blocks it hasn't the
 * words of. A search nothing matched has no archive.
 */
export interface EnterpriseDiscoveryDownload {
  record: OrganizationDiscoveryExport;
  filename: string;
  file: Blob | null;
  items: number;
  unreadBlocks: number;
}

export interface EnterpriseSettingsService {
  readMCPPolicy(
    context: EnterpriseOperationContext,
    workspaceId: string,
  ): Promise<MCPGovernancePolicy>;
  updateMCPPolicy(
    context: EnterpriseOperationContext,
    workspaceId: string,
    input: MCPGovernancePolicyInput,
  ): Promise<MCPGovernancePolicy>;
  approveMCPClient(
    context: EnterpriseOperationContext,
    workspaceId: string,
    input: MCPGovernanceApprovedClientInput,
  ): Promise<MCPGovernancePolicy>;
  renameMCPClient(
    context: EnterpriseOperationContext,
    workspaceId: string,
    clientId: string,
    input: MCPGovernanceRenameClientInput,
  ): Promise<MCPGovernancePolicy>;
  removeMCPClient(
    context: EnterpriseOperationContext,
    workspaceId: string,
    clientId: string,
  ): Promise<MCPGovernancePolicy>;
  readDLP(context: EnterpriseOperationContext): Promise<DLPPolicy>;
  updateDLP(
    context: EnterpriseOperationContext,
    input: DLPPolicyInput,
  ): Promise<DLPPolicy>;
  updateAuditRetention(
    context: EnterpriseOperationContext,
    input: AuditRetentionUpdateInput,
  ): Promise<AuditRetentionPolicy>;
  exportAudit(
    context: EnterpriseOperationContext,
    input: Omit<OrganizationAuditExportCreateInput, "mutationId">,
  ): Promise<EnterpriseDownload<OrganizationAuditExport>>;
  exportDiscovery(
    context: EnterpriseOperationContext,
    input: Omit<OrganizationDiscoveryExportCreateInput, "mutationId">,
  ): Promise<EnterpriseDiscoveryDownload>;
  createLegalHold(
    context: EnterpriseOperationContext,
    input: Omit<LegalHoldCreateInput, "mutationId">,
  ): Promise<readonly LegalHold[]>;
  releaseLegalHold(
    context: EnterpriseOperationContext,
    legalHoldId: string,
  ): Promise<readonly LegalHold[]>;
  /** What a hold covers by name, and who made and released it. */
  readLegalHold(
    context: EnterpriseOperationContext,
    legalHoldId: string,
  ): Promise<LegalHoldDetail>;
  changeLegalHoldScope(
    context: EnterpriseOperationContext,
    legalHoldId: string,
    input: LegalHoldScopeChangeInput,
  ): Promise<LegalHoldDetail>;
  readSharingSecurity(context: EnterpriseOperationContext): Promise<OrganizationSharingSecurityPolicy>;
  updateSharingSecurity(
    context: EnterpriseOperationContext,
    input: Omit<OrganizationSharingSecurityPolicyUpdateInput, "requestId">,
  ): Promise<OrganizationSharingSecurityPolicy>;
  writeClipboard(value: string): Promise<void>;
}

export type EnterpriseActionRunner = <T>(
  key: string,
  operation: (context: EnterpriseOperationContext) => Promise<T>,
) => Promise<T | undefined>;

export type EnterpriseSingleFlight = <T>(
  key: string,
  operation: () => Promise<T>,
) => Promise<T>;

export function createEnterpriseSingleFlight(): EnterpriseSingleFlight {
  const inFlight = new Map<string, Promise<unknown>>();
  return <T>(key: string, operation: () => Promise<T>) => {
    const existing = inFlight.get(key);
    if (existing) return existing as Promise<T>;
    const task = Promise.resolve().then(operation).finally(() => {
      if (inFlight.get(key) === task) inFlight.delete(key);
    });
    inFlight.set(key, task);
    return task;
  };
}

export function enterpriseOperationContext(
  context: EnterpriseOperationContext,
): EnterpriseOperationContext {
  return { ...context };
}

function enterpriseOperationError(message: string): Error {
  const error = new Error(message);
  error.name = "AbortError";
  return error;
}

function assertEnterpriseOperationCurrent(
  context: EnterpriseOperationContext,
  isCurrent: EnterpriseCurrentContext,
) {
  if (context.signal.aborted) {
    throw enterpriseOperationError("aborted enterprise settings operation");
  }
  if (!isCurrent(context)) {
    throw enterpriseOperationError("obsolete enterprise settings operation");
  }
}

export async function runEnterpriseOperation<T>(
  context: EnterpriseOperationContext,
  isCurrent: EnterpriseCurrentContext,
  operation: (context: EnterpriseOperationContext) => Promise<T>,
): Promise<T> {
  assertEnterpriseOperationCurrent(context, isCurrent);
  const result = await operation(context);
  assertEnterpriseOperationCurrent(context, isCurrent);
  return result;
}

/** One entry on each line, as the form says: a comma belongs to its entry (2026-12-02: a term with commas was saved as its pieces). */
export function enterpriseSplitLines(value: string): string[] {
  return Array.from(new Set(
    value.split(/\r?\n/u).map((entry) => entry.trim()).filter(Boolean),
  ));
}

export function enterpriseDownloadText(download: EnterpriseDownload<unknown>) {
  return enterpriseDownloadFile(new Blob([download.content], { type: download.contentType }), download.filename);
}

export function enterpriseDownloadFile(file: Blob, filename: string) {
  return triggerBrowserFileDownload(file, filename, { revokeAfterMs: 60_000 });
}

/** The organization module's part of the enterprise controls' changes. */
export type EnterpriseModuleService = Omit<EnterpriseSettingsService, "readSharingSecurity" | "updateSharingSecurity" | "writeClipboard">;
