package smoke

// undoneLater goes on where undoneAfterTheOffice ends: what undoes each
// migration since the apps' own updates. A new migration's goes at its end.
var undoneLater = map[string][]string{
	// Whether new versions of apps come by themselves, and what is remembered of each page plugin's.
	"native_app_updates_kept": {
		"ALTER TABLE leafen_app_platform_settings DROP COLUMN auto_update_off",
		"ALTER TABLE leafen_app_installs DROP COLUMN updates",
	},
	// It only takes comments left behind by moved blocks to where their blocks
	// are, and has their notices open them there: nothing to undo.
	"native_left_comments_brought_home": nil,
	// The trigger that reads a new block's backlinks made again to ask first
	// whether it has any: the one before is made again as the schema baseline
	// has it.
	"native_page_backlinks_new_blocks": {
		"DROP TRIGGER leafen_page_backlinks_block_insert",
		newBlockBacklinksAsAlwaysRead,
	},
	// The comments waiting for the lines they were said on. Those it took to a
	// sub-page itself stay there, as they are read there.
	"native_sub_page_line_comments": {
		"DROP TABLE leafen_comments_waiting",
	},
	// It only has databases made again for search: nothing to undo.
	"native_search_linked_source_names": nil,
	// Which accounts a company's login or directory made.
	"native_company_made_accounts": {
		"DROP TABLE leafen_company_made_accounts",
	},
	// It only takes databases that stand on their pages out of the trash:
	// nothing to undo.
	"native_databases_standing_on_their_pages": nil,
	// When each sign-in's person last proved it is them.
	"native_sign_in_proved": {
		"ALTER TABLE leafen_auth_sessions DROP COLUMN proved_at",
		"ALTER TABLE leafen_auth_app_sign_ins DROP COLUMN proved_at",
		"ALTER TABLE leafen_account_device_codes DROP COLUMN proved_at",
	},
	// Why a mail asked for at the login screen wasn't sent.
	"native_auth_mail_failure": {
		"DROP INDEX leafen_auth_messages_failure_idx",
		"ALTER TABLE leafen_auth_messages DROP COLUMN failure_code",
	},
	// It only has Hangul files kept as having no words read again: nothing to
	// undo.
	"native_hangul_words_read_again": nil,
	// An account's one mail of a kind: no two are there to undo.
	"native_auth_mails_apart": {
		"CREATE UNIQUE INDEX leafen_auth_messages_user_kind_v3_idx ON leafen_auth_messages (user_id, kind) WHERE format_version = 3",
	},
	// It only has the people who came in by an invitation gone over once more:
	// nothing to undo.
	"native_joined_invitees_named_throughout": nil,
	// Which login gave each list key, and its device.
	"native_switcher_key_logins": {
		"ALTER TABLE leafen_switcher_keys DROP COLUMN user_agent",
		"ALTER TABLE leafen_switcher_keys DROP COLUMN session_id",
	},
	// Where naming someone who is here already would open pages to them, until
	// the workspace's owner has chosen.
	"native_people_rule_waits": {"DROP TABLE leafen_people_rule_waits"},
	// When a company's accounts were let go. Those its OIDC login made go with
	// the table that keeps them.
	"native_company_made_oidc_accounts": {
		"ALTER TABLE leafen_company_made_accounts DROP COLUMN let_go_at",
	},
	// It only takes wikis' databases a version's restore took off their pages
	// out of the trash: nothing to undo.
	"native_wiki_databases_standing": nil,
	// The connection a company's domain left.
	"native_company_domain_gone": {
		"ALTER TABLE leafen_company_made_accounts DROP COLUMN domain_gone_from",
	},
	// Who left a workspace, and the rows its page rules named them on, closed
	// to them then.
	"native_workspace_left_members": {"DROP TABLE leafen_page_rule_closings", "DROP TABLE leafen_workspace_left_members"},
	// Who each former guest was as they left, and what a move brought of those who had left.
	"native_former_people_names": {
		"ALTER TABLE leafen_people_guests DROP COLUMN name",
		"ALTER TABLE leafen_people_guests DROP COLUMN avatar",
		"ALTER TABLE leafen_people_guests DROP COLUMN email",
		"ALTER TABLE leafen_workspace_left_members DROP COLUMN brought",
	},
	// The mail and pushes that wait take a notice of no workspace's. Run again it
	// makes the same two tables from these: nothing to undo.
	"native_placeless_deliveries": nil,
	// What a line of the server's audit log says beside before and after.
	"native_server_audit_details": {
		"ALTER TABLE leafen_server_settings_audit_events DROP COLUMN details",
	},
	"native_account_audit_details": {
		"ALTER TABLE leafen_administrator_account_audit_events DROP COLUMN details",
	},
	// Whether each person lets a page plugin know where they are.
	"native_app_locations": {
		"DROP TABLE leafen_app_locations",
	},
	// Kept values found by their property.
	"native_database_row_kept_values_property_index": {
		"DROP INDEX idx_leafen_database_row_kept_values_property",
	},
	// Which services a new server never had on.
	"native_services_never_on": {
		"ALTER TABLE leafen_server_settings DROP COLUMN services_never_on",
	},
	// Whether each account came as the company's own or from outside, and
	// when the administrators were told of those only they can say it of.
	"native_account_belongings": {
		"DROP TABLE leafen_account_belongings",
		"ALTER TABLE leafen_server_settings DROP COLUMN belongings_told_at",
	},
	// Whose each page plugin's outside login is, and by which client.
	"native_app_login_account": {
		"ALTER TABLE leafen_app_oauth_tokens DROP COLUMN client",
		"ALTER TABLE leafen_app_oauth_tokens DROP COLUMN account",
	},
	// Which unproven addresses of accounts another's word gave them.
	"native_given_account_emails": {
		"ALTER TABLE leafen_unproven_account_emails DROP COLUMN given",
	},
	// By whom each came into a workspace, who started an organization that
	// passed on, and which accounts were held for an administrator to say.
	"native_company_word": {
		"DROP TRIGGER leafen_workspace_let_in_left",
		"DROP TRIGGER leafen_organization_starters_passed_on",
		"DROP TABLE leafen_workspace_let_in",
		"DROP TABLE leafen_organization_starters",
		"ALTER TABLE leafen_account_belongings DROP COLUMN held",
	},
	// Rows of a table that stood on a page by themselves, in tables again; and
	// what may be a secret in the paths kept of the calls page plugins made.
	// Neither makes anything of the schema's, and run again finds nothing left
	// to do: nothing to undo.
	"native_table_rows_back_in_tables": nil,
	"native_app_relay_paths_hidden":    nil,
	// Where the source of each page plugin's package is.
	"native_app_package_repository": {
		"ALTER TABLE leafen_app_packages DROP COLUMN repository",
	},
	// The index of the files whose words are to be read again. Those it marked
	// stay marked, and are read once more.
	"native_pdf_words_read_again": {
		"DROP INDEX idx_leafen_file_text_extracts_again",
	},
	// What goes along with a data source to another page, as it was before a
	// database's page rules went too.
	"native_page_rules_follow_database": {
		"DROP TRIGGER leafen_database_settings_follow_source",
		"CREATE TRIGGER `leafen_database_settings_follow_source`\n" +
			"\t\tAFTER UPDATE OF `page_id` ON `leafen_data_sources`\n" +
			"\t\tWHEN OLD.`page_id` IS NOT NEW.`page_id` AND NEW.`page_id` != '' BEGIN\n" +
			"\t\t\tUPDATE `leafen_database_task_features` SET `page_id` = NEW.`page_id`\n" +
			"\t\t\tWHERE `data_source_id` = NEW.`id` AND `page_id` != NEW.`page_id`;\n" +
			"\t\t\tUPDATE `leafen_database_sprints` SET `page_id` = NEW.`page_id`\n" +
			"\t\t\tWHERE `data_source_id` = NEW.`id` AND `page_id` != NEW.`page_id`;\n" +
			"\t\tEND",
	},
	// Shares' roles checked again, content edit among them: made again from
	// what is there, as it was before. Nothing to undo.
	"native_page_share_content_edit": nil,
	// Which shares of a database that read it make pages in it.
	"native_share_page_making": {
		"ALTER TABLE leafen_page_permissions DROP COLUMN makes_pages",
		"ALTER TABLE leafen_database_shares DROP COLUMN makes_pages",
	},
	// The checks of one time against another, let go of. A table without them
	// takes every row it took with them, and run again it leaves such a table
	// as it is: nothing to undo.
	"native_time_order_checks_let_go": nil,
	// How many calls page plugins' hooks refused.
	"native_app_hook_refusals": {
		"DROP TABLE leafen_app_hook_refusals",
	},
	// What an agent's connection made or allowed beside connections and logins.
	"native_made_through_agents": {
		"DROP TABLE leafen_made_through_agents",
		"DROP INDEX idx_leafen_notion_personal_access_tokens_made_by",
		"DROP INDEX idx_leafen_app_passwords_made_by",
		"DROP INDEX idx_leafen_service_app_passwords_made_by",
		"ALTER TABLE leafen_mcp_connections DROP COLUMN expiry_noted",
		"ALTER TABLE leafen_notion_personal_access_tokens DROP COLUMN created_by_connection",
		"ALTER TABLE leafen_app_passwords DROP COLUMN created_by_connection",
		"ALTER TABLE leafen_service_app_passwords DROP COLUMN created_by_connection",
	},
	// It only makes the template each Sprints database's sprints start from,
	// and run again finds it there: nothing to undo.
	"native_sprint_database_templates": nil,
	// The comments kept for a legal hold, their files first.
	"native_held_comments": {
		"DROP TABLE leafen_held_comment_files",
		"DROP TABLE leafen_held_comments",
	},
	// The pages a content search being made has found.
	"native_organization_discovery_found": {"DROP TABLE leafen_organization_discovery_found"},
	// They give what a view and a sprint table from before lack, and run again
	// find it there: nothing to undo.
	"native_views_own_order":     nil,
	"native_sprint_table_widths": nil,
	// When another last took someone out of a teamspace.
	"native_teamspace_taken_out": {"ALTER TABLE leafen_teamspace_members DROP COLUMN taken_out_at"},
	// What runs of page plugins answered, for their undo, and which were undone.
	"native_app_run_undos": {
		"DROP TABLE leafen_app_run_undos",
		"ALTER TABLE leafen_app_runs DROP COLUMN undo_output",
	},
	// How a text column made a number reads its words. What templates hold,
	// converted with it, is as a change of type leaves it now.
	"native_property_conversion_number_marks": {"ALTER TABLE leafen_database_property_conversions DROP COLUMN number_marks"},
	// It has search read again the rows of databases that lost a property: nothing to undo.
	"native_deleted_property_values_search": nil,
	// How far the buttons a changed property is set by are converted, and
	// where a workspace's buttons are found.
	"native_property_conversion_buttons": {
		"ALTER TABLE leafen_database_property_conversions DROP COLUMN buttons",
		"DROP INDEX idx_leafen_blocks_buttons",
		"DROP INDEX idx_leafen_database_properties_buttons",
	},
	// How far the databases whose pages are to be as verified as their cells
	// say have come. What they name since, and naming no property deleted for
	// good, is as one made now does, and run again it finds none left.
	"native_verification_follow": {
		"DROP INDEX idx_leafen_data_sources_verification_follow",
		"ALTER TABLE leafen_data_sources DROP COLUMN verification_follow",
	},
	// Whether an archived teamspace goes on letting in the rest of its workspace.
	"native_teamspace_archived_outside": {"ALTER TABLE leafen_teamspaces DROP COLUMN archived_outside"},
	// How a directory says its people are reached, and what kind of employee they are.
	"native_scim_people_contact": {
		"ALTER TABLE leafen_sso_people DROP COLUMN user_type",
		"ALTER TABLE leafen_sso_people DROP COLUMN work_phone",
		"ALTER TABLE leafen_sso_people DROP COLUMN mobile_phone",
		"ALTER TABLE leafen_sso_people DROP COLUMN email_type",
		"ALTER TABLE leafen_sso_people DROP COLUMN alternate_email",
		"ALTER TABLE leafen_sso_people DROP COLUMN alternate_email_type",
	},
	// What an import's report is made of, kept beside it.
	"native_notion_migration_report_makings": {"DROP TABLE leafen_notion_migration_report_makings"},
	// Whom the company made a guest of an organization, by its word.
	"native_guest_words": {
		"DROP TRIGGER leafen_organization_guest_words_member",
		"DROP TRIGGER leafen_organization_guest_words_admitted",
		"DROP TABLE leafen_organization_guest_words",
	},
	// Which pages left what a legal hold keeps them by.
	"native_legal_hold_moved_pages": {
		"DROP TRIGGER leafen_legal_hold_moved_page",
		"DROP TRIGGER leafen_legal_hold_moved_database",
		"DROP TRIGGER leafen_legal_hold_moved_sub_item",
		"DROP TRIGGER leafen_legal_hold_moved_sub_item_gone",
		"DROP TRIGGER leafen_legal_hold_moved_wiki",
		"DROP VIEW leafen_legal_hold_leaving_kept",
		"DROP TABLE leafen_organization_legal_hold_moved_pages",
		"DROP TABLE leafen_legal_hold_leaving",
	},
	// It makes anew the index of the access requests that wait, and run again
	// makes it the same: nothing to undo.
	"native_database_access_requests_apart": nil,
	// The links by which things go to other Leafens, what was brought in by one and what of it is kept shut.
	"native_share_by_link": {
		"DROP TRIGGER trg_leafen_bring_ins_workspace_delete",
		"DROP TABLE leafen_take_link_kept",
		"DROP TABLE leafen_take_links",
		"DROP TABLE leafen_bring_in_parts",
		"DROP TABLE leafen_bring_ins",
		"DROP TABLE leafen_shared_lists",
		"DROP TABLE leafen_held_things",
		"DROP TABLE leafen_brought_pages",
		"DROP TABLE leafen_outside_reads",
	},
}
