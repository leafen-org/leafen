package app

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The files on the pages a person can read, and those a database page's
// files properties hold: the library's "문서" tab reads the docx, xlsx,
// pptx, pdf, HWP and HWPX ones, an app or an agent every kind of file
// (workspace_documents_filter.go) — latest change or name first, found by
// name or by the words the server read from them. The list walks the
// workspace's files in that order and leaves out what the person can't
// read — a page they can't open, one in the trash or on its way out, a
// template — and hands back a cursor after the last file it looked at, so
// a long list reads to its end a stretch at a time and nothing is cut off.

const (
	workspaceDocumentsScanBatch  = 200
	workspaceDocumentsScanBudget = 2000
)

// workspaceDocumentsCursor is the last block a list looked at, for the
// person, workspace and filter it was made for.
type workspaceDocumentsCursor struct {
	PrincipalID string `json:"p"`
	WorkspaceID string `json:"w"`
	Filter      string `json:"f"`
	Updated     int64  `json:"u"`
	Name        string `json:"n"`
	BlockID     string `json:"b"`
}

type storedWorkspaceDocument struct {
	BlockID   string `db:"block_id"`
	PageID    string `db:"page_id"`
	Content   string `db:"content"`
	CreatedBy string `db:"created_by"`
	Updated   int64  `db:"updated"`
	NameKey   string `db:"nm"`
	Kind      string `db:"kind"`
	Text      string `db:"text"`
	// A file property's document names its property; a file block's none.
	PropertyID string `db:"property_id"`
	Partial    string `db:"partial"`
}

// workspaceDocumentPage is what the list says of a document's page, and
// whether the person may change the page and its lock keeps it as it is for
// them (pageFileWrite) — an app opens its files only to read then, as on the
// page — for each page asked about once.
type workspaceDocumentPage struct {
	Readable, Editable    bool
	Locked                bool
	Title, Icon, IconType string
	ContainerPageID       string
}

func readWorkspaceDocumentPage(app core.App, principalID, workspaceID, pageID string) (workspaceDocumentPage, error) {
	pageWorkspaceID, rowPage, err := pageVisitWorkspace(app, principalID, pageID)
	if isPermissionDenied(err) || (err == nil && pageWorkspaceID != workspaceID) {
		return workspaceDocumentPage{}, nil
	}
	if err != nil {
		return workspaceDocumentPage{}, err
	}
	result := workspaceDocumentPage{Readable: true}
	// A page under a page in the trash is in the trash, and a row's page
	// with its database's page.
	readThrough := pageID
	if rowPage {
		authority, err := loadDatabaseRowPageAuthority(app, pageID)
		if err != nil {
			return workspaceDocumentPage{}, err
		}
		readThrough = authority.ContainerPageID
		result.Title, result.Icon, result.IconType = rowTitleAsRead(app, principalID, pageID, databaseRowPageTitle(app, pageID)), authority.Icon, authority.IconType
		result.ContainerPageID = authority.ContainerPageID
		if result.Locked, err = databaseRowPageLockedFor(app, authority, principalID); err != nil {
			return workspaceDocumentPage{}, err
		}
	} else {
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return workspaceDocumentPage{}, err
		}
		result.Title, result.Icon, result.IconType = pageTitleAsRead(app, principalID, page), page.GetString("icon"), page.GetString("icon_type")
		if result.Locked, err = pageLockedFor(app, page, principalID); err != nil {
			return workspaceDocumentPage{}, err
		}
	}
	trashed, err := loadPageTrashEffects(app, []string{readThrough})
	if err != nil {
		return workspaceDocumentPage{}, err
	}
	if _, inTrash := trashed[readThrough]; inTrash {
		return workspaceDocumentPage{}, nil
	}
	if _, err := authorizePageBody(app, principalID, pageID, permissionWorkspaceWrite); err == nil {
		result.Editable = true
	} else if !isPermissionDenied(err) {
		return workspaceDocumentPage{}, err
	}
	return result, nil
}

func registerWorkspaceDocumentRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+workspaceDocumentsListPath, listWorkspaceDocumentsRoute)
	registerWorkspaceDocumentCreateRoute(event)
	registerServiceFileOpenersRoute(event)
}

func workspaceDocumentsFailure(event *core.RequestEvent, err error) error {
	event.App.Logger().Error("workspace documents failed", "error", err)
	return apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceDocumentsFailed, "Couldn't read the documents.", err)
}

func listWorkspaceDocumentsRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	values := event.Request.URL.Query()
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	filter, problem := readWorkspaceDocumentsFilter(values)
	limit := workspaceDocumentsDefaultLimit
	if raw := values.Get("limit"); raw != "" && problem == "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > workspaceDocumentsMaxLimit {
			problem = queryCountProblem("limit", workspaceDocumentsMaxLimit, raw)
		}
		limit = parsed
	}
	if workspaceID == "" {
		problem = queryPathProblem
	}
	if problem != "" {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceDocumentsInvalid, refusalMessage("Check the document query.", problem))
	}
	after := workspaceDocumentsCursor{}
	if raw := values.Get("cursor"); raw != "" {
		decoded, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil || len(raw) > workspaceDocumentsCursorBytes || json.Unmarshal(decoded, &after) != nil ||
			after.PrincipalID != user.Id || after.WorkspaceID != workspaceID || after.Filter != filter.key() || after.BlockID == "" {
			return apiError(event, http.StatusBadRequest, errorCodeWorkspaceDocumentsInvalid, refusalMessage("Check the document query.", queryCursorProblem))
		}
	}
	if _, err := authorizeWorkspaceReader(event.App, user.Id, workspaceID); err != nil {
		if isPermissionDenied(err) {
			return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
		}
		return workspaceDocumentsFailure(event, err)
	}
	pages := map[string]workspaceDocumentPage{}
	// A page the person can't read is no page to them, nor what is under it.
	if filter.PageID != "" {
		page, err := readWorkspaceDocumentPage(event.App, user.Id, workspaceID, filter.PageID)
		if err != nil {
			return workspaceDocumentsFailure(event, err)
		}
		if !page.Readable {
			return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
		}
		pages[filter.PageID] = page
	}

	result := workspaceDocumentsWire{Documents: []workspaceDocumentWire{}, Actors: []workspaceDocumentActorWire{}}
	creators, sight := []string{}, newDatabaseValueSight(event.App, user.Id)
	scanned, finished := 0, false
	var tree *workspaceDocumentsTree
	if filter.PageID != "" {
		tree = newWorkspaceDocumentsTree(event.App, workspaceID, filter.PageID)
	}
	for len(result.Documents) < limit && scanned < workspaceDocumentsScanBudget && !finished {
		byIndex := tree != nil && tree.byIndex
		batch, err := scanWorkspaceDocuments(event.App, workspaceID, filter, after, tree != nil && !byIndex)
		if err != nil {
			return workspaceDocumentsFailure(event, err)
		}
		if byIndex {
			if err := tree.pagesAbove(batch); err != nil {
				return workspaceDocumentsFailure(event, err)
			}
		}
		finished = len(batch) < workspaceDocumentsScanBatch
		found := 0
		for index, stored := range batch {
			scanned++
			after = workspaceDocumentsCursor{Updated: stored.Updated, Name: stored.NameKey, BlockID: stored.BlockID}
			if byIndex && !tree.holds(stored.PageID) {
				continue
			}
			found++
			page, known := pages[stored.PageID]
			if !known {
				if page, err = readWorkspaceDocumentPage(event.App, user.Id, workspaceID, stored.PageID); err != nil {
					return workspaceDocumentsFailure(event, err)
				}
				pages[stored.PageID] = page
			}
			content, parseErr := parseGraphFileBlockContent(json.RawMessage(stored.Content))
			if !page.Readable || parseErr != nil || content.FileID == "" {
				continue
			}
			// Nor one in a property whose value they don't see (product_file_closed_values.go).
			if stored.PropertyID != "" {
				if shown, err := sight.shows(stored.PageID, stored.PropertyID); err != nil {
					return workspaceDocumentsFailure(event, err)
				} else if !shown {
					continue
				}
			}
			// A file property's document is the database page's to change, not an app's.
			result.Documents = append(result.Documents, workspaceDocumentWire{
				BlockID: stored.BlockID, PageID: stored.PageID, FileID: content.FileID, Name: content.Name,
				ContentType: content.ContentType, Size: content.Size, Version: mcpFileBaseVersion(content), Kind: stored.Kind,
				Preview: workspaceDocumentPreview(stored.Text), CanEdit: page.Editable && stored.PropertyID == "",
				Locked: page.Editable && page.Locked && stored.PropertyID == "", CreatedBy: stored.CreatedBy,
				UpdatedAt: time.UnixMilli(stored.Updated).UTC().Format(time.RFC3339Nano),
				PageTitle: page.Title, PageIcon: page.Icon, PageIconType: page.IconType, ContainerPageID: page.ContainerPageID,
				PropertyID: stored.PropertyID, Partial: stored.Partial,
			})
			creators = append(creators, stored.CreatedBy)
			if len(result.Documents) == limit {
				// The blocks after this one are read again from here.
				finished = finished && index == len(batch)-1
				break
			}
		}
		if byIndex {
			tree.judge(found, len(batch))
		}
	}
	if !finished {
		after.PrincipalID, after.WorkspaceID, after.Filter = user.Id, workspaceID, filter.key()
		encoded, err := json.Marshal(after)
		if err != nil {
			return workspaceDocumentsFailure(event, err)
		}
		result.NextCursor = base64.RawURLEncoding.EncodeToString(encoded)
	}
	profiles, err := pageHistoryActorProfiles(event.App, creators)
	if err != nil {
		return workspaceDocumentsFailure(event, err)
	}
	for _, profile := range profiles {
		result.Actors = append(result.Actors, workspaceDocumentActorWire{UserID: profile.UserID, Name: profile.DisplayName, Avatar: profile.Avatar})
	}
	noteWordsGiven(event.App, contentReaderOf(event.App, user.Id), result.Documents, func(document workspaceDocumentWire) (string, string) { return document.PageID, document.Preview })
	return event.JSON(http.StatusOK, result)
}

// workspaceDocumentPreview is the start of a document's words on one line,
// without what a reader made of bytes that weren't words — none at all when
// those are a quarter of it, as from a font the reader couldn't decode.
func workspaceDocumentPreview(text string) string {
	unreadable, read := 0, 0
	words := strings.Fields(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			unreadable++
			return -1
		}
		if !unicode.IsSpace(r) {
			read++
		}
		return r
	}, text))
	if unreadable*3 > read {
		return ""
	}
	preview := strings.Join(words, " ")
	if utf8.RuneCountInString(preview) <= workspaceDocumentsPreviewRunes {
		return preview
	}
	return string([]rune(preview)[:workspaceDocumentsPreviewRunes])
}
