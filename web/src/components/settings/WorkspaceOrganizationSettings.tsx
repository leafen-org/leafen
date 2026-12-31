import { useCallback, useEffect, useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import { api } from "@/api";
import { readOrganizationSettingsMembers } from "@/organizationSettingsApi";
import { useSettingsStepTab } from "./settingsSteps";
import { NativeTab, useNativeTabs } from "@/lib/nativeTabs";
import type { Session } from "@/types";

import { organizationModule, type OrganizationSettingsMutate } from "@/lib/organizationModule";
import { organizationBounds, type OrganizationAdminRole, type OrganizationSettingsSnapshot } from "@/organizationWire.generated";
import { OrganizationNameField } from "./OrganizationNameField";
import { WorkspaceOrganizationAudit } from "./WorkspaceOrganizationAudit";
import { WorkspaceOrganizationGroups } from "./WorkspaceOrganizationGroups";
import { WorkspaceOrganizationMembers } from "./WorkspaceOrganizationMembers";
import { WorkspaceOrganizationRetention } from "./WorkspaceOrganizationRetention";
import { organizationAdminRoleLabel, organizationRoleLabel } from "./organizationSettingsModel";
import { styles } from "./workspaceSettingsOverviewStyles";
import general from "./WorkspaceGeneral.module.css";
import { SettingsSectionTitle } from "@/components/settings/SettingsSectionTitle";
import { OrganizationApps } from "./OrganizationApps";
import { OrganizationWorkspaces } from "./OrganizationWorkspaces";
import tabStyles from "./WorkspaceAnalytics.module.css";

const TABS = ["general", "workspaces", "apps"] as const;
type OrganizationTab = typeof TABS[number];

/** The tab a link's part opens at: its workspaces, its page plugins, else the rest. */
function tabOfPart(part: string | undefined): OrganizationTab {
  return part === "workspaces" || part === "apps" ? part : "general";
}

export function WorkspaceOrganizationSettings({
  session,
  snapshot,
  snapshotRead,
  userId,
  workspaceId,
  workspaceOwner = false,
  mutating,
  mutate,
  part,
  appRow,
  serverAdministrator = false,
  onNavigate,
}: {
  session: Session;
  snapshot: OrganizationSettingsSnapshot;
  /** Another value each time the settings were read again. */
  snapshotRead: number;
  userId: string;
  /** The workspace the settings window is of, whose audit lines its owner reads without the audit role. */
  workspaceId: string;
  workspaceOwner?: boolean;
  mutating: boolean;
  mutate: OrganizationSettingsMutate;
  /** The part a link opens at: "workspaces" or "apps" choose their tab. */
  part?: string;
  /** The page plugin whose row its page plugins open at. */
  appRow?: string;
  /** The person administers the server, whose page plugins they install. */
  serverAdministrator?: boolean;
  /** Goes to another of the app's addresses, closing the settings window. */
  onNavigate?: (path: string) => void;
}) {
  const { t, i18n } = useTranslation("workspaceSettingsDialog");
  const titleId = useId();
  const { organization } = snapshot;
  // The settings carry the members' first window: all of them unless it says where more start.
  const membersWhole = snapshot.membersNextCursor === null;
  // Whom an admin role can go to is the server's to say: the first few who answer the words may all be guests.
  const findMembers = useCallback((role: OrganizationAdminRole, words: string, limit: number, exclude: readonly string[], signal: AbortSignal) =>
    readOrganizationSettingsMembers(session, organization.organizationId,
      { sort: "user", descending: false, query: words, locale: i18n.language, limit, adminRole: role, exclude }, signal).then((page) => page.members),
  [i18n.language, organization.organizationId, session]);
  const findPeople = useCallback((words: string, signal: AbortSignal) => api.searchOrganizationPeople(session,
    { organizationId: organization.organizationId, query: words, limit: organizationBounds.peopleMaxResults, peopleOnly: true }, { signal })
    .then((result) => ({ more: result.people.length >= organizationBounds.peopleMaxResults, people: result.people.flatMap((person) => person.userId
      ? [{ userId: person.userId, displayName: person.displayName || person.email || person.userId }] : []) })),
  [organization.organizationId, session]);
  // Admin roles are the organization module's to give.
  const AdminRoles = organizationModule()?.AdminRoles;
  // Its owner and admins also see its workspaces and the page plugins it uses, each a tab of its own beside the rest.
  const administers = organization.role === "owner" || organization.adminRoles.length > 0;
  const [tab, setTab] = useSettingsStepTab<OrganizationTab>("organization", tabOfPart(part));
  useEffect(() => { if (part) setTab(tabOfPart(part)); }, [part]);
  const tabListRef = useRef<HTMLDivElement>(null);
  const tabList = useNativeTabs<OrganizationTab>({
    tabs: TABS.map((key) => ({ key, text: t(`organizationTabs.${key}`) })),
    selected: tab, onSelect: setTab, label: t("navPoliciesDomains"), listRef: tabListRef,
  });
  const tabs = administers ? (
    <div {...tabList.tabListProps} ref={tabListRef} className={tabStyles.tabs} data-organization-tabs>
      {TABS.map((key) => (
        <NativeTab key={key} state={tabList.state} tabKey={key} className={tabStyles.tab} data-organization-tab={key}>
          {t(`organizationTabs.${key}`)}
        </NativeTab>
      ))}
    </div>
  ) : null;
  if (administers && tab === "workspaces") {
    return <>{tabs}<div data-settings-part="workspaces"><OrganizationWorkspaces session={session} organizationId={organization.organizationId} /></div></>;
  }
  if (administers && tab === "apps") {
    return (
      <>{tabs}<div data-settings-part="apps">
        <OrganizationApps session={session} organizationId={organization.organizationId}
          organizationName={organization.name || t("organizationFallback")} appRow={appRow} serverAdministrator={serverAdministrator}
          onNavigate={onNavigate} />
      </div></>
    );
  }
  return (
    <>
      {tabs}
      <section id="organization" className={styles.section} aria-labelledby={titleId} aria-busy={mutating}>
        <SettingsSectionTitle id={titleId} className={styles.sectionTitle} restates>{t("organizationAdminTitle")}</SettingsSectionTitle>
        {/* Its name, its owner's to change; then the reader's own role in it. */}
        <OrganizationNameField name={organization.name || t("organizationFallback")} canRename={organization.role === "owner"}
          disabled={mutating} mutate={mutate} />
        <div className={general.stacked} data-organization-role>
          <strong>{t("organizationYourRole")}</strong>
          <p>{[organizationRoleLabel(organization.role, t), ...organization.adminRoles.map((role) => organizationAdminRoleLabel(role, t))].join(" · ")}</p>
        </div>
      </section>
      {/* Each admin role sees only the parts its role covers. */}
      {organization.capabilities.canManagePeople ? (
        <>
          <WorkspaceOrganizationMembers
            session={session}
            organizationId={organization.organizationId}
            members={snapshot.members}
            membersNext={snapshot.membersNextCursor}
            readAt={snapshotRead}
            userId={userId}
            serverAdministrator={serverAdministrator}
            disabled={mutating}
            mutate={mutate}
          />
          <WorkspaceOrganizationGroups
            session={session}
            organizationId={organization.organizationId}
            revision={organization.revision}
            groups={snapshot.groups}
            members={snapshot.members}
            membersWhole={membersWhole}
            userId={userId}
            canManage={organization.capabilities.canManagePeople}
            disabled={mutating}
            mutate={mutate}
          />
        </>
      ) : null}
      {AdminRoles && organization.capabilities.canManageRoles ? (
        <AdminRoles
          members={snapshot.members}
          membersWhole={membersWhole}
          holders={snapshot.adminRoleMembers}
          groups={snapshot.adminGroups}
          companyGroups={snapshot.groups.filter((group) => group.managedBy === "scim")}
          findMembers={findMembers}
          userId={userId}
          disabled={mutating}
          mutate={mutate}
        />
      ) : null}
      <WorkspaceOrganizationRetention organization={organization} disabled={mutating} mutate={mutate} />
      {organization.capabilities.canViewAuditLog ? <WorkspaceOrganizationAudit organizationId={organization.organizationId} members={snapshot.members}
        membersWhole={membersWhole && organization.capabilities.canManagePeople} findPeople={findPeople} />
        : workspaceOwner ? <WorkspaceOrganizationAudit organizationId={organization.organizationId} workspaceId={workspaceId} /> : null}
    </>
  );
}
