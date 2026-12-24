package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const workspaceSearchStripes = 64

var searchDrainStripes [workspaceSearchStripes]sync.Mutex

type workspaceSearchCursor struct {
	PrincipalID string `json:"principalId"`
	WorkspaceID string `json:"workspaceId"`
	QueryHash   string `json:"queryHash"`
	Revision    int    `json:"revision"`
	Score       int64  `json:"score"`
	PageID      string `json:"pageId"`
	Row         int64  `json:"row,omitempty"`
}

type workspaceSearchIndexCursor struct {
	PrincipalID string `json:"principalId"`
	WorkspaceID string `json:"workspaceId"`
	QueryHash   string `json:"queryHash"`
	Revision    int    `json:"revision"`
	// The last ranked match a call that goes on has checked.
	CheckedScore  int64  `json:"checkedScore"`
	CheckedPageID string `json:"checkedPageId"`
	CheckedRow    int64  `json:"checkedRow,omitzero"`
	// The matches found so far, in order.
	CandidatePageIDs []string `json:"candidatePageIds"`
	CandidateScores  []int64  `json:"candidateScores"`
	CandidateRows    []int64  `json:"candidateRows"`
	Limit            int      `json:"limit"`
	// The last result shown before, where this page of results starts.
	AfterScore  int64  `json:"afterScore"`
	AfterPageID string `json:"afterPageId"`
	AfterRow    int64  `json:"afterRow,omitzero"`
}

type workspaceSearchRebuildCursor struct {
	PrincipalID string `json:"principalId"`
	WorkspaceID string `json:"workspaceId"`
	PageID      string `json:"pageId"`
}

type workspaceSearchRebuildPage struct {
	PageID string `db:"page_id"`
}

type storedWorkspaceSearchResult struct {
	PageID                 string  `db:"page_id"`
	WorkspaceID            string  `db:"workspace_id"`
	TeamspaceID            string  `db:"teamspace_id"`
	Title                  string  `db:"title"`
	Content                string  `db:"content"`
	Revision               int     `db:"revision"`
	Cursor                 int     `db:"cursor"`
	ParentID               string  `db:"parent_id"`
	Position               float64 `db:"position"`
	IsLocked               bool    `db:"is_locked"`
	LockedBy               string  `db:"locked_by"`
	InTrash                bool    `db:"in_trash"`
	TrashedAt              string  `db:"trashed_at"`
	ArchivedAt             string  `db:"archived_at"`
	ArchivedBy             string  `db:"archived_by"`
	Icon                   string  `db:"icon"`
	IconType               string  `db:"icon_type"`
	Cover                  string  `db:"cover"`
	CoverPosition          int     `db:"cover_position"`
	Font                   string  `db:"font"`
	SmallText              bool    `db:"small_text"`
	FullWidth              bool    `db:"full_width"`
	BacklinksDisplay       string  `db:"backlinks_display"`
	PageCommentsDisplay    string  `db:"page_comments_display"`
	TableOfContentsDisplay string  `db:"table_of_contents_display"`
	InlineCommentsDisplay  string  `db:"inline_comments_display"`
	Kind                   string  `db:"kind"`
	UpdatedAt              string  `db:"updated"`
	CreatedAt              string  `db:"created"`
	CreatedBy              string  `db:"created_by"`
	LastEditedBy           string  `db:"last_edited_by"`
	// A page's verification is its own, in a wiki or not (bootstrap.go).
	VerifiedAt            string `db:"verified_at"`
	VerifiedBy            string `db:"verified_by"`
	VerificationExpiresAt string `db:"verification_expires_at"`
	Preview               string `db:"preview"`
	Score                 int64  `db:"score"`
	// Partial: some of the page's documents' words are not in its entry.
	Partial bool `db:"partial"`
	// PassageLater: a short page indexed in chunks, whose passage the results
	// pick together after (workspaceSearchChunkPassages).
	PassageLater bool `db:"passage_later"`
	// A database item names the page and database that hold it.
	RowContainerPageID string `db:"row_container_page_id"`
	RowDataSourceID    string `db:"row_data_source_id"`
	// TitleFolded is a database item's title as search finds it, without
	// its mentions' words, which its title shown holds (database_row_search.go).
	TitleFolded string `db:"title_folded"`
	// InlineDatabase: a database held in a page's body, named by its block's
	// ID, under the page holding it; Template: a database template, as an
	// item of its database (workspace_search_databases.go).
	InlineDatabase bool `db:"inline_database"`
	Template       bool `db:"template"`
	// readAs: its title and line are as its reader reads it, not as the
	// index keeps it (workspace_search_reader.go), its passage that reading's.
	readAs  bool
	passage workspaceSearchPassage
	// found is the tier it was found in (workspaceSearchCandidate.tier).
	found int64
}

func registerWorkspaceSearchRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/workspaces/{workspaceId}/search", searchWorkspace)
	event.Router.GET(apiRoot+"/workspaces/{workspaceId}/search/highlights", readWorkspaceSearchHighlights)
	event.Router.GET(apiRoot+"/pages/{pageId}/preview", readPagePreview)
	event.Router.GET(apiRoot+"/pages/{pageId}/search-block", readWorkspaceSearchBlock)
	event.Router.GET(apiRoot+"/database-containers/{containerId}/preview", readDatabaseMentionPreview)
	event.Router.GET(apiRoot+blockMentionPreviewPath, readBlockMentionPreview)
	event.Router.POST(apiRoot+"/workspaces/{workspaceId}/search/rebuild", rebuildWorkspaceSearchAsking)
}

func workspaceSearchInternalError(
	event *core.RequestEvent,
	cause error,
	operation persistentWriteStorageOperation,
	stage string,
	fallbackCode string,
	fallbackMessage string,
) error {
	if storageError, ok := persistentWriteStorageAPIError(
		event, cause, operation, stage,
	); ok {
		return storageError
	}
	return apiErrorWithCause(
		event, http.StatusInternalServerError, fallbackCode, fallbackMessage,
		string(operation), stage, fallbackCode, cause,
	)
}

func rebuildWorkspaceSearch(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	input := workspaceSearchRebuildInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchCursorInvalid,
			refusalMessage("Check the search rebuild details.", bodyRefusalReason("search rebuild", err)))
	}
	cursor, err := decodeWorkspaceSearchRebuildCursor(input.Cursor, user.Id, workspaceID)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchCursorInvalid, refusalMessage("Check the search rebuild details.", queryCursorProblem))
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if err != nil {
		return workspaceSearchInternalError(
			event, err, persistentWriteWorkspaceSearchRebuild, "authorize",
			errorCodeWorkspaceSearchRebuildFailed, "Couldn't start the search rebuild.",
		)
	}
	pages := []workspaceSearchRebuildPage{}
	// Database items, databases held in pages' bodies and templates are
	// indexed beside pages and rebuilt with them.
	err = event.App.DB().NewQuery(`
		SELECT [[page_id]] FROM (
			SELECT [[id]] AS [[page_id]] FROM {{leafen_pages}}
			WHERE [[workspace]] = {:workspaceId} AND [[owner]] = {:ownerId} AND [[data_source_id]] = ''
			UNION ALL
			SELECT [[row_id]] AS [[page_id]] FROM {{leafen_database_row_pages}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[owner]] = {:ownerId}
			UNION ALL
			SELECT [[id]] AS [[page_id]] FROM {{leafen_database_containers}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[owner]] = {:ownerId} AND [[kind]] = 'source'
			UNION ALL
			SELECT [[id]] AS [[page_id]] FROM {{leafen_database_templates}}
			WHERE [[workspace_id]] = {:workspaceId} AND [[owner]] = {:ownerId}
		)
		WHERE [[page_id]] > {:afterPage}
		ORDER BY [[page_id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": authorization.WorkspaceID, "ownerId": authorization.OwnerID,
		"afterPage": cursor.PageID, "limit": workspaceSearchProjectionWindow + 1,
	}).All(&pages)
	if err != nil {
		return workspaceSearchInternalError(
			event, err, persistentWriteWorkspaceSearchRebuild, "list-pages",
			errorCodeWorkspaceSearchRebuildFailed, "Couldn't start the search rebuild.",
		)
	}
	hasMore := len(pages) > workspaceSearchProjectionWindow
	if hasMore {
		pages = pages[:workspaceSearchProjectionWindow]
	}
	if len(pages) > 0 {
		err = event.App.RunInTransaction(func(txApp core.App) error {
			ids := make([]string, 0, len(pages))
			for _, page := range pages {
				ids = append(ids, page.PageID)
			}
			encoded, err := json.Marshal(ids)
			if err != nil {
				return err
			}
			_, err = txApp.DB().NewQuery(`
				INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
				SELECT [[value]], {:workspaceId}, 1, {:now} FROM json_each({:ids}) WHERE TRUE
				ON CONFLICT ([[page_id]]) DO UPDATE SET
					[[workspace_id]] = excluded.[[workspace_id]],
					[[version]] = [[leafen_search_dirty]].[[version]] + 1,
					[[enqueued_at]] = excluded.[[enqueued_at]]
			`).Bind(dbx.Params{
				"now": time.Now().UnixMilli(), "workspaceId": authorization.WorkspaceID, "ids": string(encoded),
			}).Execute()
			return err
		})
		if err != nil {
			return workspaceSearchInternalError(
				event, err, persistentWriteWorkspaceSearchRebuild, "enqueue",
				errorCodeWorkspaceSearchRebuildFailed, "Couldn't start the search rebuild.",
			)
		}
	}
	response := workspaceSearchRebuildResponse{Queued: len(pages), HasMore: hasMore}
	if hasMore && len(pages) > 0 {
		next, err := encodeSearchCursor(workspaceSearchRebuildCursor{
			PrincipalID: user.Id, WorkspaceID: workspaceID, PageID: pages[len(pages)-1].PageID,
		})
		if err != nil {
			return workspaceSearchInternalError(
				event, err, persistentWriteWorkspaceSearchRebuild, "encode-cursor",
				errorCodeWorkspaceSearchRebuildFailed, "Couldn't start the search rebuild.",
			)
		}
		response.NextCursor = &next
	}
	return event.JSON(http.StatusOK, response)
}

func searchWorkspace(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := strings.TrimSpace(event.Request.URL.Query().Get("q"))
	if workspaceID == "" {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid, refusalMessage("Check the search query.", "the workspace is empty"))
	}
	if count := utf8.RuneCountInString(query); count > maxWorkspaceSearchQueryRunes {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid,
			refusalMessage("Check the search query.", fmt.Sprintf("q is at most %d characters, not %d", maxWorkspaceSearchQueryRunes, count)))
	}
	limit, err := workspaceSearchLimit(event.Request.URL.Query().Get("limit"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid,
			refusalMessage("Check the search scope.", fmt.Sprintf("limit is from 1 to %d", maxWorkspaceSearchResults)))
	}
	filter, err := parseWorkspaceSearchFilter(event.Request.URL.Query())
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid, refusalMessage("Check the search filters.", refusalReason(err)))
	}
	if filter.Page != "" {
		// The page a link names, found without the link's own words.
		if filter.Page, err = searchedPageID(event.App, filter.Page); err != nil {
			return workspaceSearchInternalError(
				event, err, persistentReadWorkspaceSearch, "page-link",
				errorCodeWorkspaceSearchFailed, "Couldn't search.",
			)
		}
		query = ""
	}
	// Without keywords, search browses by its filters or sort.
	if query == "" {
		browse := false
		if filter, browse = filter.forBrowse(); !browse {
			apiErrorAboutOnly(event, nil, apiErrorField{Name: "?q", Problem: apiErrorFieldMissing})
			return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid,
				refusalMessage("Check the search query.", "q is empty: give words to look for, or a filter or sort to browse by"))
		}
	}
	// The person's search window asks every workspace they reach at once
	// (workspace_search_everywhere.go).
	if searchesEveryWorkspace(event, filter) {
		return searchEveryWorkspace(event, user.Id, workspaceID, query, limit, filter)
	}
	queryFolded := foldSearchText(query)
	queryHash := workspaceSearchQueryHash(queryFolded + filter.hashKey())
	cursor, err := decodeWorkspaceSearchCursor(
		event.Request.URL.Query().Get("cursor"), user.Id, workspaceID, queryHash, filter.bestMatch(),
	)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchCursorInvalid, refusalMessage("Check the search query.", workspaceSearchCursorProblem))
	}
	indexCursor, hasIndexCursor, err := decodeWorkspaceSearchIndexCursor(
		event.Request.URL.Query().Get("indexCursor"), user.Id, workspaceID, queryHash, filter.bestMatch(),
	)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchCursorInvalid, refusalMessage("Check the search query.", workspaceSearchCursorProblem))
	}

	authorization, err := authorizeWorkspaceReader(event.App, user.Id, workspaceID)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if err != nil {
		return workspaceSearchInternalError(
			event, err, persistentReadWorkspaceSearch, "authorize",
			errorCodeWorkspaceSearchFailed, "Couldn't search.",
		)
	}

	keywords := workspaceSearchMatchFor(queryFolded)
	if keywords.Exact == "" && query != "" {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid,
			refusalMessage("Check the search query.", "q holds no words to look for"))
	}
	plainQuery := workspaceSearchPlainText(queryFolded)
	step, err := advanceWorkspaceSearch(
		event.App, authorization, user.Id, plainQuery, keywords,
		cursor, indexCursor, hasIndexCursor, limit, filter,
	)
	if err != nil {
		if errors.Is(err, errWorkspaceSearchRevisionChanged) {
			return apiError(event, http.StatusConflict, errorCodeWorkspaceSearchCursorInvalid, "The search results changed. Search again from the start.")
		}
		return workspaceSearchInternalError(
			event, err, persistentReadWorkspaceSearch, "advance",
			errorCodeWorkspaceSearchFailed, "Couldn't search.",
		)
	}
	response := workspaceSearchResponse{
		Results: []workspaceSearchResult{}, HasMore: step.HasMore && !step.Indexing,
		Indexing: step.Indexing, Revision: step.Revision, Actors: []workspaceSearchActor{},
		Backlog: !step.Indexing && workspaceSearchBacklog(event.App, workspaceID),
	}
	answered, err := answerWorkspaceSearchRows(event.Request.Context(), event.App, user.Id, workspaceID, step.Rows, keywords, plainQuery)
	if err != nil {
		return workspaceSearchAnswerError(event, err)
	}
	response.Results = answered.results
	markWorkspaceSearchForms(plainQuery, response.Results)
	if err := finishWorkspaceSearchAnswer(event.App, user.Id, &response, answered.editors); err != nil {
		return workspaceSearchAnswerError(event, err)
	}
	recordContentReads(event.App, workspaceID, contentReaderOf(event.App, user.Id), answered.reads)
	if step.Indexing {
		encoded, err := encodeWorkspaceSearchIndexCursor(step.IndexCursor)
		if err != nil {
			return workspaceSearchInternalError(
				event, err, persistentReadWorkspaceSearch, "encode-index-cursor",
				errorCodeWorkspaceSearchFailed, "Couldn't search.",
			)
		}
		response.IndexCursor = &encoded
	} else if step.HasMore && len(step.Rows) > 0 {
		encoded, err := encodeWorkspaceSearchCursor(workspaceSearchCursor{
			PrincipalID: user.Id, WorkspaceID: workspaceID, QueryHash: queryHash,
			Revision: step.Revision, Score: step.Last.Score, PageID: step.Last.PageID, Row: step.Last.Row,
		})
		if err != nil {
			return workspaceSearchInternalError(
				event, err, persistentReadWorkspaceSearch, "encode-result-cursor",
				errorCodeWorkspaceSearchFailed, "Couldn't search.",
			)
		}
		response.NextCursor = &encoded
	}
	return event.JSON(http.StatusOK, response)
}

// workspaceSearchMatchExpression is keywords as one whole text answers them
// (workspace_search_order.go).
func workspaceSearchMatchExpression(query string) string {
	return workspaceSearchMatchFor(query).Exact
}

func workspaceSearchLimit(raw string) (int, error) {
	if strings.TrimSpace(raw) == "" {
		return defaultWorkspaceSearchResults, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 || value > maxWorkspaceSearchResults {
		return 0, permissionDenied()
	}
	return value, nil
}

func workspaceSearchQueryHash(query string) string {
	sum := sha256.Sum256([]byte(query))
	return hex.EncodeToString(sum[:])
}

func workspaceSearchStripe(workspaceID string) *sync.Mutex {
	hasher := fnv.New32a()
	_, _ = hasher.Write([]byte(workspaceID))
	return &searchDrainStripes[hasher.Sum32()%workspaceSearchStripes]
}

func workspaceSearchRow(row storedWorkspaceSearchResult) *workspaceSearchRowResult {
	if row.RowContainerPageID == "" {
		return nil
	}
	return &workspaceSearchRowResult{
		RowID: row.PageID, ContainerPageID: row.RowContainerPageID, DataSourceID: row.RowDataSourceID,
	}
}
