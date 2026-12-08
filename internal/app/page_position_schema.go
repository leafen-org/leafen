package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const pagePositionIndex = "idx_leafen_pages_workspace_parent_position"

// firstPageSiblingPosition is a place before every page under the parent.
func firstPageSiblingPosition(app core.App, workspaceID string, parentID string) (float64, error) {
	var position float64
	err := app.DB().NewQuery(`
		SELECT COALESCE(MIN([[position]]), 1) - 1
		FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId} AND [[parent_id]] = {:parentId}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "parentId": parentID}).Row(&position)
	return position, err
}

func nextPageSiblingPosition(app core.App, workspaceID string, parentID string) (float64, error) {
	var position float64
	err := app.DB().NewQuery(`
		SELECT COALESCE(MAX([[position]]), 0) + 1
		FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId} AND [[parent_id]] = {:parentId}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "parentId": parentID}).Row(&position)
	return position, err
}

// newPagePlace is where a new top-level page goes other than the top.
type newPagePlace struct {
	// AtEnd puts it last, as Notion's sidebar "새 페이지" shortcut puts its
	// page at the end of the private pages (seen 2026-11-30 in Chrome, two
	// tabs at two times), where its "새로 › 페이지" puts one at their top,
	// and its add window what it makes at the end of the teamspace or the
	// private pages picked (seen 2026-12-08).
	AtEnd bool
	// After is a top-level page the same request made just before it — an
	// import's several files, an agent's several pages —, which it follows,
	// so they keep the order asked rather than each going above the last.
	After string
}

// newPageSiblingPosition is where every way of making a page puts it among
// its siblings: a sub-page last among its parent's, as its block goes at the
// end of the parent's body (Notion's sub-page "+" and public API do the same,
// seen 2026-11-30); a top-level page at the top of the private pages or of
// its teamspace's, as Notion puts one made by the private pages' "+", by
// "새로 › 페이지" and by an import (seen 2026-11-30 in Chrome, two tabs at
// two times, in a section ordered by hand), unless place says otherwise.
func newPageSiblingPosition(app core.App, workspaceID string, parentID string, place newPagePlace) (float64, error) {
	if parentID != "" || place.AtEnd {
		return nextPageSiblingPosition(app, workspaceID, parentID)
	}
	if place.After != "" {
		var after sql.NullFloat64
		err := app.DB().NewQuery(`
			SELECT [[position]] FROM {{leafen_pages}}
			WHERE [[id]] = {:id} AND [[workspace]] = {:workspaceId} AND [[parent_id]] = ''
		`).Bind(dbx.Params{"id": place.After, "workspaceId": workspaceID}).Row(&after)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
		if after.Valid {
			return pageSiblingPositionAfter(app, workspaceID, "", after.Float64)
		}
	}
	return firstPageSiblingPosition(app, workspaceID, "")
}

// pageSiblingPositionAfter is a place right after a page among its siblings:
// halfway to the next one, or one past it when it is the last.
func pageSiblingPositionAfter(app core.App, workspaceID string, parentID string, position float64) (float64, error) {
	var next sql.NullFloat64
	err := app.DB().NewQuery(`
		SELECT MIN([[position]]) FROM {{leafen_pages}}
		WHERE [[workspace]] = {:workspaceId} AND [[parent_id]] = {:parentId} AND [[position]] > {:position}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "parentId": parentID, "position": position}).Row(&next)
	if err != nil || !next.Valid {
		return position + 1, err
	}
	return position + (next.Float64-position)/2, nil
}
