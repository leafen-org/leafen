import { desktopBackgroundAvailable } from "@/lib/desktopBackground";
import { hasDesktopMenuBar, packagedWithoutMenuBar } from "@/lib/desktopMenuCommands";
import { pushSettingKeys } from "@/lib/desktopPush";
import { organizationModule } from "@/lib/organizationModule";
import { desktopUpdateSwitchShown } from "@/lib/desktopUpdater";
import { BACKUP_PLACE_FIELDS, BACKUP_PLACE_PATH_STYLE } from "@/lib/backupPlaceFields";
import { firstRunStepsSkippedNow } from "@/lib/firstRunSteps";
import { searchReachesSeveralWorkspaces } from "@/lib/searchedWorkspaces";
import { isPhoneApp } from "@/lib/packagedOrigins";
import { SERVER_ADMIN_LINE, serverAdminSections } from "@/components/serverAdmin/serverAdminModel";
import { settingsGroups, type OrganizationParts, type SettingsAccess, type SettingsGroup, type SettingsSection } from "./settingsWindowModel";

// The settings search finds the rows of the settings, by their names and
// descriptions: it lists
// them under their group and section, and a found row opens its section with
// the row in sight (settingsFoundRow). A section's own name finds all its
// rows. Keys are in workspaceSettingsDialog unless they name another
// namespace. Every row a section draws belongs here, also those a switch or
// a choice draws: a row left out can't be found (2026-11-06: 107 of them,
// from "선호하는 이름" to "앱 설치"; 2026-11-07: "백업 폴더"). The server
// management page's rows are found here too, under its line's group: a found
// one opens the page at its section, the row lit there.

// A key may depend on where the settings show (the push row's, by device),
// and a row may show only on some devices, or to some people: one that isn't
// drawn here isn't found (2026-11-06: "로그인할 때" found nothing though the
// app had the row).
type SearchKey = string | (() => string);
type SearchRow = readonly [title: SearchKey, description?: SearchKey, shown?: (access: SettingsAccess) => boolean, drawnBy?: readonly SearchKey[]];

// Rows a switch or a choice draws are found too; while they aren't drawn, the
// row that draws them is the one shown (2026-11-07: "백업 폴더" with backups off).
const drawnBy = (by: readonly SearchKey[], ...titles: SearchKey[]): SearchRow[] => titles.map((title) => [title, undefined, undefined, by]);
const BACKUP_ON = ["serverConsole:schedule.enabled", "serverConsole:schedule.enabledMeta"];
const BACKUP_PLACE = ["serverConsole:schedule.target", ...BACKUP_ON];
const SMTP_ON = ["serverConsole:email.useSmtp", "serverConsole:email.useSmtpBody"];
// Rows a part of a section has once there is one, such as an SSO connection's: till then the row it is made at is the one shown.
const within = (part: SearchKey, rows: readonly SearchRow[]): SearchRow[] =>
  rows.map(([title, description, shown, by]) => [title, description, shown, [...(by ?? []), part]]);
// Rows on one of a section's tabs: while another tab shows, the tab is the
// row that draws them, and it is chosen as the row is found (settingsFoundRow).
const onTab = within;

// The restricted member rows are the organization module's (WorkspaceSharingSecurity).
// The desktop app's command search: the Mac and Windows apps (desktop/command_search_desktop.go).
const commandSearchHere = () => hasDesktopMenuBar() || packagedWithoutMenuBar();
const restrictable = () => organizationModule()?.restrictMember !== undefined;
// The organization's sign-in rule and its guests' 2-step verification, which
// 보안's "멤버 및 게스트" shows its owner (WorkspaceSettingsPage ownerControls).
const ownerSignIn = (access: SettingsAccess) => access.enterpriseItems.owner === true && organizationModule()?.SignInPolicy !== undefined;
const ownerGuestMFA = (access: SettingsAccess) => access.enterpriseItems.owner === true && organizationModule()?.GuestMFA !== undefined;
// 조직's rows show by the parts the person sees there (WorkspaceSettingsPage's
// organizationParts): a workspace's owner without its admin roles finds its
// audit log alone, not the organization's name or groups 조직 doesn't show
// them (2026-12-02: "그룹" found "조직 그룹" over a screen of audit lines).
const organizationPart = (part: (parts: OrganizationParts) => boolean) => (access: SettingsAccess) =>
  access.organizationParts ? part(access.organizationParts) : false;
const organizationAudit = organizationPart((parts) => parts.audit === "organization");
const organizationDirectory = organizationPart((parts) => parts.directory);
// The server has the app platform, whose plugins and rules "앱 관리" shows under the services.
const appsHere = (access: SettingsAccess) => access.appPlatform === true;
// A workspace's owner and its members and guests are drawn different rows —
// 일반's settings, 사람's invite link or a request for members, 이모지's
// owners-only switch — and find only theirs (2026-12-03: a member found 17 of
// 일반's rows a member isn't shown); 일반's way to leave is everyone's.
const owner = (access: SettingsAccess) => access.canManage;
const notOwner = (access: SettingsAccess) => !access.canManage;
const ownerOnly = (rows: readonly SearchRow[]): SearchRow[] =>
  rows.map(([title, description, shown, by]) => [title, description, shown ? (access) => owner(access) && shown(access) : owner, by]);
// The organization's key policy, which those who manage its security see
// (WorkspaceUserKeyPolicy); its other rows show once keys are allowed.
const keyPolicy = (access: SettingsAccess) => access.enterpriseItems.security;
const billing = (access: SettingsAccess) => access.organizationBilling === true;
const notPhoneApp = () => !isPhoneApp();
// Who invites whom, the same rows in 요청's "제어" and 보안's "멤버 및 게스트" (WorkspaceSharingSecurity).
const requestControlRows: SearchRow[] = [
  ["whoInvitesGuestsLabel", "whoInvitesGuestsDescription"], ["whoAddsMembersLabel", "whoAddsMembersDescription"],
  ["restrictedTeamspaceAddsLabel", "restrictedAddsDescription", restrictable], ["restrictedPageAddsLabel", "restrictedAddsDescription", restrictable],
  ["whoAsksMembershipLabel", "whoAsksMembershipDescription"], ["requestControlPageAccess", "requestControlPageAccessDescription"],
  ["pendingGuestPrivatePagesLabel", "pendingGuestPrivatePagesDescription", restrictable],
  ["restrictedPrivatePagesLabel", "restrictedPrivatePagesDescription", restrictable],
];

const SETTINGS_SEARCH_ROWS: Record<SettingsSection, readonly SearchRow[]> = {
  account: [
    ["navProfile", "myAccount"], ["profileIconField"], ["emailManagementTitle", "emailManagementDescription", undefined, ["accountEmail"]], ["passwordTitle", "passwordDesc"], ["mfaTitle"],
    // The recovery codes show in 2-step verification's windows: its row is the one found.
    ["recoveryCodesTitle", "recoveryCodesDesc", undefined, ["mfaTitle"]], ["localLockTitle"],
    ["supportSection"], ["accountDeletionTitle", "accountDeletionDesc"], ["devicesSection"], ["addDevice", "addDeviceDesc"], ["agentSignInSetting", "agentSignInSettingDesc"], ["signOutAllDevices", "signOutAllDevicesDesc"], ["accountId"],
    ["preferredName"], ["backupSignInTitle", "backupSignInDesc"], ["passkeysTitle", "passkeysDescription"], ["accountEmail"],
  ],
  preferences: [
    ["themeField", "themeDescription"], ["contrastField", "contrastDescription"],
    // Neither is the phone app's (AccountPreferences).
    ["enterNewLineField", "enterNewLineDescription", notPhoneApp],
    ["languageField", "languageDescription", notPhoneApp],
    ["weekStartMondayField", "weekStartMondayDescription"],
    ["dateMentionFormatField", "dateMentionFormatDescription"],
    ["numberFormatField", "numberFormatDescription"],
    ["textDirectionField", "textDirectionDescription"],
    ["timeZoneAutoField", "timeZoneAutoDescription"],
    ["timeZoneField", "timeZoneDescription"],
    // Only for a person whose search reaches several workspaces (AccountPreferences).
    ["searchAllWorkspacesField", "searchAllWorkspacesDescription", searchReachesSeveralWorkspaces],
    ["startPageField", "startPageDescription"],
    ["viewHistoryField", "viewHistoryDescription"],
    // Only while steps of the first run are left for later (FirstRunSkipped).
    ["desktopBackground:finishSkipped", undefined, (access) => access.userId ? firstRunStepsSkippedNow(access.userId) : false],
  ],
  notifications: [
    [() => pushSettingKeys().title, () => pushSettingKeys().description], ["notificationsSlack", "notificationsSlackDesc"],
    ["notificationsEmailActivity", "notificationsEmailActivityDesc"], ["notificationsEmailAlways", "notificationsEmailAlwaysDesc"],
    ["notificationsEmailPageUpdates", "notificationsEmailPageUpdatesDesc"], ["notificationsEmailDigest", "notificationsEmailDigestDesc"],
  ],
  // The desktop app's own rows: "배터리일 때도" shows only while "깨워 두기"
  // is on, so it is left to that row.
  servers: [
    ["navServerAccounts"], ["serverAccountsAddTitle", "serverAccountsAddBody"],
    ["desktopBackground:title", undefined, desktopBackgroundAvailable],
    ["desktopBackground:keepRunning", "desktopBackground:keepRunningHelp", desktopBackgroundAvailable],
    ["desktopBackground:openAtLogin", "desktopBackground:openAtLoginHelp", desktopBackgroundAvailable],
    ["desktopBackground:keepAwake", "desktopBackground:keepAwakeHelp", desktopBackgroundAvailable],
    ["desktopBackground:commandSearch", "desktopBackground:commandSearchHelp", commandSearchHere],
    ["desktopBackground:commandSearchShortcut", "desktopBackground:commandSearchShortcutHelp", commandSearchHere],
    ["desktopBackground:menuBarIcon", "desktopBackground:menuBarIconHelp", hasDesktopMenuBar],
    ["networkProxy:title", "networkProxy:computerMeta", desktopBackgroundAvailable],
    ["networkProxy:mode", undefined, desktopBackgroundAvailable],
    ...drawnBy(["networkProxy:mode"], "networkProxy:address", "networkProxy:noProxy", "networkProxy:username", "networkProxy:password")
      .map(([title, description, , by]) => [title, description, desktopBackgroundAvailable, by] as const),
  ],
  // A workspace with pages sends them to another server, an empty one takes
  // them in: the move's part draws the other's rows then (WorkspaceMoveSetting).
  general: [
    ...ownerOnly([["workspaceNameField"], ["workspaceUrlField"], ["iconField", "workspaceIconHint"], ["exportTitle", "exportWorkspaceContent"],
      ["move.title", "move.meta"], ["deleteWorkspace", "deleteWorkspaceDesc"],
      ["landingPageField"], ["allowedDomainsField"], ["move.outTitle", undefined, undefined, ["move.title"]], ["move.codeLabel", undefined, undefined, ["move.title"]],
      ["move.inTitle"], ["pageViewAnalyticsField", "pageViewAnalyticsDescription"], ["pageViewAnonymousField", "pageViewAnonymousDescription"], ["peopleDirectoryField"],
      ["peopleActivityField"], ["peopleHoverCardsField"], ["peopleCsvMembers", "peopleCsvDescription"]]),
    ["memberLeaveWorkspace", "memberLeaveWorkspaceDesc"],
  ],
  // A member who can't add members asks for them with their "멤버 추가" button.
  // The groups are found by their tab, and the members by the tabs' list.
  people: [["navWorkspaceMembers"], ["peopleTabGroups", "groupsLead"], ["memberRequestTitle", "memberRequestNote", notOwner, ["memberRequestOpen"]],
    ["inviteLinkTitle", "inviteLinkDescription", owner]],
  sidebar: [["sidebarPresetsTitle", "sidebarSubtitle"], ["sidebarPresetDefaultGroup"], ["sidebarPresetOptionalGroup"]],
  import: [["importDialog:file", undefined, undefined, ["importDialog:browse.filesTitle"]], ["importDialog:notion"], ["importDialog:leafen.tab"], ["importDialog:browse.dropTitle"]],
  analytics: [["workspaceAnalytics:title"]],
  // The workspace's usage, and the organization's with its limit for those
  // who manage its billing (WorkspaceUsageReport).
  usage: [["usageStorage"], ["filesTile"], ["pendingTile", "usagePendingDescription", owner], ["workspacesTile", undefined, billing],
    ["storageLimitField", "usageLimitDescription", billing], ["workspaceContentTitle", "serverConsole:workspaceContent.notice", owner]],
  integrations: [
    ...onTab("connectionsInstalledTab", [["connectionsInstalledTitle", "connectionsInstalledDescription"]]),
    ...onTab("connectionsManageTab", [["allConnectionsTitle", "allConnectionsDescription"],
      ["allPersonalAccessTokensTitle", "allPersonalAccessTokensDescription"], ["allAgentKeysTitle", "allAgentKeysDescription"]]),
  ],
  connections: [
    ["mcpServerUrlTitle", "mcpServerUrlDesc"], ["mcpSnippetsTitle", "mcpSnippetsDesc"], ["agents.connectedTitle"],
    ["manualTokensTitle", "manualTokensDesc"],
    ["keyPolicyAllowed", "keyPolicyDesc", keyPolicy], ["keyPolicyGuestAgents", "keyPolicyGuestAgentsDesc", keyPolicy, ["keyPolicyAllowed"]],
    ["keyPolicyMaxScope", undefined, keyPolicy, ["keyPolicyAllowed"]], ["keyPolicyMaxDays", undefined, keyPolicy, ["keyPolicyAllowed"]],
    // Its own row shows only while the address must be https; else "문구 복사" connects one.
    ["agents.connect", undefined, undefined, ["agents.copyText"]],
  ],
  "verified-pages": [["navVerifiedPages", "verifiedPagesSubtitle"]],
  "public-pages": [["navPublicPages", "publicPagesSubtitle"], ["publicSitesTitle"], ["publicFormsTitle"], ["publicLinksTitle"], ["siteBannerTitle", "siteBannerDescription"]],
  emoji: [["navEmoji", "emojiSubtitle"], ["emojiAdd"], ["emojiOwnersOnlyField", "emojiOwnersOnlyDescription", owner]],
  developer: [["personalAccessTokenCreateTitle", "personalAccessTokenCreateDescription"], ["developerModeField", "developerModeDescription"]],
  teamspaces: [["teamspacesOwnersOnly"]],
  "sharing-security": [
    ...onTab("securityTabGeneral", [["disablePublicSharing"], ["disableCrossWorkspaceCopies"], ["disableExports"],
      ["viewLinksTitle"], ["viewLinksLabel"], ["viewLinkSingleUseOnlyLabel"], ["viewLinkWithoutSecretLabel"], ["viewLinkMaxSecondsLabel"],
      ["userHtmlTitle"], ["userHtmlLabel"]]),
    ["membersGuestsTitle"],
    ...onTab("membersGuestsTitle", [...requestControlRows,
      ["signInPolicyTitle", "signInPolicyDescription", ownerSignIn], ["signInPolicyPasswordTwoStep", "signInPolicyDescription", ownerSignIn],
      ["guestMFATitle", "guestMFADescription", ownerGuestMFA]]),
    ...onTab("securityTabRetention", [["trashRetentionLabel", "trashRetentionDescription"], ["deletedPagesRetentionLabel", "deletedPagesRetentionDescription"]]),
  ],
  identity: [
    ["identityDomainsTitle"], ["workspaceCreationTitle", "workspaceCreationAllow"], ["managedUsersTitle", "managedUsersDashboard"],
    ["managedUsersPasswordResetAll"], ["managedUsersLogoutAll"], ["identityServerSignIn.managed"],
    ["identityServerSignIn.ssoTitle"], ["enterpriseMcpTitle"], ["enterpriseScimTitle"], ["identityWorkspaceId"],
    ["verifiedDomainsTitle", "verifiedDomainsDescription"], ["enterpriseLinkedWorkspace", "identityServerSignIn.arrivalsDescription"], ["enterpriseMcpEnable", "enterpriseMcpDescription"], ["enterpriseMcpClientsTitle", "enterpriseMcpClientsDescription"], ["identityOrganizationId"],
  ],
  enterprise: [["navEnterprise"], ["enterpriseEnableDlp", "enterpriseDlpDescription"], ["enterpriseRetention", "enterpriseRetentionDescription"], ["enterpriseExportAudit", "enterpriseExportAuditWhere"], ["enterpriseExportDiscovery", "enterpriseDiscoveryDescription"], ["enterpriseLegalHoldsRow", "enterpriseLegalDescription"], ["enterpriseAdminApiConnection", "enterpriseAdminApiDescription"], ["enterpriseAdminApiTokens"],
    ...drawnBy(["enterpriseEnableDlp"], "enterpriseContentMode", "enterpriseSensitiveTerms")],
  // Its name says who renames it to the others; its members' list and its
  // admin roles are found by their group's title.
  // Its owner and admins see its rows under tabs — 일반, 워크스페이스, 앱 —: a row on a tab not shown chooses
  // its tab as it is found; one with no tabs (a workspace's owner reading its audit lines) has none to choose.
  organization: [["navPoliciesDomains"], ...onTab("organizationTabs.general", [
    ["organizationNameField", "organizationNameHint", organizationPart((parts) => parts.name && parts.owner)],
    ["organizationNameField", "organizationNameOwnerOnly", organizationPart((parts) => parts.name && !parts.owner)],
    ["organizationMembersTitle", "organizationMembersSearchDescription", organizationPart((parts) => parts.people)],
    ["organizationGroupsRow", "organizationGroupsDescription", organizationPart((parts) => parts.people)],
    ["adminRolesTitle", "adminRolesSubtitle", organizationPart((parts) => parts.roles)],
    ["activityRetention.feed", "activityRetention.feedHelp", organizationAudit],
    ["activityRetention.analytics", "activityRetention.analyticsHelp", organizationPart((parts) => parts.analytics)],
    ["auditScopedViewTitle", undefined, organizationAudit], ["viewDisplay.title", undefined, organizationAudit],
    ["navAuditLog", undefined, organizationAudit],
    ["navAuditLog", "auditWorkspaceScope", organizationPart((parts) => parts.audit === "workspace" && parts.directory)]]),
    ["navAuditLog", "auditWorkspaceScope", organizationPart((parts) => parts.audit === "workspace" && !parts.directory)],
    ["organizationTabs.workspaces", "ariaSearchOrganizationWorkspaces", organizationDirectory],
    ["organizationTabs.apps", "organizationApps.lead", organizationDirectory],
    ...onTab("organizationTabs.apps", [["organizationApps.policiesTitle", undefined, organizationDirectory],
      ["organizationApps.strictTitle", "organizationApps.strictBody", organizationDirectory],
      ["organizationApps.oversightTitle", "organizationApps.oversightBody", organizationDirectory]])],
  requests: [["requestsTabAll"], ...onTab("requestsTabAll", [["requestsTypeMembers"]]), ...onTab("requestsTabControls", [["requestsControlsTitle"],
    ...requestControlRows])],
  "server-admin": [["navServerAdmin"]],
  "server-users": [["serverConsole:users.title"]],
  "server-sso": [["serverSSO.connectionsTitle"], ["serverSSO.connectionsLead", "serverSSO.connectionsDescription"],
    ["identityDomainsTitle"], ["verifiedDomainsTitle", "verifiedDomainsDescription"],
    ["serverSSO.groupsTitle", "serverSSO.ownGroupsDescription"],
    ...within("serverSSO.connectionsLead", [["serverSSO.connectionTitle"], ["serverSSO.administratorsTitle"], ["serverSSO.managedPeopleTitle"],
      ["ssoLogin.method", "ssoLogin.methodDescription"], ["ssoOidc.enable", "ssoOidc.enableDescription"], ["ssoOidc.people"], ["ssoOidc.trial.title", "ssoOidc.trial.description"],
      ["enterpriseEnableSso", "enterpriseSsoDescription"], ["enterpriseAutoCreate", "enterpriseAutoCreateDescription"],
      ["enterpriseSamlValuesTitle", "enterpriseSamlValuesDescription"], ["enterpriseEnableScim", "enterpriseScimDescription"],
      ["ssoDirectory.guideTitle", "ssoDirectory.guideDescription"], ["enterpriseScimTokensTitle", "enterpriseScimTokensDescription"], ["ssoDirectory.checkTitle"],
      ["serverSSO.groupsLead", "serverSSO.groupsDescription"], ["ssoDirectory.claimTitle", "ssoDirectory.claimDescription"],
      ["serverSSO.policiesTitle"], ["managedUserProfileChanges"], ["managedUserExternalWorkspaces"], ["emailSecondaryPolicy"],
      ["managedUserSessionDuration", "managedUserSessionDurationDescription"],
      ...drawnBy(["enterpriseEnableSso"], "enterpriseEnforcement")])],
  "server-managed": [["managedUsersDashboard", "managedUsersDashboardDescription"], ["managedUsersLogoutAll", "managedUsersLogoutAllDescription"],
    ["managedUsersPasswordResetAll", "managedUsersPasswordResetAllDescription"]],
  "server-apps": [["desktopLanding:start.manage", "desktopLanding:manageApps.meta"], ["desktopLanding:manageApps.turnedOff"], ["serverConsole:apps.pluginsHeading", "serverConsole:apps.pluginsMeta", appsHere],
    ["serverConsole:apps.autoUpdate.title", "serverConsole:apps.autoUpdate.body", appsHere],
    ["serverConsole:apps.strict.title", "serverConsole:apps.strict.body", appsHere], ["serverConsole:apps.homeScreen.title", "serverConsole:apps.homeScreen.body", appsHere],
    ["serverConsole:apps.platform.outsideClosedTitle", "serverConsole:apps.platform.outsideClosedNote", appsHere],
    ["serverConsole:apps.platform.guestBlockTitle", "serverConsole:apps.platform.guestBlockNote", appsHere],
    ["serverConsole:apps.platform.mail.title", undefined, appsHere], ["serverConsole:apps.platform.mail.perDay", undefined, appsHere],
    ["serverConsole:apps.platform.mail.contactName", "serverConsole:apps.platform.mail.contactNameHelp", appsHere],
    ["serverConsole:apps.platform.mail.contact", "serverConsole:apps.platform.mail.contactHelp", appsHere],
    ["serverConsole:apps.oversight.title", "serverConsole:apps.oversight.body", appsHere], ["serverConsole:apps.unsigned.title", "serverConsole:apps.unsigned.body", appsHere],
    ["serverConsole:apps.packageLimit.title", undefined, appsHere]],
  "server-audit": [["navAuditLog"], ["serverAuditOrganizationPointer", "serverAuditOrganizationReaders"], ["serverConsole:requestLog.title", "serverConsole:requestLog.meta"], ["serverConsole:readLog.title", "serverConsole:readLog.meta"], ["serverConsole:requestLog.retention"], ["serverConsole:requestLog.successful", "serverConsole:requestLog.help"], ["serverConsole:readLog.keep"]],
  // What SMTP needs shows once "SMTP 사용" is on.
  "server-email": [["serverConsole:email.useSmtp", "serverConsole:email.useSmtpBody"],
    ["serverConsole:email.title", "serverConsole:email.meta", undefined, SMTP_ON],
    ["serverConsole:email.requireVerification", "serverConsole:email.requireVerificationBody", undefined, SMTP_ON],
    ...drawnBy(SMTP_ON, "serverConsole:email.host", "serverConsole:email.port", "serverConsole:email.username", "serverConsole:email.senderName",
      "serverConsole:email.senderAddress", "emailProviderTestRecipient", "serverConsole:email.password", "serverConsole:email.encryption")],
  "server-providers": [["serverConsole:nav.providers", "serverConsole:providers.meta"],
    ["serverConsole:email.signup", "serverConsole:email.signupInvitedHelp"], ["serverConsole:email.memberAdd", "serverConsole:email.memberAddHelp"],
    ["serverConsole:email.switcherLists", "serverConsole:email.switcherListsHelp"],
    ["serverConsole:email.signupContact", "serverConsole:email.signupContactHelp"], ["serverConsole:providers.useGoogle"],
    ["serverConsole:providers.connectionsRow", "serverConsole:providers.connectionsHelp"],
    ...drawnBy(["serverConsole:providers.useGoogle"], "serverConsole:providers.clientId", "serverConsole:providers.clientSecret", "serverConsole:providers.redirectUri"),
  ],
  // Each way out shows as "연결 방법" is set to it.
  "server-tunnel": [["serverConsole:tunnel.title"],
    ...drawnBy(["serverConsole:tunnel.way"], "serverConsole:tunnel.tailscale", "serverConsole:tunnel.ownAddress", "serverConsole:tunnel.quick", "serverConsole:tunnel.token"),
    ["networkProxy:title", "networkProxy:serverMeta"], ["networkProxy:mode"],
    ...drawnBy(["networkProxy:mode"], "networkProxy:address", "networkProxy:noProxy", "networkProxy:username", "networkProxy:password"),
    ["serverConsole:outward.title"], ["serverConsole:outward.switch", "serverConsole:outward.help"],
    ["serverConsole:pushRelay.title"], ["serverConsole:pushRelay.switch", "serverConsole:pushRelay.help"],
    ["serverConsole:tunnel.way"],
    ...drawnBy(["serverConsole:tunnel.way"], "serverConsole:tunnel.addressField", "serverConsole:tunnel.tokenField", "serverConsole:tunnel.certificate"),
  ],
  "server-map": [["serverConsole:map.title"], ["serverConsole:map.useTiles"], ["serverConsole:map.tileUrl"], ["serverConsole:placeSearch.enabled"],
    ...drawnBy(["serverConsole:map.useTiles"], "serverConsole:map.attribution", "serverConsole:map.attributionUrl"),
    ...drawnBy(["serverConsole:placeSearch.enabled"], "serverConsole:placeSearch.provider", "serverConsole:placeSearch.endpoint", "serverConsole:placeSearch.apiKey", "serverConsole:placeSearch.apiKeyId")],
  "server-general": [["serverConsole:identity.name", "serverConsole:identity.nameMeta"], ["serverConsole:identity.title", "serverConsole:identity.meta"],
    // Its usage, by its group's title: the counts in it are read out, not settings.
    ["serverConsole:report.usageTitle"], ["serverConsole:report.storage"], ["serverConsole:report.authActivity"],
    // The commercial license, by its title and the check a held file offers; its other rows read the file out.
    ["serverConsole:license.title", "serverConsole:license.noneMeta"], ["serverConsole:license.revocation"]],
  "server-updates": [["serverConsole:nav.updates"], ["serverConsole:updates.dailyCheck"], ["serverConsole:updates.currentTitle"],
    ["serverConsole:updates.sponsor", "serverConsole:updates.sponsorHelp"],
    ["serverConsole:updates.appAutoUpdate", undefined, desktopUpdateSwitchShown],
    ["serverConsole:build.build"], ["serverConsole:build.builtAt"], ["serverConsole:build.deployedAt"], ["serverConsole:build.schema"], ["serverConsole:build.changes"]],
  "server-data": [["serverConsole:schedule.title", "serverConsole:schedule.meta"], ["serverConsole:backup.title", "serverConsole:backup.meta"], ["serverConsole:schedule.enabled", "serverConsole:schedule.enabledMeta"], ["serverConsole:backup.create"],
    ...drawnBy(BACKUP_ON, "serverConsole:protection.title", "serverConsole:schedule.target", "serverConsole:schedule.interval", "serverConsole:schedule.keep",
      "serverConsole:protection.code", "serverConsole:protection.password"),
    ...drawnBy(BACKUP_PLACE, "serverConsole:schedule.folder",
      ...[...BACKUP_PLACE_FIELDS.webdav, ...BACKUP_PLACE_FIELDS.s3].map((field) => field.label), BACKUP_PLACE_PATH_STYLE)],
  "server-standby": [["serverConsole:replication.title", "serverConsole:replication.help"], ["serverConsole:standby.title", "serverConsole:standby.addHelp"],
    ["serverConsole:standby.joinTitle"], ["serverConsole:standby.joinLabel"],
    // Continuous copies and standbys show once regular backups are on: till then "연속 복제" says so.
    ["serverConsole:replication.toggle", "serverConsole:replication.help", undefined, ["serverConsole:replication.title"]],
    ...drawnBy(["serverConsole:replication.title"], "serverConsole:standby.add"),
    ...drawnBy(["serverConsole:standby.add", "serverConsole:replication.title"], "serverConsole:standby.auto")],
  "server-restore": [["serverConsole:restore.title", "serverConsole:restore.meta"],
    // Shown once a takeover or a restore set data aside.
    ...drawnBy(["serverConsole:restore.title"], "serverConsole:restore.keptTitle"), ["serverConsole:serverMove.title", "serverConsole:serverMove.meta"],
    ["serverConsole:serverMove.outTitle", "serverConsole:serverMove.outHelp"], ["serverConsole:serverMove.codeLabel"], ["serverConsole:serverMove.inTitle"],
    ["serverConsole:reset.action", "serverConsole:reset.meta"]],
};

// Other names people look for a section or a row by, which only the search
// reads: what it was called before, or what others call it.
const ALSO_SECTIONS: Partial<Record<SettingsSection, string>> = { preferences: "preferences", analytics: "analytics", identity: "identity" };
const ALSO_ROWS = new Set<SearchKey>(["disablePublicSharing", "preferredName", "startPageField", "peopleDirectoryField", "peopleHoverCardsField", "sidebarPresetsTitle", "usageStorage", "enterpriseExportDiscovery", "enterpriseLegalHoldsRow"]);

export type SettingsSearchResult = {
  section: SettingsSection;
  /** The group and the section, as "계정 / 기본 설정". */
  path: string;
  /** A row's title, then the rows that draw it, while it isn't drawn. */
  rows: Array<{ title: string; description: string; drawnBy: string[] }>;
};

function searchKey(key: SearchKey) {
  return typeof key === "function" ? key() : key;
}

export function searchSettings(
  query: string,
  access: SettingsAccess,
  name: { group: (group: SettingsGroup["id"]) => string; section: (section: SettingsSection) => string },
  translate: (key: string) => string,
): SettingsSearchResult[] {
  const wanted = query.trim().toLocaleLowerCase();
  if (!wanted) return [];
  // Each word is looked for on its own, anywhere in the row.
  const words = wanted.split(/\s+/);
  const results: SettingsSearchResult[] = [];
  const organization = organizationModule();
  for (const group of settingsGroups(access)) {
    // The window's line to the server management page stands for the page's sections, searched where it is, beside the group's
    // others: those the page draws (ServerAdminPage.tsx).
    const sections = group.sections.flatMap((section): SettingsSection[] => (section === SERVER_ADMIN_LINE
      ? [section, ...serverAdminSections({ administrator: access.administrator,
        managedUsers: organization?.ManagedUsers !== undefined, ssoConnections: organization?.ServerSSO !== undefined })]
      : [section]));
    for (const section of sections) {
      const sectionName = name.section(section);
      const also = (key: string) => translate(`settingsSearchAlso.${key}`);
      const rows = SETTINGS_SEARCH_ROWS[section].filter(([, , shown]) => !shown || shown(access)).map(([title, description, , by]) => ({
        title: translate(searchKey(title)),
        also: ALSO_ROWS.has(title) ? also(searchKey(title)) : "",
        // A line's link marks (<people>…</people>) aren't words to find or show.
        description: description ? translate(searchKey(description)).replace(/<\/?[a-z]+>/gu, "") : "",
        drawnBy: (by ?? []).map((key) => translate(searchKey(key))),
      }));
      const sectionAlso = ALSO_SECTIONS[section];
      const found = `${sectionName}\n${sectionAlso ? also(sectionAlso) : ""}`.toLocaleLowerCase().includes(wanted)
        ? rows
        : rows.filter((row) => {
          const text = `${row.title}\n${row.also}\n${row.description}`.toLocaleLowerCase();
          return words.every((word) => text.includes(word));
        });
      if (found.length > 0) {
        results.push({ section, path: `${name.group(group.id)} / ${sectionName}`, rows: found.map(({ title, description, drawnBy }) => ({ title, description, drawnBy })) });
      }
    }
  }
  return results;
}
