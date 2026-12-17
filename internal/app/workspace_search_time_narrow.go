package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A time sort kept to chosen pages, teamspaces or people walks only the plain
// pages the filter keeps — inside the chosen pages, in the chosen teamspaces,
// made or last edited by the chosen people — each asked by the filter's own
// rule as the walk reads it, and keeps of the matches it ranks whole only
// those the filter keeps, read at once; the filter still decides each match
// after (applyWorkspaceSearchFilter). Handed every match to check a batch at
// a time, a common word kept to one small place read the places of most of a
// workspace's matches, a batch after another over many calls: past twenty
// seconds on a small server at thirty thousand pages (2026-12-13).

// workspaceSearchTimeNarrowing is what a time sort's walk keeps to of a
// filter, as SQL over the page record aliased page, with its values.
type workspaceSearchTimeNarrowing struct {
	sql    string
	params dbx.Params
}

// newWorkspaceSearchTimeNarrowing reads what the walk keeps to of a filter:
// nothing when it keeps to no pages, teamspaces or people. A page's maker
// and last editor are those its search facts read
// (loadWorkspaceSearchCandidateFacts), its place the page and those above it
// as loadWorkspaceSearchPlaces reads them.
func newWorkspaceSearchTimeNarrowing(filter workspaceSearchFilter) (workspaceSearchTimeNarrowing, error) {
	narrowing := workspaceSearchTimeNarrowing{params: dbx.Params{}}
	for _, kept := range []struct {
		name   string
		values []string
		sql    string
	}{
		{"narrowMakers", filter.CreatedBy, keptCreatedBySQL("[[page]].[[id]]", "[[page]]") + ` IN `},
		{"narrowEditors", filter.EditedBy, keptLastEditedBySQL("[[page]].[[id]]", keptPageUpdatedSQL("[[page]]"), "[[page]]") + ` IN `},
		{"narrowIn", filter.In, `EXISTS (` + workspaceSearchTimePlaceSQL + ` SELECT 1 FROM [[narrow_place]] WHERE [[narrow_place]].[[page_id]] IN `},
		{"narrowTeamspaces", filter.Teamspaces, `EXISTS (` + workspaceSearchTimePlaceSQL + ` SELECT 1 FROM [[narrow_place]]
			JOIN {{leafen_pages}} [[narrow_held]] ON [[narrow_held]].[[id]] = [[narrow_place]].[[page_id]]
			WHERE [[narrow_held]].[[teamspace_id]] IN `},
	} {
		if len(kept.values) == 0 {
			continue
		}
		encoded, err := json.Marshal(kept.values)
		if err != nil {
			return narrowing, err
		}
		narrowing.params[kept.name] = string(encoded)
		closing := ""
		if kept.name == "narrowIn" || kept.name == "narrowTeamspaces" {
			closing = ")"
		}
		narrowing.sql += ` AND ` + kept.sql + `(SELECT [[value]] FROM json_each({:` + kept.name + `}))` + closing
	}
	return narrowing, nil
}

// workspaceSearchTimePlaceSQL is the page aliased page and the pages above
// it, however deep, each once: its place as a search's filter reads it.
var workspaceSearchTimePlaceSQL = `WITH RECURSIVE [[narrow_place]]([[page_id]]) AS (
		SELECT [[page]].[[id]]
		UNION
		SELECT ` + pageAncestryParentSQL("[[narrow_page]]") + ` FROM [[narrow_place]]
		JOIN {{leafen_pages}} [[narrow_page]] ON [[narrow_page]].[[id]] = [[narrow_place]].[[page_id]]
		WHERE ` + pageAncestryParentSQL("[[narrow_page]]") + ` != ''
	)`

// narrowed keeps, of the matches a time sort ranks whole, those its filter
// keeps by their pages, teamspaces and people, read at once.
func (narrowing workspaceSearchTimeNarrowing) narrowed(
	app core.App, filter workspaceSearchFilter, ranked []workspaceSearchCandidate,
) ([]workspaceSearchCandidate, error) {
	if narrowing.sql == "" {
		return ranked, nil
	}
	return applyWorkspaceSearchFilter(app, workspaceSearchFilter{
		CreatedBy: filter.CreatedBy, EditedBy: filter.EditedBy, Teamspaces: filter.Teamspaces, In: filter.In,
		Content: workspaceSearchContentAll, Sort: filter.Sort,
	}, ranked)
}
