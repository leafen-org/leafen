import { useEffect, useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import { organizationModule } from "@/lib/organizationModule";
import { NotionAdminApiPanel } from "@/components/NotionAdminApiPanel";
import type { Session, Workspace } from "@/types";
import { DeveloperSettingsSection } from "./DeveloperSettingsSection";
import { EmojiSettingsSection } from "./EmojiSettingsSection";
import { SidebarPresetsSection } from "./SidebarPresetsSection";
import { PublicPagesSection } from "./PublicPagesSection";
import { VerifiedPagesSection } from "./VerifiedPagesSection";
import { WorkspaceConnectionsSection } from "./WorkspaceConnectionsSection";
import { WorkspaceAIConnections } from "./WorkspaceAIConnections";
import { WorkspaceAnalyticsSection } from "./WorkspaceAnalyticsSection";
import { WorkspaceSettingsOverview } from "./WorkspaceSettingsOverview";
import { WorkspaceMemberGeneral } from "./WorkspaceMemberGeneral";
import { WorkspacePeopleSection } from "./WorkspacePeopleSection";
import { WorkspaceOrganizationSettings } from "./WorkspaceOrganizationSettings";
import { WorkspaceUsageReport } from "./WorkspaceUsageReport";
import { WorkspaceContentSection } from "./WorkspaceContentSection";
import { WorkspaceTeamspacesSection } from "./WorkspaceTeamspacesSection";
import { openSecurityAtMembers, WorkspaceSharingSecurity } from "./WorkspaceSharingSecurity";
import { AUDIT_LOG_PART, WorkspaceOrganizationAudit } from "./WorkspaceOrganizationAudit";
import { WorkspaceRequestsSection } from "./WorkspaceRequestsSection";
import { WorkspaceServerAdministratorLog } from "./WorkspaceServerAdministratorLog";
import { useWorkspaceEnterpriseSettings } from "./useWorkspaceEnterpriseSettings";
import { organizationStanding, useWorkspaceOrganizationSettings } from "./useWorkspaceOrganizationSettings";
import { styles } from "./workspaceSettingsOverviewStyles";
import { ListNotice } from "./SettingsRowNotice";
import { WorkspaceDeletedPages } from "./WorkspaceDeletedPages";
import { canManageWorkspace } from "./workspaceSettingsPageModel";
import type { OrganizationParts, SettingsSection } from "./settingsWindowModel";
import { openServerAdmin, serverAdminSections } from "@/components/serverAdmin/serverAdminModel";
import { requestSettingsWindow } from "./settingsWindowRequest";
import { appSettingsRow } from "./WorkspaceAppRoleButton";
import { useOrganizationAppsManaged } from "@/lib/organizationAdministration";

// The workspace's sections of the settings window: what the person may see
// of them, read once the window is open, and each section's content.

export type WorkspaceSettingsAccess = ReturnType<typeof useWorkspaceSettingsAccess>;

export function useWorkspaceSettingsAccess({
  section,
  session,
  workspace,
  workspaces,
}: {
  section: SettingsSection;
  session: Session;
  workspace: Workspace;
  workspaces: Workspace[];
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const enterprise = useWorkspaceEnterpriseSettings({
    view: section,
    // 요청's "제어" shows the security settings' rows of who invites whom.
    active: section === "enterprise" || section === "sharing-security" || section === "identity" || section === "requests",
    errorFallback: t("errLoadOrganization"),
    session,
    workspace,
    workspaces,
  });
  const organizationSettings = useWorkspaceOrganizationSettings({
    // Security reads it for whether the person owns the organization.
    active: section === "organization" || section === "identity" || section === "sharing-security",
    view: section,
    errorFallback: t("errLoadOrganization"),
    changeFallback: t("errChangeOrganization"),
    session,
    workspace,
  });
  const capabilities = organizationSettings.organization?.capabilities;
  // A role given or taken elsewhere, which the organization's settings notice (useWorkspaceOrganizationSettings), is read
  // again for 보안 and 신원 too: once for each standing, whatever that read then answers.
  const standing = organizationStanding(organizationSettings.organization);
  const standingFollowed = useRef("");
  useEffect(() => {
    if (!standing || enterprise.loading || standingFollowed.current === standing) return;
    standingFollowed.current = standing;
    if (organizationStanding(enterprise.organization) !== standing) enterprise.refresh();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- as the standing or the read moves, not at each draw
  }, [standing, enterprise.loading]);
  const workspaceOwner = canManageWorkspace(workspace);
  // The person reads the organization's settings by an admin role only with
  // something of them to show: an IT admin's role covers none of its parts
  // (2026-11-05: the item opened on a bare title). A workspace's owner always
  // has its lines of the audit log (WorkspaceOrganizationAudit).
  // Its owner and every admin role also see its workspaces and the apps it uses (WorkspaceOrganizationSettings' tabs),
  // an IT admin's role among them: it turns the organization's apps on and off.
  const directory = organizationSettings.canReadSettings && Boolean(organizationSettings.organization
    && (organizationSettings.organization.role === "owner" || organizationSettings.organization.adminRoles.length > 0));
  const organizationAdmin = organizationSettings.canReadSettings && Boolean(capabilities?.canManagePeople
    || capabilities?.canManageRoles || capabilities?.canViewAuditLog || capabilities?.canViewAnalytics || directory);
  // What 조직 shows, as WorkspaceOrganizationSettings draws it; its line and its search follow it.
  const organizationParts: OrganizationParts | null = organizationSettings.organization ? {
    admin: organizationAdmin, name: organizationSettings.canReadSettings, owner: Boolean(capabilities?.canManageRoles),
    people: Boolean(capabilities?.canManagePeople), roles: Boolean(capabilities?.canManageRoles && organizationModule()?.AdminRoles),
    audit: capabilities?.canViewAuditLog ? "organization" : workspaceOwner ? "workspace" : null, analytics: Boolean(capabilities?.canViewAnalytics),
    directory,
  } : null;
  return {
    canManage: workspaceOwner,
    canViewEnterprise: enterprise.organization ? enterprise.canViewEnterprise : null,
    enterpriseItems: { security: enterprise.areas.security, identity: enterprise.areas.identity,
      owner: enterprise.organization?.capabilities?.canManageRoles === true, organization: enterprise.organization?.name ?? "" },
    // Read, and the person in none: nothing of it is theirs.
    canReadOrganization: organizationParts ? workspaceOwner || organizationAdmin
      : organizationSettings.loading || organizationSettings.error ? null : false,
    organizationParts,
    // 사용량's organization rows, as WorkspaceUsageReport reads them.
    organizationBilling: capabilities?.canManageBilling === true,
    // Whether the person reads the organization's audit log from here — all
    // of it, or as the workspace's owner its lines; null while that is read.
    organizationAudit: organizationParts ? organizationParts.audit !== null : null,
    enterprise,
    organizationSettings,
  };
}

export function WorkspaceSettingsContent({
  section,
  access,
  inviteAsked,
  requestsTab = false,
  session,
  workspace,
  workspaces,
  onWorkspaceChange,
  onWorkspaceDeleted,
  onWorkspaceLeft,
  onWorkspaceRefresh,
  onSelectSection,
  onOpenPage,
  onNavigate,
  serverAdministrator = false,
  part,
  appRow,
}: {
  section: SettingsSection;
  access: WorkspaceSettingsAccess;
  /** The ask the people section opens its invitation form by, the same object while it is the same ask; null for none. */
  inviteAsked: object | null;
  /** The people section opens at its "요청" tab, a wider touch screen's (WorkspacePeopleSection). */
  requestsTab?: boolean;
  session: Session;
  workspace: Workspace;
  workspaces: Workspace[];
  onWorkspaceChange: (workspace: Workspace) => void;
  onWorkspaceDeleted: (workspaceId: string) => void | Promise<void>;
  onWorkspaceLeft: () => Promise<void>;
  onWorkspaceRefresh: () => Promise<void>;
  /** Opens another section of the settings window, at a row lit (settingsFoundRow.ts). */
  onSelectSection?: (section: SettingsSection, rows?: string[]) => void;
  /** Closes the settings window on a page. */
  onOpenPage?: (pageId: string) => void;
  /** Closes the settings window on another of the app's addresses. */
  onNavigate?: (path: string) => void;
  /** The person administers the server, whose apps they install. */
  serverAdministrator?: boolean;
  /** The part of the section a link opens at (조직's Workspaces or Apps choose their tab). */
  part?: string;
  /** The app whose row 조직's Apps opens at. */
  appRow?: string;
}) {
  const { t } = useTranslation("workspaceSettingsDialog");
  const adminRequiredId = useId();
  const { canManage, enterprise, organizationSettings } = access;
  const enterpriseSection = section === "enterprise" || section === "sharing-security";
  // Who may use an app-managed workspace's app: the organization's own page plugins for its owner and IT admins, who change
  // it there, else the server's app catalog for its administrators. Requests for apps are the catalog's, whose administrators
  // install them. Neither while whether they change the organization's isn't known: a read that failed is no answer.
  const managesApps = useOrganizationAppsManaged(session, workspace.organizationId);
  const openApps = managesApps === true && onSelectSection
    ? () => requestSettingsWindow({ section: "organization", part: "apps" })
    : managesApps === false && serverAdministrator && onSelectSection
      ? () => requestSettingsWindow({ section: "server-apps", part: "installed" }) : undefined;
  // The enterprise controls are the organization module's; the Admin API's
  // tokens, which are the core's, show within them or on their own.
  const EnterprisePanel = organizationModule()?.enterprise?.Panel;
  const adminPanel = (
    <NotionAdminApiPanel
      organizationId={workspace.organizationId}
      canManageSecurity={enterprise.areas.adminTokens}
      bounds={enterprise.notionAdmin.bounds}
      service={enterprise.notionAdmin.service}
    />
  );
  const enterprisePanel = (view: "identity" | "governance") => !enterprise.snapshot ? null : EnterprisePanel ? (
    <EnterprisePanel
      areas={enterprise.areas}
      isCurrent={enterprise.isCurrent}
      adminPanel={adminPanel}
      organizationId={workspace.organizationId}
      requestGeneration={enterprise.requestGeneration}
      service={enterprise.service}
      sessionIdentity={enterprise.sessionIdentity}
      signal={enterprise.signal}
      snapshot={enterprise.snapshot}
      view={view}
      session={session}
      onOpenAuditLog={onSelectSection ? () => requestSettingsWindow({ section: "organization", part: AUDIT_LOG_PART }) : undefined}
    />
  ) : view === "governance" ? <section className={styles.section}>{adminPanel}</section> : null;
  const notice = (text: string, busy = false) => (
    <section className={styles.section} aria-busy={busy || undefined}>
      <div className={styles.notice} data-tone={busy ? "neutral" : undefined}>{text}</div>
    </section>
  );
  // The organization could not be read: what failed, with a way to read it again.
  const failed = (text: string, onRetry: () => void) => (
    <section className={styles.section}>
      <ListNotice role="alert" onRetry={onRetry} data-organization-read-failed>{text}</ListNotice>
    </section>
  );

  let content;
  if (section === "identity") {
    // "신원": domains and who may create workspaces
    // with them, managed users, SAML SSO, the enterprise-managed connections,
    // SCIM, and the IDs they're set up with.
    const organization = organizationSettings.snapshot;
    // Domains and managed users are the organization module's.
    const { IdentityDomains, ManagedUsers } = organizationModule() ?? {};
    content = (
      <div data-workspace-identity>
        {IdentityDomains ? (
          <section className={styles.section} role="region" aria-label={t("identityDomainsTitle")}>
            <div className={styles.sectionTitle}>{t("identityDomainsTitle")}</div>
            {organization ? (
              <IdentityDomains organization={organization} disabled={organizationSettings.mutating}
                mutate={organizationSettings.mutate} session={session} />
            ) : (
              organizationSettings.error ? (
                <ListNotice role="alert" onRetry={organizationSettings.refresh} data-organization-read-failed>{organizationSettings.error}</ListNotice>
              ) : <div className={styles.notice} data-tone="neutral">{t("loadingOrganization")}</div>
            )}
          </section>
        ) : null}
        {ManagedUsers && organization?.organization.capabilities.canManageIdentity ? (
          // An account's actions are the server management page's: their places here lead there, for one who sees it.
          <ManagedUsers session={session} organizationId={workspace.organizationId}
            openOnServer={serverAdminSections({ administrator: serverAdministrator, managedUsers: true }).includes("server-managed")
              ? (account) => openServerAdmin({ section: "server-managed", account }) : undefined} />
        ) : null}
        {enterprise.loading ? notice(t("loadingOrganization"), true)
          : enterprise.error ? failed(enterprise.error, enterprise.refresh)
          : enterprisePanel("identity")}
        <section className={styles.section} role="region" aria-label={t("identitySetupTitle")}>
          <div className={styles.sectionTitle}>{t("identitySetupTitle")}</div>
          <div className={styles.securityRow}>
            <div className={styles.securityInstruction}><strong>{t("identityWorkspaceId")}</strong></div>
            <code className={styles.securityCode}>{workspace.id}</code>
          </div>
          <div className={styles.securityRow}>
            <div className={styles.securityInstruction}><strong>{t("identityOrganizationId")}</strong></div>
            <code className={styles.securityCode}>{workspace.organizationId}</code>
          </div>
        </section>
      </div>
    );
  } else if (section === "organization") {
    content = organizationSettings.loading ? notice(t("loadingOrganization"), true)
      : organizationSettings.error ? failed(organizationSettings.error, organizationSettings.refresh)
      : organizationSettings.snapshot ? (
        <WorkspaceOrganizationSettings
          session={session}
          part={part}
          appRow={appRow}
          serverAdministrator={serverAdministrator}
          onNavigate={onNavigate}
          snapshot={organizationSettings.snapshot}
          snapshotRead={organizationSettings.snapshotRead}
          userId={session.user.id}
          workspaceId={workspace.id}
          workspaceOwner={canManage}
          mutating={organizationSettings.mutating}
          mutate={organizationSettings.mutate}
        />
      ) : canManage && organizationSettings.organization && workspace.organizationId ? (
        // A workspace's owner who doesn't administer its organization reads its lines of the audit log alone.
        <WorkspaceOrganizationAudit organizationId={workspace.organizationId} workspaceId={workspace.id} />
      ) : notice(t("loadingOrganization"), true);
  } else if (enterpriseSection) {
    // Which workspaces require their guests to use 2-step verification is the
    // organization module's, for the organization's owner.
    const { GuestMFA, SignInPolicy } = organizationModule() ?? {};
    const owner = Boolean(organizationSettings.snapshot?.organization.capabilities.canManageRoles);
    content = enterprise.loading ? notice(t("loadingOrganization"), true)
      : enterprise.error ? failed(enterprise.error, enterprise.refresh)
      : enterprise.snapshot && section === "enterprise" ? enterprisePanel("governance")
      : enterprise.snapshot ? (<>
        <WorkspaceSharingSecurity
          canManageSecurity={enterprise.canManageSecurity}
          isCurrent={enterprise.isCurrent}
          onSaved={enterprise.sharingSecuritySaved}
          versionNow={organizationSettings.seen?.policyVersion}
          organizationId={workspace.organizationId}
          organizationName={organizationSettings.organization?.name || t("organizationFallback")}
          policy={enterprise.snapshot.sharingSecurity}
          requestGeneration={enterprise.requestGeneration}
          service={enterprise.service}
          sessionIdentity={enterprise.sessionIdentity}
          signal={enterprise.signal}
          snapshotIdentity={enterprise.snapshot.snapshotIdentity}
          ownerControls={owner && (SignInPolicy || GuestMFA) ? <>
            {SignInPolicy ? <SignInPolicy session={session} organizationId={workspace.organizationId} /> : null}
            {GuestMFA ? <GuestMFA session={session} organizationId={workspace.organizationId} /> : null}
          </> : null}
          onOpenRequests={canManage && onSelectSection ? () => onSelectSection("requests") : undefined}
          deletedPages={canManage ? <WorkspaceDeletedPages session={session} workspaceId={workspace.id} /> : null}
        />
        <WorkspaceServerAdministratorLog session={session} workspaceId={workspace.id} />
      </>) : notice(t("loadingOrganization"), true);
  } else if (section === "connections") {
    content = <WorkspaceAIConnections session={session} workspace={workspace} onNavigate={onNavigate} />;
  } else if (section === "integrations") {
    content = (
      <WorkspaceConnectionsSection session={session} workspace={workspace} onOpenMcp={() => onSelectSection?.("connections")}
        onOpenDeveloper={() => onSelectSection?.("developer")} />
    );
  } else if (section === "verified-pages") {
    content = <VerifiedPagesSection session={session} workspace={workspace} onOpenPage={(pageId) => onOpenPage?.(pageId)} />;
  } else if (section === "public-pages") {
    content = <PublicPagesSection session={session} workspace={workspace} onOpenPage={(pageId) => onOpenPage?.(pageId)} />;
  } else if (section === "emoji") {
    content = <EmojiSettingsSection session={session} workspace={workspace} />;
  } else if (section === "sidebar") {
    content = <SidebarPresetsSection session={session} workspaceId={workspace.id} />;
  } else if (section === "developer") {
    content = <DeveloperSettingsSection session={session} workspace={workspace} onNavigate={onNavigate} />;
  } else if ((section === "analytics" || section === "usage") && !canManage && access.canReadOrganization === null) {
    // Whether an admin role of theirs shows it is still being read.
    content = organizationSettings.error ? failed(organizationSettings.error, organizationSettings.refresh) : notice(t("loadingOrganization"), true);
  } else if (section === "analytics") {
    content = <WorkspaceAnalyticsSection session={session} workspace={workspace} />;
  } else if (section === "requests") {
    const security = access.canViewEnterprise && access.enterpriseItems.security ? enterprise.snapshot : null;
    const controls = security ? (openRequests: () => void) => (
      <WorkspaceSharingSecurity
        membersOnly
        onOpenRequests={openRequests}
        canManageSecurity={enterprise.canManageSecurity}
        isCurrent={enterprise.isCurrent}
        onSaved={enterprise.sharingSecuritySaved}
        versionNow={organizationSettings.seen?.policyVersion}
        organizationId={workspace.organizationId}
        organizationName={organizationSettings.organization?.name || t("organizationFallback")}
        policy={security.sharingSecurity}
        requestGeneration={enterprise.requestGeneration}
        service={enterprise.service}
        sessionIdentity={enterprise.sessionIdentity}
        signal={enterprise.signal}
        snapshotIdentity={security.snapshotIdentity}
      />
    ) : undefined;
    content = (
      <WorkspaceRequestsSection
        session={session}
        workspace={workspace}
        controls={controls}
      />
    );
  } else if (section === "people") {
    content = (
      <WorkspacePeopleSection key={`${session.user.id}:${session.sessionId}:${workspace.id}`}
        addAsked={inviteAsked}
        initialTab={requestsTab ? "requests" : undefined}
        onOpenSecurity={access.canViewEnterprise && access.enterpriseItems.security && onSelectSection
          ? () => { openSecurityAtMembers(); onSelectSection("sharing-security"); } : undefined}
        onNavigate={onNavigate}
        onOpenApps={openApps}
        onOpenAdminRoles={access.organizationParts?.roles
          ? () => requestSettingsWindow({ section: "organization", part: "admin-roles" }) : undefined}
        onOpenApp={onSelectSection ? (userId) => onSelectSection("integrations", [appSettingsRow(userId)]) : undefined}
        onWorkspaceLeft={onWorkspaceLeft}
        onWorkspaceRefresh={onWorkspaceRefresh}
        session={session}
        workspace={workspace}
      />
    );
  } else if (canManage && section === "teamspaces") {
    content = <WorkspaceTeamspacesSection session={session} workspace={workspace} />;
  } else if ((canManage || access.organizationBilling) && section === "usage") {
    // A billing admin who doesn't own the workspace sees the organization's usage and limit alone: no page's or file's name.
    content = <><WorkspaceUsageReport session={session} workspace={workspace} workspaceOwner={canManage} seen={organizationSettings.seen} />
      {canManage ? <WorkspaceContentSection session={session} workspace={workspace} /> : null}</>;
  } else if (canManage) {
    content = (
      <WorkspaceSettingsOverview
        session={session}
        workspace={workspace}
        workspaces={workspaces}
        canManageWorkspace={canManage}
        onWorkspaceChange={onWorkspaceChange}
        onWorkspaceDeleted={onWorkspaceDeleted}
        onWorkspaceLeft={onWorkspaceLeft}
        onWorkspaceRefresh={onWorkspaceRefresh}
        onOpenPage={onOpenPage}
      />
    );
  } else if (section === "general") {
    content = <WorkspaceMemberGeneral session={session} workspace={workspace} onWorkspaceLeft={onWorkspaceLeft} />;
  } else {
    content = (
      <section className={styles.section} aria-labelledby={adminRequiredId}>
        <div id={adminRequiredId} className={styles.sectionTitle}>{t("adminRequired")}</div>
        <div className={styles.notice} data-tone="neutral">{t("adminOnlyNotice")}</div>
      </section>
    );
  }
  return <div className={styles.adminConsole} data-surface="workspace-admin">{content}</div>;
}
