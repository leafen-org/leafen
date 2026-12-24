package app

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database may show others beside its own sources, in tabs of its own or
// in a dashboard's widgets, and who opens it may not open those. Its page
// shows them there as closed — the tab or the widget by the name it has
// here, saying its database is one they can't open, never that database's
// name nor anything of it — and everything else as it is. A tool that gives
// the database gives it so: its own sources and views and those the account
// opens, and that there are views left out. Before, one closed among them
// refused the whole database (2026-12-22): a member's agent couldn't read a
// database its person works in, and heard a refusal for a change it had
// just made to it, its answer being the database.

// mcpSourceOpens is whether the account reads a data source where it is —
// its page, or its database shared with the person on its own — and the
// connection reaches it.
func mcpSourceOpens(app core.App, authority mcpAuthority, sourcePageID, dataSourceID string) (bool, error) {
	page, err := authorizeSourceReader(app, authority.PrincipalID, sourcePageID, dataSourceID)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return mcpAuthorityReachesPage(app, authority, page.Page), nil
}

// mcpSourceOpensNow is mcpSourceOpens of a data source by its ID, one that
// is gone opening to no one.
func mcpSourceOpensNow(app core.App, authority mcpAuthority, dataSourceID string) (bool, error) {
	source, err := loadMCPDataSourceLocationToRead(app, dataSourceID)
	if errors.Is(err, errMCPScopeDenied) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return mcpSourceOpens(app, authority, source.PageID, source.ID)
}

// errMCPClosedView is a view whose database the account can't open, on a
// page it can.
var errMCPClosedView = mcpDenied("that view shows a database this account can't open, so neither its settings nor its rows are read here: " +
	"someone who can share that database can give access to it")

// mcpClosedViews are the views of a database, its dashboards' widgets among
// them, that show a source left out of it (sources, by ID, those known
// first), by the names they have in this database.
type mcpClosedViews struct {
	sources map[string]bool
	count   int
	names   []string
}

func (closed *mcpClosedViews) shows(dataSourceID string) bool {
	return closed != nil && closed.sources[dataSourceID]
}

func (closed *mcpClosedViews) add(name string) {
	if closed == nil {
		return
	}
	closed.count++
	if name = strings.TrimSpace(name); name != "" {
		closed.names = append(closed.names, fmt.Sprintf("%q", name))
	}
}

// line says the views were left out, as many as the database's page shows
// closed; none while there are none.
func (closed mcpClosedViews) line() []string {
	if closed.count == 0 {
		return nil
	}
	said := "%d views of this database are not here%s, as they show databases this account can't open. " +
		"Someone who can share those can give access."
	if closed.count == 1 {
		said = "%d view of this database is not here%s, as it shows a database this account can't open. " +
			"Someone who can share that one can give access."
	}
	named := ""
	if len(closed.names) > 0 {
		named = " (" + strings.Join(closed.names, ", ") + ")"
	}
	return []string{fmt.Sprintf("Left out: "+said, closed.count, named)}
}

// mcpDatabaseMemberSource is the database that owns one of a database's
// sources, for reading it; opens is false for one it shows from another
// database that the account can't open, or that is gone or in the trash.
func mcpDatabaseMemberSource(
	app core.App, authority mcpAuthority, location mcpDatabaseContainerLocation, member mcpDatabaseContainerMember,
) (source mcpDatabaseContainerLocation, opens bool, err error) {
	source, err = resolveMCPDatabaseContainerSource(app, location, member.DataSourceID)
	if member.SourceContainerID == "" {
		return source, err == nil, err
	}
	// A linked database shows nothing else: why its one can't be read is said.
	if errors.Is(err, errMCPScopeDenied) && location.Kind != databaseContainerKindLinked {
		return source, false, nil
	}
	if err == nil {
		opens, err = mcpSourceOpens(app, authority, source.PageID, source.DataSourceID)
	}
	return source, opens, err
}

// mcpDatabaseFetchedViews are a database's views as fetch gives them, none
// with sourcesOnly, but those of the closed sources, and what is said of
// the views left out.
func mcpDatabaseFetchedViews(
	app core.App, authority mcpAuthority, location mcpDatabaseContainerLocation,
	schemas map[string][]notionMCPDataSourceProperty, closed map[string]bool, sourcesOnly bool,
) ([]mcpFetchedView, []string, error) {
	fetched, left := []mcpFetchedView{}, mcpClosedViews{sources: closed}
	if sourcesOnly && len(closed) == 0 {
		return fetched, nil, nil
	}
	views, err := loadMCPDatabaseContainerViews(app, location)
	if err != nil {
		return nil, nil, err
	}
	for _, view := range views {
		if left.shows(view.DataSourceID) {
			left.add(view.Name)
			continue
		}
		config, err := mcpFetchedViewConfig(app, authority, view, view.DataSourceID, schemas[view.DataSourceID], &left)
		if err != nil {
			return nil, nil, err
		}
		if !sourcesOnly {
			fetched = append(fetched, mcpFetchedView{URL: mcpViewURLPrefix + view.ID, Config: config})
		}
	}
	return fetched, left.line(), nil
}

// mcpViewSourceClosed refuses a view whose data source the account can't
// read, on a page it can.
func mcpViewSourceClosed(app core.App, authority mcpAuthority, source mcpDataSourceLocation) error {
	if !mcpAuthorityReachesPageID(app, authority, source.PageID) {
		return errMCPOutsideTokenPages
	}
	if opens, err := mcpSourceOpens(app, authority, source.PageID, source.ID); err != nil || !opens {
		return cmp.Or(err, errMCPClosedView)
	}
	return nil
}

// withoutClosed is what a version of a page holds by data source, for one of
// its databases, but what another database closed to the reader now has
// there — its views name its columns —, as the page's own versions leave it
// out (page_history_linked_source_access.go); it names a linked database.
func (state *mcpVersionDatabaseState) withoutClosed(
	app core.App, authority mcpAuthority, database *mcpHistoryDatabase, held map[string]pageHistoryDatabaseState,
) (map[string]pageHistoryDatabaseState, error) {
	if database.Inline && len(database.SourceIDs) == 0 {
		var err error
		if state.Name, err = mcpVersionLinkedName(app, authority, database.ContainerID, state.Name); err != nil {
			return nil, err
		}
	}
	shown := maps.Clone(held)
	for sourceID, source := range held {
		if _, own := state.source(sourceID); own || len(source.Views) == 0 {
			continue
		}
		if opens, err := mcpSourceOpensNow(app, authority, sourceID); err != nil {
			return nil, err
		} else if !opens {
			delete(shown, sourceID)
		}
	}
	return shown, nil
}

// mcpVersionLinkedName is what a version calls a linked database, the data
// source it shows: nothing where that one is closed to the reader now, and
// name where it shows none.
func mcpVersionLinkedName(app core.App, authority mcpAuthority, containerID, name string) (string, error) {
	members, err := loadMCPDatabaseContainerMemberships(app, containerID)
	// dropped read: names only; unread, the database goes by its own name
	if err != nil || len(members) == 0 {
		return name, nil
	}
	if opens, err := mcpSourceOpensNow(app, authority, members[0].DataSourceID); err != nil || !opens {
		return "", err
	}
	title := ""
	// dropped read: words only; unread, it goes unnamed
	_, _ = queryRow(app.DB().NewQuery(`SELECT [[title]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": members[0].DataSourceID}), &title)
	return title, nil
}
