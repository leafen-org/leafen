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
)
