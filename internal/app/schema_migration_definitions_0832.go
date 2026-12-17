package app

// The product migrations after the schema baseline, from version 832, in
// version order. schema_migration_definitions.go says what a migration is,
// how productMigrations joins these files and where a new one goes.
var productMigrationsFrom0832 = []productMigration{
	{version: 832, name: "native_retire_earlier_wiki_listing", checksum: nativeRetireEarlierWikiListingChecksum, impact: schemaMigrationImpact("BPR-026", "instance-product-export"), up: dropEarlierWikiListing, validate: validateEarlierWikiListingDropped},
	{version: 833, name: "native_retire_workspace_activity_backfill",
		checksum: nativeRetireWorkspaceActivityBackfillChecksum,
		impact:   schemaMigrationImpact("BPR-010", "instance-product-export"), up: dropWorkspaceActivityBackfill,
		validate: validateWorkspaceActivityBackfillDropped},
	{version: 834, name: "native_mcp_notion_tools", checksum: nativeMCPNotionToolsChecksum, impact: schemaMigrationImpact("BPR-020", "instance-product-export"), up: ensureNativeMCPNotionToolsSchema, validate: validateNativeMCPNotionToolsSchema},
	{version: 835, name: "native_retire_areas", checksum: nativeRetireAreasChecksum, impact: schemaMigrationImpact("BPR-022,BPR-027", "instance-product-export"), up: retireAreas, validate: validateAreasRetired},
	{version: 836, name: "native_request_controls", checksum: nativeRequestControlsChecksum, impact: schemaMigrationImpact("BPR-009,BPR-021,BPR-027", "instance-product-export"), up: ensureNativeRequestControlsSchema, validate: validateNativeRequestControlsSchema},
	{version: 837, name: "native_page_unlink_keeps_connections", checksum: nativePageUnlinkKeepsConnectionsChecksum,
		impact:  schemaMigrationImpact("BPR-021,BPR-036", "instance-product-export"),
		content: copyConnectionsOntoUnlinkedPages, validate: validateConnectionsOntoUnlinkedPages},
	{version: 838, name: "native_internal_connection_token_grace", checksum: nativeInternalConnectionTokenGraceChecksum,
		impact: schemaMigrationImpact("BPR-021", "instance-product-export"),
		up:     ensureNativeInternalConnectionTokenGraceSchema, validate: validateNativeInternalConnectionTokenGraceSchema},
	{version: 839, name: "native_retire_app_agent_form_answers", checksum: nativeRetireAppAgentFormAnswersChecksum, impact: schemaMigrationImpact("BPR-020,BPR-043", "instance-product-export"), up: dropAppAgentFormAnswers, validate: validateAppAgentFormAnswersDropped},
	{version: 840, name: "native_comment_tombstones", checksum: nativeCommentTombstonesChecksum, impact: schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"), up: ensureNativeCommentTombstonesSchema, validate: validateNativeCommentTombstonesSchema},
	{version: 841, name: "native_synced_copy_leftover_blocks", checksum: nativeSyncedCopyLeftoverBlocksChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), content: moveSyncedCopyLeftoverBlocks, validate: validateSyncedCopyLeftoverBlocks},
	{version: 842, name: "native_notion_import_kept_mappings", checksum: nativeNotionImportKeptMappingsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionImportKeptMappingsSchema, validate: validateNativeNotionImportKeptMappingsSchema},
	{version: 843, name: "native_moved_linked_views_unnamed", checksum: nativeMovedLinkedViewsUnnamedChecksum,
		impact:  schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		content: clearMovedUntitledLinkedViewNames, validate: validateMovedUntitledLinkedViewNames},
	{version: 844, name: "native_moved_databases_unnamed", checksum: nativeMovedDatabasesUnnamedChecksum, impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"), content: clearMovedDefaultSourceNames, validate: validateMovedDefaultSourceNames},
	{version: 845, name: "native_search_date_mention_words", checksum: nativeSearchDateMentionWordsChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchDateMentionWords,
		validate: validateSearchDateMentionWordsRequeued},
	{version: 846, name: "native_comment_connections", checksum: nativeCommentConnectionsChecksum, impact: schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"), up: ensureNativeCommentConnectionsSchema, validate: validateNativeCommentConnectionsSchema},
	{version: 847, name: "native_search_row_child_lines", checksum: nativeSearchRowChildLinesChecksum, impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchRowChildLines, validate: validateSearchRowChildLinesRequeued},
	{version: 848, name: "native_person_steps", checksum: nativePersonStepsChecksum, impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"), up: ensureNativePersonStepsSchema, validate: validateNativePersonStepsSchema},
	{version: 849, name: "native_scheduled_backup_last_run", checksum: nativeScheduledBackupLastRunChecksum,
		impact: schemaMigrationImpact("BPR-037", "instance-product-export"),
		up:     ensureNativeScheduledBackupLastRunSchema, validate: validateNativeScheduledBackupLastRunSchema},
	{version: 850, name: "native_connection_reach", checksum: nativeConnectionReachChecksum, impact: schemaMigrationImpact("BPR-021", "instance-product-export"), up: ensureNativeConnectionReachSchema, validate: validateNativeConnectionReachSchema},
	{version: 851, name: "native_moved_template_names_unnamed", checksum: nativeMovedTemplateNamesUnnamedChecksum, impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"), content: clearMovedTemplateNames, validate: validateMovedTemplateNames},
	{version: 852, name: "native_notion_migration_format_orders", checksum: nativeNotionMigrationFormatOrdersChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionMigrationFormatOrdersSchema, validate: validateNativeNotionMigrationFormatOrdersSchema},
	{version: 853, name: "native_page_guest_links", checksum: nativePageGuestLinksChecksum, impact: schemaMigrationImpact("BPR-004,BPR-036,BPR-038", "instance-product-export"), up: ensureNativePageGuestLinksSchema, validate: validateNativePageGuestLinksSchema},
	{version: 854, name: "native_agent_sign_in_request_origin", checksum: nativeAgentSignInRequestOriginChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-020", "instance-product-export"),
		up:     ensureNativeAgentSignInRequestOriginSchema, validate: validateNativeAgentSignInRequestOriginSchema},
	{version: 855, name: "native_device_connection_widens", checksum: nativeDeviceConnectionWidensChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeDeviceConnectionWidensSchema, validate: validateNativeDeviceConnectionWidensSchema},
	{version: 856, name: "native_workspace_carried_people", checksum: nativeWorkspaceCarriedPeopleChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeWorkspaceCarriedPeopleSchema, validate: validateNativeWorkspaceCarriedPeopleSchema},
	{version: 857, name: "native_page_workspace_moves", checksum: nativePageWorkspaceMovesChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), up: ensureNativePageWorkspaceMovesSchema, validate: validateNativePageWorkspaceMovesSchema},
	{version: 858, name: "native_connection_default_workspace", checksum: nativeConnectionDefaultWorkspaceChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeConnectionDefaultWorkspaceSchema, validate: validateNativeConnectionDefaultWorkspaceSchema},
	{version: 859, name: "native_page_export_count_whole", checksum: nativePageExportCountWholeChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), up: ensureNativePageExportCountWhole, validate: validateNativePageExportCountWhole},
	{version: 860, name: "native_people_guest_trash_checks", checksum: nativePeopleGuestTrashChecksChecksum, impact: schemaMigrationImpact("BPR-021", "instance-product-export"), up: ensureNativePeopleGuestTrashChecks, validate: validateNativePeopleGuestTrashChecks},
	{version: 861, name: "native_search_untitled_database_names", checksum: nativeSearchUntitledDatabaseNamesChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchUntitledDatabaseNames, validate: validateSearchUntitledDatabaseNamesRequeued},
	{version: 862, name: "native_search_page_database_lines", checksum: nativeSearchPageDatabaseLinesChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchPageDatabaseLines,
		validate: validateSearchPageDatabaseLinesRequeued},
	{version: 863, name: "native_comment_readers_present", checksum: nativeCommentReadersPresentChecksum,
		impact: schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		up:     ensureNativeCommentReadersPresentSchema, validate: validateNativeCommentReadersPresentSchema},
	{version: 864, name: "native_account_github_support_opened", checksum: nativeAccountGitHubSupportOpenedChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"), up: ensureNativeAccountGitHubSupportSchema,
		validate: validateNativeAccountGitHubSupportSchema},
	{version: 865, name: "native_notion_migration_second_copy", checksum: nativeNotionMigrationSecondCopyChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionMigrationSecondCopySchema, validate: validateNativeNotionMigrationSecondCopySchema},
	{version: 866, name: "native_person_connection_rights", checksum: nativePersonConnectionRightsChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativePersonConnectionKindsSchema, content: liftAgentConnections,
		validate: validateAgentConnectionsLifted},
	{version: 867, name: "native_person_screen_language", checksum: nativePersonScreenLanguageChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"), up: ensureNativePersonScreenLanguageSchema,
		validate: validateNativePersonScreenLanguageSchema},
	{version: 868, name: "native_agent_connection_unnarrowed", checksum: nativeAgentConnectionUnnarrowedChecksum, impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"), content: unnarrowAgentConnections, validate: validateAgentConnectionsUnnarrowed},
	{version: 869, name: "native_formula_double_quoted_strings", checksum: nativeFormulaDoubleQuotedStringsChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), content: quoteDatabaseFormulaStrings, validate: validateStoredDatabaseFormulas},
	{version: 870, name: "native_formula_comparisons_unchained", checksum: nativeFormulaComparisonsUnchainedChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: unchainDatabaseFormulaComparisons, validate: validateStoredDatabaseFormulas},
	{version: 871, name: "native_auth_session_token_generation", checksum: nativeAuthSessionTokenGenerationChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthSessionTokenGenerationSchema, validate: validateNativeAuthSessionTokenGenerationSchema},
	{version: 872, name: "native_outward_connections", checksum: nativeOutwardConnectionsChecksum, impact: schemaMigrationImpact("BPR-038", "instance-product-export"), up: ensureNativeOutwardConnectionsSchema, validate: validateNativeOutwardConnectionsSchema},
	{version: 873, name: "native_formula_grammar_kept", checksum: nativeFormulaGrammarKeptChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), content: keepDatabaseFormulaGrammar, validate: validateStoredDatabaseFormulas},
	{version: 874, name: "native_search_hangul_joined_runs", checksum: nativeSearchHangulJoinedRunsChecksum, impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchHangulRuns, validate: validateSearchHangulRunsRequeued},
	{version: 875, name: "native_search_arabic_letter_forms", checksum: nativeSearchArabicLetterFormsChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchArabicLetterForms,
		validate: validateSearchArabicLetterFormsRequeued},
	{version: 876, name: "native_organization_guest_agents", checksum: nativeOrganizationGuestAgentsChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeOrganizationGuestAgentsSchema, validate: validateNativeOrganizationGuestAgentsSchema},
	{version: 877, name: "native_search_table_row_lines", checksum: nativeSearchTableRowLinesChecksum, impact: schemaMigrationImpact("BPR-022", "instance-product-export"), content: requeueSearchTableRowLines, validate: validateSearchTableRowLinesRequeued},
	{version: 878, name: "native_kept_person_mentions_named", checksum: nativeKeptPersonMentionsNamedChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-010,BPR-021", "instance-product-export"),
		up:     ensureNativePersonMentionRepairsSchema, content: nameKeptPersonMentions,
		validate: validateNativePersonMentionRepairsSchema},
	{version: 879, name: "native_app_session_opener", checksum: nativeAppSessionOpenerChecksum, impact: schemaMigrationImpact("BPR-020,BPR-043", "instance-product-export"), up: ensureNativeAppSessionOpenerSchema, validate: validateNativeAppSessionOpenerSchema},
	{version: 880, name: "native_sidebar_page_link_changes", checksum: nativeSidebarPageLinkChangesChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-027", "instance-product-export"),
		up:     ensureNativeSidebarPageLinkChangesSchema, validate: validateNativeSidebarPageLinkChangesSchema},
	{version: 881, name: "native_app_request_names", checksum: nativeAppRequestNamesChecksum, impact: schemaMigrationImpact("BPR-043", "instance-product-export"), up: ensureNativeAppRequestNamesSchema, validate: validateNativeAppRequestNamesSchema},
	{version: 882, name: "native_database_icon_file_references", checksum: nativeDatabaseIconFileReferencesChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-014", "instance-product-export"),
		up:     ensureDatabaseIconHistoryReferences, content: keepDatabaseIconFiles,
		validate: validateDatabaseIconHistoryReferences},
	{version: 883, name: "native_database_template_file_references",
		checksum: nativeDatabaseTemplateFileReferencesChecksum,
		impact:   schemaMigrationImpact("BPR-011,BPR-014", "instance-product-export"),
		up:       ensureDatabaseTemplateFileReferences, validate: validateDatabaseTemplateFileReferences},
	{version: 884, name: "native_database_template_icon_references",
		checksum: nativeDatabaseTemplateIconReferencesChecksum,
		impact:   schemaMigrationImpact("BPR-011,BPR-014", "instance-product-export"),
		up:       ensureDatabaseTemplateIconReferences, validate: validateDatabaseTemplateIconReferences},
	{version: 885, name: "native_database_row_kept_files", checksum: nativeDatabaseRowKeptFilesChecksum, impact: schemaMigrationImpact("BPR-008,BPR-014", "instance-product-export"), up: ensureDatabaseRowKeptFilesIndex, validate: validateDatabaseRowKeptFilesIndex},
	{version: 886, name: "native_deleted_database_orphan_sources", checksum: nativeDeletedDatabaseOrphanSourcesChecksum, impact: schemaMigrationImpact("BPR-011,BPR-012", "instance-product-export"), up: keepOrphanDataSourcesInTrash, validate: validateOrphanDataSourcesInTrash},
	{version: 887, name: "native_wiki_property_visibility", checksum: nativeWikiPropertyVisibilityChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), content: settleWikiPropertyVisibility, validate: validateWikiPropertyVisibility},
	{version: 888, name: "native_wiki_computed_property_visibility",
		checksum: nativeWikiComputedPropertyVisibilityChecksum,
		impact:   schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content:  settleWikiComputedPropertyVisibility, validate: validateWikiPropertyVisibility},
	{version: 889, name: "native_trashed_database_hold_end", checksum: nativeTrashedDatabaseHoldEndChecksum,
		impact: schemaMigrationImpact("BPR-011,BPR-012", "instance-product-export"),
		up:     ensureTrashedDatabaseHoldEnd, validate: validateTrashedDatabaseHoldEnd},
	{version: 890, name: "native_data_source_trash_in_place_by", checksum: nativeDataSourceTrashInPlaceByChecksum,
		impact: schemaMigrationImpact("BPR-011,BPR-012", "instance-product-export"),
		up:     ensureDataSourceTrashInPlaceBy, validate: validateDataSourceTrashInPlaceBy},
	{version: 891, name: "native_block_move_parts", checksum: nativeBlockMovePartsChecksum, impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"), up: ensureBlockMovePartsSchema, validate: validateBlockMovePartsSchema},
	{version: 892, name: "native_agent_sign_in_number", checksum: nativeAgentSignInNumberChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-020", "instance-product-export"),
		up:     ensureNativeAgentSignInNumberSchema, validate: validateNativeAgentSignInNumberSchema},
	{version: 893, name: "native_teamspace_member_page_role", checksum: nativeTeamspaceMemberPageRoleChecksum,
		impact: schemaMigrationImpact("BPR-022,BPR-027", "instance-product-export"),
		up:     ensureNativeTeamspaceMemberPageRoleSchema, validate: validateNativeTeamspaceMemberPageRoleSchema},
	{version: 894, name: "native_replies_with_their_threads", checksum: nativeRepliesWithTheirThreadsChecksum,
		impact: schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		up:     keepRepliesWithTheirThreads, validate: validateRepliesWithTheirThreads},
	{version: 895, name: "native_imported_people_pairs", checksum: nativeImportedPeoplePairsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeImportedPeoplePairsSchema, validate: validateNativeImportedPeoplePairsSchema},
	{version: 896, name: "native_name_invitation_role", checksum: nativeNameInvitationRoleChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeNameInvitationRoleSchema, validate: validateNativeNameInvitationRoleSchema},
	{version: 897, name: "native_device_connection_key_days", checksum: nativeDeviceConnectionKeyDaysChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeDeviceConnectionKeyDaysSchema, validate: validateNativeDeviceConnectionKeyDaysSchema},
	{version: 898, name: "native_imported_comment_authors", checksum: nativeImportedCommentAuthorsChecksum,
		impact: schemaMigrationImpact("BPR-010,BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeImportedCommentAuthorsSchema, validate: validateNativeImportedCommentAuthorsSchema},
	{version: 899, name: "native_organization_owners_of_several", checksum: nativeOrganizationOwnersOfSeveralChecksum,
		impact: schemaMigrationImpact("BPR-021,BPR-027", "instance-product-export"),
		up:     ensureNativeOrganizationOwnersOfSeveral, validate: validateNativeOrganizationOwnersOfSeveral},
	{version: 900, name: "native_internal_connection_expiry", checksum: nativeInternalConnectionExpiryChecksum,
		impact: schemaMigrationImpact("BPR-021", "instance-product-export"),
		up:     ensureNativeInternalConnectionExpirySchema, validate: validateNativeInternalConnectionExpirySchema},
	{version: 901, name: "native_auth_audit_agent_sign_in", checksum: nativeAuthAuditAgentSignInChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthAuditAgentSignInSchema, validate: validateNativeAuthAuditAgentSignInSchema},
	{version: 902, name: "native_data_epoch_cause", checksum: nativeDataEpochCauseChecksum,
		impact: schemaMigrationImpact("BPR-037,BPR-041", "instance-product-export"),
		up:     ensureNativeDataEpochCauseSchema, validate: validateNativeDataEpochCauseSchema},
	{version: 903, name: "native_invitation_codes_at_rest", checksum: nativeInvitationCodesAtRestChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeInvitationCodesAtRestSchema, validate: validateNativeInvitationCodesAtRestSchema},
	{version: 904, name: "native_page_teamspace_open_role", checksum: nativePageTeamspaceOpenRoleChecksum,
		impact: schemaMigrationImpact("BPR-022,BPR-027", "instance-product-export"),
		up:     ensureNativePageTeamspaceOpenRoleSchema, validate: validateNativePageTeamspaceOpenRoleSchema},
	{version: 905, name: "native_auth_provider_state_place", checksum: nativeAuthProviderStatePlaceChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthProviderStatePlaceSchema, validate: validateNativeAuthProviderStatePlaceSchema},
	{version: 906, name: "native_notion_import_block_history", checksum: nativeNotionImportBlockHistoryChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionImportBlockHistorySchema, validate: validateNativeNotionImportBlockHistorySchema},
	{version: 907, name: "native_wiki_page_place_changes", checksum: nativeWikiPagePlaceChangesChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-027", "instance-product-export"),
		up:     ensureNativeWikiPagePlaceChangesSchema, validate: validateNativeWikiPagePlaceChangesSchema},
	{version: 908, name: "native_notion_imported_block_authors", checksum: nativeNotionImportedBlockAuthorsChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionImportedBlockAuthorsSchema, validate: validateNativeNotionImportedBlockAuthorsSchema},
	{version: 909, name: "native_private_page_owner_role", checksum: nativePrivatePageOwnerRoleChecksum,
		impact: schemaMigrationImpact("BPR-022,BPR-027", "instance-product-export"),
		up:     ensureNativePrivatePageOwnerRoleSchema, validate: validateNativePrivatePageOwnerRoleSchema},
	{version: 910, name: "native_workspace_owner_members", checksum: nativeWorkspaceOwnerMembersChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-027", "instance-product-export"),
		up:     ensureNativeWorkspaceOwnerMembersSchema, validate: validateNativeWorkspaceOwnerMembersSchema},
	{version: 911, name: "native_organization_audit_workspace_order", checksum: nativeOrganizationAuditWorkspaceOrderChecksum,
		impact: schemaMigrationImpact("BPR-021,BPR-027", "instance-product-export"),
		up:     ensureNativeOrganizationAuditWorkspaceOrderSchema, validate: validateNativeOrganizationAuditWorkspaceOrderSchema},
	{version: 912, name: "native_notion_imported_authors_edited_at", checksum: nativeNotionImportedAuthorsEditedAtChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     keepNotionImportedEditorsAtStoredTimes, validate: validateNotionImportedEditorsAtStoredTimes},
	{version: 913, name: "native_notion_migration_format_media", checksum: nativeNotionMigrationFormatMediaChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeNotionMigrationFormatMediaSchema, validate: validateNativeNotionMigrationFormatMediaSchema},
	{version: 914, name: "native_closed_mention_quotes_anchored", checksum: nativeClosedMentionQuotesAnchoredChecksum,
		impact:  schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		content: anchorClosedMentionQuotes, validate: validateClosedMentionQuoteAnchors},
	{version: 915, name: "native_search_row_unique_ids", checksum: nativeSearchRowUniqueIDsChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchRowUniqueIDs, validate: validateSearchRowUniqueIDsRequeued},
	{version: 916, name: "native_sql_query_rows_capture_order", checksum: nativeSQLQueryRowsCaptureOrderChecksum,
		impact: schemaMigrationImpact("BPR-020", "instance-product-export"),
		up:     ensureNativeSQLQueryRowsCaptureOrderSchema, validate: validateNativeSQLQueryRowsCaptureOrderSchema},
	{version: 917, name: "native_comment_quote_mentions_kept", checksum: nativeCommentQuoteMentionsKeptChecksum,
		impact:  schemaMigrationImpact("BPR-010,BPR-021", "instance-product-export"),
		content: keepStandingQuoteMentions, validate: validateStandingQuoteMentions},
	{version: 918, name: "native_workspace_trusted_account_emails", checksum: nativeWorkspaceTrustedAccountEmailsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeWorkspaceTrustedAccountEmailsSchema, validate: validateNativeWorkspaceTrustedAccountEmailsSchema},
	{version: 919, name: "native_database_shares", checksum: nativeDatabaseSharesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-021", "instance-product-export"),
		up:     ensureNativeDatabaseSharesSchema, validate: validateNativeDatabaseSharesSchema},
	{version: 920, name: "native_auth_provider_choices", checksum: nativeAuthProviderChoicesChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeAuthProviderChoicesSchema, validate: validateNativeAuthProviderChoicesSchema},
	{version: 921, name: "native_unproven_signup_emails", checksum: nativeUnprovenSignupEmailsChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeUnprovenSignupEmailsSchema, validate: validateNativeUnprovenSignupEmailsSchema},
	{version: 922, name: "native_database_share_content_edit", checksum: nativeDatabaseShareContentEditChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-021", "instance-product-export"),
		up:     ensureNativeDatabaseShareContentEditSchema, validate: validateNativeDatabaseShareContentEditSchema},
	{version: 923, name: "native_public_database_root", checksum: nativePublicDatabaseRootChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-021", "instance-product-export"),
		up:     ensureNativePublicDatabaseRootSchema, validate: validateNativePublicDatabaseRootSchema},
	{version: 924, name: "native_commercial_license", checksum: nativeCommercialLicenseChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativeCommercialLicenseSchema, validate: validateNativeCommercialLicenseSchema},
	{version: 925, name: "native_search_named_database_source_words", checksum: nativeSearchNamedDatabaseSourceWordsChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchNamedDatabaseSourceWords, validate: validateSearchNamedDatabaseSourceWordsRequeued},
	{version: 926, name: "native_account_search_all_workspaces", checksum: nativeAccountSearchAllWorkspacesChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"), up: ensureNativeAccountSearchWorkspacesSchema,
		validate: validateNativeAccountSearchWorkspacesSchema},
	{version: 927, name: "native_search_page_database_first_source_line", checksum: nativeSearchDatabaseFirstSourceLineChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchPageDatabaseFirstSourceLines, validate: validateSearchPageDatabaseFirstSourceLinesRequeued},
	{version: 928, name: "native_database_visits", checksum: nativeDatabaseVisitsChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"),
		up:     ensureNativeDatabaseVisitsSchema, validate: validateNativeDatabaseVisitsSchema},
	{version: 929, name: "native_mcp_key_life_from", checksum: nativeMCPKeyLifeFromChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeMCPKeyLifeFromSchema, validate: validateNativeMCPKeyLifeFromSchema},
	{version: 930, name: "native_key_refresh_left_life", checksum: nativeKeyRefreshLeftLifeChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativeKeyRefreshLeftLifeSchema, validate: validateNativeKeyRefreshLeftLifeSchema},
	{version: 931, name: "native_property_conversion_undone_by_undo", checksum: nativePropertyConversionUndoneByUndoChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativePropertyConversionUndoneByUndoSchema, validate: validateNativePropertyConversionUndoneByUndoSchema},
	{version: 932, name: "native_internal_connection_token_rotation", checksum: nativeInternalConnectionTokenRotationChecksum,
		impact: schemaMigrationImpact("BPR-021", "instance-product-export"),
		up:     ensureNativeInternalConnectionTokenRotationSchema, validate: validateNativeInternalConnectionTokenRotationSchema},
	{version: 933, name: "native_internal_connection_auto_rotation", checksum: nativeInternalConnectionAutoRotationChecksum,
		impact: schemaMigrationImpact("BPR-021", "instance-product-export"),
		up:     ensureNativeInternalConnectionAutoRotationSchema, validate: validateNativeInternalConnectionAutoRotationSchema},
	{version: 934, name: "native_scim_list_access_membership_gone", checksum: nativeSCIMListAccessMembershipGoneChecksum,
		impact: schemaMigrationImpact("BPR-005", "instance-product-export"),
		up:     ensureSCIMListAccessMembershipGone, validate: validateSCIMListAccessMembershipGone},
	{version: 935, name: "native_search_korean_morphemes", checksum: nativeSearchKoreanMorphemesChecksum,
		impact:  schemaMigrationImpact("BPR-022", "instance-product-export"),
		content: requeueSearchKoreanMorphemes, validate: validateSearchKoreanMorphemesRequeued},
	{version: 936, name: "native_notification_read_on_open", checksum: nativeNotificationReadOnOpenChecksum,
		impact: schemaMigrationImpact("BPR-010", "instance-product-export"),
		up:     ensureNativeNotificationReadOnOpenSchema, validate: validateNativeNotificationReadOnOpenSchema},
	{version: 937, name: "native_person_memory_place", checksum: nativePersonMemoryPlaceChecksum,
		impact: schemaMigrationImpact("BPR-020,BPR-021", "instance-product-export"),
		up:     ensureNativePersonMemoryPlaceSchema, validate: validateNativePersonMemoryPlaceSchema},
	{version: 938, name: "native_workspace_email_digests", checksum: nativeWorkspaceEmailDigestsChecksum,
		impact: schemaMigrationImpact("BPR-010", "instance-product-export"),
		up:     ensureNativeWorkspaceEmailDigestsSchema, validate: validateNativeWorkspaceEmailDigestsSchema},
	{version: 939, name: "native_database_button_webhook_content", checksum: nativeDatabaseButtonWebhookContentChecksum,
		impact:  schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		content: fillDatabaseButtonWebhookContent, validate: validateDatabaseButtonWebhookContent},
	{version: 940, name: "native_notification_unread_page", checksum: nativeNotificationUnreadPageChecksum,
		impact: schemaMigrationImpact("BPR-010", "instance-product-export"),
		up:     ensureNativeNotificationUnreadPageSchema, validate: validateNativeNotificationUnreadPageSchema},
	{version: 941, name: "native_switcher_key_signed_out", checksum: nativeSwitcherKeySignedOutChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeSwitcherKeySignedOutSchema, validate: validateNativeSwitcherKeySignedOutSchema},
	{version: 942, name: "native_web_push_computer", checksum: nativeWebPushComputerChecksum,
		impact: schemaMigrationImpact("BPR-010", "instance-product-export"),
		up:     ensureNativeWebPushComputerSchema, validate: validateNativeWebPushComputerSchema},
	{version: 943, name: "native_page_history_block_spans_block", checksum: nativePageHistoryBlockSpansBlockChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     ensureNativePageHistoryBlockSpansBlockSchema, validate: validateNativePageHistoryBlockSpansBlockSchema},
	{version: 944, name: "native_workspace_block_comment_order", checksum: nativeWorkspaceBlockCommentOrderChecksum,
		impact: schemaMigrationImpact("BPR-005,BPR-008,BPR-010", "instance-product-export"),
		up:     ensureNativeWorkspaceBlockCommentOrderSchema, validate: validateNativeWorkspaceBlockCommentOrderSchema},
	{version: 945, name: "native_workspace_content_revision_trash", checksum: nativeWorkspaceContentRevisionTrashChecksum,
		impact: schemaMigrationImpact("BPR-005,BPR-016,BPR-039", "instance-product-export"),
		up:     ensureNativeWorkspaceContentRevisionTrashSchema, validate: validateNativeWorkspaceContentRevisionTrashSchema},
	{version: 946, name: "native_sso_connections", checksum: nativeSSOConnectionsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSSOConnectionsSchema, validate: validateNativeSSOConnectionsSchema},
	{version: 947, name: "native_sso_saml_providers", checksum: nativeSSOSAMLProvidersChecksum,
		impact: schemaMigrationImpact("BPR-004", "instance-product-export"),
		up:     ensureNativeSSOSAMLProvidersSchema, validate: validateNativeSSOSAMLProvidersSchema},
	{version: 948, name: "native_sso_scim_directories", checksum: nativeSSOSCIMDirectoriesChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSSOSCIMDirectoriesSchema, validate: validateNativeSSOSCIMDirectoriesSchema},
	{version: 949, name: "native_sso_company_groups", checksum: nativeSSOCompanyGroupsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSSOCompanyGroupsSchema, validate: validateNativeSSOCompanyGroupsSchema},
	{version: 950, name: "native_group_names_case", checksum: nativeGroupNamesCaseChecksum,
		impact: schemaMigrationImpact("BPR-005", "instance-product-export"),
		up:     ensureNativeGroupNamesCaseSchema, validate: validateNativeGroupNamesCaseSchema},
	{version: 951, name: "native_app_run_log_cut", checksum: nativeAppRunLogCutChecksum,
		impact: schemaMigrationImpact("BPR-043", "instance-product-export"),
		up:     ensureNativeAppRunLogCutSchema, validate: validateNativeAppRunLogCutSchema},
	{version: 952, name: "native_public_site_tree_order", checksum: nativePublicSiteTreeOrderChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-021", "instance-product-export"),
		up:     ensureNativePublicSiteTreeOrderSchema, validate: validateNativePublicSiteTreeOrderSchema},
	{version: 953, name: "native_server_owner", checksum: nativeServerOwnerChecksum,
		impact: schemaMigrationImpact("BPR-019,BPR-037", "instance-product-export"),
		up:     ensureNativeServerOwnerSchema, validate: validateNativeServerOwnerSchema},
	{version: 954, name: "native_form_visits", checksum: nativeFormVisitsChecksum,
		impact: schemaMigrationImpact("BPR-022", "instance-product-export"),
		up:     ensureNativeFormVisitsSchema, validate: validateNativeFormVisitsSchema},
	{version: 955, name: "native_workspace_import_batch_unlinked", checksum: nativeWorkspaceImportBatchUnlinkedChecksum,
		impact: schemaMigrationImpact("BPR-018,BPR-021", "instance-product-export"),
		up:     ensureNativeWorkspaceImportBatchUnlinkedSchema, validate: validateNativeWorkspaceImportBatchUnlinkedSchema},
	{version: 956, name: "native_managed_user_suspensions_kept", checksum: nativeManagedUserSuspensionsKeptChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeManagedUserSuspensionsKeptSchema, validate: validateNativeManagedUserSuspensionsKeptSchema},
	{version: 957, name: "native_app_install_open_by_default", checksum: nativeAppInstallOpenByDefaultChecksum,
		impact: schemaMigrationImpact("BPR-043", "instance-product-export"),
		up:     ensureNativeAppInstallOpenByDefaultSchema, validate: validateNativeAppInstallOpenByDefaultSchema},
	{version: 958, name: "native_account_update_seen_version", checksum: nativeAccountUpdateSeenVersionChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativeAccountUpdateSeenSchema, validate: validateNativeAccountUpdateSeenSchema},
	{version: 959, name: "native_legal_hold_custodian_page_order", checksum: nativeLegalHoldCustodianPageOrderChecksum,
		impact: schemaMigrationImpact("BPR-005,BPR-008", "instance-product-export"),
		up:     ensureNativeLegalHoldCustodianPageOrderSchema, validate: validateNativeLegalHoldCustodianPageOrderSchema},
	{version: 960, name: "native_block_copy_target_root", checksum: nativeBlockCopyTargetRootChecksum,
		impact: schemaMigrationImpact("BPR-008,BPR-021", "instance-product-export"),
		up:     ensureNativeBlockCopyTargetRootSchema, validate: validateNativeBlockCopyTargetRootSchema},
	{version: 961, name: "native_data_epoch_cause_reset", checksum: nativeDataEpochCauseResetChecksum,
		impact: schemaMigrationImpact("BPR-037,BPR-041", "instance-product-export"),
		up:     ensureNativeDataEpochCauseResetSchema, validate: validateNativeDataEpochCauseResetSchema},
	{version: 962, name: "native_push_relay_switch", checksum: nativePushRelaySwitchChecksum,
		impact: schemaMigrationImpact("BPR-038", "instance-product-export"),
		up:     ensureNativePushRelaySchema, validate: validateNativePushRelaySchema},
	{version: 963, name: "native_organization_group_member_order", checksum: nativeOrganizationGroupMemberOrderChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeOrganizationGroupMemberOrderSchema, validate: validateNativeOrganizationGroupMemberOrderSchema},
	{version: 964, name: "native_scim_operation_organizations", checksum: nativeSCIMOperationOrganizationsChecksum,
		impact: schemaMigrationImpact("BPR-004,BPR-005", "instance-product-export"),
		up:     ensureNativeSCIMOperationOrganizationsSchema, validate: validateNativeSCIMOperationOrganizationsSchema},
	{version: 965, name: "native_web_push_service", checksum: nativeWebPushServiceChecksum,
		impact: schemaMigrationImpact("BPR-010", "instance-product-export"),
		up:     ensureNativeWebPushServiceSchema, validate: validateNativeWebPushServiceSchema},
	{version: 966, name: "native_app_data_first_views_unnamed", checksum: nativeAppDataFirstViewsUnnamedChecksum, impact: schemaMigrationImpact("BPR-011,BPR-043", "instance-product-export"), content: clearAppDataDefaultViewNames, validate: validateAppDataDefaultViewNames},
}

const (
	nativeRetireEarlierWikiListingChecksum        = "f406c9d4968c85a5af637337699a072c832833ba16c8babdd2ac3485363aaac6"
	nativeRetireWorkspaceActivityBackfillChecksum = "af42faff52f4da56f721da685e50d31450859a54fb0a4d2e6c26a5d129c7c266"
	nativeMCPNotionToolsChecksum                  = "57e254b61f9fb166864e919923edf833f1b47e56401c5dd899bfe955787c8262"
	nativeRetireAreasChecksum                     = "8124c0265da3e2f5efcf06d45abd77176da99bb55ad1f1649d0b317492e25155"
	nativeRequestControlsChecksum                 = "40072246db747bd5b4cc9b16a1fd29c12a4410c11412f465945afe82c476a158"
	nativePageUnlinkKeepsConnectionsChecksum      = "7249aa4bcaefb70ad212112636afae47dfb769cb6272fc3937e80f891f449554"
	nativeInternalConnectionTokenGraceChecksum    = "9eadf2cb119abf36a58fa43e3cea88d80faf7f34735e24a26e388dc88feb0a96"
	nativeRetireAppAgentFormAnswersChecksum       = "dde79b626f8c93ef0c82a38dae0a1902faf68295deb034b5c282b1cf474fae8d"
	nativeCommentTombstonesChecksum               = "629861a4cb274214315585e1183d1a3d37209bc76acd4d00d555be66ac054b6b"
	nativeSyncedCopyLeftoverBlocksChecksum        = "bf60a5b9a895b04603a53de8f587501e489fb0c92edb662e25e8506b002b8134"
	nativeNotionImportKeptMappingsChecksum        = "0c7ff4ad3c652c638f6c8790a7e14db31e324e2565e73a06507fa4f974851792"
	nativeMovedLinkedViewsUnnamedChecksum         = "aea0ec8b745fb6f7febd802d4625b02ffe95ceae6fc3bfeb999714aa73e749fc"
	nativeMovedDatabasesUnnamedChecksum           = "06b9e2e8666d63bc6cd84bc49b3e559e2cd566566ffe7ae199da324ec04367a3"
	nativeSearchDateMentionWordsChecksum          = "a6c11726bd7a3257cbce81af6ec4b8090ccd379196cda3844b40ef68bb95b281"
	nativeCommentConnectionsChecksum              = "9f96fb3afb25d2e01491dfb35cdba2ed660f986fb88a096e09d51b72b06e20c9"
	nativeSearchRowChildLinesChecksum             = "49fae29339dbc697931cd7fc1cfc164ace505015aba66e8f94504d8a29d6def0"
	nativePersonStepsChecksum                     = "d21c8a1406ca0e3c43fc0d2be7a7750fd98973aedd3536e3578d0d833a82c37e"
	nativeScheduledBackupLastRunChecksum          = "09a49b6fcd975f770c299a053b0c28df4f7598362bbac028d61de4f7628e9979"
	nativeConnectionReachChecksum                 = "e3b9ddbcf2af4b57a6ff3c673221a45ef961e5dcd22e1510d7a46fb33c6e7afb"
	nativeMovedTemplateNamesUnnamedChecksum       = "fa02c8f0eccefbd7a9d2e006fc74b270245b196b35258dca232557aec6cf4ad7"
	nativeAgentSignInRequestOriginChecksum        = "e2125da2ff35dd78e0fe3c8aada92652fcea365d5f120821d1e5e99406e8e49e"
	nativeDeviceConnectionWidensChecksum          = "0e139fe65f69c4df0a0936127352cb200e8d94f2648cc12072ee061a045939c7"
	nativeWorkspaceCarriedPeopleChecksum          = "7a5bb995a61e02b1f20e4bb111a02c3aaf3e579c64645a3847ca3981d2e159d6"
	nativePageWorkspaceMovesChecksum              = "1f7abc7c10471d9fb26b6a5c88eeeca08e6d877ad992c0e93b38a67aa7cdadce"
	nativeConnectionDefaultWorkspaceChecksum      = "fa12f960cf4aaee43882e145491bd3fb8cccdbcd6377653288033bd9673c4d31"
	nativePageExportCountWholeChecksum            = "eec3880699b5de49dba1e776938b84b59030d33d76a3c0a1100c98a33df65d88"
	nativePeopleGuestTrashChecksChecksum          = "6cf5e467228c568b7daa9e094a9ec5fbd1387ec50ddf141786a5badfad5ee4bb"
	nativeSearchUntitledDatabaseNamesChecksum     = "1c8ba6557744f9169225d5bd81dac0af8a42087a803ab9a6e5c214c262947dac"
	nativeSearchPageDatabaseLinesChecksum         = "b6850ad67f54f47fa775686b50cb0721d142dc27b304a64f1fecaae1d0c3a44f"
	nativeCommentReadersPresentChecksum           = "4b59b1ab7ccd7fab4479c2d564d9a17a8a17168c575b5a52373caa8bf45b385c"
	nativeAccountGitHubSupportOpenedChecksum      = "3fdc229b674d9f3c33353dfcd6822c685b57a18c1d21a180cb15f0d1ed4ee289"
	nativeNotionMigrationSecondCopyChecksum       = "5482d90c808791e66518aa3131f2ced5c99fd4c48b67d489923538bf1d5195f2"
	nativePersonConnectionRightsChecksum          = "fff3dedb0755e75a2d2793d611600ec02e8b4766f4c76a11c264d7056441bc22"
	nativePersonScreenLanguageChecksum            = "765f1c1ae7ff84d02a113db9dd4e16da41b043cb794905484385d8af75376d7f"
	nativeAgentConnectionUnnarrowedChecksum       = "645e706fa6ba25677b5a97afb91a508252e2f9e643ed9880c4a5ff9361ef6e14"
	nativeFormulaDoubleQuotedStringsChecksum      = "5c6637c2a9201d475e1479d7f1ef8f4836ccbd2d5f188621e0210e2b925481ec"
	nativeFormulaComparisonsUnchainedChecksum     = "5b7e85703b46bbab7ba0c525e6e4fad0b192190ad35dd7d5177d74b390080687"
	nativeAuthSessionTokenGenerationChecksum      = "21be33088814dfc9f95a544c825e27f3facb69014cad532e5bd369dc29b9070e"
	nativeOutwardConnectionsChecksum              = "310f0fa47a6308a1e0fd352e7a0672d604c1753677227d70200f9d7e13e4d31a"
	nativeFormulaGrammarKeptChecksum              = "1ec117d1dda2ba0af3ed51b264d8959b21d997c6600cda5c3232fd321731f2ac"
	nativeSearchHangulJoinedRunsChecksum          = "131fbc3c56d9e22d78edc9c39dde2df469ead9a9545e11cde5716796861eb23f"
	nativeSearchArabicLetterFormsChecksum         = "b2ba60e676b24ce56a2a475162b2c920b625576fee6203d9c197154988d710bb"
	nativeOrganizationGuestAgentsChecksum         = "cea54cffc6b6f31264402f644fae6b0863cf58338c9f4c4adbbd85a0caddf202"
	nativeSearchTableRowLinesChecksum             = "a79265d663e122105c0c8f1a170695e8091fff2086e989810557448a3a5db785"
	nativeKeptPersonMentionsNamedChecksum         = "d222293f34f2c38aba015bc90a56f94f53cabb47cdd36d1f222c3c42f5a9aa17"
	nativeAppSessionOpenerChecksum                = "6e42d377c181951cbb88b1bca1b5def76551d96ceccebe03e14e06050e42ebd5"
	nativeSidebarPageLinkChangesChecksum          = "f9a930d31bd0e511461e100b144a7725fc13f66bff46fa41775cce82c92e5c98"
	nativeAppRequestNamesChecksum                 = "e5159d11bdf9d1648f469fc6f63411e268563f3641e78f84fb2573a9f1551127"
	nativeDatabaseIconFileReferencesChecksum      = "fa299fc5275f5671806b54381cb2ace07992158752b8dc1093ef13f73847fa0b"
	nativeDatabaseTemplateFileReferencesChecksum  = "277aeeea2fb5c8ffa644dde00a4fd68c7a9336980125f3238bdf34be60401b11"
	nativeDatabaseTemplateIconReferencesChecksum  = "fc54d8f5bf592d0914b9e97ca9f691c085aaf80ee854c511450f1a5d1ce23945"
	nativeDatabaseRowKeptFilesChecksum            = "437152e3f6ccf2449068f6743812c7ec0ef7f30fa06548906065752fd365545a"
	nativeDeletedDatabaseOrphanSourcesChecksum    = "0f4de8f29f5afa55356bd89236efdc0b2cd8ad45e73ca43a2e61330840713039"
	nativeWikiPropertyVisibilityChecksum          = "66c867db75c46b74ceec24bc7510565f39c34cf0425a420b977804f6bfab6b8f"
	nativeWikiComputedPropertyVisibilityChecksum  = "98bdf651d8f602311a02aa72e79ae5c52791b2b95dca794cbbbbe33aafc31b63"
	nativeTrashedDatabaseHoldEndChecksum          = "f6975b7b2c69de2844800bd6c86a0d8d8f6d9434553ff16eabe609abb3c8ea0a"
	nativeDataSourceTrashInPlaceByChecksum        = "549d61074f3685d0f165c799cc6124aa9f0bcd4f15508dd28530823db2b5df89"
	nativeBlockMovePartsChecksum                  = "22817309d9065a74454ceffc17cb956f04e15e5144b26c6207a3ca25e4c89a8c"
	nativeAgentSignInNumberChecksum               = "6259d3f4a5ff510cefb7f6923f8b5c7304260d55329a2053992ed48def8fe98f"
	nativeTeamspaceMemberPageRoleChecksum         = "b9daf77b616cddbe95b39c949bf6970f833c487efc0c584c01dd3e050b8e42f6"
	nativeRepliesWithTheirThreadsChecksum         = "2594b8854f73e12ce47ae9618006ed8f06ef269b15e93f23d59ad4ef44ad17e2"
	nativeImportedPeoplePairsChecksum             = "bdd4cc0ab513b54a9fa289745c98c79b7251e568edeec6eaf486bdcca0b38c14"
	nativeNameInvitationRoleChecksum              = "cb94cae6aa0b0e85e9bf264e4d7d55e2ee6c6eb19c4454ef85b588de312d8093"
	nativeDeviceConnectionKeyDaysChecksum         = "4cdafed5f1b503823ae4897555168045e04eefcd654e2d2159ee1ab533f6501f"
	nativeImportedCommentAuthorsChecksum          = "c3ef5e686e0cd4f80e870f1922cdd6c1afebb9269629fbcd9482b6f7b04f732a"
	nativeOrganizationOwnersOfSeveralChecksum     = "40c062a31ba5db0bff32d6a42540a603672e98df769350a18d1fec4b87f2cb5c"
	nativeInternalConnectionExpiryChecksum        = "3dff8cec5dda9d288efa4e6552a0d69bebf01e385a8bd5948dc30d8f0b0749d8"
	nativeAuthAuditAgentSignInChecksum            = "85806c85ea03b11290438d511b75928072c875d8a8bb53409ed25150c2d7f9bc"
	nativeDataEpochCauseChecksum                  = "3daefca4490296ecc40d448eff88db48c58a33adecd333ba3e432f09b1a2b9b0"
	nativeInvitationCodesAtRestChecksum           = "1a21dc423dc402ac2192747b5bdbd19d2a122390c58f55202e22bfb929c03ce7"
	nativePageTeamspaceOpenRoleChecksum           = "4e00da3f08f494e6fb2a355d310177080971659f1e04c97a65953a3ee2b1ee5b"
	nativeAuthProviderStatePlaceChecksum          = "121741c427adea9d1ad0f43eda6209a30f69be051198bf7b8dad3372922c5fb9"
	nativeNotionImportBlockHistoryChecksum        = "9e69f79e44985e4bb721bb5bce3ac5164da4e97125311d518d605e0a5ee13b8e"
	nativeWikiPagePlaceChangesChecksum            = "f6d99be8f650edf7738c02e681a62f86e7b7561709a6e8328d2b5a53dd6e1933"
	nativeNotionImportedBlockAuthorsChecksum      = "db3a4427f9bcfab559f327ef915dd759d35125c1d92b57dbf0b0089fb239a032"
	nativePrivatePageOwnerRoleChecksum            = "16db62bbad8928fdb1858de0ba09802b54125a5d8826c3d5f9e13cb6ad2987ca"
	nativeWorkspaceOwnerMembersChecksum           = "380ad3589ca8d1b9e418e8223b2784ac9556208e933d8b9535cdae298a004be7"
	nativeOrganizationAuditWorkspaceOrderChecksum = "9956b5e64cd807d149415721e1a536e2cc2aa380473deadb32b75b506295f80f"
	nativeNotionImportedAuthorsEditedAtChecksum   = "b128e23d873a204e8a4989aa2eb68aca812adb91b5a292d578a32c0b374c284c"
	nativeNotionMigrationFormatMediaChecksum      = "1cc72de5050ab309084407204191eaeb68b77f7753cc2bee3469d082417ddd66"
	nativeClosedMentionQuotesAnchoredChecksum     = "74d18ab579596ed9f4898b2c47a6bac226467a5a55df0068d5bec67dbc6bc9fb"
	nativeSearchRowUniqueIDsChecksum              = "1d3347e479c4f11b706a0cf9f3ef8ba39fcfc419e0869beeb8597fe1e469e2fa"
	nativeSQLQueryRowsCaptureOrderChecksum        = "3034a20ae036256b8daa89f35fcaebe422e5260a959d9939c34e07552fec7393"
	nativeCommentQuoteMentionsKeptChecksum        = "797b28c2af85a4036643105125bb1ad949683d09e8bc4dd4d4bfe52293973a6b"
	nativeWorkspaceTrustedAccountEmailsChecksum   = "b893542c3402ccb7d352b68865f467ed3860db1e9cb46bea828ed158c5232900"
	nativeDatabaseSharesChecksum                  = "d0dd30749e9b32159e9bc0d84d4b3a5f891209c875f546810898b169591ee49e"
	nativeAuthProviderChoicesChecksum             = "a1ea83024335a896647e10e8d51c4262e778f492536cf4100f8c0c645142af4c"
	nativeUnprovenSignupEmailsChecksum            = "0b14a1fe86590199077a7b66c866d6b542e3b94627bc91d096b64168232791bc"
	nativeDatabaseShareContentEditChecksum        = "56a60266fb4f147797ae2c03e98d61493f323f5259d5d24d8638b6475549b020"
	nativePublicDatabaseRootChecksum              = "f6118c9f460dab9b748ecefb2569553f4368d3d7c9f3b2ce8bac5b0c9e7c446e"
	nativeCommercialLicenseChecksum               = "a6b91f5c7b3a6929bddda16a1291905ce7603fdccc33f9b58f88901f850dc1f0"
	nativeSearchNamedDatabaseSourceWordsChecksum  = "9204f811e1174ee67c984f87543eb29532cc386c9fe66080c50ee1d1a6d3aa9e"
	nativeAccountSearchAllWorkspacesChecksum      = "dfa28d2f644c0a88b01ca07325a55c374755bcd043a368e43bf4e55557d522dc"
	nativeSearchDatabaseFirstSourceLineChecksum   = "3da724a430275197f9b3eb6f5cec7d5d872f4d70ff44445f144053d944c0d80d"
	nativeDatabaseVisitsChecksum                  = "3dc333300fc548631e423619348e7f49f1267c2fbefff1a58eda3a058f0588cd"
	nativeMCPKeyLifeFromChecksum                  = "08c55a91c7eeac4a08fd5b114c68cda66a69d67a7a8e8a8d47cd9e00d1318786"
	nativeKeyRefreshLeftLifeChecksum              = "0ad2df55e2bbdb1109c20a5618b5476786eda3b5cc0c8b1ceeae7c40491273ae"
	nativePropertyConversionUndoneByUndoChecksum  = "a78fd3298b4488c292855ad4f0836024c0351b595b8eed96297cb9b2839f92ff"
	nativeInternalConnectionTokenRotationChecksum = "47c825d3b46565445b1c171dd5bc1d8811fc09f80471b289b20791d4448ce747"
	nativeInternalConnectionAutoRotationChecksum  = "d603adb82adc72044b972bfa83be8b7a7abf71a6ae1009b56b2b773f7f8c1870"
	nativeSCIMListAccessMembershipGoneChecksum    = "ef20e9fc29d21fd3f96493059289b8373a071e67204f43327acaeb049c0f5904"
	nativeSearchKoreanMorphemesChecksum           = "cf3145631e32d86dd057214abc18a2db29be377eae33fd87b352292f6d52be6a"
	nativeNotificationReadOnOpenChecksum          = "84eb5b858433a8cd37b19425116b468f0d2cd8e88466094c721f9f2447d20ab2"
	nativePersonMemoryPlaceChecksum               = "8a41294c81de775deb5f20925d3bd74752726ace5fd314a885dd09e1070a0d98"
	nativeWorkspaceEmailDigestsChecksum           = "eca1704c699690ebf4009d95fd8e615f3ef50d4036dde1afab154e3b20e6cc1d"
	nativeDatabaseButtonWebhookContentChecksum    = "325c4fe4351b743312e8fd2140ff8b69e415853ae23d24c1a7b264ca4ba93ca1"
	nativeNotificationUnreadPageChecksum          = "545c03ad6dab62bda7008a5d22e34f64afe1c314a0ad0c889989187f98da8f72"
	nativeSwitcherKeySignedOutChecksum            = "c9474423772adf0ad4146602c326c9246a02e7dc2af2ea32a334b71d7e2403fd"
	nativeWebPushComputerChecksum                 = "d9fcb0dc54910f7a3eb041c9d80a07195c7c61f001b2d7061369f09f4ef69bcc"
	nativePageHistoryBlockSpansBlockChecksum      = "03b282690e1b91a26a1e63eae9dfc761efbee6cdf7faa9c70f29c1d5eaa6e390"
	nativeWorkspaceBlockCommentOrderChecksum      = "deebdc28d624c5097eeabc78d6c04360ad741ba5360daa476dcaa2b38d1df310"
	nativeWorkspaceContentRevisionTrashChecksum   = "7cf0aef244fb79379fd7a5fd194f6bae8269e18dce89a3a05015a66b3448f73a"
	nativeSSOConnectionsChecksum                  = "f992bf2e88110f449aeb388406a8699932be935c5796b0436fd199a52edc7677"
	nativeSSOSAMLProvidersChecksum                = "e8ecfbdfe73523ce3aa821b6e8cf32dccd9c6a1a0781d8880029b24a6668df66"
	nativeSSOSCIMDirectoriesChecksum              = "2340e02faee16748181a291559e178bd69204f89358d6163ab311bd8510b3531"
	nativeSSOCompanyGroupsChecksum                = "664523fdc028fc69daa5e8c2730fce1b27a2a40f73c0df1e95abca49de7f44fb"
	nativeGroupNamesCaseChecksum                  = "b783983c239cc25cefc33a90a4218cd24d424170eb451dd3e433acd6bccc8b64"
	nativeAppRunLogCutChecksum                    = "fe671e4e2990052fa599e9e27a8e09ec571da57e535ba688ab1a54deee631b1d"
	nativePublicSiteTreeOrderChecksum             = "d141bbc6067283108483f59e9e9cfbb749c5f5f12f1d5ad612bfa30f334eb14f"
	nativeServerOwnerChecksum                     = "65a07eabdcb3b701fce8fc87c25c372ed7d72a1ef0656d89196a1c92b6f1363e"
	nativeFormVisitsChecksum                      = "2a8fc378ac7ba26749bcc72cdf9dc9bcd15fb20ca5b07dd30218b55fcea5b4fb"
	nativeWorkspaceImportBatchUnlinkedChecksum    = "3736ec220490b77708d8c5074b2c73ab7474547dfbc5725ece449ec95fabbd5f"
	nativeManagedUserSuspensionsKeptChecksum      = "bb84c99903dacf7dcc299987a4dbc8b55313d5ca7a86c8a40454602c7bc7d1e4"
	nativeAppInstallOpenByDefaultChecksum         = "74508a3193e03ae0ec0eb8a61fb9db5db8b30ad3ab31826232a9db8376578bba"
	nativeAccountUpdateSeenVersionChecksum        = "496ec4f94d6b28291487713f8702669a979dff29e85a7bef774fc2ec77d88669"
	nativeLegalHoldCustodianPageOrderChecksum     = "ea497c85f6e080c4535941abbd7d81640a6f74054c6dbe9fc21bd5f05febd84e"
	nativeBlockCopyTargetRootChecksum             = "d44dc9ed503ed977d202c18de5e0add6fc66bb9147d0b1dda92936c524d0e650"
	nativeDataEpochCauseResetChecksum             = "ec724dd23b459712b9ec50e458482e81e02fffe8942a8234ea944f0d11b79128"
	nativePushRelaySwitchChecksum                 = "83c6513729bad0ab062823f6f4737360394f7c6469b41315dba943918663bf0e"
	nativeOrganizationGroupMemberOrderChecksum    = "3b14a45221ff67b732cfc597e9bc4278e02dde81e123971aca71f38a1f32be11"
	nativeSCIMOperationOrganizationsChecksum      = "97f4110b847eac7666092dfe0b346d83e8046354f641d11b926a2464d70e6950"
	nativeWebPushServiceChecksum                  = "c5d86c45bf0923658d796fa584a7e0d0ff45f2ac8c6f98c36eeb7768b5916191"
	nativeAppDataFirstViewsUnnamedChecksum        = "9dd67ab4b21d6128b1803131ff0bcaaf65f4369b2b00a9553a6b04ded33ca97a"
)
