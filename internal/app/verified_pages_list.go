package app

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The settings' "인증된 페이지":
// the workspace's verified pages a member can open, to search and to filter
// by owner or teamspace — pages verified in or outside a wiki, and databases
// verified on their page — each with its icon, its owners, its teamspace, who
// verified it, when, and until when. One whose verification ran out stays
// listed as expired until it is verified again or its verification is taken
// away: the page keeps it. One that ran out while a server still cleared it
// from its page is read from the turn that did, whose generation is still the
// page's. A page in the trash or under a page there, and a database in the
// trash or on such a page, is left out.

const (
	workspaceVerifiedPagesPath   = "/workspaces/{workspaceId}/verified-pages"
	workspaceVerifiedPagesWindow = 200
)

type verifiedPageRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type verifiedPageItem struct {
	PageID string `json:"pageId"`
	// A database's block on its page; empty for a page.
	BlockID string `json:"blockId,omitempty"`
	Title   string `json:"title"`
	// A page's title's spans as its reader reads them, while it holds a
	// mention (page_title_spans.go).
	TitleSpans []graphTextSpan `json:"titleSpans,omitempty"`
	// Its icon, and a page's kind: one without an icon is drawn by it.
	Icon      string            `json:"icon"`
	IconType  string            `json:"iconType"`
	PageKind  string            `json:"pageKind,omitempty"`
	Owners    []verifiedPageRef `json:"owners"`
	Teamspace *verifiedPageRef  `json:"teamspace"`
	// Who verified it; empty for one cleared as it ran out, which kept no name.
	VerifiedBy verifiedPageRef `json:"verifiedBy"`
	VerifiedAt string          `json:"verifiedAt"`
	ExpiresAt  string          `json:"expiresAt"`
	// Its verification ran out at ExpiresAt.
	Expired bool `json:"expired,omitzero"`
	// The pages above it, nearest first, for "다음에 포함".
	AncestorIDs []string `json:"ancestorIds"`
}

type verifiedPagesResponse struct {
	Items []verifiedPageItem `json:"items"`
	// More follow from ?cursor=NextCursor.
	HasMore    bool   `json:"hasMore"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type storedVerifiedPage struct {
	ItemKey      string `db:"item_key"`
	PageID       string `db:"page_id"`
	BlockID      string `db:"block_id"`
	DataSourceID string `db:"data_source_id"`
	Title        string `db:"title"`
	Icon         string `db:"icon"`
	IconType     string `db:"icon_type"`
	PageKind     string `db:"page_kind"`
	TeamspaceID  string `db:"teamspace_id"`
	VerifiedAt   string `db:"verified_at"`
	VerifiedBy   string `db:"verified_by"`
	ExpiresAt    string `db:"verification_expires_at"`
}

// verifiedRows says which verifications a query of the list reads: those
// their pages keep, or those cleared from them as they ran out.
type verifiedRows bool

const (
	verificationKept    verifiedRows = true
	verificationCleared verifiedRows = false
)

// verificationColumnsSQL is a listed row's verification from a page's or a
// data source's own columns, or, cleared as it ran out, from the turn it had:
// made when it was verified, due when it ended. Both are written as the
// columns are, so the list sorts the two together.
func (which verifiedRows) verificationColumnsSQL(table string) string {
	if which == verificationKept {
		return table + `.[[verified_at]], ` + table + `.[[verified_by]], ` + table + `.[[verification_expires_at]]`
	}
	return `strftime('%Y-%m-%dT%H:%M:%fZ', [[turn]].[[created_at]] / 1000.0, 'unixepoch') AS [[verified_at]], '' AS [[verified_by]],
				strftime('%Y-%m-%dT%H:%M:%fZ', [[turn]].[[due_at]] / 1000.0, 'unixepoch') AS [[verification_expires_at]]`
}

// verifiedPageRowsSQL are the workspace's pages keeping a verification, found
// by their own index (migration 826), or those it was cleared from, found by
// its turn; the trash and import marks are read after the row (+).
func verifiedPageRowsSQL(which verifiedRows) string {
	from := `{{leafen_pages}} [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[verified_at]] != ''`
	if which == verificationCleared {
		from = `{{leafen_wiki_verification_queue}} [[turn]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[turn]].[[page_id]]
			WHERE [[turn]].[[workspace_id]] = {:workspaceId} AND [[turn]].[[data_source_id]] = '' AND [[turn]].[[expired_at]] > 0
				AND [[turn]].[[generation]] = [[page]].[[wiki_verification_generation]] AND +[[page]].[[verified_at]] = ''`
	}
	return `SELECT 'page:' || [[page]].[[id]] AS [[item_key]], [[page]].[[id]] AS [[page_id]], '' AS [[block_id]],
				'' AS [[data_source_id]], [[page]].[[title]], [[page]].[[icon]], [[page]].[[icon_type]], [[page]].[[kind]] AS [[page_kind]],
				[[page]].[[teamspace_id]], ` + which.verificationColumnsSQL("[[page]]") + `
			FROM ` + from + `
				AND +[[page]].[[in_trash]] = FALSE AND [[page]].[[archived_at]] = '' AND +[[page]].[[notion_import_staging]] = FALSE`
}

// verifiedSourceRowsSQL are the workspace's databases verified on their page,
// or those it was cleared from, as verifiedPageRowsSQL.
func verifiedSourceRowsSQL(which verifiedRows) string {
	from := `{{leafen_data_sources}} [[source]]`
	where := `[[source]].[[workspace_id]] = {:workspaceId} AND [[source]].[[verified_at]] != ''`
	if which == verificationCleared {
		from = `{{leafen_wiki_verification_queue}} [[turn]] JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[turn]].[[data_source_id]]`
		where = `[[turn]].[[workspace_id]] = {:workspaceId} AND [[turn]].[[data_source_id]] != '' AND [[turn]].[[expired_at]] > 0
				AND [[turn]].[[generation]] = [[source]].[[verification_generation]] AND [[source]].[[verified_at]] = ''`
	}
	reads := databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]")
	return `SELECT 'source:' || [[source]].[[id]], ` + reads + `,
				COALESCE((SELECT [[container]].[[block_id]] FROM {{leafen_database_container_sources}} [[membership]]
					JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[id]] = [[membership]].[[container_id]]
					WHERE [[membership]].[[data_source_id]] = [[source]].[[id]] AND [[container]].[[kind]] = 'source'
						AND [[container]].[[page_id]] = ` + reads + `
					ORDER BY [[container]].[[id]] LIMIT 1), ''),
				[[source]].[[id]], [[source]].[[title]], [[source]].[[icon]], [[source]].[[icon_type]], 'database',
				[[page]].[[teamspace_id]], ` + which.verificationColumnsSQL("[[source]]") + `
			FROM ` + from + `
			JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = ` + reads + `
				AND [[page]].[[in_trash]] = FALSE AND [[page]].[[archived_at]] = '' AND [[page]].[[notion_import_staging]] = FALSE
			WHERE ` + where + `
				AND ` + databaseSourceNotTrashedSQL("[[source]].[[id]]")
}

func registerWorkspaceVerifiedPageRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+workspaceVerifiedPagesPath, listWorkspaceVerifiedPages)
}

func listWorkspaceVerifiedPages(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	if _, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead); err != nil {
		return wikiAPIError(event, err, "verified-pages")
	}
	after, err := decodeTextIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWikiInvalid, "Give the nextCursor of the last list, or none to start.")
	}
	// Pages and databases together, newest verification first, a bounded
	// batch looked at each time; the next window goes on from the last one.
	scan := workspaceVerifiedPagesWindow * 4
	rows := []storedVerifiedPage{}
	if err := event.App.DB().NewQuery(`
		SELECT * FROM (` + verifiedPageRowsSQL(verificationKept) + ` UNION ALL ` + verifiedPageRowsSQL(verificationCleared) + `
			UNION ALL ` + verifiedSourceRowsSQL(verificationKept) + ` UNION ALL ` + verifiedSourceRowsSQL(verificationCleared) + `
		)
		WHERE {:afterKey} = '' OR [[verified_at]] < {:afterAt} OR ([[verified_at]] = {:afterAt} AND [[item_key]] > {:afterKey})
		ORDER BY [[verified_at]] DESC, [[item_key]] LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "afterAt": after.At, "afterKey": after.ID, "limit": scan + 1}).All(&rows); err != nil {
		return wikiAPIError(event, err, "verified-pages")
	}
	more := len(rows) > scan
	if more {
		rows = rows[:scan]
	}
	// A page under a page in the trash went there with it, and a database
	// with its page (loadPageTrashEffects): neither is listed.
	listedPages := make([]string, 0, len(rows))
	for _, row := range rows {
		listedPages = append(listedPages, row.PageID)
	}
	trashed, err := loadPageTrashEffects(event.App, listedPages)
	if err != nil {
		return wikiAPIError(event, err, "verified-pages")
	}

	now := time.Now().UTC()
	teamspaces := map[string]*verifiedPageRef{}
	response := verifiedPagesResponse{Items: []verifiedPageItem{}}
	// The data source each listed database is, by its place in the list.
	sources := []string{}
	for index, row := range rows {
		if _, inTrash := trashed[row.PageID]; inTrash {
			continue
		}
		// Only the pages the reader can open, as the rest of settings lists them.
		if _, err := authorizePage(event.App, user.Id, row.PageID, permissionWorkspaceRead); err != nil {
			if isPermissionDenied(err) {
				continue
			}
			return wikiAPIError(event, err, "verified-pages")
		}
		verification, err := loadVerification(event.App, verificationTarget{
			PageID: row.PageID, BlockID: row.BlockID, DataSourceID: row.DataSourceID,
		})
		if err != nil {
			return wikiAPIError(event, err, "verified-pages")
		}
		until, err := time.Parse(time.RFC3339Nano, row.ExpiresAt)
		item := verifiedPageItem{
			PageID: row.PageID, BlockID: row.BlockID, Title: row.Title, Owners: []verifiedPageRef{},
			Icon: row.Icon, IconType: row.IconType, PageKind: row.PageKind, Expired: err == nil && !until.After(now),
			VerifiedBy: verifiedPageRef{ID: row.VerifiedBy},
			VerifiedAt: row.VerifiedAt, ExpiresAt: row.ExpiresAt,
		}
		ancestors, err := mcpPageAncestorIDs(event.App, row.PageID)
		if err != nil {
			return wikiAPIError(event, err, "verified-pages")
		}
		item.AncestorIDs = ancestors
		for _, owner := range verification.Owners {
			item.Owners = append(item.Owners, verifiedPageRef{ID: owner.UserID})
		}
		if row.TeamspaceID != "" {
			teamspace, known := teamspaces[row.TeamspaceID]
			if !known {
				// A teamspace the reader can't see stays unnamed.
				_, stored, _, err := authorizeTeamspace(event.App, user.Id, workspaceID, row.TeamspaceID, false)
				if err == nil {
					teamspace = &verifiedPageRef{ID: stored.ID, Name: stored.Name}
				} else if !errors.Is(err, errTeamspaceNotFound) {
					return wikiAPIError(event, err, "verified-pages")
				}
				teamspaces[row.TeamspaceID] = teamspace
			}
			item.Teamspace = teamspace
		}
		response.Items, sources = append(response.Items, item), append(sources, row.DataSourceID)
		if len(response.Items) == workspaceVerifiedPagesWindow && (index+1 < len(rows) || more) {
			response.NextCursor = encodeTextIDCursor(row.VerifiedAt, row.ItemKey)
			break
		}
	}
	if response.NextCursor == "" && more {
		response.NextCursor = encodeTextIDCursor(rows[len(rows)-1].VerifiedAt, rows[len(rows)-1].ItemKey)
	}
	response.HasMore = response.NextCursor != ""
	named := []*verifiedPageRef{}
	for index := range response.Items {
		item := &response.Items[index]
		named = append(named, &item.VerifiedBy)
		for owner := range item.Owners {
			named = append(named, &item.Owners[owner])
		}
	}
	if err := nameVerificationPeople(event.App, user.Id, workspaceID, nil, named); err != nil {
		return wikiAPIError(event, err, "verified-pages")
	}
	verifiedItemsAsRead(event.App, user.Id, response.Items, sources)
	return event.JSON(http.StatusOK, response)
}

// verifiedItemsAsRead puts the listed pages' titles and databases' names as
// their reader reads them (page_name_mentions.go).
func verifiedItemsAsRead(app core.App, readerID string, items []verifiedPageItem, sources []string) {
	titles, names := map[string]*string{}, map[string]*string{}
	for index := range items {
		if sources[index] != "" {
			names[sources[index]] = &items[index].Title
		} else {
			titles[items[index].PageID] = &items[index].Title
		}
	}
	closer := readerCloser(app, readerID)
	pageTitlesAsReadBy(app, closer, titles, true)
	sourceNamesAsReadBy(app, closer, names)
	plain := make(map[string]string, len(titles))
	for id, title := range titles {
		plain[id] = *title
	}
	spans := titleSpansAsReadFor(app, closer, plain)
	for index := range items {
		if sources[index] == "" {
			items[index].TitleSpans = spans[items[index].PageID]
		}
	}
}
