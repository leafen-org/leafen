package app

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type storedGraphReadItem struct {
	Kind             string `db:"kind"`
	SortKey          string `db:"sort_key"`
	Payload          string `db:"payload"`
	SnapshotRevision int    `db:"snapshot_revision"`
}

type storedGraphRowValue struct {
	RowID      string `db:"row_id"`
	PropertyID string `db:"property_id"`
	Type       string `db:"type"`
	Value      string `db:"value"`
	Spans      string `db:"spans"`
}

type graphEntityReference struct {
	ID           string `db:"id"`
	Owner        string `db:"owner"`
	PageID       string `db:"page_id"`
	ParentID     string `db:"parent_id"`
	DataSourceID string `db:"data_source_id"`
	ContainerID  string `db:"container_id"`
	Type         string `db:"type"`
	Config       string `db:"config"`
}

type graphProjection struct {
	blocks     map[string]graphEntityReference
	sources    map[string]graphEntityReference
	views      map[string]graphEntityReference
	properties map[string]graphEntityReference
	rows       map[string]graphEntityReference
	// containers holds the content of database blocks named by view operations.
	containers map[string]databaseContainerBlockContent
	// returningDatabases names the database blocks a change writes back as
	// their page took them away, unable to show them (database_unavailable_blocks.go).
	returningDatabases map[string]struct{}
}

func (p *pocketBaseYgoPersistence) createContentGraphMutation(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}

	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	var input graphMutationInput
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeGraphInvalid,
			refusalMessage("Check the content change details.", bodyRefusalReason("content change", err)))
	}
	input.MutationID = strings.TrimSpace(input.MutationID)
	if pageID == "" || input.MutationID == "" || len(input.MutationID) > maxGraphIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeGraphInvalid, refusalMessage("Check the content change details.",
			fmt.Sprintf("mutationId is a new id of yours, 1–%d bytes, so the same change sent again isn't made twice", maxGraphIdentifierLength)))
	}
	// Several changes one after another, each by its own ID (content_graph_in_turn.go).
	changes, reason := graphMutationsInTurn(input)
	inTurn := len(input.InTurn) > 0
	if reason != "" {
		return apiError(event, http.StatusBadRequest, errorCodeGraphInvalid, refusalMessage("Check the content change details.", reason))
	}
	// Each operation holds its kind's one payload, all of them asked before any is taken (content_graph_in_turn.go).
	if err := graphChangesShapeRefusal(changes, inTurn); err != nil {
		return writeGraphChangeError(event, err, "mutation", errorCodeGraphInvalid, "Check the content change details.")
	}
	var answered graphMutationReceipt
	taken := false
	turns := input.InTurn
	for turn, input := range changes {
		// A row's values among them are taken as their own route takes them (content_graph_row_values_turn.go).
		if inTurn && turns[turn].RowValues != nil {
			receipt, refused, answer := p.takeRowValuesTurn(event, user.Id, pageID, turns[turn], turn)
			if refused {
				return answer
			}
			taken, answered = taken || !receipt.Duplicate, receipt
			continue
		}
		// So is what only a route of its own takes: rows to the trash or back, a row's icon, a task's status (content_graph_route_turn.go).
		if inTurn && len(turns[turn].ByRoute) > 0 {
			receipt, refused, answer := takeRouteTurn(event, turns[turn], turn)
			if refused {
				return answer
			}
			taken, answered = taken || !receipt.Duplicate, receipt
			continue
		}
		// A change of several refused says which (inTurn[n]).
		placed := func(err error) error { return graphRefusalInTurn(err, inTurn, turn) }
		// The templates the rows it writes start from or were chosen for, filled once it is taken (content_graph_row_templates.go).
		templateFills, templateRows, err := takeRowTemplateFills(&input)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		// The text the editor wrote with the change, and before it, goes with it (content_graph_mutation_words.go).
		words, typing, err := takeGraphMutationText(&input)
		if err == nil {
			err = refuseAppWords(event.Request.Context(), words, typing)
		}
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		lifted, err := liftGraphBlockStoredText(&input)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		if err := refuseMisformedGraphBlocks(input.Operations); err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		// A row's icon, cover and style change on its page, not with its row
		// (content_graph_row_presentation.go); a button's Slack steps post, and a key's email steps send, where this server can.
		if err := refuseGraphChangeBeforeSaving(event.Request, p.app, pageID, input, event.Get(userKeyAuthorityKey) != nil); err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		if err := validateContentGraphCompoundInput(&input); err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphInvalid, "Check the content change details.")
		}
		sent := graphSentBlocks(input.Operations)
		// What the writer's reading left out is put back (content_graph_writer_mentions.go), an app's names as made.
		if err := restoreGraphWriteAsStored(p.app, user.Id, &input); err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		if err := appGraphWriteInMadeNames(p.app, event.Get(userKeyAuthorityKey), &input); err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		keptCopies, err := p.letDeletedSyncedOriginalsGo(event.Request.Context(), user.Id, pageID, input.Operations)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		// The rows this change makes are followed by their maker (an
		// integration's or an import's aren't: they don't come this way).
		fresh, err := newRowIDs(p.app, input.Operations)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		// What the editor reads once for a block and keeps on it is no one's
		// edit (content_graph_block_fills.go).
		fills, err := graphChangeOnlyFillsBlocks(p.app, pageID, input, words, typing, lifted)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		receipt, err := p.applyContentGraphMutationContext(
			event.Request.Context(), user.Id, pageID, input,
			// A block added after the page's last goes in without its siblings'
			// places read and written again, as an import's does
			// (content_graph_append_projection.go; 2026-10-21: a long page's
			// every block read all its siblings while it held the one write
			// connection).
			// A column's options are checked against the ones it holds; an agent's key leaves none out that pages hold (database_option_removal.go).
			contentGraphMutationHooks{EnforcePageLock: true, PersonChange: !fills, BesideHeldDatabase: true, LiftedTexts: lifted, SentBlocks: sent, SearchFromNamedBlocks: true,
				StructuralAppend: true, Words: words, Typing: typing, TellRoom: true, CheckOperations: databaseOptionChangesChecked(event.Get(userKeyAuthorityKey) != nil),
				KeepsEditTime: fills, LeafenOwn: fills, SuppressNotifications: fills, SuppressAutomationEvents: fills, HidesPropertiesMadeOutsideViews: true},
		)
		if err != nil {
			return writeGraphChangeError(event, placed(err), "mutation", errorCodeGraphMutationFailed, "Couldn't save the content.")
		}
		if !receipt.Duplicate {
			if err := followNewRowsComments(p.app, user.Id, fresh); err != nil {
				logAPIDiagnostic(event, http.StatusOK, errorCodeGraphMutationFailed, newDiagnosticReference(), "content_graph.mutation",
					"follow-new-rows", errorCodeGraphMutationFailed, err, diagnosticSourcePosition(0))
			}
			p.fillRowsFromTemplates(event, user.Id, input.MutationID, templateFills, templateRows)
		}
		// The copies of a deleted original left on pages the person can't
		// change, which the editor tells them of.
		receipt.KeptSyncedCopies = keptCopies
		// The page's title and the text the change wrote, as its writer reads them (page_name_mentions.go).
		if receipt.Page != nil {
			receipt.Page.Title = rowTitleAsRead(p.app, user.Id, pageID, receipt.Page.Title)
		}
		receipt.TextUpdate = changeTextAsRead(p.app, user.Id, pageID, receipt.TextUpdate)
		taken = taken || !receipt.Duplicate
		answered = receipt
	}
	status := http.StatusOK
	if taken {
		status = http.StatusCreated
	}
	return event.JSON(status, answered)
}

func readContentGraph(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("id"))
	refused := func(problem string) error {
		return apiError(event, http.StatusBadRequest, errorCodeGraphCursorInvalid, refusalMessage("Check the content query.", problem))
	}
	// A window holds maxGraphReadItems unless the reader asks for up to maxGraphReadWindowItems: a whole read
	// takes fewer windows, each a round trip and the page's access read again (2026-12-05: a table of 50,000
	// rows opened after its 500 windows, 80-90 s on a NAS-class server).
	limit := maxGraphReadItems
	if raw := strings.TrimSpace(event.Request.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > maxGraphReadWindowItems {
			return refused(queryCountProblem("limit", maxGraphReadWindowItems, raw))
		}
		limit = parsed
	}
	cursor, err := decodeGraphCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return refused(queryCursorProblem)
	}
	// rows=none reads the page without its databases' rows.
	withRows := true
	rows := event.Request.URL.Query().Get("rows")
	switch rows {
	case "":
	case "none":
		withRows = false
	default:
		return refused(queryChoiceProblem("rows", "none", rows))
	}
	// text=blocks gives the page's text blocks their words from its
	// collaborative document, as a public page's read does
	// (public_content_ygo_projection.go): a preview that draws the page
	// without opening it, the layout builder's "콘텐츠", shows its words.
	withText := false
	text := event.Request.URL.Query().Get("text")
	switch text {
	case "":
	case "blocks":
		withText = true
	default:
		return refused(queryChoiceProblem("text", "blocks", text))
	}
	// since=N reads only the rows the page's changes after position N
	// changed, when they say which, or else its first window, as without it.
	since := -1
	if raw := strings.TrimSpace(event.Request.URL.Query().Get("since")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			return refused(fmt.Sprintf("since is the position of one of the page's changes, 0 or more, not %.80q", raw))
		}
		if cursor != "" || !withRows {
			return refused("since goes without cursor and rows")
		}
		since = parsed
	}
	// blocks=page with since says the reader takes the page's blocks among
	// what its changes changed (changedBlocks), blocks=changed those the
	// changes named alone where they named them (changedBlocksOnly, the
	// others gone in goneBlocks); a reader that doesn't say so reads the page
	// whole after a change of its blocks.
	blocksTaken := graphBlocksNotTaken
	blocks := event.Request.URL.Query().Get("blocks")
	switch blocks {
	case "":
	case "page", "changed":
		if since < 0 {
			return refused("blocks goes with since, the position the page's blocks are read from")
		}
		blocksTaken = map[string]graphBlocksTaken{"page": graphBlocksTakenWhole, "changed": graphBlocksTakenChanged}[blocks]
	default:
		return refused(queryChoiceProblem("blocks", "page, changed", blocks))
	}
	// external=<page>.<position>,… reads only the rows the changes of other
	// pages the page shows rows of changed (content_graph_external_changed_rows.go).
	external, ok := parseGraphExternalSince(event.Request.URL.Query().Get("external"))
	if !ok {
		return refused(fmt.Sprintf("external lists other pages, each once and at most %d, with the position of its changes: "+
			"<page ID>.<position>, with a comma between", maxGraphExternalPages))
	}
	if external != nil && (cursor != "" || !withRows || since >= 0) {
		return refused("external goes without cursor, rows and since")
	}
	// words=page gives a page's first window its words at the same moment
	// (content_graph_words.go).
	withWords := false
	asked := event.Request.URL.Query().Get("words")
	switch asked {
	case "":
	case "page":
		if cursor != "" || since >= 0 || external != nil {
			return refused("words goes with a page's first window: without cursor, since and external")
		}
		withWords = true
	default:
		return refused(queryChoiceProblem("words", "page", asked))
	}
	// under=moving opens the page as it stands while its blocks are moved or
	// copied, to view, for who shows them on their way (block_move_reading.go).
	under := event.Request.URL.Query().Get("under")
	if under != "" && under != "moving" {
		return refused(queryChoiceProblem("under", "moving", under))
	}

	var response graphReadResponse
	words := ""
	workspaceID := ""
	// The page itself is read when its words come with its first window.
	var opened *contentRead
	var wordsMoment pageWordsMoment
	// One moment of the page, read beside the writes (read_snapshot.go).
	read := func(txApp core.App) error {
		if under == "moving" {
			readUnderBlockMove(txApp)
		}
		// Someone the page is closed to reads the databases of it shared with them alone (database_share_access.go).
		authorization, only, err := authorizeGraphReader(txApp, user.Id, pageID)
		if isGuestMFARequired(err) {
			return &graphRequestError{
				status: http.StatusForbidden, code: errorCodeGuestMFARequired,
				message: "This organization asks its guests to turn on 2-step verification.",
			}
		}
		if isPermissionDenied(err) {
			if busy := pageBusyForMember(txApp, user.Id, pageID); busy != "" {
				return pageBusyError(busy)
			}
			return graphNotFoundError()
		}
		if err != nil {
			return err
		}
		// Taken as the snapshot has begun: its first reads were the page's access.
		if withWords && len(only) == 0 {
			if words, wordsMoment, err = pageWordsAsRead(txApp, user.Id, pageID); err != nil {
				return err
			}
		}
		workspaceID = authorization.Workspace.WorkspaceID
		if len(only) == 0 && (withWords || withText && cursor == "") {
			opened = pageOpenedRead(authorization.Page)
		}
		linkedScope, err := authorizeLinkedDatabaseReadScope(
			txApp, user.Id, authorization, pageID,
		)
		if linkedScope.only = only; err != nil {
			return err
		}
		// An inline database alone in the trash, opened alone, read beside the page (content_graph_trashed_database.go).
		if trashedID := strings.TrimSpace(event.Request.URL.Query().Get("trashedDatabase")); trashedID != "" && since < 0 {
			if linkedScope.trashed, err = loadGraphTrashedDatabase(txApp, authorization.Workspace.OwnerID, pageID, trashedID); err != nil {
				return err
			}
			if err = linkedScope.readTrashedLinks(txApp, user.Id, authorization, pageID); err != nil {
				return err
			}
		}
		changed := false
		if since >= 0 {
			response, changed, err = loadContentGraphChangedPartsTaking(
				txApp, authorization.Workspace.OwnerID, pageID, linkedScope, since, blocksTaken,
			)
			if err != nil {
				return err
			}
		} else if external != nil {
			if response, changed, err = loadContentGraphExternalChangedRows(
				txApp, authorization.Workspace.OwnerID, pageID, linkedScope, external,
			); err != nil {
				return err
			}
		}
		if !changed {
			response, err = loadContentGraphWindowParts(
				txApp, authorization.Workspace.OwnerID, pageID, linkedScope, cursor, limit, withRows,
			)
		}
		if err != nil {
			return err
		}
		if withText {
			if response.Items, err = projectPublicBlockText(txApp, pageID, response.Items); err != nil {
				return err
			}
		}
		if err := markRowLocksUnlockedFor(txApp, user.Id, &response); err != nil {
			return err
		}
		// What the databases' property access rules keep from this reader,
		// and the changed rows gone for them (content_graph_changed_rows.go).
		if err := redactGraphReadForReader(txApp, user.Id, &response); err != nil {
			return err
		}
		// What names a page closed to this reader (content_graph_reader_mentions.go).
		response.Items = graphPageAsRead(txApp, user.Id, pageID, response.Items)
		// What of it came in shut (held_things_as_read.go).
		if err := heldItemsAsRead(txApp, user.Id, workspaceID, pageID, response.Items); err != nil {
			return err
		}
		if err := linkedScope.markRowsAlone(txApp, user.Id, workspaceID, response.Items); err != nil {
			return err
		}
		if err := markPropertyAccessManagers(txApp, user.Id, response.Items); err != nil {
			return err
		}
		if err := markSprintDatabases(txApp, response.Items); err != nil {
			return err
		}
		if err := markVerificationPairs(txApp, response.Items); err != nil {
			return err
		}
		if err := markPropertiesGivingAccess(txApp, response.Items); err != nil {
			return err
		}
		if err := markNotionPropertyOrder(txApp, response.Items); err != nil {
			return err
		}
		if err := markProjectDatabases(txApp, response.Items); err != nil {
			return err
		}
		if err := markPeopleDatabases(txApp, authorization.Workspace, response.Items); err != nil {
			return err
		}
		if err := markUntitledRowNames(txApp, response.Items); err != nil {
			return err
		}
		if err := markPagesToCome(txApp, pageID, response.Items); err != nil {
			return err
		}
		if err := markAutomatedDatabases(txApp, authorization.Workspace.OwnerID, response.Items); err != nil {
			return err
		}
		response.CanEdit, err = graphReaderEdits(txApp, user.Id, pageID, only, response.Items)
		if err == nil && response.CanEdit {
			response.CanEdit, err = madeLoginWrites(txApp, authorization.Workspace.WorkspaceID, pageID)
		}
		if err != nil {
			return err
		}
		response.CanSuggest, err = pageAcceptsSuggestions(txApp, user.Id, pageID)
		if err == nil {
			// Held by an operation under way: it takes edits again after.
			response.Busy = pageHoldForMember(txApp, user.Id, pageID, response.CanEdit)
			response.HeldDatabases, err = heldDatabasesShownOn(txApp, pageID, response.Busy, linkedScope)
		}
		// What a move that couldn't all be taken back left of it elsewhere, said on the page.
		if err == nil && cursor == "" && len(only) == 0 {
			response.Splits, err = pageSplitsForReader(txApp, user.Id, pageID, workspaceID)
		}
		return err
	}
	// Words of another moment than the blocks read are read again with them.
	for attempt := 1; ; attempt++ {
		err = runReadSnapshot(event.Request.Context(), event.App, read)
		if err != nil || !withWords || wordsMoment.agrees(response.SnapshotRevision) || attempt == pageWordsReads {
			break
		}
	}
	if err != nil {
		return writeGraphError(event, err, "read", errorCodeGraphReadFailed, "Couldn't load the content.")
	}
	// What it gave, for the read log (read_log_requests.go).
	recordGraphReads(event, workspaceID, user.Id, response.Items, opened)
	noteRequestGiven(event, user.Id, "page", pageID)
	// A draft's body read on another sign-in than its maker's keeps it when
	// left (page_drafts.go), as its room's opening there does.
	if opened != nil {
		if err := notePageDraftOpened(event.App, pageID, currentBrowserSessionID(event)); err != nil {
			event.App.Logger().Warn("page drafts: a draft's opening not noted", "error", err)
		}
	}
	response.Words = words
	return event.JSON(http.StatusOK, response)
}

// pageAcceptsContentEdits tells a reader whether the page's content would
// take their edits now: write access to a page outside the trash. Its lock,
// which they may lift, shows with the page: the app's writes and its room
// then refuse their changes (web lib/refusedTextLetGo.ts). A reader showing
// this page inside another one, such as a synced block copy, edits it only then.
func pageAcceptsContentEdits(app core.App, principalID string, pageID string) (bool, error) {
	if _, err := decidedBesideHeldDatabase(app, pageID, func(app core.App) (pageAuthorization, error) {
		return authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite)
	}); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	trashed, err := pageInTrashPath(app, pageID)
	if err != nil || trashed {
		return false, err
	}
	// While its content is being replaced, or its workspace leaves, it takes none (workspace_move_gather.go).
	stopped, err := pageStopsTakingEdits(app, pageID)
	return err == nil && !stopped, err
}

// pageAcceptsSuggestions tells a reader whether they may suggest edits to
// the page's text, by the rule the suggestion routes apply: comment access
// to a page, or a database page, outside the trash, whose content isn't being
// replaced. The page's lock is shown with the page.
func pageAcceptsSuggestions(app core.App, principalID string, pageID string) (bool, error) {
	if stopped, err := pageStopsTakingEdits(app, pageID); err != nil || stopped {
		return false, err
	}
	return pageAcceptsSuggestionsApart(app, principalID, pageID)
}

// pageAcceptsSuggestionsApart is pageAcceptsSuggestions apart from a
// replacement of the page's content.
func pageAcceptsSuggestionsApart(app core.App, principalID string, pageID string) (bool, error) {
	rowPage, err := isDatabaseRowPageRoom(app, pageID)
	if err != nil {
		return false, err
	}
	authorization, err := authorizeSuggestionBody(app, principalID, suggestionSurface{Room: pageID, Row: rowPage})
	if isPermissionDenied(err) || errors.Is(err, errDatabaseRowPageNotFound) || errors.Is(err, errCommentDeleteBusy) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	trashed, err := suggestionBodyInTrash(app, authorization)
	return err == nil && !trashed, err
}
