package app

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpRecentVisit is one of the person's visits the recent pages list: a
// page's, or a database's that a page's body holds, opened alone (HolderID,
// database_visits.go).
type mcpRecentVisit struct {
	ID        string
	HolderID  string
	VisitedAt time.Time
}

// mcpRecentVisits are the person's visits in the workspaces the connection
// reaches, newest first, as the screen's "최근" lists them: the pages' and,
// among them by when, the databases pages' bodies hold that the person
// opened alone, which the screen's lists show too (withDatabaseVisits).
func mcpRecentVisits(ctx context.Context, authority mcpAuthority) ([]mcpRecentVisit, error) {
	visits := []mcpRecentVisit{}
	visitedAt := func(value string) time.Time {
		at, _ := time.Parse(time.RFC3339Nano, value)
		return at
	}
	for _, workspaceID := range authority.WorkspaceIDs {
		result, err := mcpNativeCall(ctx, "GET", "/workspaces/"+workspaceID+"/page-visits", "", nil)
		if err != nil {
			return nil, err
		}
		if mcpNativeRefusal(result) != nil {
			continue
		}
		listed := pageVisitsWire{}
		if encoded, err := json.Marshal(result.Body); err != nil || json.Unmarshal(encoded, &listed) != nil {
			return nil, failedBecause(errMCPToolFailed, err)
		}
		for _, visit := range listed.Visits {
			visits = append(visits, mcpRecentVisit{ID: visit.PageID, VisitedAt: visitedAt(visit.VisitedAt)})
		}
		for _, visit := range listed.Databases {
			visits = append(visits, mcpRecentVisit{ID: visit.Database.ContainerID, HolderID: visit.Database.PageID, VisitedAt: visitedAt(visit.VisitedAt)})
		}
	}
	slices.SortStableFunc(visits, func(a, b mcpRecentVisit) int { return b.VisitedAt.Compare(a.VisitedAt) })
	return visits, nil
}

// mcpRecentVisitItem is a visit as the recent pages list it: its page, or a
// database opened alone as a favorite one is listed, while its page is one
// the connection may read (listMCPFavoritePages).
func mcpRecentVisitItem(app core.App, authority mcpAuthority, visit mcpRecentVisit) (notionMCPPageListItem, bool) {
	if visit.HolderID == "" {
		item, _, readable := mcpListedPage(app, authority, visit.ID)
		return item, readable
	}
	if _, _, readable := mcpListedPage(app, authority, visit.HolderID); !readable || !mcpDatabaseContainerExists(app, visit.ID) {
		return notionMCPPageListItem{}, false
	}
	return mcpListedDatabase(app, authority, visit.HolderID, visit.ID), true
}
