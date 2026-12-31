#!/usr/bin/env node

// Every row a settings section draws is found by the settings search
// (components/settings/settingsWindowSearch.ts): a row the index leaves out
// can't be found, and a hand-kept index falls behind the rows (2026-11-06:
// 107 rows, from "선호하는 이름" to "앱 설치"; 2026-11-07: "백업 폴더", and
// the rows under 법적 보존). This check reads the names the settings' sources
// draw a row under — `<strong>{t("…")}</strong>` and the `title` of
// SettingRow, SettingField, SettingSwitch and SettingRowGroup — and stops the
// build when one is neither in the index nor left out below with its reason.

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const webRoot = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const sourceRoot = join(webRoot, 'src')
const DEFAULT_NAMESPACE = 'workspaceSettingsDialog'

// What the settings draw that isn't a setting to find, by why.
const LEFT_OUT = {
  // Drawn only for a server of an earlier release, which the app's window may meet; later ones keep OIDC on an SSO connection.
  earlierServer: ['serverConsole:providers.useOidc', 'serverConsole:providers.displayName', 'serverConsole:providers.issuer', 'serverConsole:providers.scopes'],
  // A value read out, not a setting: last and next runs, counts, versions.
  readout: [
    'serverConsole:backup.lastFile', 'serverConsole:backup.keptFile', 'serverConsole:schedule.followsPrimary', 'serverConsole:schedule.kept',
    'serverConsole:schedule.lastAttempt', 'serverConsole:schedule.lastSuccess', 'serverConsole:schedule.next', 'serverConsole:schedule.openedTitle',
    'serverConsole:report.takeLinks', // Drawn only while there are such files.
    'serverConsole:report.files', 'serverConsole:report.sessions', 'serverConsole:report.users', 'serverConsole:report.workspaces',
    'serverConsole:updates.available', 'serverConsole:standby.versionPair', 'serverConsole:standby.olderUntil', 'serverConsole:apps.usage.endpointPublic',
    // What a held commercial license file says (AdministratorCommercialLicense.tsx).
    'serverConsole:license.status', 'serverConsole:license.number', 'serverConsole:license.licensee', 'serverConsole:license.term',
    'serverConsole:license.seats', 'serverConsole:license.support',
    'workspaceAnalytics:viewsCount', 'workspaceSettingsDialog:usageExpiredRow', 'workspaceSettingsDialog:groupsEmptyTitle', 'workspaceSettingsDialog:groupsNoMatchTitle',
    'workspaceSettingsDialog:move.movedPeopleTitle', 'workspaceSettingsDialog:move.movedPublicTitle',
    'workspaceSettingsDialog:move.movedFormsTitle',
    // A finished move's report, shown on the new server until it is put away.
    'serverConsole:serverMove.movedInTitle',
    // The backup made before the last reset, shown while it is kept (ServerResetSection.tsx).
    'serverConsole:reset.backupTitle',
    'firstInstall:agentsConnected',
    // The last mail that couldn't be sent, shown while there is one (AdministratorMailFailure.tsx).
    'serverConsole:email.unsent',
    // A heading over accounts, shown only while there are some to choose for (AdministratorAccountBelongings.tsx).
    'serverConsole:belongings.held',
    'serverConsole:belongings.recorded',
    // The certificate an app's address has, in the app's own window under the address (PlatformAppCertificate.tsx).
    'serverConsole:apps.platform.certificate.given',
    // One of the passkeys there are, in the window that manages them.
    'workspaceSettingsDialog:passkeyNumbered',
    // The reader's own role in the organization, under its name.
    'workspaceSettingsDialog:organizationYourRole',
  ],
  // An action shown only while a saved secret is there to clear.
  clearSecret: [
    'serverConsole:email.clearPassword', 'serverConsole:placeSearch.clear', 'serverConsole:providers.clearSecret',
    'networkProxy:clearPassword',
  ],
  // A step of a form being filled in (a token, a key, a webhook, an app account, a new server account, two-step setup).
  formStep: [
    'serverConsole:users.email', 'serverConsole:users.name',
    'workspaceSettingsDialog:enterCodeTitle', 'workspaceSettingsDialog:scanQrTitle', 'workspaceSettingsDialog:webhookSecretTitle',
    'workspaceSettingsDialog:apiKeyTitle', 'workspaceSettingsDialog:connectionApps.open', 'workspaceSettingsDialog:keyExpiryLabel',
    'workspaceSettingsDialog:keyScopeLabel', 'workspaceSettingsDialog:newManualTokenTitle', 'workspaceSettingsDialog:appAccountName',
    'workspaceSettingsDialog:agents.instructionTitle', 'workspaceSettingsDialog:agents.kind.app', 'workspaceSettingsDialog:agents.promptTitle',
    'workspaceSettingsDialog:agents.thisComputer', 'workspaceSettingsDialog:agents.otherComputer', 'workspaceSettingsDialog:agents.phoneSendTitle',
    'workspaceSettingsDialog:personalAccessTokenExpiryLabel', 'workspaceSettingsDialog:developerTools.mcpTokenName',
    'workspaceSettingsDialog:agents.openPage',
    // The backups' password being chosen or typed, under the rows found (BackupProtection.tsx, PersonSteps.tsx).
    'serverConsole:protection.newPassword', 'serverConsole:protection.confirmPassword', 'serverConsole:protection.openLabel',
    // A code this server made for another, shown once made (ServerMoveSetting.tsx, StandbySetting.tsx).
    'serverConsole:serverMove.inCodeLabel', 'serverConsole:standby.codeLabel',
  ],
  // A box of an app's review, there while the app is being installed; after that its own window has the switch.
  appReview: ['serverConsole:apps.credentials.enabled'],
  // A switch in one installed app's own window, opened from its row (PlatformAppEndpoints.tsx and PlatformAppHookAddresses.tsx in PlatformAppNetworkDialog.tsx).
  appWindow: ['serverConsole:apps.platform.endpointOpenTitle', 'serverConsole:apps.platform.hookAddresses.administrators'],
  // A line saying what a part needs first, beside the way to it: a backup place, under what a restore left.
  needsFirst: ['serverConsole:restore.needsBackup'],
  // The name over the members' own list on a tablet, which the members' tab finds.
  listHeading: ['workspaceSettingsDialog:membersManageTitle'],
  // One person's or one organization's own panel, opened from a list.
  detailPanel: [
    'workspaceSettingsDialog:managedUserDelete', 'workspaceSettingsDialog:managedUserDeletionScheduled',
    'workspaceSettingsDialog:managedUserEdit', 'workspaceSettingsDialog:managedUserExternal',
    'workspaceSettingsDialog:managedUserPasswordReset', 'workspaceSettingsDialog:managedUsersLogout',
    'workspaceSettingsDialog:enterpriseMcpWorkspace',
  ],
  // The 연결 section's "관리" view, which the section opens to by its own button.
  manageView: [
    'workspaceSettingsDialog:automationWebhooksField', 'workspaceSettingsDialog:customMcpAllowlistField',
    'workspaceSettingsDialog:customMcpServersField', 'workspaceSettingsDialog:tokenCreatorsField',
  ],
}

function sources(directory) {
  const files = []
  for (const name of readdirSync(directory)) {
    const path = join(directory, name)
    if (statSync(path).isDirectory()) files.push(...sources(path))
    else if (name.endsWith('.tsx') && !/(Dialog|Sheet|Popover|Menu)\.tsx$/u.test(name)) files.push(path)
  }
  return files
}

const settingsSources = [
  ...sources(join(sourceRoot, 'components', 'settings')),
  ...sources(join(sourceRoot, 'components', 'account')),
  ...sources(join(sourceRoot, 'components', 'admin')),
  ...sources(join(sourceRoot, 'organization')),
  ...readdirSync(join(sourceRoot, 'components'))
    .filter((name) => /^WorkspaceSettings.*\.tsx$/u.test(name) || name === 'NotionAdminApiPanel.tsx')
    .map((name) => join(sourceRoot, 'components', name)),
]

const index = readFileSync(join(sourceRoot, 'components', 'settings', 'settingsWindowSearch.ts'), 'utf8')
const indexed = new Set([...index.matchAll(/"((?:[A-Za-z]+:)?[\w.]+)"/gu)]
  .map(([, key]) => (key.includes(':') ? key : `${DEFAULT_NAMESPACE}:${key}`)))
const leftOut = new Set(Object.values(LEFT_OUT).flat())

const missing = []
for (const path of settingsSources) {
  const text = readFileSync(path, 'utf8')
  const namespace = /useTranslation\(\[?"(\w+)"/u.exec(text)?.[1] ?? DEFAULT_NAMESPACE
  // Also a block's subhead and an organization policy's switch, whose names a
  // span holds (2026-12-02: "비밀번호와 2단계 인증 요구" and "게스트 2단계 인증
  // 요구" weren't found).
  const names = [
    ...text.matchAll(/<strong>\{t\(\s*"([\w.:]+)"/gu),
    ...text.matchAll(/<Setting(?:Row|Field|Switch|RowGroup)\s+title=\{t\(\s*"([\w.:]+)"/gu),
    ...text.matchAll(/organizationSubhead\}>\s*<span>\{t\(\s*"([\w.:]+)"/gu),
    ...text.matchAll(/sharingPolicyToggle\}[^<]{0,300}>\s*<span>\{t\(\s*"([\w.:]+)"/gu),
  ].map(([, key]) => (key.includes(':') ? key : `${namespace}:${key}`))
  for (const name of new Set(names)) {
    if (!indexed.has(name) && !leftOut.has(name)) missing.push(`${relative(webRoot, path)}: ${name}`)
  }
}

if (missing.length > 0) {
  console.error('Settings rows the settings search can\'t find — add each to settingsWindowSearch.ts (with what draws it, if a choice does),')
  console.error('or leave it out in scripts/check-settings-search-index.mjs with its reason:')
  for (const line of missing) console.error(`  ${line}`)
  process.exit(1)
}
