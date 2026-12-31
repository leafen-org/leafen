#!/usr/bin/env node

// Every event the organization's audit log names says what it did, not that
// something was done: a teamspace's owner made and unmade read as one line,
// an email domain allowed named no domain, and each new event did the same
// again until someone looked (2026-12-28). So an event is listed here by what
// its line says beside who and when, and one in the catalog
// (workspaceSettingsDialog auditEvents) that isn't fails the build, as does
// one the server writes that the catalog has no words for:
//
//   target   the thing it touched, by name, says it all (a page deleted)
//   change   what it was and became, whose, or which: the line keeps it under
//            the names every line does (internal/app/organization_audit_lines.go)
//            and organizationAuditModel.ts says it
//   itself   there is nothing more to say (the organization made)
//
// The server's own log names an administrator's change by its route
// (administratorAuditModel.ts administratorChanges): a route that changes
// something and is neither there nor listed here as keeping a line of its
// own, or as changing nothing, fails too, for it would read "서버 변경".
import { readdirSync, readFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..'), product = resolve(web, '..')

const words = (text) => text.trim().split(/\s+/u)
const says = {
  target: words(`
    account_history.view agent.command agent.connection.request_allowed agent.connection.request_declined agent.migration_scope.finished agent.migration_scope.granted agent.migration_scope.removed
    agent.service.tool_called agent.session.record agent.session.start agent_project.create blueprint.test_organization_made
    bot.created bot.deeper_allowed bot.deeper_withdrawn connection.create connection.expire connection.refresh content.read
    content.read_log.watch_off content.read_log.watch_on export.database_csv export.html export.markdown_csv export.notion_markdown
    export.page_markdown export.page_native_archive export.print_html managed_user.delete managed_user.delete_blocked
    managed_user.delete_cancel managed_user.delete_schedule managed_user.logout managed_user.password_reset
    managed_user.remove_external_workspace managed_user.suspend managed_user.unsuspend notion_admin.agent.status.update
    notion_admin.managed_user.session.revoke notion_admin.mcp_client.enterprise_access.allowed notion_admin.mcp_client.enterprise_access.denied
    notion_admin.mcp_client.revoke notion_admin.token.create notion_admin.token.revoke notion_admin.workspace_export.enqueue
    mcp.data_source_sql_query organization.saml.domain.challenge organization.saml.domain.verified organization.scim.group.updated
    organization.scim.token.created organization.scim.token.revoked organization.scim.user.created organization_member.guest_admit
    organization_member.guest_promote page.deletion_recovered page.permanently_deleted page.purged personal_access_token.create
    personal_access_token.revoke public_mutation.publish_site public_mutation.relink_sharing public_mutation.rotate_share_token public_mutation.unlink_sharing
    public_mutation.unpublish_site
    teamspace.archive teamspace.create teamspace.delete teamspace.join teamspace.keep_archived_shut teamspace.leave
    teamspace.open_archived teamspace.request teamspace.restore teamspace.set_default user.deleted view_link.closed view_link.opened view_link.secret_wrong
    workspace.activity.create workspace.activity.delete workspace.activity.edit workspace.activity.move workspace.activity.rename
    workspace.activity.restore workspace.content.browse_files workspace.content.browse_pages workspace.content.delete_file
    workspace.content.delete_page workspace.content.download_file workspace.content.open_page workspace.content.take_over_page
    workspace.content.trash_page workspace.created workspace.deleted workspace.invite_link.disable workspace.invite_link.enable
    workspace.invite_link.reset`),
  change: words(`
    account_email.add account_email.primary account_email.remove account_email.scim account_history.policy agent.approval agent_policy.update
    analytics.view_display.policy bot.duty_changed bot.owner_changed bot.renamed bot.settings_changed connection.change connection.disconnect
    connection.request content.read_log.readers content.read_log.viewed database.form.audience_changed database.page_rule.changed
    database.page_rule.created database.page_rule.left_closed database.page_rule.left_kept database.page_rule.left_opened
    database.page_rule.people_kept database.page_rule.people_named database.page_rule.removed database.page_rule.rows_closed
    database.page_rule.rows_kept database.property.access_changed managed_user.policies managed_user.update notion_admin.analytics_report.create
    notion_admin.agent.creation_policy.update notion_admin.agent.credit_limit.update notion_admin.agent.workspace_credit_limit.update
    notion_admin.credit_access_assignment.create notion_admin.credit_access_assignment.delete notion_admin.credit_access_assignment.move
    notion_admin.credit_access_policy.create notion_admin.credit_access_policy.delete notion_admin.credit_access_policy.update
    notion_admin.legal_hold.create notion_admin.legal_hold.export notion_admin.legal_hold.release notion_admin.legal_hold.update
    notion_admin.legal_hold.users.add notion_admin.legal_hold.users.remove notion_admin.permission_group.create
    notion_admin.permission_group.delete notion_admin.permission_group.member.add notion_admin.permission_group.member.remove
    notion_admin.permission_group.member.update notion_admin.permission_group.update organization.app_access.update
    organization.audit_retention.updated organization.dlp.updated organization.guest_mfa.update organization.legal_hold.created
    organization.legal_hold.released organization.legal_hold.scope_added organization.legal_hold.scope_removed
    organization.mcp_governance.blocked organization.mcp_governance.client_approve organization.mcp_governance.client_remove
    organization.mcp_governance.client_rename organization.mcp_governance.enabled organization.saml.updated organization.scim.user.updated
    organization.sign_in_policy.update organization_audit.export organization_discovery.export organization_owner.transfer
    organization_settings.admin_group_add organization_settings.admin_group_remove organization_settings.admin_role_add
    organization_settings.admin_role_remove organization_settings.analytics_retention organization_settings.domain_add
    organization_settings.domain_remove organization_settings.domain_verify organization_settings.feed_retention
    organization_settings.group_create organization_settings.group_delete organization_settings.group_member_add
    organization_settings.group_member_remove organization_settings.group_update organization_settings.member_deactivate
    organization_settings.member_reactivate organization_settings.member_remove organization_settings.member_role
    organization_settings.owner_transfer organization_settings.rename organization_settings.update
    organization_settings.workspace_creation_policy public_mutation.grant_permission public_mutation.remove_permission
    public_mutation.set_web_sharing public_mutation.update_permission teamspace.add_member teamspace.remove_member teamspace.respond
    teamspace.set_defaults teamspace.update teamspace.update_member teamspace.update_settings workspace.allowed_email_domain.add
    workspace.allowed_email_domain.remove workspace.connection_policies.update workspace.member.restricted workspace.member.unrestricted
    workspace.permission_group.create workspace.permission_group.delete workspace.permission_group.member_add
    workspace.permission_group.member_remove workspace.permission_group.owner_add workspace.permission_group.owner_remove
    workspace.permission_group.update workspace.settings.update workspace_guest.remove
    workspace_member.add workspace_member.invite workspace_member.invite_cancel workspace_member.join workspace_member.leave
    workspace_member.remove workspace_member.remove_by_managing_organization workspace_owner.add workspace_owner.remove
    workspace_owner.transfer`),
  itself: words(`
    app_oversight.disabled app_oversight.enabled app_strict.disabled app_strict.enabled organization.created organization.migrated
    organization.saml.return_address organization.scim.configuration.updated organization_audit.retention_prune`),
}

// The administrator's changes that keep a line of their own, by route, or change nothing.
const keptByItself = words(`
  POST:/admin/accounts POST:/admin/accounts/belongings PUT:/admin/accounts/{accountId}/administrator
  POST:/admin/accounts/{accountId}/cleanup PATCH:/admin/accounts/{accountId}/cleanup/{jobId}/assignments
  POST:/admin/accounts/{accountId}/cleanup/{jobId}/cancel POST:/admin/accounts/{accountId}/cleanup/{jobId}/commit
  POST:/admin/accounts/{accountId}/cleanup/{jobId}/retry POST:/admin/accounts/{accountId}/device-codes PUT:/admin/accounts/{accountId}/owner
  PUT:/admin/accounts/{accountId}/password POST:/admin/accounts/{accountId}/sessions/revoke
  POST:/admin/accounts/{accountId}/sessions/{sessionId}/revoke PATCH:/admin/accounts/{accountId}/state
  DELETE:/admin/accounts/{accountId}/two-step POST:/admin/auth-providers/{provider}/return PUT:/admin/backups/schedule
  POST:/admin/backups/this-computer/folder PUT:/admin/commercial-license
  DELETE:/admin/commercial-license POST:/admin/commercial-license/check PUT:/admin/network-proxy PUT:/admin/outward-connections
  POST:/admin/reports PUT:/admin/request-log POST:/admin/server-reset/passkey PUT:/admin/services/{service}
  PUT:/admin/services/{service}/workspaces/{serviceWorkspaceId}/owner PATCH:/admin/settings`)

const failures = []
const catalog = []
const walk = (node, path) => {
  if (typeof node === 'string') catalog.push(path)
  else for (const [key, value] of Object.entries(node)) walk(value, path ? `${path}.${key}` : key)
}
walk(JSON.parse(readFileSync(join(web, 'src/locales/en/workspaceSettingsDialog.json'), 'utf8')).auditEvents, '')
const listed = Object.values(says).flat()
for (const action of catalog) if (!listed.includes(action)) failures.push(`${action}: say here what its line tells beside who and when, and have it told`)
for (const action of listed) if (!catalog.includes(action)) failures.push(`${action}: listed here, but the log has no words for it (auditEvents)`)
for (const action of new Set(listed.filter((each, at) => listed.indexOf(each) !== at))) failures.push(`${action}: listed twice`)

for (const folder of ['internal/app', 'organization']) {
  for (const file of readdirSync(join(product, folder)).filter((name) => name.endsWith('.go') && !name.endsWith('_test.go'))) {
    const source = readFileSync(join(product, folder, file), 'utf8')
    for (const [, action] of source.matchAll(/rganizationAuditEvent\{[^{}]*?\bAction:\s*"([^"]+)"[^+]/gu)) {
      if (/\.[a-z]/u.test(action) && !catalog.includes(action) && action !== 'user_key_policy.update') failures.push(`${folder}/${file}: ${action} has no words in the log (auditEvents)`)
    }
  }
}

const model = readFileSync(join(web, 'src/components/admin/administratorAuditModel.ts'), 'utf8')
const named = [...model.slice(model.indexOf('const administratorChanges')).matchAll(/^\s*\[\/(\^.+)\/u, "\w+"\],$/gmu)].map(([, pattern]) => new RegExp(pattern, 'u'))
const routes = [...readFileSync(join(product, 'internal/app/route_classes_administrator.go'), 'utf8').matchAll(/"((?:[A-Z]+ )+)(\/[^"]*)"/gu)]
  .flatMap(([, methods, path]) => methods.trim().split(' ').filter((method) => method !== 'GET').map((method) => [method, path]))
for (const [method, path] of routes) {
  const known = named.some((pattern) => pattern.test(`${method} ${path}`)), own = keptByItself.includes(`${method}:${path}`)
  if (!known && !own) failures.push(`${method} ${path}: name it in administratorChanges, or list it here as keeping a line of its own`)
}
for (const route of keptByItself) if (!routes.some(([method, path]) => route === `${method}:${path}`)) failures.push(`${route.replace(':', ' ')}: listed here, but no such route`)

if (failures.length) {
  console.error(`Audit lines that wouldn't say what was done:\n${failures.map((each) => `  ${each}`).join('\n')}`)
  process.exit(1)
}
console.log(`Audit lines: ${catalog.length} events say what they did, ${routes.length} administrator's changes are named.`)
