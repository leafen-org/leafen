package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/keptroom"
)

func updatePageMetadata(event *core.RequestEvent) error {
	return updatePageMetadataWithRooms(event, nil, nil)
}

// updatePageMetadataWithRooms applies a page metadata change from the app.
// What it leaves to do once kept — open editors reconnected under a new
// lock, a page moved or restored into a wiki made the wiki's — the change
// does itself, whichever way it came, through the server's own rooms and
// documents (page_metadata_settle.go); those given here go unread.
func updatePageMetadataWithRooms(
	event *core.RequestEvent, _ workspaceRoomInvalidator, _ *pocketBaseYgoPersistence,
) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	var input pageMetadataInput
	// What the request leaves out stays as the page has it
	// (page_metadata_sent_fields.go).
	var sent pageMetadataSentFields
	if err := rereadableRequestBody(event); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page details.", bodyRefusalReason("page change", err)))
	}
	bindErr := event.BindBody(&input)
	if bindErr == nil {
		bindErr = event.BindBody(&sent)
	}
	if bindErr != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page details.", bodyRefusalReason("page change", bindErr)))
	}
	input = normalizePageMetadataInput(input)
	input, sent = pageMetadataInputSpellingTitle(input, sent)
	// A title as its writer read it is the title stored, its spans too (page_name_mentions.go, page_title_spans.go).
	input, titleErr := pageTitleInputAsStored(event.App, user.Id, pageID, input, sent.Title != nil)
	if titleErr != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", titleErr)
	}
	if !validPageMetadataMutationInput(pageID, input) {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the page details.", pageMetadataInputProblem(pageID, input)))
	}
	// An agent's move that opens the page to more people asks its person (agent_page_opening_ask.go).
	if asked, err := askBeforeOpening(event, func() (pageOpening, error) { return pageMetadataMoveOpening(event.App, pageID, input, sent) }); asked {
		return err
	}

	// The list the change was made on goes beside it (page_metadata_list_token.go).
	listToken := input.WorkspaceRefreshToken
	input.WorkspaceRefreshToken = ""
	requestHash := pageMetadataSentRequestHash(pageID, input, sent)
	var (
		response  pageMetadataResponse
		status    pageMetadataMutationStatus
		refreshed string
	)
	// Its version comes after what was typed in the page before it (page_history_room_typing.go).
	storeRoomTypingBeforeWrite(event.Request.Context(), event.App, pageID)
	err := event.App.RunInTransaction(func(txApp core.App) error {
		// What it leaves to do is done for this request (page_metadata_settle.go).
		defer holdTransactionCall(txApp, event.Request.Context())()
		var err error
		if input, err = pageMetadataInputKeepingUnsent(txApp, pageID, input, sent); err != nil {
			return err
		}
		response, status, refreshed, err = applyPageMetadataKeepingList(txApp, user, pageID, input, requestHash, listToken)
		return err
	})
	response.WorkspaceRefreshToken = refreshed
	if status == pageMetadataParentConflict {
		return answerPageParentRefused(event, user.Id, pageID, input)
	}
	if status != pageMetadataApplied {
		return answerPageMetadataRefused(event, user.Id, pageID, status)
	}
	// Kept, it failed to settle: the same change sent again settles it.
	if failure := (*pageMetadataSettleFailure)(nil); errors.As(err, &failure) {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed,
			"Couldn't save the page details.", "page_metadata", failure.step, errorCodePageMetadataUpdateFailed, failure.err)
	}
	if isDLPPolicyDecisionError(err) {
		return writeDLPPolicyError(event, err, "page-metadata")
	}
	if err != nil {
		var requestError *graphRequestError
		if errors.As(err, &requestError) {
			return apiError(event, requestError.status, requestError.code, requestError.message)
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
	}
	// A wiki that took it in answers it as the wiki's page.
	if response.Page, err = pageAnsweredAfterSettling(event.App, response.Page); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
	}
	// The page's title as its writer reads it (page_name_mentions.go).
	pageResponseAsRead(event.App, user.Id, &response.Page)
	// In the trash now, it says what it refuses them there, as their list of pages does (page_trash_restore_access.go).
	if response.Page.InTrash {
		if err := markTrashedPageClosed(withAccessMemo(event.App), user.Id, &response.Page); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodePageMetadataUpdateFailed, "Couldn't save the page details.", err)
		}
	}
	return event.JSON(http.StatusOK, response)
}

type pageMetadataMutationStatus uint8

const (
	pageMetadataApplied pageMetadataMutationStatus = iota
	pageMetadataPageMissing
	pageMetadataParentConflict
	pageMetadataCursorConflict
	pageMetadataIdentityReused
	pageMetadataReplacementLocked
	pageMetadataPageLocked
)

func applyPageMetadata(
	app core.App,
	actorID string,
	pageID string,
	input pageMetadataInput,
	requestHash string,
) (pageMetadataResponse, pageMetadataMutationStatus, error) {
	return applyPageMetadataWithLock(app, actorID, pageID, input, requestHash, pageLockIgnored)
}

func applyPageMetadataWithLock(
	app core.App,
	actorID string,
	pageID string,
	input pageMetadataInput,
	requestHash string,
	lock pageLockMode,
) (pageMetadataResponse, pageMetadataMutationStatus, error) {
	response := pageMetadataResponse{}
	status := pageMetadataApplied
	err := app.RunInTransaction(func(txApp core.App) error {
		var err error
		response, status, err = applyPageMetadataTransactionWithLock(
			txApp, personAccessSubject(actorID), pageID, input, requestHash, lock,
		)
		return err
	})
	return response, status, err
}

// applyPageMetadataTransaction changes page metadata for the public API, MCP
// and the server's own work, which the page lock does not stop.
func applyPageMetadataTransaction(
	app core.App,
	actorID, pageID string,
	input pageMetadataInput,
	requestHash string,
) (pageMetadataResponse, pageMetadataMutationStatus, error) {
	return applyPageMetadataTransactionWithLock(app, personAccessSubject(actorID), pageID, input, requestHash, pageLockIgnored)
}

func applyPageMetadataTransactionWithLock(
	app core.App,
	subject pageAccessSubject,
	pageID string,
	input pageMetadataInput,
	requestHash string,
	lock pageLockMode,
) (pageMetadataResponse, pageMetadataMutationStatus, error) {
	actorID := subject.actorID()
	// The trash is the way to delete it, on a full disk as well.
	if input.InTrash {
		defer keptroom.MakingRoom()()
	}
	beginPageMetadataUpkeep(app, subject)
	// Whether the page may go there asks who may do what with it, its parents
	// and its workspace several times over: each answer is kept until the
	// page is written, and no longer (access_memo.go).
	checks, together := withAccessMemo(app), childPagesMovedTogether(app)
	if together != nil {
		var err error
		if checks, err = together.checksOf(app, actorID, pageID, input.ParentID); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	authorization, err := subject.authorizePage(checks, pageID, permissionWorkspaceWrite)
	if err != nil && pageMetadataBesideHeldDatabase(app, err, pageID, input) {
		checks = withAccessMemo(app)
		authorization, err = subject.authorizePage(checks, pageID, permissionWorkspaceWrite)
	}
	if isPermissionDenied(err) {
		return pageMetadataResponse{}, pageMetadataPageMissing, nil
	}
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	receipts, err := app.FindRecordsByFilter(
		receiptsCollection,
		"owner = {:owner} && mutation_id = {:mutationId}",
		"",
		1,
		0,
		dbx.Params{"owner": actorID, "mutationId": input.MutationID},
	)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if len(receipts) == 1 {
		receipt := receipts[0]
		if receipt.GetString("page") != pageID || receipt.GetString("request_hash") != requestHash && !pageMetadataTakenAlong(receipt) {
			return pageMetadataResponse{}, pageMetadataIdentityReused, nil
		}
		pageResponse, err := pageRecordResponseWithWiki(app, authorization.Page)
		if err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
		// Made again, it settles what its first making may have left undone (page_metadata_settle.go).
		if err := settlePageMetadataChange(app, pageChangeSettlementAgain(actorID, authorization.Page, input)); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
		return pageMetadataResponse{
			Page: pageResponse,
			Receipt: pageMetadataReceipt{
				MutationID: input.MutationID, Cursor: pageMetadataReceiptCursor(receipt, authorization.Page), Duplicate: true,
			},
		}, pageMetadataApplied, nil
	}
	leased, err := workspaceMarkdownReplacePageLeased(app, pageID, "")
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if leased {
		return pageMetadataResponse{}, pageMetadataReplacementLocked, nil
	}

	page := authorization.Page
	oldParentID, stateBefore := page.GetString("parent_id"), pageMetadataStateOf(page)
	wasLocked, wasTrashed, titleBefore := stateBefore.locked, stateBefore.trashed, page.GetString("title")
	// Parts of its state a device kept go unless changed since (page_metadata_state.go).
	holds, err := pageMetadataBaseHolds(app, actorID, page, input)
	if err != nil || !holds && !pageMetadataStateAlone(page, input) {
		return pageMetadataResponse{}, pageMetadataCursorConflict, err
	}
	if input, err = keptPageMetadataState(app, actorID, page, input, holds); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if pageMetadataAsksNothing(page, actorID, input) {
		return pageMetadataLeftAsIs(app, page, input)
	}
	// Its content's rules: DLP, and pictures for its look (page_metadata_content_checks.go).
	if err := checkPageMetadataContent(app, authorization, page, input); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if lock == pageLockEnforced && pageMetadataChangesLockedContent(page, input) {
		locked, err := pageLockedFor(app, page, actorID)
		if err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
		if locked {
			return pageMetadataResponse{}, pageMetadataPageLocked, nil
		}
	}
	// The parent the request asks for; a restore that finds its parent gone
	// puts the page at the top, a place its trash chose, not a move.
	parentRequested, moveAsked := input.ParentID != page.GetString("parent_id"), pageMetadataMoves(page, actorID, input)
	input, err = placePageMetadataInputAgainstTrash(checks, actorID, page, input)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	// Where the page goes, unless the place refuses it
	// (page_metadata_place.go says why).
	destination, refusal, err := pageMetadataPlaceRefusal(checks, subject, authorization, input, parentRequested, lock)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if refusal != nil {
		return pageMetadataResponse{}, pageMetadataParentConflict, nil
	}
	previousPlace := pagePlaceOf(page)
	placeChanges := destination != previousPlace
	movementRequested := input.Position != nil || input.ParentID != oldParentID || placeChanges
	// Moved, it keeps its mover's full access where it goes (page_mover_full_access.go).
	moverHeld, err := moverHoldsFullAccess(checks, actorID, pageID, placeChanges || parentRequested && input.ParentID != oldParentID)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	committed, err := commitPageMetadataRecordKept(
		app, authorization, actorID, pageMetadataKeepFor(subject, page, input),
		func(page *core.Record, editedAt int64) {
			setPageTitle(page, input.Title, input.TitleSpans)
			page.Set("parent_id", input.ParentID)
			if input.Position != nil {
				page.Set("position", *input.Position)
			}
			if input.IsLocked != nil {
				page.Set("is_locked", *input.IsLocked)
				page.Set("locked_by", pageLockedBy(wasLocked, *input.IsLocked, page.GetString("locked_by"), actorID))
			}
			applyPageTrashState(page, input.InTrash, time.UnixMilli(editedAt).UTC().Format(time.RFC3339Nano))
			if input.IsArchived != nil {
				applyPageArchiveState(
					page, *input.IsArchived, actorID, time.UnixMilli(editedAt).UTC().Format(time.RFC3339Nano),
				)
			}
			if input.Icon != nil {
				page.Set("icon", *input.Icon)
				page.Set("icon_type", *input.IconType)
			}
			applyPageCover(page, input.Cover, input.CoverPosition)
			applyPageStyleMetadata(page, input)
			applyPageCustomizationMetadata(page, input)
		},
	)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	page = committed.Page
	if placeChanges || moverHeld {
		if page, err = settleMovedPage(app, authorization, actorID, previousPlace, input.ParentID, destination, moverHeld, committed.EditedAt); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	if together != nil {
		if err := together.written(app, pageID); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	// Subscriptions learn of a page sent to the trash, back from it, or
	// moved; of a full-page database as a database.
	switch {
	case page.GetBool("in_trash") != wasTrashed:
		kind, database := eventWebhookPageDeleted, eventWebhookDatabaseDeleted
		if wasTrashed {
			kind, database = eventWebhookPageUndeleted, eventWebhookDatabaseUndeleted
		}
		if isFullPageDatabase(page) {
			recordFullPageDatabaseWebhookEvent(app, database, page, actorID)
		} else {
			recordPageWebhookEvent(app, kind, page, actorID)
		}
	case page.GetString("parent_id") != oldParentID || placeChanges:
		if isFullPageDatabase(page) {
			recordFullPageDatabaseWebhookEvent(app, eventWebhookDatabaseMoved, page, actorID)
		} else {
			recordPageWebhookEvent(app, eventWebhookPageMoved, page, actorID)
		}
	}
	// Sockets open on the page, or under it, turn read-only or editable.
	if page.GetBool("in_trash") != wasTrashed || movementRequested {
		recheckCollaborationAccessAfterCommit(app)
	}
	// Pages showing its databases learn it went to the trash or came back.
	if page.GetBool("in_trash") != wasTrashed {
		if err := announcePageTreeGraphReadersAfterCommit(app, pageID); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	// Its personal unlocks stay through a change of the lock for everyone (page_lock_policy.go).
	if page.GetBool("is_locked") != wasLocked {
		if err := recordPageLockChange(app, pageID, "", actorID, !wasLocked); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
		kind := eventWebhookPageLocked
		if wasLocked {
			kind = eventWebhookPageUnlocked
		}
		recordPageWebhookEvent(app, kind, page, actorID)
	}
	if movementRequested && input.Position == nil && input.ParentID != oldParentID {
		if err := placePageLastAmongSiblings(
			app, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID, pageID, input.ParentID,
		); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
		if refreshed, err := app.FindRecordById(pagesCollection, pageID); err == nil {
			page = refreshed
		} else {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	childActor, childActivity := pageMetadataChildBlockAuthor(subject)
	if err := keepChildPageBlockWithPage(
		app, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID, childActor,
		page, oldParentID, wasTrashed, input.Position, childActivity...,
	); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if err := keepLineCommentsWithPage(app, page, oldParentID, wasTrashed); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	// One back from the trash answers with the sidebar place its block
	// gave it (restoreChildPageBlock).
	if wasTrashed && !page.GetBool("in_trash") {
		if page, err = app.FindRecordById(pagesCollection, pageID); err != nil {
			return pageMetadataResponse{}, pageMetadataApplied, err
		}
	}
	if err := recordPageMetadataInteraction(app, subject, authorization, pageID, input.MutationID, committed.EditedAt); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	if err := replaceProductFilePageReferences(
		app, authorization.Workspace.WorkspaceID, page.Id,
		page.GetString("icon"), page.GetString("icon_type"), page.GetString("cover"),
	); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	receiptCollection, err := app.FindCollectionByNameOrId(receiptsCollection)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	receipt := core.NewRecord(receiptCollection)
	receipt.Set("owner", actorID)
	receipt.Set("page", page.Id)
	receipt.Set("mutation_id", input.MutationID)
	receipt.Set("request_hash", requestHash)
	receipt.Set("cursor", committed.Cursor)
	if !holds {
		receipt.Set("cursor", pageMetadataReceiptPastBase)
	}
	if err := savePageMetadataReceipts(app, receipt, input); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	moved := page.GetString("parent_id") != oldParentID || placeChanges
	if err := notePageMetadataState(app, page, stateBefore, moved && moveAsked, input); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	// What it leaves to do once kept, whichever way it came (page_metadata_settle.go).
	if err := settlePageMetadataChange(app, pageChangeSettlement(
		actorID, page, input, wasLocked, wasTrashed, moved, titleBefore,
	)); err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	pageResponse, err := pageRecordResponseWithWiki(app, page)
	if err != nil {
		return pageMetadataResponse{}, pageMetadataApplied, err
	}
	return pageMetadataResponse{
		Page: pageResponse,
		Receipt: pageMetadataReceipt{
			MutationID: input.MutationID, Cursor: committed.Cursor, Duplicate: false,
		},
	}, pageMetadataApplied, nil
}

// pageParentCreatesCycle reports whether putting a page under a parent puts
// it under itself, following the parent's ancestry through database pages to
// the pages above them.
func pageParentCreatesCycle(app core.App, pageID string, parentID string) (bool, error) {
	return pageAncestryIncludes(app, parentID, pageID)
}
