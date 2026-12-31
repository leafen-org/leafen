package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page read on a device leaves a copy there that opens without the server:
// its blocks and databases, its words, and the pictures shown on it, its
// comments' among them. What is closed to the person since goes from the
// device by this answer, whether or not they open the page again: before, a
// copy went only as its page was opened and refused, so one taken away and
// never opened stayed, and a comment's picture, which no copy of a page
// names, stayed even then. The device asks while it is connected, as it
// starts, as the server answers it again and as the person's access may have
// changed (web closedCopies.ts); nothing goes from one that is away.
//
// Only what is surely closed is named, as a copy named goes and one of a page
// still theirs would be missed the next time they are away: a page that is
// there and refuses them of itself — not one the server doesn't have (made on
// the device and not sent yet), one an operation holds for a while, one on
// its way out or whose workspace moved away, nor one waiting for a guest's
// 2-step verification. A list that can't be judged whole isn't answered.

const (
	closedCopiesPath = apiRoot + "/closed-copies"
	// One request asks about at most this many pages, and as many files.
	maxClosedCopies          = 100
	closedCopiesMaxBodyBytes = 64 << 10
)

type closedCopiesInput struct {
	PageIDs []string `json:"pageIds"`
	FileIDs []string `json:"fileIds"`
}

// closedCopiesResponse names, of what was asked about, what is closed to the
// person. PagesByDatabases are pages closed to them of which they read a
// database shared with them alone: a copy of the page itself is closed.
type closedCopiesResponse struct {
	PageIDs          []string `json:"pageIds"`
	PagesByDatabases []string `json:"pagesByDatabases"`
	FileIDs          []string `json:"fileIds"`
}

func readClosedCopies(request *core.RequestEvent) error {
	user, ok := authenticatedUser(request)
	if !ok {
		return apiError(request, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := closedCopiesInput{}
	request.Request.Body = http.MaxBytesReader(request.Response, request.Request.Body, closedCopiesMaxBodyBytes)
	decoder := json.NewDecoder(request.Request.Body)
	decoder.DisallowUnknownFields()
	var trailing any
	if err := decoder.Decode(&input); err != nil || !errors.Is(decoder.Decode(&trailing), io.EOF) ||
		len(input.PageIDs) > maxClosedCopies || len(input.FileIDs) > maxClosedCopies {
		return apiError(request, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("The list is invalid.",
			firstNonempty(requestBodyProblem("list of pages and files", err), fmt.Sprintf("pageIds and fileIds each list at most %d IDs, with nothing after them", maxClosedCopies))))
	}
	response := closedCopiesResponse{PageIDs: []string{}, PagesByDatabases: []string{}, FileIDs: []string{}}
	// A read of many: what it decides once is kept for it (access_memo.go).
	app := withAccessMemo(request.App)
	for _, asked := range []struct {
		field string
		ids   []string
		judge func(id string) error
	}{
		{"pageIds", input.PageIDs, func(id string) error {
			closed, byDatabases, err := pageCopyClosed(app, user.Id, id)
			if closed && byDatabases {
				response.PagesByDatabases = append(response.PagesByDatabases, id)
			} else if closed {
				response.PageIDs = append(response.PageIDs, id)
			}
			return err
		}},
		{"fileIds", input.FileIDs, func(id string) error {
			closed, err := fileCopyClosed(app, user.Id, id)
			if closed {
				response.FileIDs = append(response.FileIDs, id)
			}
			return err
		}},
	} {
		seen := map[string]bool{}
		for index, raw := range asked.ids {
			id := strings.TrimSpace(raw)
			if id == "" || len(id) > maxWorkspacePermissionIdentifierLength {
				return apiError(request, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("The list is invalid.",
					identifierFieldProblem(fmt.Sprintf("%s[%d]", asked.field, index), id, maxWorkspacePermissionIdentifierLength, true)))
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			if err := asked.judge(id); err != nil {
				return apiErrorWithCause(
					request, http.StatusInternalServerError, errorCodeYgoPersistence,
					"Couldn't read what is closed.", "offline.closed_copies",
					"read", errorCodeYgoPersistence, err,
				)
			}
		}
	}
	return request.JSON(http.StatusOK, response)
}

// closedForGood says a decision refuses the person of itself, rather than for
// a while: an operation holding the page, or a guest's 2-step verification.
func closedForGood(err error) bool {
	return isPermissionDenied(err) && pageAccessHeld(err) == "" && !isGuestMFARequired(err)
}

// pageCopyClosed says a page that is there is closed to the person, and
// whether they still read a database of it shared with them alone.
func pageCopyClosed(app core.App, userID, pageID string) (closed, byDatabases bool, err error) {
	// By the page's words, and by the page itself: a row's words don't say
	// what holds them.
	if _, err = authorizeCollaborationStateRoom(app, userID, pageID); !closedForGood(err) {
		return false, false, exceptDenied(err)
	}
	if _, err = authorizePage(app, userID, pageID, permissionWorkspaceRead); !closedForGood(err) {
		return false, false, exceptDenied(err)
	}
	if there, err := pageStandsOpenToOthers(app, pageID); err != nil || !there {
		return false, false, err
	}
	_, only, err := authorizePageDatabasesAlone(app, userID, pageID)
	if exceptDenied(err) != nil {
		return false, false, err
	}
	return true, len(only) > 0, nil
}

// exceptDenied is err unless it is a refusal of the person.
func exceptDenied(err error) error {
	if isPermissionDenied(err) {
		return nil
	}
	return err
}

// pageStandsOpenToOthers says the server has the page and refuses it to
// nobody of itself: it is shown, is not on its way out, and its workspace is
// here to stay.
func pageStandsOpenToOthers(app core.App, pageID string) (bool, error) {
	page, fences, err := loadAccessPage(app, pageID, pageAccessRoleView)
	if err != nil {
		return false, exceptDenied(err)
	}
	if _, _, err := pageStateAdmitsHeld(app, page, pageAccessRoleView, fences); err != nil {
		return false, exceptDenied(err)
	}
	if !isDatabaseRowPageRecord(page) {
		return true, nil
	}
	gone, err := rowPageGoneThroughOwnRole(app, page)
	return !gone, err
}

// fileCopyClosed says the person can't read the file, wherever it is held,
// nor will once the operation holding a page that shows it is over. One the
// server doesn't have is closed too: a device's copy came from it.
func fileCopyClosed(app core.App, userID, fileID string) (bool, error) {
	_, _, err := authorizeWorkspaceFile(app, userID, fileID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		_, _, err = authorizeWorkspaceIconFileRead(app, userID, fileID)
	}
	if !isPermissionDenied(err) {
		return false, err
	}
	pages := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT ` + productFileReferenceShownPageSQL("[[held]]") + `
		FROM {{leafen_file_references}} [[held]] WHERE [[held]].[[file_id]] = {:file} LIMIT 100`).
		Bind(dbx.Params{"file": fileID}).Column(&pages); err != nil {
		return false, err
	}
	for _, pageID := range pages {
		if _, err := authorizePage(app, userID, pageID, permissionWorkspaceRead); isPermissionDenied(err) && !closedForGood(err) {
			return false, nil
		} else if exceptDenied(err) != nil {
			return false, err
		}
	}
	return true, nil
}
