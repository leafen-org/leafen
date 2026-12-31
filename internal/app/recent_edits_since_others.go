package app

import (
	"cmp"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page the reader edited stays in Home's "최근 편집" once someone else
// edits it too, where the reader's own edit puts it (2026-12-31: the list held
// the pages edited last by the reader alone, so the notes everyone writes in
// were the first to go from it). A page keeps only its last editor; when each
// person edited it is kept in leafen_page_interactions. A value written to a
// database's page is kept there as an edit of the page holding the database;
// which page it was is in the version that change left of the holding page.

const (
	// recentEditsAtOnce is how many of the pages the reader edited are looked
	// up at once for the ones someone else edited since.
	recentEditsAtOnce = 500
	// recentEditsHolderChanges bounds the reader's changes to databases
	// looked at for the pages they wrote, read so many at once.
	recentEditsHolderChanges  = 200
	recentEditsVersionsAtOnce = 25
	// recentEditsMomentBefore is how long before a change was kept its
	// versions may have been made: a large one takes a while to write.
	recentEditsMomentBefore = 60_000
	// recentEditsClockSlack is how far the times one change writes may fall
	// apart: each is read as it is written.
	recentEditsClockSlack = 2_000
	// recentEditsTypingMinute: typing in a body is kept once a minute, at the
	// minute's start (persistYgoUpdates), and no other edit falls on one but
	// by chance.
	recentEditsTypingMinute = 60_000
)

// recentEditedPage is a page the reader edited, and when they last did.
type recentEditedPage struct {
	PageID string `db:"page_id" json:"page"`
	At     int64  `db:"edited_at" json:"at"`
	Holder bool   `db:"holder" json:"-"`
}

// recentEditsSinceOthers reads the pages of a workspace the reader edited
// and someone else edited after them, newest by the reader's own edit first,
// out of the trash: each as recentEditColumns reads it, with that edit's time.
func recentEditsSinceOthers(app core.App, workspaceID, userID string) ([]recentEditRow, error) {
	edited, err := recentEditedPages(app, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	found := []recentEditRow{}
	for from := 0; from < len(edited) && len(found) < recentEditsLooked; from += recentEditsAtOnce {
		encoded, err := json.Marshal(edited[from:min(from+recentEditsAtOnce, len(edited))])
		if err != nil {
			return nil, err
		}
		rows := []recentEditRow{}
		if err := app.DB().Select(append(recentEditColumns(), "[[mine]].[[at]] AS [[edited_at]]")...).
			From("(SELECT json_extract([[value]], '$.page') AS [[page]], json_extract([[value]], '$.at') AS [[at]] FROM json_each({:edited})) AS mine").
			// From those pages on: SQLite went through the workspace's every
			// page for each of them.
			Join("CROSS JOIN", "leafen_pages", dbx.NewExp("[[leafen_pages.id]] = [[mine.page]]")).
			Where(dbx.NewExp(`[[leafen_pages.workspace]] = {:workspaceId} AND [[leafen_pages.last_edited_by]] != {:userId}
				AND [[leafen_pages.in_trash]] = FALSE AND [[leafen_pages.notion_import_staging]] = FALSE
				AND unixepoch([[leafen_pages.updated]], 'subsec') * 1000 >= [[mine.at]] - {:slack}`,
				// A change that left the page's last edited time where it was
				// was no edit of it: a relation mirrored, a discussion's mark.
				dbx.Params{"edited": string(encoded), "workspaceId": workspaceID, "userId": userID, "slack": recentEditsClockSlack})).
			All(&rows); err != nil {
			return nil, err
		}
		found = append(found, rows...)
	}
	return found, nil
}

// recentEditedPages are the pages the reader edited in a workspace, newest
// first. A page holding a database whose pages alone they wrote is none of them.
func recentEditedPages(app core.App, workspaceID, userID string) ([]recentEditedPage, error) {
	params := dbx.Params{"workspaceId": workspaceID, "userId": userID}
	pages := []recentEditedPage{}
	// Each page once, from one to the next by the index, rather than every
	// minute a person ever typed in.
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[edited]]([[type]], [[page_id]]) AS (
			SELECT [[types]].[[value]], (SELECT MIN([[first]].[[page_id]]) FROM {{leafen_page_interactions}} [[first]]
				INDEXED BY [[idx_leafen_page_interactions_member_pages]]
				WHERE [[first]].[[workspace_id]] = {:workspaceId} AND [[first]].[[user_id]] = {:userId}
					AND [[first]].[[interaction_type]] = [[types]].[[value]])
			FROM json_each('["` + pageInteractionCreated + `","` + pageInteractionEdited + `"]') [[types]]
			UNION ALL
			SELECT [[edited]].[[type]], (SELECT MIN([[next]].[[page_id]]) FROM {{leafen_page_interactions}} [[next]]
				INDEXED BY [[idx_leafen_page_interactions_member_pages]]
				WHERE [[next]].[[workspace_id]] = {:workspaceId} AND [[next]].[[user_id]] = {:userId}
					AND [[next]].[[interaction_type]] = [[edited]].[[type]] AND [[next]].[[page_id]] > [[edited]].[[page_id]])
			FROM [[edited]] WHERE [[edited]].[[page_id]] IS NOT NULL
		)
		SELECT [[edited]].[[page_id]], (SELECT MAX([[last]].[[occurred_at]]) FROM {{leafen_page_interactions}} [[last]]
				INDEXED BY [[idx_leafen_page_interactions_member_pages]]
				WHERE [[last]].[[workspace_id]] = {:workspaceId} AND [[last]].[[user_id]] = {:userId}
					AND [[last]].[[interaction_type]] = [[edited]].[[type]] AND [[last]].[[page_id]] = [[edited]].[[page_id]]) AS [[edited_at]],
			[[edited]].[[type]] = '` + pageInteractionEdited + `'
				AND EXISTS (SELECT 1 FROM {{leafen_data_sources}} [[source]] WHERE [[source]].[[page_id]] = [[edited]].[[page_id]]) AS [[holder]]
		FROM [[edited]] WHERE [[edited]].[[page_id]] IS NOT NULL
	`).Bind(params).All(&pages); err != nil {
		return nil, err
	}
	holders, typed := []string{}, []recentEditedPage{}
	edited := make([]recentEditedPage, 0, len(pages))
	for _, page := range pages {
		switch {
		case page.Holder:
			holders = append(holders, page.PageID)
		case page.At%recentEditsTypingMinute == 0:
			typed = append(typed, page)
		default:
			edited = append(edited, page)
		}
	}
	changed, typedHolders, err := recentEditsOfHolders(app, workspaceID, userID, holders)
	if err != nil {
		return nil, err
	}
	written, err := recentTypingTimes(app, workspaceID, userID, append(typed, typedHolders...))
	if err != nil {
		return nil, err
	}
	edited = append(append(edited, changed...), written...)
	sortRecentEditedPages(edited)
	seen := make(map[string]bool, len(edited))
	return slices.DeleteFunc(edited, func(page recentEditedPage) bool {
		listed := seen[page.PageID]
		seen[page.PageID] = true
		return listed
	}), nil
}

func sortRecentEditedPages(pages []recentEditedPage) {
	slices.SortStableFunc(pages, func(left, right recentEditedPage) int {
		return cmp.Or(cmp.Compare(right.At, left.At), cmp.Compare(left.PageID, right.PageID))
	})
}

// recentTypingTimes gives the newest pages the reader typed in when in its
// minute they last did, by the version it left: pages typed in within one
// minute stood in no order.
func recentTypingTimes(app core.App, workspaceID, userID string, typed []recentEditedPage) ([]recentEditedPage, error) {
	if len(typed) == 0 {
		return typed, nil
	}
	sortRecentEditedPages(typed)
	newest := typed[:min(recentEditsAtOnce, len(typed))]
	encoded, err := json.Marshal(newest)
	if err != nil {
		return nil, err
	}
	timed := []recentEditedPage{}
	if err := app.DB().NewQuery(`
		SELECT [[typed]].[[page_id]], COALESCE((SELECT MAX([[own]].[[created_at]]) FROM {{leafen_page_history_versions}} [[own]]
			INDEXED BY [[idx_leafen_page_history_versions_workspace_time]]
			WHERE [[own]].[[workspace_id]] = {:workspaceId} AND [[own]].[[actor_id]] = {:userId} AND [[own]].[[page_id]] = [[typed]].[[page_id]]
				AND [[own]].[[created_at]] >= [[typed]].[[at]] AND [[own]].[[created_at]] < [[typed]].[[at]] + {:minute}), [[typed]].[[at]]) AS [[edited_at]]
		FROM (SELECT json_extract([[value]], '$.page') AS [[page_id]], json_extract([[value]], '$.at') AS [[at]] FROM json_each({:typed})) [[typed]]
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "userId": userID, "typed": string(encoded), "minute": recentEditsTypingMinute,
	}).All(&timed); err != nil {
		return nil, err
	}
	return append(timed, typed[len(newest):]...), nil
}

// recentEditsOfHolders reads the reader's last changes to the pages holding
// databases: the pages each wrote or made there, and the page itself where
// the change edited it. The ones they typed in are apart, by the minute.
func recentEditsOfHolders(app core.App, workspaceID, userID string, holders []string) (edited, typed []recentEditedPage, err error) {
	if len(holders) == 0 {
		return nil, nil, nil
	}
	encoded, err := json.Marshal(holders)
	if err != nil {
		return nil, nil, err
	}
	changes := []recentEditedPage{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[occurred_at]] AS [[edited_at]]
		FROM {{leafen_page_interactions}} INDEXED BY [[idx_leafen_page_interactions_member_window]]
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId} AND [[interaction_type]] = '` + pageInteractionEdited + `'
			AND [[page_id]] IN (SELECT [[value]] FROM json_each({:holders}))
		ORDER BY [[occurred_at]] DESC, [[event_id]] DESC LIMIT {:changes}
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "userId": userID, "holders": string(encoded), "changes": recentEditsHolderChanges,
	}).All(&changes); err != nil {
		return nil, nil, err
	}
	// The times to look for their versions in, newest first, each looked in once.
	type span struct {
		From int64 `json:"from"`
		To   int64 `json:"to"`
	}
	spans := []span{}
	for _, change := range changes {
		if change.At%recentEditsTypingMinute == 0 {
			typed = append(typed, change)
			continue
		}
		looked := span{From: change.At - recentEditsMomentBefore, To: change.At + recentEditsClockSlack}
		if last := len(spans) - 1; last >= 0 && looked.To >= spans[last].From {
			spans[last].From = looked.From
			continue
		}
		spans = append(spans, looked)
	}
	within, err := json.Marshal(spans)
	if err != nil {
		return nil, nil, err
	}
	versions := []recentHolderVersion{}
	if err := app.DB().NewQuery(`
		SELECT [[version]].[[page_id]], [[version]].[[version_cursor]], [[version]].[[source]], [[version]].[[created_at]],
			[[page]].[[kind]] = '` + pageKindDatabase + `' AS [[database]]
		FROM (SELECT json_extract([[value]], '$.from') AS [[from]], json_extract([[value]], '$.to') AS [[to]] FROM json_each({:spans})) [[span]]
		CROSS JOIN {{leafen_page_history_versions}} [[version]] INDEXED BY [[idx_leafen_page_history_versions_workspace_time]]
			ON [[version]].[[workspace_id]] = {:workspaceId} AND [[version]].[[created_at]] BETWEEN [[span]].[[from]] AND [[span]].[[to]]
				AND [[version]].[[actor_id]] = {:userId}
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[version]].[[page_id]]
		WHERE [[version]].[[page_id]] IN (SELECT [[value]] FROM json_each({:holders}))
			AND [[version]].[[source]] IN ({:graph}, {:words}, {:page}, {:metadata}, {:restore})
		ORDER BY [[version]].[[created_at]] DESC, [[version]].[[version_cursor]] DESC LIMIT {:changes}
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "userId": userID, "holders": string(encoded), "spans": string(within), "changes": recentEditsHolderChanges,
		"graph": pageHistoryEventGraph, "words": pageHistoryEventCollaboration, "page": pageHistoryEventPage,
		"metadata": pageHistoryEventMetadata, "restore": pageHistoryEventRestore,
	}).All(&versions); err != nil {
		return nil, nil, err
	}
	found := map[string]bool{}
	for from := 0; from < len(versions) && len(found) < recentEditsLooked; from += recentEditsVersionsAtOnce {
		read, err := recentEditsOfVersions(app, versions[from:min(from+recentEditsVersionsAtOnce, len(versions))])
		if err != nil {
			return nil, nil, err
		}
		for _, page := range read {
			found[page.PageID] = true
		}
		edited = append(edited, read...)
	}
	return edited, typed, nil
}

// recentHolderVersion is a version the reader's change left of a page
// holding a database, which is a database's own page or one it is put in.
type recentHolderVersion struct {
	PageID    string `db:"page_id" json:"page"`
	Cursor    int64  `db:"version_cursor" json:"cursor"`
	Source    string `db:"source" json:"-"`
	CreatedAt int64  `db:"created_at" json:"-"`
	Database  bool   `db:"database" json:"-"`
}

// recentEditsOfVersions are the pages the versions' changes edited, as
// noteGraphPageEdited counts them: the page for its own words, blocks, title
// or look, or on a database's own page for what the database is and a page
// added; and the pages of its databases the change wrote or made.
func recentEditsOfVersions(app core.App, versions []recentHolderVersion) ([]recentEditedPage, error) {
	encoded, err := json.Marshal(versions)
	if err != nil {
		return nil, err
	}
	stored := []struct {
		PageID  string `db:"page_id"`
		Cursor  int64  `db:"version_cursor"`
		Payload []byte `db:"payload"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[event]].[[page_id]], [[event]].[[version_cursor]], [[event]].[[payload]]
		FROM json_each({:versions}) [[named]] CROSS JOIN {{leafen_page_history_events}} [[event]]
			ON [[event]].[[page_id]] = json_extract([[named]].[[value]], '$.page') AND [[event]].[[version_cursor]] = json_extract([[named]].[[value]], '$.cursor')
		WHERE [[event]].[[kind]] = {:graph}
	`).Bind(dbx.Params{"versions": string(encoded), "graph": pageHistoryEventGraph}).All(&stored); err != nil {
		return nil, err
	}
	payloads := map[recentHolderVersion][]byte{}
	for _, event := range stored {
		payloads[recentHolderVersion{PageID: event.PageID, Cursor: event.Cursor}] = event.Payload
	}
	edited := []recentEditedPage{}
	for _, version := range versions {
		own := version.Source != pageHistoryEventGraph
		if payload := payloads[recentHolderVersion{PageID: version.PageID, Cursor: version.Cursor}]; !own && len(payload) > 0 {
			raw, err := unpackPageHistory(payload)
			if err != nil {
				return nil, err
			}
			change := struct {
				Blocks    []struct{}          `json:"graphDeltas"`
				Texts     []struct{}          `json:"textDeltas"`
				Databases map[string]struct{} `json:"databases"`
				Rows      []struct {
					ID        string `json:"id"`
					Change    string `json:"change"`
					KeepsEdit bool   `json:"keepsEdit"`
				} `json:"rows"`
				KeepsEdits bool `json:"keepsEdits"`
			}{}
			if err := json.Unmarshal(raw, &change); err != nil {
				return nil, err
			}
			own = len(change.Blocks) > 0 || len(change.Texts) > 0 || version.Database && len(change.Databases) > 0 && !change.KeepsEdits
			for _, row := range change.Rows {
				// A row sent to the trash or back keeps its last edit, and so does
				// one a relation set on another reached.
				edits := row.Change == pageHistoryChangeRowAdded || row.Change == pageHistoryChangeRowEdited
				if !edits || row.KeepsEdit || change.KeepsEdits {
					continue
				}
				edited = append(edited, recentEditedPage{PageID: row.ID, At: version.CreatedAt})
				own = own || version.Database && row.Change == pageHistoryChangeRowAdded
			}
		}
		if own {
			edited = append(edited, recentEditedPage{PageID: version.PageID, At: version.CreatedAt})
		}
	}
	return edited, nil
}
