package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A synced block is where its original and its copies are, the pages it is
// edited in: the reader sees the original's page
// and the copies on pages they can open, out of the trash with every page
// above them. Someone who can't open the original's page sees none of it.

const syncedBlockLocationsLimit = 100

type syncedBlockLocation struct {
	BlockID string `json:"blockId" db:"id"`
	PageID  string `json:"pageId" db:"page_id"`
	// InTrash marks an original whose page is in the trash, by itself or
	// under a page there: a page's body (synced_block_page_original.go) or a
	// block on it.
	InTrash bool `json:"inTrash,omitzero" db:"-"`
	// Gone marks an original block no longer on any page, deleted with a
	// block that held it while its copies stayed; it has no page and no
	// copies to list.
	Gone bool `json:"gone,omitzero" db:"-"`
}

type syncedBlockLocations struct {
	Original syncedBlockLocation   `json:"original"`
	Copies   []syncedBlockLocation `json:"copies"`
	HasMore  bool                  `json:"hasMore"`
	// NextAfter reads the copies after these ("<pageId> <blockId>").
	NextAfter string `json:"nextAfter,omitempty"`
}

func readSyncedBlockLocations(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	query := event.Request.URL.Query()
	locations, err := loadSyncedBlockLocations(event.App, user.Id,
		strings.TrimSpace(event.Request.PathValue("id")), strings.TrimSpace(event.Request.PathValue("blockId")),
		strings.TrimSpace(query.Get("after")), strings.TrimSpace(query.Get("copies")) != "none")
	if err != nil {
		return writeGraphError(event, err, "synced-block-locations", errorCodeGraphReadFailed, "Couldn't read where the synced block is.")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, locations)
}

// loadSyncedBlockLocations reads where the synced block on the page is, the
// block being the original or one of its copies: its copies a window at a
// time, after the one `after` names, unless copies is false (copies=none) —
// a copy being drawn asks only where its original is, and reading the
// original's copies and judging each one's page for that answer was work
// thrown away, once for every copy on every page opened.
func loadSyncedBlockLocations(app core.App, principalID, pageID, blockID, after string, copies bool) (syncedBlockLocations, error) {
	result := syncedBlockLocations{Copies: []syncedBlockLocation{}}
	page, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceRead)
	if err != nil {
		return result, refusedUnlessStorage(graphNotFoundError(), err)
	}
	owner := page.Workspace.OwnerID
	block := storedSyncedBlockSource{}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[parent_id]], [[position]], [[type]], [[content]] FROM {{leafen_blocks}}
		WHERE [[id]] = {:id} AND [[page_id]] = {:pageId} AND [[owner]] = {:owner}
	`).Bind(dbx.Params{"id": blockID, "pageId": pageID, "owner": owner}).One(&block)
	if errors.Is(err, sql.ErrNoRows) || err == nil && block.Type != graphBlockTypeSyncedBlock {
		return result, graphNotFoundError()
	}
	if err != nil {
		return result, err
	}
	content := map[string]any{}
	_ = json.Unmarshal([]byte(block.Content), &content)
	result.Original = syncedBlockLocation{BlockID: blockID, PageID: pageID}
	if page := syncedCopyPage(content); page != "" {
		// A copy of a page's body: the page is its original.
		if result.Original, err = loadSyncedPageOriginal(app, principalID, page); err != nil {
			return result, err
		}
	} else if originalID, _ := content["syncedBlockId"].(string); strings.TrimSpace(originalID) != "" {
		result.Original.BlockID = strings.TrimSpace(originalID)
		if err := app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_blocks}}
			WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[type]] = 'synced_block'
		`).Bind(dbx.Params{"id": result.Original.BlockID, "owner": owner}).Row(&result.Original.PageID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				result.Original = syncedBlockLocation{BlockID: result.Original.BlockID, Gone: true}
				return result, nil
			}
			return result, err
		}
		if _, err := authorizePageBody(app, principalID, result.Original.PageID, permissionWorkspaceRead); err != nil {
			return result, refusedUnlessStorage(errSyncedBlockUnsyncUnavailable, err)
		}
		if _, result.Original.InTrash, err = loadPageTrashEffect(app, result.Original.PageID); err != nil {
			return result, err
		}
	}
	if !copies {
		return result, nil
	}
	afterPage, afterBlock, _ := strings.Cut(after, " ")
	listed := []syncedBlockLocation{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[page_id]] FROM {{leafen_blocks}}
		WHERE [[owner]] = {:owner} AND [[type]] = 'synced_block' AND ` + syncedBlockOriginalSQL + ` = {:original}
			AND ([[page_id]] > {:afterPage} OR ([[page_id]] = {:afterPage} AND [[id]] > {:afterBlock}))
		ORDER BY [[page_id]], [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"owner": owner, "original": result.Original.BlockID, "limit": syncedBlockLocationsLimit + 1,
		"afterPage": afterPage, "afterBlock": afterBlock,
	}).All(&listed); err != nil {
		return result, err
	}
	if len(listed) > syncedBlockLocationsLimit {
		listed, result.HasMore = listed[:syncedBlockLocationsLimit], true
		last := listed[len(listed)-1]
		result.NextAfter = last.PageID + " " + last.BlockID
	}
	// A copy on a page in the trash, or under a page there, isn't listed
	// (loadPageTrashEffects).
	copyPages := make([]string, 0, len(listed))
	for _, copied := range listed {
		copyPages = append(copyPages, copied.PageID)
	}
	trashed, err := loadPageTrashEffects(app, copyPages)
	if err != nil {
		return result, err
	}
	for _, copied := range listed {
		if _, inTrash := trashed[copied.PageID]; inTrash {
			continue
		}
		authorization, err := authorizePageBody(app, principalID, copied.PageID, permissionWorkspaceRead)
		if storageFailure(err) {
			return syncedBlockLocations{}, err
		}
		if err != nil || authorization.Page == nil {
			continue
		}
		result.Copies = append(result.Copies, copied)
	}
	return result, nil
}
