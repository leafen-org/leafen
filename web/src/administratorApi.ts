import type {
  AdministratorAccountCleanup,
  AdministratorAccountCleanupAssignmentInput,
  AdministratorAccountCleanupCommitInput,
  AdministratorAccountCleanupStartInput,
  AdministratorAccountDevices,
  AdministratorAccountLeftBehind,
  AdministratorAccountBelongingInput,
  AdministratorAccountBelongings,
  AdministratorAccountDirectory,
  AdministratorAccountInput,
  AdministratorAccountMutation,
  AdministratorAccountMutationInput,
  AdministratorAccountPasswordInput,
  AdministratorAccountRoleInput,
  AdministratorAccountStateInput,
  AdministratorAuditLog,
  AdministratorBackupCurrentResult,
  AdministratorBackupInput,
  AdministratorBackupJobResult,
  AdministratorInstanceReportCurrentResult,
  AdministratorInstanceReportInput,
  AdministratorInstanceReportResult,
  AdministratorReplicaRestoreInput,
  AdministratorStandbyTakeoverInput,
  AdministratorReplicaResult,
  AdministratorServerMoveIn,
  AdministratorServerMoveOut,
  AdministratorServerResetInput,
  AdministratorServerResetPasskey,
  AdministratorServerResetState,
  AdministratorStandbyCode,
  AdministratorBackupRecoveryCode,
  AdministratorScheduledBackupInput,
  AdministratorScheduledBackupResult,
  AdministratorNetworkProxy,
  AdministratorNetworkProxyInput,
  AdministratorOutwardConnections,
  AdministratorOutwardConnectionsInput,
  AdministratorRequestLog,
  AdministratorRequestLogInput,
  AdministratorScheduledBackupSnapshotList,
  AdministratorSession,
  AdministratorSettings,
  AdministratorSettingsInput,
  AdministratorSMTPTestInput,
  AdministratorSMTPTestResult,
  AdministratorServerWorkspaceList,
  AdministratorServiceHeirList,
  AdministratorServiceList,
  AdministratorServiceWorkspaceList,
  AdministratorSetupInput,
  AdministratorSetupStatus,
} from "./administratorWire.generated";
import type { ServerVersion } from "@/components/admin/AdministratorServerBuild";
import type { CommercialLicense } from "@/lib/commercialLicense";
import type {
  SetupRestoreAgentBegun, SetupRestoreAgentOutside, SetupRestoreAgentSecrets, SetupRestoreAgentState,
  SetupRestoreChoice, SetupRestorePlace, SetupRestorePlaceInput, SetupRestoreUploaded, SetupRestoreProgress, SetupRestoreResult,
} from "./lib/setupRestore";
import type { AccountDeviceCode } from "./authWire.generated";
import { organizationOperations } from "./organizationWire.generated";
import { newId } from "./lib/ids";
import { REAUTH_HEADER } from "../../shared-web/src/reauth";
import type { Session } from "./types";

type JsonRequest = <T>(
  path: string,
  init?: RequestInit,
  session?: Session | null,
) => Promise<T>;

type ResponseRequest = (
  path: string,
  session: Session,
  init?: RequestInit,
) => Promise<Response>;

const administratorBackupPath = "/admin/backups";
const administratorReportPath = "/admin/reports";
const administratorAccountsPath = "/admin/accounts";
const administratorBackupJobPath = (jobId: string) =>
  `${administratorBackupPath}/${encodeURIComponent(jobId)}`;

export function createAdministratorApi(request: JsonRequest, requestBinaryResponse: ResponseRequest) {
  return {
    setupStatus: () => request<AdministratorSetupStatus>("/setup/status"),
    serverVersion: (session: Session, signal?: AbortSignal) => request<ServerVersion>("/admin/server-version", { signal }, session),
    commercialLicense: (session: Session, signal?: AbortSignal) => request<CommercialLicense>("/admin/commercial-license", { signal }, session),
    putCommercialLicense: (session: Session, content: string) => request<CommercialLicense>(
      "/admin/commercial-license", { method: "PUT", body: JSON.stringify({ content }) }, session,
    ),
    removeCommercialLicense: (session: Session) => request<CommercialLicense>("/admin/commercial-license", { method: "DELETE" }, session),
    checkCommercialLicense: (session: Session) => request<CommercialLicense>("/admin/commercial-license/check", { method: "POST" }, session),
    claimAdministrator: (input: AdministratorSetupInput) => request<AdministratorSession>(
      "/setup/claim", { method: "POST", body: JSON.stringify(input) },
    ),
    setupRestorePlace: (input: SetupRestorePlaceInput, signal?: AbortSignal) => request<SetupRestorePlace>(
      "/setup/restore/place", { method: "POST", body: JSON.stringify(input), signal },
    ),
    setupRestore: (input: SetupRestorePlaceInput & { choice: SetupRestoreChoice; takeOver?: boolean }) => request<SetupRestoreResult>(
      "/setup/restore", { method: "POST", body: JSON.stringify(input) },
    ),
    setupRestoreUpload: (input: { setupCode: string; name: string; bytes: number; modified: number }, signal?: AbortSignal) => request<SetupRestoreUploaded>(
      "/setup/restore/upload", { method: "POST", body: JSON.stringify(input), signal },
    ),
    setupRestoreUploadPart: (id: string, at: number, part: Blob, setupCode: string, signal?: AbortSignal) => request<SetupRestoreUploaded>(
      `/setup/restore/upload/${encodeURIComponent(id)}/${at}`,
      { method: "PUT", headers: { "content-type": "application/octet-stream", ...(setupCode ? { "leafen-setup-code": setupCode } : {}) }, body: part, signal },
    ),
    setupRestoreUploadEnd: (id: string, setupCode: string) => request<void>(
      `/setup/restore/upload/${encodeURIComponent(id)}`, { method: "DELETE", headers: setupCode ? { "leafen-setup-code": setupCode } : {} },
    ),
    setupRestoreProgress: (watch: string, signal?: AbortSignal) => request<SetupRestoreProgress>(
      "/setup/restore/progress", { method: "POST", body: JSON.stringify({ watch }), signal },
    ),
    setupRestoreSignIn: (pass: string) => request<AdministratorSession>(
      "/setup/restore/sign-in", { method: "POST", body: JSON.stringify({ pass }) },
    ),
    beginSetupRestoreAgent: (setupCode: string, outside: SetupRestoreAgentOutside) => request<SetupRestoreAgentBegun>(
      "/setup/restore/agent", { method: "POST", body: JSON.stringify({ setupCode, outside }) },
    ),
    setupRestoreAgentState: (setupCode: string, signal?: AbortSignal) => request<SetupRestoreAgentState>(
      "/setup/restore/agent/state", { method: "POST", body: JSON.stringify({ setupCode }), signal },
    ),
    typeSetupRestoreAgentSecrets: (setupCode: string, secrets: SetupRestoreAgentSecrets) => request<SetupRestoreAgentState>(
      "/setup/restore/agent/secrets", { method: "POST", body: JSON.stringify({ setupCode, ...secrets }) },
    ),
    endSetupRestoreAgent: (setupCode: string) => request<SetupRestoreAgentState>(
      "/setup/restore/agent/end", { method: "POST", body: JSON.stringify({ setupCode }) },
    ),
    administratorSettings: (session: Session, signal?: AbortSignal) =>
      request<AdministratorSettings>("/admin/settings", { signal }, session),
    saveAdministratorSettings: (session: Session, input: AdministratorSettingsInput, signal?: AbortSignal) =>
      request<AdministratorSettings>(
        "/admin/settings",
        { method: "PATCH", body: JSON.stringify(input), signal },
        session,
      ),
    setAdministratorProviderReturn: (session: Session, provider: "google" | "oidc", added: boolean) =>
      request<AdministratorSettings>(
        `/admin/auth-providers/${provider}/return`,
        { method: "POST", body: JSON.stringify({ added }) },
        session,
      ),
    listAdministratorAccounts: (
      session: Session,
      input: { query?: string; cursor?: string; authorityRevision?: number } = {},
      signal?: AbortSignal,
    ) => {
      const query = new URLSearchParams();
      if (input.query) query.set("query", input.query);
      if (input.cursor) query.set("cursor", input.cursor);
      if (input.authorityRevision) query.set("authorityRevision", String(input.authorityRevision));
      const suffix = query.size ? `?${query}` : "";
      return request<AdministratorAccountDirectory>(`${administratorAccountsPath}${suffix}`, { signal }, session);
    },
    administratorAccountBelongings: (session: Session, signal?: AbortSignal) =>
      request<AdministratorAccountBelongings>(`${administratorAccountsPath}/belongings`, { signal }, session),
    chooseAdministratorAccountBelongings: (session: Session, input: AdministratorAccountBelongingInput) =>
      request<AdministratorAccountBelongings>(`${administratorAccountsPath}/belongings`, { method: "POST", body: JSON.stringify(input) }, session),
    sendAdministratorSMTPTest: (session: Session, input: AdministratorSMTPTestInput, signal?: AbortSignal) =>
      request<AdministratorSMTPTestResult>(
        "/admin/settings/smtp-test",
        { method: "POST", body: JSON.stringify(input), signal },
        session,
      ),
    /** The server's services, one summary line each: whether it runs, how many people use it, what it stores. */
    administratorServices: (session: Session, signal?: AbortSignal) =>
      request<AdministratorServiceList>("/admin/services", { signal }, session),
    /** Turns a service on or off for the whole server; the server starts again on it by itself, or when the app's own is started again. */
    switchAdministratorService: (session: Session, service: string, on: boolean) =>
      request<AdministratorServiceList>(`/admin/services/${encodeURIComponent(service)}`, { method: "PUT", body: JSON.stringify({ on }) }, session),
    /** A service's workspaces, each with its primary owner, for the server's owner alone. */
    administratorServiceWorkspaces: (session: Session, service: string, signal?: AbortSignal) =>
      request<AdministratorServiceWorkspaceList>(`/admin/services/${encodeURIComponent(service)}/workspaces`, { signal }, session),
    /** Who one of them may be handed on to, by name. */
    administratorServiceHeirs: (session: Session, service: string, workspace: string, query: string, signal?: AbortSignal) =>
      request<AdministratorServiceHeirList>(
        `/admin/services/${encodeURIComponent(service)}/workspaces/${encodeURIComponent(workspace)}/heirs${query ? `?${new URLSearchParams({ query })}` : ""}`, { signal }, session),
    /** Makes one of them its primary owner, the person having shown again it is them (shared-web/src/reauth.ts). */
    handOnServiceWorkspace: (session: Session, service: string, workspace: string, newOwnerId: string, proof: string) =>
      request<AdministratorServiceWorkspaceList>(`/admin/services/${encodeURIComponent(service)}/workspaces/${encodeURIComponent(workspace)}/owner`,
        { method: "PUT", body: JSON.stringify({ newOwnerId }), headers: { [REAUTH_HEADER]: proof } }, session),
    /** Starts the server again where a service's switch waits for it. */
    restartForServiceSwitches: (session: Session) =>
      request<{ restarting: boolean }>("/admin/services/restart", { method: "POST", body: "{}" }, session),
    /** An organization's workspaces, for its owner and admins: found by name or owner, or one read again by its ID. */
    organizationWorkspaceDirectory: (
      session: Session, organizationId: string, input: { query?: string; cursor?: string; id?: string } = {}, signal?: AbortSignal,
    ) => {
      const query = new URLSearchParams();
      if (input.query) query.set("query", input.query);
      if (input.cursor) query.set("cursor", input.cursor);
      // One workspace's row, read again after something there is removed.
      if (input.id) query.set("id", input.id);
      const suffix = query.size ? `?${query}` : "";
      return request<AdministratorServerWorkspaceList>(
        `${organizationOperations.workspaceDirectory.path.replace("{organizationId}", encodeURIComponent(organizationId))}${suffix}`,
        { method: organizationOperations.workspaceDirectory.method, signal }, session);
    },
    administratorAuditLog: (
      session: Session, input: { kind?: string; cursor?: string } = {}, signal?: AbortSignal,
    ) => {
      const query = new URLSearchParams();
      if (input.kind) query.set("kind", input.kind);
      if (input.cursor) query.set("cursor", input.cursor);
      const suffix = query.size ? `?${query}` : "";
      return request<AdministratorAuditLog>(`/admin/audit${suffix}`, { signal }, session);
    },
    createAdministratorAccount: (session: Session, input: AdministratorAccountInput, signal?: AbortSignal) =>
      request<AdministratorAccountMutation>(
        administratorAccountsPath,
        { method: "POST", body: JSON.stringify(input), signal },
        session,
      ),
    resetAdministratorAccountPassword: (
      session: Session, accountId: string, input: AdministratorAccountPasswordInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/password`,
      { method: "PUT", body: JSON.stringify(input), signal }, session,
    ),
    // A one-time code that signs one device in to the account (administrator_device_codes.go).
    createAdministratorDeviceCode: (session: Session, accountId: string, signal?: AbortSignal) =>
      request<AccountDeviceCode>(
        `${administratorAccountsPath}/${encodeURIComponent(accountId)}/device-codes`,
        { method: "POST", signal }, session,
      ),
    setAdministratorAccountState: (
      session: Session, accountId: string, input: AdministratorAccountStateInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/state`,
      { method: "PATCH", body: JSON.stringify(input), signal }, session,
    ),
    setAdministratorAccountRole: (
      session: Session, accountId: string, input: AdministratorAccountRoleInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/administrator`,
      { method: "PUT", body: JSON.stringify(input), signal }, session,
    ),
    // The server's owner hands the seat to another administrator (internal/app/administrator_account_role.go).
    handOnServerOwnership: (
      session: Session, accountId: string, input: AdministratorAccountMutationInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/owner`,
      { method: "PUT", body: JSON.stringify(input), signal }, session,
    ),
    revokeAdministratorAccountSessions: (
      session: Session, accountId: string, input: AdministratorAccountMutationInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/sessions/revoke`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    // Its person lost the authenticator (internal/app/administrator_account_two_step.go).
    turnOffAdministratorAccountTwoStep: (
      session: Session, accountId: string, input: AdministratorAccountMutationInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/two-step`,
      { method: "DELETE", body: JSON.stringify(input), signal }, session,
    ),
    // How an account came in and its devices (account_joins.go).
    readAdministratorAccountDevices: (session: Session, accountId: string, signal?: AbortSignal) =>
      request<AdministratorAccountDevices>(`${administratorAccountsPath}/${encodeURIComponent(accountId)}/devices`, { signal }, session),
    /** How many private pages nobody but this account opens, wherever they are. */
    readAdministratorAccountLeftBehind: (session: Session, accountId: string, signal?: AbortSignal) =>
      request<AdministratorAccountLeftBehind>(`${administratorAccountsPath}/${encodeURIComponent(accountId)}/left-behind`, { signal }, session),
    revokeAdministratorAccountSession: (
      session: Session, accountId: string, sessionId: string, input: AdministratorAccountMutationInput, signal?: AbortSignal,
    ) => request<AdministratorAccountMutation>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/sessions/${encodeURIComponent(sessionId)}/revoke`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    startAdministratorAccountCleanup: (
      session: Session, accountId: string, input: AdministratorAccountCleanupStartInput, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    administratorAccountCleanup: (
      session: Session, accountId: string, jobId: string, cursor?: string, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup/${encodeURIComponent(jobId)}${cursor ? `?cursor=${encodeURIComponent(cursor)}` : ""}`,
      { signal }, session,
    ),
    assignAdministratorAccountCleanupSuccessors: (
      session: Session, accountId: string, jobId: string,
      input: AdministratorAccountCleanupAssignmentInput, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup/${encodeURIComponent(jobId)}/assignments`,
      { method: "PATCH", body: JSON.stringify(input), signal }, session,
    ),
    commitAdministratorAccountCleanup: (
      session: Session, accountId: string, jobId: string,
      input: AdministratorAccountCleanupCommitInput, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup/${encodeURIComponent(jobId)}/commit`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    cancelAdministratorAccountCleanup: (
      session: Session, accountId: string, jobId: string,
      input: AdministratorAccountCleanupCommitInput, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup/${encodeURIComponent(jobId)}/cancel`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    retryAdministratorAccountCleanup: (
      session: Session, accountId: string, jobId: string,
      input: AdministratorAccountCleanupCommitInput, signal?: AbortSignal,
    ) => request<AdministratorAccountCleanup>(
      `${administratorAccountsPath}/${encodeURIComponent(accountId)}/cleanup/${encodeURIComponent(jobId)}/retry`,
      { method: "POST", body: JSON.stringify(input), signal }, session,
    ),
    currentAdministratorReport: (session: Session, signal?: AbortSignal) =>
      request<AdministratorInstanceReportCurrentResult>(
        `${administratorReportPath}/current`, { signal }, session,
      ),
    refreshAdministratorReport: (session: Session, input: AdministratorInstanceReportInput, signal?: AbortSignal) =>
      request<AdministratorInstanceReportResult>(
        administratorReportPath,
        { method: "POST", body: JSON.stringify(input), signal },
        session,
      ),
    createAdministratorBackup: (session: Session, input: AdministratorBackupInput, signal?: AbortSignal) =>
      request<AdministratorBackupJobResult>(
        administratorBackupPath,
        { method: "POST", body: JSON.stringify(input), signal },
        session,
      ),
    currentAdministratorBackup: (session: Session, signal?: AbortSignal) =>
      request<AdministratorBackupCurrentResult>(
        `${administratorBackupPath}/current`, { signal }, session,
      ),
    administratorBackup: (session: Session, jobId: string, signal?: AbortSignal) =>
      request<AdministratorBackupJobResult>(
        administratorBackupJobPath(jobId), { signal }, session,
      ),
    retryAdministratorBackup: (session: Session, jobId: string, signal?: AbortSignal) =>
      request<AdministratorBackupJobResult>(
        `${administratorBackupJobPath(jobId)}/retry`, { method: "POST", signal }, session,
      ),
    cancelAdministratorBackup: (session: Session, jobId: string, signal?: AbortSignal) =>
      request<AdministratorBackupJobResult>(
        `${administratorBackupJobPath(jobId)}/cancel`, { method: "POST", signal }, session,
      ),
    downloadAdministratorBackup: (session: Session, jobId: string, signal?: AbortSignal) =>
      requestBinaryResponse(
        `${administratorBackupJobPath(jobId)}/download`, session, { signal },
      ),
    requestLog: (session: Session, signal?: AbortSignal) =>
      request<AdministratorRequestLog>("/admin/request-log", { signal }, session),
    saveRequestLog: (session: Session, input: AdministratorRequestLogInput, signal?: AbortSignal) =>
      request<AdministratorRequestLog>("/admin/request-log", { method: "PUT", body: JSON.stringify(input), signal }, session),
    networkProxy: (session: Session, signal?: AbortSignal) =>
      request<AdministratorNetworkProxy>("/admin/network-proxy", { signal }, session),
    saveNetworkProxy: (session: Session, input: AdministratorNetworkProxyInput, signal?: AbortSignal) =>
      request<AdministratorNetworkProxy>("/admin/network-proxy", { method: "PUT", body: JSON.stringify(input), signal }, session),
    outwardConnections: (session: Session, signal?: AbortSignal) =>
      request<AdministratorOutwardConnections>("/admin/outward-connections", { signal }, session),
    saveOutwardConnections: (session: Session, input: AdministratorOutwardConnectionsInput, signal?: AbortSignal) =>
      request<AdministratorOutwardConnections>("/admin/outward-connections", { method: "PUT", body: JSON.stringify(input), signal }, session),
    scheduledBackup: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/schedule`, { signal }, session),
    saveScheduledBackup: (session: Session, input: AdministratorScheduledBackupInput, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule`,
        { method: "PUT", body: JSON.stringify(input), signal },
        session,
      ),
    runScheduledBackup: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/run`, { method: "POST", signal }, session,
      ),
    dismissScheduledBackupSuggestion: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/suggestion/dismiss`, { method: "POST", signal }, session,
      ),
    scheduledBackupSnapshots: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupSnapshotList>(`${administratorBackupPath}/schedule/snapshots`, { signal }, session),
    restoreScheduledBackup: (session: Session, snapshot: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore`,
        { method: "POST", body: JSON.stringify({ snapshot, requestId: newId() }), signal },
        session,
      ),
    // One service's data alone, from a backup that holds it.
    restoreServiceFromBackup: (session: Session, snapshot: string, service: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore/service`, { method: "POST", body: JSON.stringify({ snapshot, service }), signal }, session,
      ),
    cancelScheduledBackupRestore: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore`, { method: "DELETE", signal }, session,
      ),
    undoScheduledBackupRestore: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore/undo`, { method: "POST", body: "{}", signal }, session,
      ),
    deleteRestoreKept: (session: Session, folder: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore/kept/${encodeURIComponent(folder)}`, { method: "DELETE", signal }, session,
      ),
    restartForScheduledBackupRestore: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/schedule/restore/restart`, { method: "POST", body: "{}", signal }, session,
      ),
    thisComputerFolders: (session: Session, computer: string, signal?: AbortSignal) =>
      request<{ chooses: boolean; cloudFolders: { service: string; account: string; path: string }[] }>(
        `${administratorBackupPath}/this-computer?computer=${encodeURIComponent(computer)}`, { signal }, session,
      ),
    chooseThisComputerFolder: (session: Session, computer: string, title: string, signal?: AbortSignal) =>
      request<{ folder: string }>(
        `${administratorBackupPath}/this-computer/folder`, { method: "POST", body: JSON.stringify({ computer, title }), signal }, session,
      ),
    saveReplication: (session: Session, enabled: boolean, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/replication`, { method: "PUT", body: JSON.stringify({ enabled }), signal }, session,
      ),
    keepServerApart: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/replication/apart`, { method: "POST", body: "{}", signal }, session,
      ),
    backupReplica: (session: Session, signal?: AbortSignal) =>
      request<AdministratorReplicaResult>(`${administratorBackupPath}/replica`, { signal }, session),
    /** A new recovery code, which opens nothing until keepBackupRecoveryCode says it is kept. */
    createBackupRecoveryCode: (session: Session, signal?: AbortSignal) =>
      request<AdministratorBackupRecoveryCode>(
        `${administratorBackupPath}/protection/code`, { method: "POST", body: JSON.stringify({ whenKept: true }), signal }, session,
      ),
    keepBackupRecoveryCode: (session: Session, codeReceipt: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/protection/code/keep`, { method: "POST", body: JSON.stringify({ codeReceipt }), signal }, session,
      ),
    setBackupPassword: (session: Session, password: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/protection/password`, { method: "PUT", body: JSON.stringify({ password }), signal }, session,
      ),
    dropBackupProtection: (session: Session, way: "code" | "password", signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/protection/${way}`, { method: "DELETE", signal }, session),
    openBackups: (session: Session, secret: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/protection/open`, { method: "POST", body: JSON.stringify({ secret }), signal }, session,
      ),
    writeBackupsHere: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/protection/write-here`, { method: "POST", body: "{}", signal }, session),
    createStandbyCode: (session: Session, signal?: AbortSignal) =>
      request<AdministratorStandbyCode>(`${administratorBackupPath}/standby/code`, { method: "POST", body: "{}", signal }, session),
    dismissStandby: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/standby`, { method: "DELETE", signal }, session),
    joinAsStandby: (session: Session, code: string, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/standby/join`, { method: "PUT", body: JSON.stringify({ code }), signal }, session,
      ),
    leaveStandby: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/standby/join`, { method: "DELETE", signal }, session),
    setStandbyAutoTakeover: (session: Session, enabled: boolean, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(
        `${administratorBackupPath}/standby/auto`, { method: "PUT", body: JSON.stringify({ enabled }), signal }, session,
      ),
    takeOverNow: (session: Session, input: AdministratorStandbyTakeoverInput = {}, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/standby/takeover`, { method: "POST", body: JSON.stringify(input), signal }, session),
    // Moving a whole server to another (server_move.go).
    serverMoveIn: (session: Session, signal?: AbortSignal) =>
      request<AdministratorServerMoveIn>("/admin/server-move/in", { method: "GET", signal }, session),
    openServerMoveIn: (session: Session) =>
      request<AdministratorServerMoveIn>("/admin/server-move/in", { method: "POST", body: "{}" }, session),
    closeServerMoveIn: (session: Session) =>
      request<AdministratorServerMoveIn>("/admin/server-move/in", { method: "DELETE" }, session),
    serverMoveOut: (session: Session, signal?: AbortSignal) =>
      request<AdministratorServerMoveOut>("/admin/server-move/out", { method: "GET", signal }, session),
    startServerMoveOut: (session: Session, code: string) =>
      request<AdministratorServerMoveOut>("/admin/server-move/out", { method: "POST", body: JSON.stringify({ code }) }, session),
    cancelServerMoveOut: (session: Session) =>
      request<AdministratorServerMoveOut>("/admin/server-move/out", { method: "DELETE" }, session),
    restoreReplica: (session: Session, input: AdministratorReplicaRestoreInput = {}, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>(`${administratorBackupPath}/replica/restore`,
        { method: "POST", body: JSON.stringify(input), signal }, session),
    serverReset: (session: Session, signal?: AbortSignal) =>
      request<AdministratorServerResetState>("/admin/server-reset", { signal }, session),
    beginServerResetPasskey: (session: Session, signal?: AbortSignal) =>
      request<AdministratorServerResetPasskey>("/admin/server-reset/passkey", { method: "POST", body: "{}", signal }, session),
    resetServer: (session: Session, input: AdministratorServerResetInput, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>("/admin/server-reset", { method: "POST", body: JSON.stringify(input), signal }, session),
    restoreServerResetBackup: (session: Session, signal?: AbortSignal) =>
      request<AdministratorScheduledBackupResult>("/admin/server-reset/backup/restore", { method: "POST", body: "{}", signal }, session),
  };
}
