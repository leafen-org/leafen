package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	workspacesCollection = "leafen_workspaces"
	pagesCollection      = "leafen_pages"
	userStateCollection  = "leafen_user_state"
	receiptsCollection   = "leafen_mutation_receipts"

	errorCodeUnauthorized           = "LEAFEN_UNAUTHORIZED"
	errorCodeBootstrapFailed        = "LEAFEN_BOOTSTRAP_FAILED"
	errorCodeWorkspaceCreateFailed  = "LEAFEN_WORKSPACE_CREATE_FAILED"
	errorCodeWorkspaceNotFound      = "LEAFEN_WORKSPACE_NOT_FOUND"
	errorCodePageCreateFailed       = "LEAFEN_PAGE_CREATE_FAILED"
	errorCodePageNotFound           = "LEAFEN_PAGE_NOT_FOUND"
	errorCodePageBusy               = "LEAFEN_PAGE_BUSY"
	errorCodePageUpdateFailed       = "LEAFEN_PAGE_UPDATE_FAILED"
	errorCodeCursorConflict         = "LEAFEN_CURSOR_CONFLICT"
	errorCodeMutationIdentityReused = "LEAFEN_MUTATION_ID_REUSED"
	errorCodeAPIRouteNotFound       = "LEAFEN_API_ROUTE_NOT_FOUND"
)

type pageMutationInput struct {
	Content    string `json:"content"`
	MutationID string `json:"mutationId"`
	BaseCursor int    `json:"baseCursor"`
}

type mutationReceiptResponse struct {
	MutationID string `json:"mutationId"`
	Cursor     int    `json:"cursor"`
	Duplicate  bool   `json:"duplicate"`
}

type pageMutationResponse struct {
	Page    pageResponse            `json:"page"`
	Receipt mutationReceiptResponse `json:"receipt"`
}

func registerProductSchema(pb *pocketbase.PocketBase) {
	registerPageStyleMetadataHooks(pb)
	registerComposedTextHooks(pb)
	registerStoredFilesDisk(pb)
	registerReplicaFilesCame(pb)
	registerPersonRenameHooks(pb)
	registerServiceAccountChangeHooks(pb)
	registerMigrationAnswerHandOver(pb)
	registerSharedServerPort(pb)
	pb.OnBootstrap().BindFunc(func(event *core.BootstrapEvent) error {
		// One process opens the data folder at a time (data_folder_temp.go).
		release, err := takeDataOpeningTurn(pb.DataDir())
		if err != nil {
			return err
		}
		// A command leaves what waits for a server's start (server_start_work.go).
		if err = leaveStartWork(pb); err == nil {
			err = event.Next()
			noteOpenedData(pb)
		}
		release()
		if err != nil {
			return err
		}
		dropAbandonedLeafenTemp(pb.DataDir())
		// data.db first, then each service's file (data_files.go).
		if err := upgradeDataFiles(pb); err != nil {
			return err
		}
		// A reset's fresh data takes over what it keeps before anything
		// else runs on it (server_reset_start.go).
		if err := carryOverServerReset(pb); err != nil {
			return fmt.Errorf("finishing the server's reset: %w", err)
		}
		// The deletion inventories name every table, and an index serves every
		// foreign key: a development build breaking either stops here, a release
		// build logs it (deletion_inventories_start.go, foreign_key_child_indexes.go).
		if err := checkDeletionInventoriesAtStart(pb); err != nil {
			return err
		}
		return checkForeignKeyChildIndexesAtStart(pb)
	})
}

func registerProductRoutes(
	event *core.ServeEvent,
	jobs *durableJobRunner,
	roomInvalidator workspaceRoomInvalidator,
	ygo *pocketBaseYgoPersistence,
) {
	event.Router.GET(apiRoot+"/bootstrap", bootstrapProduct)
	event.Router.POST(apiRoot+"/workspaces", createWorkspace(ygo))
	event.Router.POST(apiRoot+pageCreatePath, createPage(ygo)).
		Bind(requestBodyLimit(pageCreationMaxBodyBytes))
	event.Router.GET(apiRoot+"/pages/{id}", readPage)
	event.Router.GET(apiRoot+"/pages/{id}/database-leftovers", readDatabasePageLeftovers)
	registerPageDraftRoutes(event, roomInvalidator)
	registerUnseenPages(event)
	registerPageLinkTargetRoutes(event)
	registerPageCopyMentionRoutes(event)
	registerPageShareLinkedClosedRoutes(event)
	event.Router.PATCH(apiRoot+"/pages/{id}", updatePage)
	event.Router.POST(apiRoot+pageDuplicationStartPath, startPageDuplication).
		Bind(requestBodyLimit(pageDuplicationMaxBodyBytes))
	event.Router.GET(apiRoot+pageDuplicationReadPath, readPageDuplication)
	registerPublicPageDuplicateRoutes(event)
	event.Router.POST(apiRoot+pageWorkspaceMoveStartPath, startPageWorkspaceMove).
		Bind(requestBodyLimit(pageWorkspaceMoveMaxBodyBytes))
	event.Router.GET(apiRoot+pageWorkspaceMoveReadPath, readPageWorkspaceMove)
	event.Router.POST(apiRoot+blockMoveStartPath, startBlockMove).Bind(blockMoveBodyLimit())
	event.Router.GET(apiRoot+blockMoveReadPath, readBlockMove)
	registerBlockMovePartRoutes(event)
	registerCopiedStepsRoute(event)
	event.Router.POST(apiRoot+wikiMutationStartPath, startWikiMutation).
		Bind(requestBodyLimit(wikiMutationMaxBodyBytes))
	event.Router.GET(apiRoot+wikiMutationReadPath, readWikiMutation)
	registerPageVerificationRoutes(event)
	// Generated pagePermanentDeletePath is "/pages/{id}/permanent-delete".
	event.Router.POST(
		apiRoot+pagePermanentDeletePath,
		deletePagePermanently(roomInvalidator),
	).Bind(requestBodyLimit(pagePermanentDeleteMaxBodyBytes))
	event.Router.POST(apiRoot+pageTrashEmptyPath, emptyWorkspaceTrash(roomInvalidator)).
		Bind(requestBodyLimit(pageTrashEmptyMaxBodyBytes))
	registerPageDeletionHoldRoutes(event, roomInvalidator)
	registerPageTrashLegalHoldRoutes(event)
	registerPageTrashListRoutes(event)
	registerAdministratorWorkspaceContentRoutes(event, roomInvalidator)
	registerProductFileRoutes(event)
	registerOperationAnswerDownloadRoute(event)
	registerProductFilePosterRoutes(event)
	registerCustomEmojiRoutes(event)
	registerPersonalAccessTokenRoutes(event)
	registerInternalConnectionRoutes(event)
	registerWorkspaceConnectionRoutes(event)
	registerWorkspacePublicContentRoutes(event)
	registerUndoHoldRoutes(event)
	registerWorkspaceVerifiedPageRoutes(event)
	registerAccountDeveloperIDRoutes(event)
	registerWorkspaceConnectionPolicyRoutes(event)
	registerServerTunnelRoutes(event)
	registerWorkspacePeopleDirectoryRoutes(event)
	registerPeopleProfileRoutes(event)
	registerWorkspaceEmailDigestRoutes(event)
	registerPeopleDatabaseRoutes(event)
	registerWorkspaceAllowedEmailDomainRoutes(event)
	registerSSOArrivalRoutes(event)
	registerProductFileUsageReportRoutes(event)
	registerProductFileManualCleanupRoutes(event)
	event.Router.POST(apiRoot+"/jobs", jobs.create)
	event.Router.GET(apiRoot+"/jobs/{id}", jobs.get)
	event.Router.POST(apiRoot+"/jobs/{id}/retry", jobs.retry)
	event.Router.POST(apiRoot+"/jobs/{id}/cancel", jobs.cancelJob)
	event.Router.POST(apiRoot+"/pages/{id}/content-graph/mutations", ygo.createContentGraphMutation)
	registerSyncedBlockRoutes(event, ygo)
	event.Router.GET(apiRoot+"/pages/{id}/content-graph/changes", ygo.readContentGraphChanges)
	event.Router.GET(apiRoot+"/pages/{id}/content-graph", readContentGraph)
	event.Router.GET(apiRoot+"/pages/{id}/content-graph/file-blocks", readContentGraphFileBlocks)
	event.Router.GET(apiRoot+"/pages/{id}/content-graph/external-revisions", readContentGraphExternalRevisions)
	event.Router.GET(apiRoot+"/workspaces/{workspaceId}/database-containers", readDatabaseContainerPicker)
	event.Router.GET(apiRoot+"/workspaces/{workspaceId}/form-views", readFormViewPicker)
	registerDatabaseRowMentionSearchRoute(event)
	registerPageBacklinksRoutes(event)
	registerPageMarkdownRoutes(event)
	registerPageHistoryRoutes(event, ygo)
	registerPageFavoriteRoutes(event)
	registerDatabaseFavoriteRoutes(event)
	registerFormFavoriteRoutes(event)
	registerMyTaskViewRoutes(event)
	registerSidebarLayoutRoutes(event)
	registerSidebarPresetRoutes(event)
	registerPageVisitRoutes(event)
	registerRecentEditRoutes(event)
	registerWorkspaceDocumentRoutes(event)
	registerPageLockRoutes(event, roomInvalidator, ygo)
	registerDatabaseRowPageRoutes(event, ygo)
	registerDatabaseRowTemplateApplyRoute(event, ygo)
	registerDatabasePageLayoutRoutes(event)
	registerDatabaseRowPageLockRoutes(event, roomInvalidator)
	registerPageLinkRoutes(event)
	registerDatabaseToolbarConfigRoutes(event, ygo)
	registerDatabaseSprintRoutes(event, ygo, roomInvalidator)
	registerDatabaseMyTasksRoute(event)
	registerDatabaseMyTasksAcrossRoute(event)
	registerDatabaseMyTaskSourceRoutes(event)
	registerDatabaseMyTaskActionRoutes(event, ygo)
	registerDatabaseQueryRoutes(event)
	registerDatabaseAutomationRoutes(event)
	registerWorkspaceMembershipRoutes(event, roomInvalidator)
	registerTeamspaceRoutes(event, roomInvalidator)
	registerWorkspaceSettingsRoutes(event)
	registerWorkspaceDeletionRoutes(event, roomInvalidator)
	registerAccountDeletionRoutes(event, roomInvalidator)
	registerWorkspaceChangeCatchupRoutes(event)
	registerPersonOpenSocketRoute(event)
	registerOrganizationRoutes(event)
	registerOrganizationSharingSecurityRoutes(event)
	registerOrganizationWorkspaceListRoute(event)
	registerOrganizationWorkspaceDirectoryRoute(event)
	registerWorkspaceSearchRoutes(event)
	registerNotionImportRoutes(event, jobs)
	registerImportedPeopleMappingRoutes(event, ygo)
	registerWorkspaceImportRoutes(event, jobs)
	registerWorkspaceExportRoutes(event, jobs)
	registerPageAnalyticsRoutes(event)
	registerWorkspaceAnalyticsRoutes(event)
	registerCommentRoutes(event, ygo)
	registerPageSuggestionRoutes(event, ygo)
	registerNotificationRoutes(event)
	registerWorkspaceActivityRoutes(event)
	registerPageChildrenRoutes(event)
	registerPagePathRoutes(event)
	registerBundleSourceRoutes(event)
	registerPublicContentRoutes(event)
	registerPublicContentFileRoutes(event)
	registerPublicCustomEmojiRoutes(event)
	registerPublicMutationRoutes(event)
	registerFormRoutes(event, ygo)
	registerRuntimeConfigRoute(event)
	registerServerIdentityRoute(event)
	registerServerReleaseRoute(event)
	registerCoverImageRoutes(event)
	registerPlaceSearchRoutes(event)
	registerAccountLanguageRoutes(event)
	registerAccountDisplayPreferenceRoutes(event)
	registerNotificationPreferenceRoutes(event)
	registerPublicSiteDocumentRoutes(event)
	registerPublicLinkPreviewRoutes(event)
	registerFormDocumentRoute(event)
	registerAccountProfileRoutes(event)
	registerAccountAvatarRoutes(event)
	registerAccountPhotoRoutes(event)
	registerSwitcherListRoutes(event)
}

func readPage(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	if event.Request.URL.Query().Get("accessOnly") != "1" {
		// To open it, it reads as it stands while its blocks are on their way (block_move_reading.go).
		under := event.Request.URL.Query().Get("under")
		if under != "" && under != "moving" {
			return apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
				refusalMessage("Check the page query.", queryChoiceProblem("under", "moving", under)))
		}
		if under == "moving" {
			// Answered once the snapshot is done: its connection waits for no one's network.
			var answer func() error
			if err := runReadSnapshot(event.Request.Context(), event.App, func(app core.App) error {
				readUnderBlockMove(app)
				answer = readPageRecordIn(event, app, user.Id, pageID)
				return nil
			}); err != nil {
				return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageCreateFailed, "Couldn't read the page.", err)
			}
			return answer()
		}
		return readPageRecord(event, user.Id, pageID)
	}
	return readPageActionAccess(event, user.Id, pageID)
}

// readPageRecord answers a page's own record, its body aside (page_answer_content.go).
func readPageRecord(event *core.RequestEvent, userID, pageID string) error {
	// A read: what it decides about who may see what is kept for it
	// (access_memo.go); it read the workspace three times (2026-10-17).
	return readPageRecordIn(event, withAccessMemo(event.App), userID, pageID)()
}

// readPageRecordIn reads a page's record in app, and is what answers with it.
func readPageRecordIn(event *core.RequestEvent, app core.App, userID, pageID string) func() error {
	failed := func(err error) func() error {
		return func() error {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageCreateFailed, "Couldn't read the page.", err)
		}
	}
	authorization, err := authorizePage(app, userID, pageID, permissionWorkspaceRead)
	// Someone the page is closed to reads it, asked for a database of it shared
	// with them alone, as that database's place, none of its own (database_share_access.go).
	if database := event.Request.URL.Query().Get("database"); database != "" && isPermissionDenied(err) && pageAccessHeld(err) == "" {
		if alone, aloneErr := authorizeDatabaseAlone(app, userID, pageID, database, pageAccessRoleView); !isPermissionDenied(aloneErr) {
			if aloneErr != nil {
				return failed(aloneErr)
			}
			return func() error {
				return event.JSON(http.StatusOK, pageResponseOfDatabasesAlone(alone.Page, []string{database}))
			}
		}
	}
	if isGuestMFARequired(err) {
		return func() error { return guestMFAAPIError(event) }
	}
	if isPermissionDenied(err) {
		return func() error { return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.") }
	}
	if err != nil {
		return failed(err)
	}
	response, err := pageRecordResponseWithWiki(app, authorization.Page)
	if err != nil {
		return failed(err)
	}
	// A page's title naming a page closed to its reader (content_graph_reader_mentions.go).
	pageResponseAsRead(app, userID, &response)
	// One in the trash says whether its reader may bring it back, or delete it for good (page_trash_restore_access.go).
	if err := markPageReadInTrashClosed(app, userID, &response); err != nil {
		return failed(err)
	}
	return func() error {
		noteRequestGiven(event, userID, "page", pageID)
		return event.JSON(http.StatusOK, response)
	}
}

func updatePage(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	// A database row's page keeps its content in its body (page_row_path_requests.go).
	if answered, err := answeredOnItsRowRoute(event, itemContentReplaced); answered {
		return err
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	var input pageMutationInput
	// The content is what this change writes: a request without it changes
	// nothing rather than emptying it, as a page metadata change keeps what
	// it leaves out (page_metadata_sent_fields.go).
	var sent struct {
		Content *string `json:"content"`
	}
	err := rereadableRequestBody(event)
	if err == nil {
		err = errors.Join(event.BindBody(&input), event.BindBody(&sent))
	}
	if err != nil || sent.Content == nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page change details.",
			firstNonempty(requestBodyProblem("page change", err), "content is left out: the page's whole text as it is to be, \"\" to empty it")))
	}
	input.MutationID = strings.TrimSpace(input.MutationID)
	if pageID == "" || input.MutationID == "" || len([]rune(input.MutationID)) > 255 || len([]rune(input.Content)) > 2_000_000 || input.BaseCursor < 0 {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page change details.", pageContentChangeProblem(input)))
	}

	response, status, err := applyPageMutationWithLock(event.App, user.Id, pageID, input, pageLockEnforced)
	if status == pageMutationPageLocked {
		return answerLockRefusal(event, pageLockedError())
	}
	if status == pageMutationPageMissing {
		return answerPageChangeRefused(event, user.Id, pageID)
	}
	if status == pageMutationIdentityReused {
		return apiError(event, http.StatusConflict, errorCodeMutationIdentityReused, "This ID was used for a different change.")
	}
	if status == pageMutationCursorConflict {
		return apiError(event, http.StatusConflict, errorCodeCursorConflict, pageCursorConflictMessage)
	}
	if status == pageMutationReplacementLocked {
		return answerPageHeld(event, pageID, pageBusyReplacing)
	}
	if isDLPPolicyDecisionError(err) {
		return writeDLPPolicyError(event, err, "page-update")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageUpdateFailed, "Couldn't save the page.", err)
	}
	// The page's title as its writer reads it (page_name_mentions.go).
	pageResponseAsRead(event.App, user.Id, &response.Page)
	return event.JSON(http.StatusOK, response)
}

func pageRecordResponse(record *core.Record) pageResponse {
	return pageResponse{
		ID:                     record.Id,
		WorkspaceID:            record.GetString("workspace"),
		TeamspaceID:            record.GetString("teamspace_id"),
		Title:                  record.GetString("title"),
		Content:                pageContentAnswered(record.GetString("content"), true),
		Revision:               record.GetInt("revision"),
		Cursor:                 record.GetInt("cursor"),
		ParentID:               record.GetString("parent_id"),
		Position:               record.GetFloat("position"),
		IsLocked:               record.GetBool("is_locked"),
		LockedBy:               strings.TrimSpace(record.GetString("locked_by")),
		InTrash:                record.GetBool("in_trash"),
		TrashedAt:              pageTrashTimestamp(record),
		ArchivedAt:             pageArchiveTimestamp(record),
		ArchivedBy:             strings.TrimSpace(record.GetString("archived_by")),
		Icon:                   record.GetString("icon"),
		IconType:               record.GetString("icon_type"),
		Cover:                  record.GetString("cover"),
		CoverPosition:          record.GetInt("cover_position"),
		Font:                   record.GetString("font"),
		SmallText:              record.GetBool("small_text"),
		FullWidth:              record.GetBool("full_width"),
		BacklinksDisplay:       record.GetString("backlinks_display"),
		PageCommentsDisplay:    record.GetString("page_comments_display"),
		TableOfContentsDisplay: pageTableOfContentsDisplay(record), InlineCommentsDisplay: pageInlineCommentsDisplay(record),
		Kind: pageRecordKind(record),
		// Who made it and edited it last, and when, as the app's start reads
		// them (2026-11-11: a new workspace's first page, answered here, had
		// no maker in its menu's activity until the page list was read again).
		CreatedBy:    record.GetString("created_by"),
		LastEditedBy: record.GetString("last_edited_by"),
		CreatedAt:    record.GetString("created"),
		UpdatedAt:    record.GetString("updated"),
		IsWiki:       record.GetBool("is_wiki"),
		WikiRootID: func() string {
			if record.GetBool("is_wiki") {
				return record.Id
			}
			return ""
		}(),
		VerifiedAt:            record.GetString("verified_at"),
		VerifiedBy:            record.GetString("verified_by"),
		VerificationExpiresAt: record.GetString("verification_expires_at"),
		WikiRevision:          record.GetInt("wiki_revision"),
		// A database's page, read as a page, says so: it opens as its row's
		// page, not as a page of the page list (2026-11-14: one another tab
		// moved into a database stayed drawn as a page; a wiki's page is a
		// page, wiki_read.go).
		DatabaseRow: isDatabaseRowPageRecord(record),
	}
}

func authenticatedUser(event *core.RequestEvent) (*core.Record, bool) {
	if event.Auth == nil || event.Auth.Collection().Name != "users" {
		return nil, false
	}
	return event.Auth, true
}
