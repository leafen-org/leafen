package app

// The product migrations from version 972, in version order, after those of
// schema_migration_definitions_0971.go. schema_migration_definitions.go says
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0972 = []productMigration{
	{version: 972, name: "native_scim_enterprise_profile", checksum: nativeSCIMEnterpriseProfileChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSCIMEnterpriseProfileSchema, validate: validateNativeSCIMEnterpriseProfileSchema},
	{version: 973, name: "native_service_invitations", checksum: nativeServiceInvitationsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeServiceInvitationsSchema, validate: validateNativeServiceInvitationsSchema},
	{version: 974, name: "native_account_landing_bands_closed", checksum: nativeAccountLandingBandsClosedChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativeAccountLandingBandsSchema, validate: validateNativeAccountLandingBandsSchema},
	{version: 975, name: "native_app_endpoint_cut_runs", checksum: nativeAppEndpointCutRunsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeAppEndpointCutRunsSchema, validate: validateNativeAppEndpointCutRunsSchema},
	{version: 976, name: "native_platform_apps_off", checksum: nativePlatformAppsOffChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePlatformAppsOffSchema, validate: validateNativePlatformAppsOffSchema},
	{version: 977, name: "native_service_invitation_owners", checksum: nativeServiceInvitationOwnersChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeServiceInvitationOwnersSchema, validate: validateNativeServiceInvitationOwnersSchema},
	{version: 978, name: "native_page_people_count", checksum: nativePagePeopleCountChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePagePeopleCountSchema, validate: validateNativePagePeopleCountSchema},
	{version: 979, name: "native_sign_in_app_window", checksum: nativeSignInAppWindowChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSignInAppWindowSchema, validate: validateNativeSignInAppWindowSchema},
	{version: 980, name: "native_workspace_import_batch_top_items_index", checksum: nativeWorkspaceImportBatchTopItemsIndexChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeWorkspaceImportBatchTopItemsIndex, validate: validateNativeWorkspaceImportBatchTopItemsIndex},
	{version: 981, name: "native_block_trash_retention_jobs", checksum: nativeBlockTrashRetentionJobsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeBlockTrashRetentionJobsSchema, validate: validateNativeBlockTrashRetentionJobsSchema},
	{version: 982, name: "native_page_trash_retention_jobs", checksum: nativePageTrashRetentionJobsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageTrashRetentionJobsSchema, validate: validateNativePageTrashRetentionJobsSchema},
	{version: 983, name: "native_undo_holds", checksum: nativeUndoHoldsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeUndoHoldsSchema, validate: validateNativeUndoHoldsSchema},
	{version: 984, name: "native_account_early_access_cards_closed", checksum: nativeAccountEarlyAccessCardsClosedChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativeAccountEarlyAccessCardsSchema, validate: validateNativeAccountEarlyAccessCardsSchema},
	{version: 985, name: "native_page_link_targets", checksum: nativePageLinkTargetsChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-022", "instance-product-export"),
		up:     ensureNativePageLinkTargetsSchema, validate: validateNativePageLinkTargetsSchema},
	{version: 986, name: "native_sign_in_places", checksum: nativeSignInPlacesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSignInPlacesSchema, validate: validateNativeSignInPlacesSchema},
	{version: 987, name: "native_page_state_changes", checksum: nativePageStateChangesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageStateChangesSchema, validate: validateNativePageStateChangesSchema},
	{version: 988, name: "native_form_answer_receipts_unnamed", checksum: nativeFormAnswerReceiptsUnnamedChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     letGoOfFormAnswerRespondents, validate: validateFormAnswerRespondentsLetGo},
	{version: 989, name: "native_database_automation_paused_detail", checksum: nativeDatabaseAutomationPausedDetailChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeDatabaseAutomationPausedDetailSchema, validate: validateNativeDatabaseAutomationPausedDetailSchema},
	{version: 990, name: "native_form_web_answers_unnamed", checksum: nativeFormWebAnswersUnnamedChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     letGoOfFormWebAnswerRespondents, validate: validateFormWebAnswerRespondentsLetGo},
	{version: 991, name: "native_platform_app_events", checksum: nativePlatformAppEventsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePlatformAppEventsSchema, validate: validateNativePlatformAppEventsSchema},
	{version: 992, name: "native_form_answer_renewals_unnamed", checksum: nativeFormAnswerRenewalsUnnamedChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     letGoOfFormAnswerMomentRenewals, validate: validateFormAnswerMomentRenewalsLetGo},
	{version: 993, name: "native_app_person_data_any_install", checksum: nativeAppPersonDataAnyInstallChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeAppPersonDataAnyInstallSchema, validate: validateNativeAppPersonDataAnyInstallSchema},
	{version: 994, name: "native_workspace_file_blocks_index", checksum: nativeWorkspaceFileBlocksIndexChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     ensureNativeWorkspaceFileBlocksIndex, validate: validateNativeWorkspaceFileBlocksIndex},
	{version: 995, name: "native_outside_invitation_mails", checksum: nativeOutsideInvitationMailsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeOutsideInvitationMailsSchema, validate: validateNativeOutsideInvitationMailsSchema},
	{version: 996, name: "native_sidebar_default_shortcuts_let_go", checksum: nativeSidebarDefaultShortcutsLetGoChecksum,
		impact: schemaMigrationImpact("BPR-038,BPR-040", "instance-product-export"),
		up:     letGoOfSidebarDefaultShortcuts, validate: validateSidebarDefaultShortcutsLetGo},
	{version: 997, name: "native_page_deletion_hold_revision", checksum: nativePageDeletionHoldRevisionChecksum,
		impact: schemaMigrationImpact("BPR-005,BPR-016,BPR-039", "instance-product-export"),
		up:     ensureNativePageDeletionHoldRevisionSchema, validate: validateNativePageDeletionHoldRevisionSchema},
	{version: 998, name: "native_office_engines_taken_from_apps", checksum: nativeOfficeEnginesTakenFromAppsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     letOfficeTakeItsEngineApps, validate: validateOfficeTookItsEngineApps},
	{version: 999, name: "native_office_editor_workspaces_hidden", checksum: nativeOfficeEditorWorkspacesHiddenChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     hideOfficeEditorWorkspaces, validate: validateOfficeEditorWorkspacesHidden},
	{version: 1000, name: "native_service_switches", checksum: nativeServiceSwitchesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeServiceSwitchesSchema, validate: validateNativeServiceSwitchesSchema},
	{version: 1001, name: "native_sso_oidc_providers", checksum: nativeSSOOIDCProvidersChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSSOOIDCProvidersSchema, validate: validateNativeSSOOIDCProvidersSchema},
	{version: 1002, name: "native_sso_directory_groups", checksum: nativeSSODirectoryGroupsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSSODirectoryGroupsSchema, validate: validateNativeSSODirectoryGroupsSchema},
	{version: 1003, name: "native_company_groups_in_use", checksum: nativeCompanyGroupsInUseChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeCompanyGroupsInUseSchema, validate: validateNativeCompanyGroupsInUseSchema},
	{version: 1004, name: "native_property_conversion_cell_spans", checksum: nativePropertyConversionCellSpansChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativePropertyConversionCellSpansSchema, validate: validateNativePropertyConversionCellSpansSchema},
	{version: 1005, name: "native_search_linked_database_names", checksum: nativeSearchLinkedDatabaseNamesChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchLinkedDatabaseNames,
		validate: validateSearchLinkedDatabaseNamesRequeued},
	{version: 1006, name: "native_account_start_screen", checksum: nativeAccountStartScreenChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativeAccountStartScreenSchema, validate: validateNativeAccountStartScreenSchema},
	{version: 1007, name: "native_credit_access_company_groups", checksum: nativeCreditAccessCompanyGroupsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeCreditAccessCompanyGroupsSchema, validate: validateNativeCreditAccessCompanyGroupsSchema},
	{version: 1008, name: "native_page_drafts", checksum: nativePageDraftsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageDraftsSchema, validate: validateNativePageDraftsSchema},
	{version: 1009, name: "native_page_draft_holdings_index", checksum: nativePageDraftHoldingsIndexChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageDraftHoldingsIndex, validate: validateNativePageDraftHoldingsIndex},
	{version: 1010, name: "native_company_group_places_by_people", checksum: nativeCompanyGroupPlacesByPeopleChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeCompanyGroupPlacesByPeopleSchema, validate: validateNativeCompanyGroupPlacesByPeopleSchema},
	{version: 1011, name: "native_database_row_mention_cells_index", checksum: nativeDatabaseRowMentionCellsIndexChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeDatabaseRowMentionCellsIndex, validate: validateNativeDatabaseRowMentionCellsIndex},
	{version: 1012, name: "native_platform_app_events_app_turn", checksum: nativePlatformAppEventsAppTurnChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePlatformAppEventsAppTurnIndex, validate: validateNativePlatformAppEventsAppTurnIndex},
	{version: 1013, name: "native_page_draft_opened_in", checksum: nativePageDraftOpenedInChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageDraftOpenedInSchema, validate: validateNativePageDraftOpenedInSchema},
	{version: 1014, name: "native_service_accounts_version", checksum: nativeServiceAccountsVersionChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeServiceAccountsVersionSchema, validate: validateNativeServiceAccountsVersionSchema},
	{version: 1015, name: "native_oidc_provider_server_network", checksum: nativeOIDCServerNetworkChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeOIDCServerNetworkSchema, validate: validateNativeOIDCServerNetworkSchema},
	{version: 1016, name: "native_workspace_document_holders", checksum: nativeWorkspaceDocumentHoldersChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021,BPR-022", "instance-product-export"),
		up:     ensureNativeWorkspaceDocumentHoldersIndex, content: requeueSearchEmbeddedDocuments,
		validate: validateNativeWorkspaceDocumentHoldersIndex},
	{version: 1017, name: "native_database_row_title_index", checksum: nativeDatabaseRowTitleIndexChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeDatabaseRowTitleIndex, validate: validateNativeDatabaseRowTitleIndex},
	{version: 1018, name: "native_relation_backlinks_two_way", checksum: nativeRelationBacklinksTwoWayChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeRelationBacklinksTwoWaySchema, validate: validateNativeRelationBacklinksTwoWaySchema},
	{version: 1019, name: "native_search_file_names_shown", checksum: nativeSearchFileNamesShownChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchFileNamesShown, validate: validateSearchFileNamesShownRequeued},
	{version: 1020, name: "native_page_title_spans_mended", checksum: nativePageTitleSpansMendedChecksum,
		impact:  schemaMigrationImpact("BPR-002,BPR-008,BPR-012", "instance-product-export"),
		content: mendBrokenPageTitleSpans, validate: validatePageTitleSpansMended},
	{version: 1021, name: "native_app_catalog_package_parts", checksum: nativeAppCatalogPackagePartsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeAppCatalogPackagePartsSchema, validate: validateNativeAppCatalogPackagePartsSchema},
	{version: 1022, name: "native_database_row_made_times_mended", checksum: nativeDatabaseRowMadeTimesMendedChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     mendDatabaseRowMadeTimes, validate: validateDatabaseRowMadeTimesMended},
	{version: 1023, name: "native_page_history_naming", checksum: nativePageHistoryNamingChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-014", "instance-product-export"),
		up:     ensureNativePageHistoryNamingSchema, validate: validateNativePageHistoryNamingSchema},
	{version: 1024, name: "native_page_anchor_block_length", checksum: nativePageAnchorBlockLengthChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativePageAnchorBlockLengthSchema, validate: validateNativePageAnchorBlockLengthSchema},
	{version: 1025, name: "native_deleted_database_linked_views", checksum: nativeDeletedDatabaseLinkedViewsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeDeletedDatabaseLinkedViewsSchema, validate: validateNativeDeletedDatabaseLinkedViewsSchema},
	{version: 1026, name: "native_settings_file_references", checksum: nativeSettingsFileReferencesChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-014", "instance-product-export"),
		up:     ensureNativeSettingsFileReferencesSchema, content: referenceSettingsFilesKept,
		validate: validateNativeSettingsFileReferencesSchema},
	{version: 1027, name: "native_app_updates_kept", checksum: nativeAppUpdatesKeptChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeAppUpdatesKeptSchema, validate: validateNativeAppUpdatesKeptSchema},
	{version: 1028, name: "native_left_comments_brought_home", checksum: nativeLeftCommentsBroughtHomeChecksum,
		impact:  schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		content: bringLeftCommentsHome, validate: validateLeftCommentsBroughtHome},
	{version: 1029, name: "native_page_backlinks_new_blocks", checksum: nativePageBacklinksNewBlocksChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativePageBacklinksNewBlocksSchema, validate: validateNativePageBacklinksNewBlocksSchema},
	{version: 1030, name: "native_sub_page_line_comments", checksum: nativeSubPageLineCommentsChecksum,
		impact: schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		up:     ensureNativeCommentsWaitingSchema, content: settleSubPageLineComments, validate: validateSubPageLineCommentsSettled},
	{version: 1031, name: "native_search_linked_source_names", checksum: nativeSearchLinkedSourceNamesChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchLinkedSourceNames,
		validate: validateSearchLinkedSourceNamesRequeued},
	{version: 1032, name: "native_company_made_accounts", checksum: nativeCompanyMadeAccountsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeCompanyMadeAccountsSchema, validate: validateNativeCompanyMadeAccountsSchema},
	{version: 1033, name: "native_databases_standing_on_their_pages", checksum: nativeDatabasesStandingOnTheirPagesChecksum,
		impact:  schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		content: standHalfBackDatabases, validate: validateHalfBackDatabasesStand},
	{version: 1034, name: "native_sign_in_proved", checksum: nativeSignInProvedChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeSignInProvedSchema, validate: validateNativeSignInProvedSchema},
	{version: 1035, name: "native_auth_mail_failure", checksum: nativeAuthMailFailureChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthMailFailureSchema, validate: validateNativeAuthMailFailureSchema},
	{version: 1036, name: "native_hangul_words_read_again", checksum: nativeHangulWordsReadAgainChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: rereadHangulWithoutWords, validate: validateHangulWithoutWordsReread},
	{version: 1037, name: "native_auth_mails_apart", checksum: nativeAuthMailsApartChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthMailsApartSchema, validate: validateNativeAuthMailsApartSchema},
	{version: 1038, name: "native_joined_invitees_named_throughout", checksum: nativeJoinedInviteesNamedChecksum,
		impact:  schemaMigrationImpact("BPR-004,BPR-018", "instance-product-export"),
		content: goOverJoinedInviteesAgain, validate: validateJoinedInviteesGoneOver},
	{version: 1039, name: "native_switcher_key_logins", checksum: nativeSwitcherKeyLoginsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeSwitcherKeyLoginsSchema, validate: validateNativeSwitcherKeyLoginsSchema},
	{version: 1040, name: "native_people_rule_waits", checksum: nativePeopleRuleWaitsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-018", "instance-product-export"),
		up:     ensureNativePeopleRuleWaitsSchema, content: pairPeopleInvitedByPlans, validate: validateNativePeopleRuleWaitsSchema},
	{version: 1041, name: "native_company_made_oidc_accounts", checksum: nativeCompanyMadeOIDCChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeCompanyMadeOIDCAccountsSchema, validate: validateNativeCompanyMadeOIDCAccountsSchema},
	{version: 1042, name: "native_wiki_databases_standing", checksum: nativeWikiDatabasesStandingChecksum,
		impact:  schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		content: standLostWikiDatabases, validate: validateLostWikiDatabasesStand},
	{version: 1043, name: "native_company_domain_gone", checksum: nativeCompanyDomainGoneChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeCompanyDomainGoneSchema, validate: validateNativeCompanyDomainGoneSchema},
	{version: 1044, name: "native_workspace_left_members", checksum: nativeWorkspaceLeftMembersChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-018", "instance-product-export"),
		up:     ensureNativeWorkspaceLeftMembersSchema, content: closeWhatLeftPeopleHeld, validate: validateNativeWorkspaceLeftMembersSchema},
	{version: 1045, name: "native_former_people_names", checksum: nativeFormerPeopleNamesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-018", "instance-product-export"),
		up:     ensureFormerPeopleNamesSchema, validate: validateFormerPeopleNamesSchema},
	{version: 1046, name: "native_placeless_deliveries", checksum: nativePlacelessDeliveriesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-018", "instance-product-export"),
		up:     ensureNativePlacelessDeliveriesSchema, validate: validateNativePlacelessDeliveriesSchema},
	{version: 1047, name: "native_server_audit_details", checksum: nativeServerAuditDetailsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeServerAuditDetailsSchema, validate: validateNativeServerAuditDetailsSchema},
	{version: 1048, name: "native_account_audit_details", checksum: nativeAccountAuditDetailsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAccountAuditDetailsSchema, validate: validateNativeAccountAuditDetailsSchema},
	{version: 1049, name: "native_app_locations", checksum: nativeAppLocationsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAppLocationsSchema, validate: validateNativeAppLocationsSchema},
	{version: 1050, name: "native_database_row_kept_values_property_index", checksum: nativeKeptValuesPropertyIndexChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeDatabaseRowKeptValuesPropertyIndex, validate: validateNativeDatabaseRowKeptValuesPropertyIndex},
	{version: 1051, name: "native_services_never_on", checksum: nativeServicesNeverOnChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeServicesNeverOnSchema, validate: validateNativeServicesNeverOnSchema},
	{version: 1052, name: "native_account_belongings", checksum: nativeAccountBelongingsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAccountBelongingsSchema, content: keepBelongingsOfAccountsHere, validate: validateNativeAccountBelongingsSchema},
	{version: 1053, name: "native_app_login_account", checksum: nativeAppLoginAccountChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAppLoginAccountSchema, validate: validateNativeAppLoginAccountSchema},
	{version: 1054, name: "native_given_account_emails", checksum: nativeGivenAccountEmailsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeGivenAccountEmailsSchema, content: keepGivenAccountEmailsHere, validate: validateNativeGivenAccountEmailsSchema},
	{version: 1055, name: "native_company_word", checksum: nativeCompanyWordChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeCompanyWordSchema, content: keepCompanyWordOnAccountsHere, validate: validateNativeCompanyWordSchema},
	{version: 1056, name: "native_table_rows_back_in_tables", checksum: nativeTableRowsBackInTablesChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: putTableRowsBackInTables, validate: validateTableRowsBackInTables},
	{version: 1057, name: "native_app_relay_paths_hidden", checksum: nativeAppRelayPathsHiddenChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     hideAppRelayPathsKept, validate: validateAppRelayPathsHidden},
	{version: 1058, name: "native_app_package_repository", checksum: nativeAppPackageRepositoryChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAppPackageRepositorySchema, validate: validateNativeAppPackageRepositorySchema},
	{version: 1059, name: "native_pdf_words_read_again", checksum: nativePDFWordsReadAgainChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"),
		up:     ensureNativeFileTextAgainIndex, content: rereadPDFWords, validate: validateNativeFileTextAgainIndex},
	{version: 1060, name: "native_page_rules_follow_database", checksum: nativePageRulesFollowDatabaseChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativePageRulesFollowDatabaseSchema, content: bringPageRulesToTheirDatabases, validate: validateNativePageRulesFollowDatabaseSchema},
	{version: 1061, name: "native_page_share_content_edit", checksum: nativePageShareContentEditChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativePageShareContentEditSchema, validate: validateNativePageShareContentEditSchema},
	{version: 1062, name: "native_share_page_making", checksum: nativeSharePageMakingChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeSharePageMakingSchema, validate: validateNativeSharePageMakingSchema},
	{version: 1063, name: "native_time_order_checks_let_go", checksum: nativeTimeOrderChecksChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-008,BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeTimeOrderChecksSchema, validate: validateNativeTimeOrderChecksSchema},
	{version: 1064, name: "native_app_hook_refusals", checksum: nativeAppHookRefusalsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAppHookRefusalsSchema, validate: validateNativeAppHookRefusalsSchema},
	{version: 1065, name: "native_made_through_agents", checksum: nativeMadeThroughAgentsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeMadeThroughAgentsSchema, validate: validateNativeMadeThroughAgentsSchema},
	{version: 1066, name: "native_sprint_database_templates", checksum: nativeSprintDatabaseTemplatesChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: giveSprintDatabasesTheirTemplate, validate: validateSprintDatabaseTemplates},
	{version: 1067, name: "native_held_comments", checksum: nativeHeldCommentsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-008", "instance-product-export"),
		up:     ensureNativeHeldCommentsSchema, validate: validateNativeHeldCommentsSchema},
	{version: 1068, name: "native_organization_discovery_found", checksum: nativeOrganizationDiscoveryFoundChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeOrganizationDiscoveryFoundSchema, validate: validateNativeOrganizationDiscoveryFoundSchema},
	{version: 1069, name: "native_views_own_order", checksum: nativeViewsOwnOrderChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: giveViewsTheirOwnOrder, validate: validateViewsOwnOrder},
	{version: 1070, name: "native_sprint_table_widths", checksum: nativeSprintTableWidthsChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: giveSprintTablesTheirWidths, validate: validateSprintTableWidths},
	{version: 1071, name: "native_teamspace_taken_out", checksum: nativeTeamspaceTakenOutChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeTeamspaceTakenOutSchema, validate: validateNativeTeamspaceTakenOutSchema},
	{version: 1072, name: "native_app_run_undos", checksum: nativeAppRunUndosChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-008", "instance-product-export"),
		up:     ensureNativeAppRunUndosSchema, validate: validateNativeAppRunUndosSchema},
	{version: 1073, name: "native_property_conversion_number_marks", checksum: nativePropertyConversionNumberMarksChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativePropertyConversionNumberMarksSchema, content: convertTemplateValuesLeftBehind,
		validate: validateNativePropertyConversionNumberMarksSchema},
	{version: 1074, name: "native_deleted_property_values_search", checksum: nativeDeletedPropertyValuesSearchChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchDeletedPropertyValues,
		validate: validateSearchDeletedPropertyValuesRequeued},
	{version: 1075, name: "native_property_conversion_buttons", checksum: nativePropertyConversionButtonsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativePropertyConversionButtonsSchema, validate: validateNativePropertyConversionButtonsSchema},
	{version: 1076, name: "native_verification_follow", checksum: nativeVerificationFollowChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     ensureNativeVerificationFollowSchema, content: noteEarlierVerifications,
		validate: validateNativeVerificationFollowSchema},
	{version: 1077, name: "native_teamspace_archived_outside", checksum: nativeTeamspaceArchivedOutsideChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeTeamspaceArchivedOutsideSchema, validate: validateNativeTeamspaceArchivedOutsideSchema},
	{version: 1078, name: "native_notion_migration_report_makings", checksum: nativeNotionMigrationReportMakingsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionMigrationReportMakingsSchema, validate: validateNativeNotionMigrationReportMakingsSchema},
	{version: 1079, name: "native_guest_words", checksum: nativeGuestWordsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeGuestWordsSchema, content: keepGuestWordsHere, validate: validateNativeGuestWordsSchema},
	{version: 1080, name: "native_legal_hold_moved_pages", checksum: nativeLegalHoldMovedPagesChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeLegalHoldMovedPagesSchema, content: keepLegalHoldPagesMovedBefore, validate: validateNativeLegalHoldMovedPagesSchema},
	{version: 1081, name: "native_database_access_requests_apart", checksum: nativeDatabaseAccessRequestsApartChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeDatabaseAccessRequestsApart, validate: validateNativeDatabaseAccessRequestsApart},
	{version: 1082, name: "native_scim_people_contact", checksum: nativeSCIMPeopleContactChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSCIMPeopleContactSchema, validate: validateNativeSCIMPeopleContactSchema},
	{version: 1083, name: "native_share_by_link", checksum: nativeShareByLinkChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005,BPR-008", "instance-product-export"),
		up:     ensureNativeShareByLinkSchema, validate: validateNativeShareByLinkSchema},
}

const (
	nativeSCIMEnterpriseProfileChecksum             = "e0a98a891cb34d1e1188a5a7c799f73a0e8897fe236df67a322a976adb06ad3f"
	nativeAccountLandingBandsClosedChecksum         = "78efa00ef64a7f276a964850e90fd676db1b5cbda1292f3cc3d4caff7c468437"
	nativePlatformAppsOffChecksum                   = "18502f5d187c8630e74483d54ef77b81b1eb097ebc217e6aab4579f540cb6eae"
	nativeServiceInvitationOwnersChecksum           = "a55f8ac9b04239353e8339cba00a1b9d432906d3b43aaa6013d5c8b03b2eb886"
	nativeSignInAppWindowChecksum                   = "6bb3ca161c84977711e9c7c5c220637b4deb56f70ead6b928a8f6033ceb87781"
	nativeWorkspaceImportBatchTopItemsIndexChecksum = "104120c2b30fcb9b543c1328f7562d785be666fddecdc1098d4184bd4ea779a6"
	nativeBlockTrashRetentionJobsChecksum           = "f4a90fd13e137076daed7c18137005fcc254fda8061aa7a22963ea14eb81aba3"
	nativePageTrashRetentionJobsChecksum            = "1fe35b56c1eb5d4daf022a974e79dbb6e498cb9a1307addd099cce243d1d5d72"
	nativeUndoHoldsChecksum                         = "3f79905f63e086ca13e0842544d2993c1d43ce0a729c00eb4b38f5468ed3fc29"
	nativeAccountEarlyAccessCardsClosedChecksum     = "cfc66ed06e94919f51fef6f7d79379f07d657f4e9abbdc537ce48648de64fe66"
	nativePageLinkTargetsChecksum                   = "473d7f37da6800e8b4314162646b4a9264bec45d64380fd8aff1a38b3a44f4be"
	nativeSignInPlacesChecksum                      = "f5f959aec1c79037351ea98aeadb9043f933c3c4dee2fc08ebb521b937625913"
	nativePageStateChangesChecksum                  = "8722aa10c26336c45049b50e98ddfe44680d48b980fd66c389b4d8b59914da92"
	nativeFormAnswerReceiptsUnnamedChecksum         = "71e9b82fa48002fce348241e8b70c665c82f7420edede0dfe7d7c04e20f939a9"
	nativeDatabaseAutomationPausedDetailChecksum    = "bf1c8f89dc6ca43e589a010f986174ed10b4d6907ac470c48f2f508e2ac7b62b"
	nativeFormWebAnswersUnnamedChecksum             = "8e3735d395a250985367a8d124d9e52215ac97785aa4bbfc4edb3f2db75d2df8"
	nativePlatformAppEventsChecksum                 = "8df7416de5280a72b78ad3e9c74e9afd818855d405592ce43db2f66a7a8398ff"
	nativeFormAnswerRenewalsUnnamedChecksum         = "0557e473f8d1a8dd6714baad82d3906ead530af85dfe9269c47eb39a7500acd9"
	nativeAppPersonDataAnyInstallChecksum           = "fa0bf47db2675f2abd01d137ef65f3c425febe83b4d29c251ea58a3aa9752bb4"
	nativeWorkspaceFileBlocksIndexChecksum          = "1803b06d71db5d4212a394af1c885ae7936481de4bfb35a3d2ca15f671162b3e"
	nativeOutsideInvitationMailsChecksum            = "40f4589ee34e8cccfee61a67b3de147e10f7251163caf76e88fb77ab44c3ff28"
	nativeSidebarDefaultShortcutsLetGoChecksum      = "6b23cba2422d3220059eeebfa996d7aac3b2bebbba4d59946565a270d6b61788"
	nativePageDeletionHoldRevisionChecksum          = "f8480295270f02e09bdc69a6087f2bd9ef20c4053ae09c93d7ad5812ad520f52"
	nativeOfficeEnginesTakenFromAppsChecksum        = "d1451b7f4685cc630cf38561d3e4feef5c058f1c9a4f85aa8474a917262794bf"
	nativeSearchLinkedDatabaseNamesChecksum         = "d0407faa3c99de4412a10cb0ef927263543faa52cb66f01505b7e1e4fad4f45b"
	nativePropertyConversionCellSpansChecksum       = "8e6f162dbd6b7fbb9632710530627371c818b88dfc818c90a9257f08c0c6d5ef"
	nativeOfficeEditorWorkspacesHiddenChecksum      = "4ff7381c623a971531381e85db7b8edf6e84d4d552193a56f823a651a3ac0346"
	nativePageDraftsChecksum                        = "89c47e253fee1e1478f297db7fff73299b742d0f67e446ed6b54b52a6bc1bccc"
	nativePageDraftHoldingsIndexChecksum            = "5c768d9573a57e635e74063cf757da9cd4105dfe1823c0b737ca2b6ea7761b61"
	nativeCompanyGroupPlacesByPeopleChecksum        = "1dde4911ef9d15418a4371e1158f81a74d2977643180eb62f5057b58d889f1d6"
	nativeDatabaseRowMentionCellsIndexChecksum      = "0af113c234855cb79d3010a1615f417c7bdbe88de85c809fbcae8a58e256fa20"
	nativePlatformAppEventsAppTurnChecksum          = "45701bfe17846446ceedbf8fd102476da24fdf3d71199cfeb90780fad3dfbdad"
	nativePageDraftOpenedInChecksum                 = "af3af93bd3cf993f58f419da16df712bf46de69a5e0b62468654fb2c3a5352e4"
	nativeServiceAccountsVersionChecksum            = "72179515429bb0e7f2107758609acf48cd95ff2abc0b04c5df6074caea8a2d80"
	nativeWorkspaceDocumentHoldersChecksum          = "5b972a9ce97e08f49d060b9dcfddf0f99dd24b34a5504bdfc7ea17c1dbb789d9"
	nativeDatabaseRowTitleIndexChecksum             = "a4d552f0c0fcdf2a4c31fa4a118a9a30c80e123ff3c9dc7146f51ea8e4d16651"
	nativeRelationBacklinksTwoWayChecksum           = "bdb4a03463cf3b958599da0e4aaf1bf47de398b723f39bb8901216c14449dad5"
	nativeSearchFileNamesShownChecksum              = "6413f1e1fcbbbbbe863fc7aa718f2a05eeef0647c35ac5fadfbf3964ce362e69"
	nativePageTitleSpansMendedChecksum              = "202823c9ec425777cc93e9dde8f35d203f287b3b2309274e866f5bda1226c064"
	nativeAppCatalogPackagePartsChecksum            = "824e0760d29f43ad42b70a7b68e0141519dfc393a14ceac3fc9aa88b6b4fbe3a"
	nativeDatabaseRowMadeTimesMendedChecksum        = "96c9681128b8bc5cebfc81bd678619b19fc2bba9ebaef9348add05a70c4e2a48"
	nativePageHistoryNamingChecksum                 = "92abbfe8987a0139c4dd39aa0cb836b7afccdb4c844de55847de20ac26ea2380"
	nativePageAnchorBlockLengthChecksum             = "0f17e078c90c0a6e9fc391c6bce7b8a45063261c2a5ef8abf0bc0836a2fcdf1a"
	nativeDeletedDatabaseLinkedViewsChecksum        = "b3861d5ed4dc84656320cde9428347f09383606e2867aa03c79cc24452f9ea01"
	nativeSettingsFileReferencesChecksum            = "50686e3b2344c1691d662fa1030ef0fcaa17693b7a25ff8ba6dc80343320310b"
	nativeAppUpdatesKeptChecksum                    = "1519a931cd1b4a80ba636f66738cdda10b9f60851c44241383649d9e8d1fe68b"
	nativeLeftCommentsBroughtHomeChecksum           = "12ca46d3290ea6267d70e0b9527a9c78c6685c0d5d56a0323549fd4eec7978cd"
	nativePageBacklinksNewBlocksChecksum            = "172eec2860eb6201c9ef418f1590ec723772e2ded945114491189a84880419f6"
	nativeSubPageLineCommentsChecksum               = "5db76e92a47df5862d3d4bddbc85ec678819b51d3eea4adafbff900e1426cd9f"
	nativeSearchLinkedSourceNamesChecksum           = "befe1b5fedcc2baae01ca939106c943e4e5a9671d5325ef77d83ac7a31cca373"
	nativeCompanyMadeAccountsChecksum               = "533493128c611687e1c1dee5725449341263238c55fc8f441aa9c4205384dd4d"
	nativeDatabasesStandingOnTheirPagesChecksum     = "538ed19c7582890b2cf43a7c60f6030bdc5d38adf457e4ff8d9ea5dc2c0878b4"
	nativeSignInProvedChecksum                      = "724da47cd483c740770ffca423754b03706ec1c6f96fdf0c44852f8506d08429"
	nativeAuthMailFailureChecksum                   = "afa5133a01fe4f522eef511d23dff6c36b667d1c7c528637ecef98e68938afc0"
	nativeHangulWordsReadAgainChecksum              = "3cbfaf22ea52bbd71ef216db02efcbb19916126535e674823f2156a28a9d8877"
	nativeAuthMailsApartChecksum                    = "6e09ffd86496b41049a053b95439645aceaa18562b7b26d8117d0091d87a13f5"
	nativeJoinedInviteesNamedChecksum               = "261a2e94f185fbe583f08e0835e020dc7ce29720268e0a57cd266614b1bdfd30"
	nativeSwitcherKeyLoginsChecksum                 = "8eb2900294c3b82acebb5bf98c53c07086b25d18d529d6f4c6b0eb5f6c948c68"
	nativePeopleRuleWaitsChecksum                   = "d04b4859cb556cf039d17c09c86584141c328761e41278d58693da8575ba7771"
	nativeCompanyMadeOIDCChecksum                   = "d97301e7e6e73bec612137af92ab58a25f909e56f214dfb2aca38af4dae52d75"
	nativeWikiDatabasesStandingChecksum             = "a3f913972bbdca1b575e0e556c81df8d3acbf1b01dfd893e260b191679cfe334"
	nativeCompanyDomainGoneChecksum                 = "c8df1f358365ba62999b6fafe3fe656729f0d9c0f7b205e21c98d7279bf9c5bb"
	nativeWorkspaceLeftMembersChecksum              = "7365cc47d7c5a4c3e3f01fcd8c51fa1b578ca43ea380101154283f169e60a1b9"
	nativeFormerPeopleNamesChecksum                 = "d5fdac95f0c5a0880e3adf0772446b12f041d8e538aa3543e9a6bee974bb9c13"
	nativePlacelessDeliveriesChecksum               = "404a72e2b69585dc62aca1fe122c9296f19fdfcd71ba818d28435521e252b566"
	nativeServerAuditDetailsChecksum                = "f6852a4b6683f413c46d1f599ee2455ace388ca91f7f7187c334adbbbf0f3b6e"
	nativeAccountAuditDetailsChecksum               = "893f7b8dfb101f5b53606873e7b2916e8c8c0da8312b942d295372be8f2c09c8"
	nativeAppLocationsChecksum                      = "dd03c616299a9d8413211281afa621ae06c45d7521c331a29074f9b6169b701f"
	nativeKeptValuesPropertyIndexChecksum           = "f58b820a790a1f83ef10a55c14b6b54898784b74c2b98c286d9ac81b77b4c6ba"
	nativePageRulesFollowDatabaseChecksum           = "e57acb09e3ffcaade6ca6968343e257ee7dd8d7ef62f5ff0508a411aab00667d"
	nativePageShareContentEditChecksum              = "b0b1cf5c6838e17df29895a6ff297f0b53f2a6701b87362efbab785657153377"
	nativeSharePageMakingChecksum                   = "d1e9add88073ef08add5d3805374f0298c40466f0ad29b7b4ff7e5ca29696156"
	nativeTimeOrderChecksChecksum                   = "8bd447a599885c85fb5df6608c911ddf2280b6d728f2a96b7bc38efb16f950df"
	nativeAppHookRefusalsChecksum                   = "be1696b922eb9237b8466be1d10cfc9ad42d2ba9161da8e7aa8400c34958b92d"
	nativeMadeThroughAgentsChecksum                 = "50e4ad68c8bf4a8498b9656dd9bd0675172522e313c25355074d40e8e342aed5"
	nativeHeldCommentsChecksum                      = "4ac537cc91edf0aed6ad277e4fca00442fa542f2f348c969b2e7aed5e1c1f2f6"
	nativePropertyConversionButtonsChecksum         = "080eb0faea5d9f5ea4ff73510d14bb43f85f71cb9c015bab6635c6796a65c73e"
	nativePropertyConversionNumberMarksChecksum     = "06eede4c75ed4a780557b3971c94a2eac755dc0504d3c8fa8827067609acb2f5"
	nativeOrganizationDiscoveryFoundChecksum        = "42519fcb3add41c3c2201bd8eb51845e524b475fbd22cb017233519cb817371a"
	nativeAppRunUndosChecksum                       = "87d21ec211bb3f62e105fca1b72fdf19173d62cccc85f436bd13174dc93bf2f2"
	nativeDatabaseAccessRequestsApartChecksum       = "4b89ee5adbe9aa5c386594359c8c24f32033ad34baaea055bcd28c9c7ffe118e"
)
