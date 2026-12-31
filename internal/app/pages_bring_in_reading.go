package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/meant"
)

// A page, a database or a workspace someone lets other Leafens take is read
// as an export of theirs is (workspace_export_inventory.go), whole, in one
// go, at one moment of the database — on a connection that can't write to
// it: opened read-only, not told to only read, which a statement could turn
// off (database_sql_query_connection.go). What an export keeps of how far down
// it has come, a table a job's turns write, is here a table of the connection's
// own by the same name, which the walk writes and finds before the database's
// and which goes with the reading. So nothing of it is left behind by a server
// that stops, and no one's writing waits for it.
//
// What goes is what the sharer reads or, of a page on the web that gives what
// it is now (bringin.Packing.Public), what of that a visitor sees at that
// moment, by what decides a visitor's copy of it
// (page_duplication_site_reader.go): the pages the site shows, the items its
// views list, the properties visitors are shown. Whether the site lets its
// visitors duplicate the page is another switch, and says nothing here.

const (
	takenPagesJobID = "take"
	// takenPagesAtOnce is how many are read at once: the database's log keeps
	// what is written since each began (workspace_export_moment.go).
	takenPagesAtOnce = 2
	// takenWalkStep is how many pages a step of the walk looks at: each begins
	// again at the first item of a database, and there is no turn to end.
	takenWalkStep = 64 << 10
)

var takenPagesPlaces = make(chan struct{}, takenPagesAtOnce)

// takenPages is what is shared as it is read.
type takenPages struct {
	ctx context.Context
	// server is the running one, whose files are read, and app the database at
	// the moment read.
	server, app core.App
	job         storedJob
	payload     workspaceExportJobPayload
	scope       workspaceExportScopeAuthorization
	// site names the site whose visitor it is read as, as a visitor's copy of it
	// does; none for what is read as the sharer reads it.
	site      storedPageDuplicationJob
	access    *workspaceExportArchiveAccess
	shapeOnly bool
	title     string
}

func (taken *takenPages) published() bool { return taken.site.SourcePublicLinkID != "" }

func (taken *takenPages) workspaceID() string { return taken.scope.Workspace.WorkspaceID }

// readTakenPages reads something of the pages someone shares, refusing one
// they may not and, with public, one no visitor sees.
func readTakenPages(ctx context.Context, by account.Identity, thing bringin.Thing, shapeOnly, public bool, read func(*takenPages) error) error {
	server, workspaceID, scope, err := sharedPages(thing)
	if err != nil {
		return err
	}
	select {
	case takenPagesPlaces <- struct{}{}:
		defer func() { <-takenPagesPlaces }()
	case <-ctx.Done():
		return ctx.Err()
	}
	// What its open pages were typed a moment ago, too.
	storeWorkspaceRoomsTyping(ctx, server, workspaceID)
	return inTakenPagesMoment(ctx, server, func(app core.App) error {
		taken := newTakenPages(ctx, server, app, by, workspaceID, scope)
		taken.shapeOnly = shapeOnly
		if err := taken.allowed(by.UserID); err != nil {
			return err
		}
		if err := taken.readsAs(by.UserID, public); err != nil {
			return err
		}
		if err := taken.walk(); err != nil {
			return err
		}
		return read(taken)
	})
}

func newTakenPages(ctx context.Context, server, app core.App, by account.Identity, workspaceID string, scope workspaceExportScope) *takenPages {
	taken := &takenPages{ctx: ctx, server: server, app: app,
		job: storedJob{ID: takenPagesJobID, Owner: by.UserID, WorkspaceID: workspaceID, Kind: workspaceExportJobKind},
		payload: workspaceExportJobPayload{Scope: scope, Format: workspaceExportFormatPageNativeArchive, Shared: true,
			Options: workspaceExportOptions{IncludeFiles: true}}}
	if scope.Kind == workspaceExportScopeWorkspace {
		taken.payload.Format = workspaceExportFormatNativeArchive
	}
	return taken
}

// sharedPages finds what is shared on the running server.
func sharedPages(thing bringin.Thing) (core.App, string, workspaceExportScope, error) {
	running := sealingServer.Load()
	if running == nil {
		return nil, "", workspaceExportScope{}, errors.New("the server's data folder isn't open yet")
	}
	workspaceID, scope, err := takenPagesScope(*running, thing)
	return *running, workspaceID, scope, err
}

// takenPagesScope is what a shared thing is of, as an export names it, and
// its workspace: a page; a database by its page, its block or its own ID; or a
// workspace.
func takenPagesScope(app core.App, thing bringin.Thing) (string, workspaceExportScope, error) {
	none := &bringin.Refusal{Code: errorCodePageNotFound, Why: meant.PagesSharesNone}
	if thing.Kind == bringin.KindWorkspace {
		var there bool
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_workspaces}} WHERE [[id]] = {:id})`).
			Bind(dbx.Params{"id": thing.ID}).Row(&there); err != nil {
			return "", workspaceExportScope{}, err
		}
		if !there {
			return "", workspaceExportScope{}, none
		}
		return thing.ID, workspaceExportScope{Kind: workspaceExportScopeWorkspace}, nil
	}
	var found struct {
		Workspace string `db:"workspace"`
		SourceID  string `db:"source_id"`
	}
	err := app.DB().NewQuery(`
		SELECT [[workspace]], '' AS [[source_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}
		UNION ALL SELECT [[workspace_id]], [[id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}
		UNION ALL SELECT * FROM (SELECT [[container]].[[workspace_id]], [[membership]].[[data_source_id]] FROM {{leafen_database_containers}} [[container]]
			JOIN {{leafen_database_container_sources}} [[membership]] ON [[membership]].[[container_id]] = [[container]].[[id]]
				AND [[membership]].[[source_container_id]] = ''
			WHERE [[container]].[[id]] = {:id} AND [[container]].[[kind]] = 'source' ORDER BY [[membership]].[[position]] LIMIT 1)
		LIMIT 1
	`).Bind(dbx.Params{"id": thing.ID}).One(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workspaceExportScope{}, none
	}
	if err != nil {
		return "", workspaceExportScope{}, err
	}
	if found.SourceID != "" {
		return found.Workspace, workspaceExportScope{Kind: workspaceExportScopeDatabase, TargetID: found.SourceID}, nil
	}
	return found.Workspace, workspaceExportScope{Kind: workspaceExportScopePage, TargetID: thing.ID}, nil
}

// inTakenPagesMoment has fn read the database as it stands now.
func inTakenPagesMoment(ctx context.Context, server core.App, fn func(core.App) error) error {
	path := filepath.Join(server.DataDir(), dataDatabaseFile)
	opened, err := datafiles.OpenDatabase("file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?mode=ro" +
		"&_pragma=busy_timeout(" + strconv.FormatInt(sqliteBusyTimeout.Milliseconds(), 10) + ")&_pragma=temp_store(MEMORY)" +
		"&_pragma=cache_size(-" + strconv.FormatInt(sqlitePageCacheKiB(), 10) + ")" +
		"&_pragma=mmap_size(" + strconv.FormatInt(sqliteMemoryMap(), 10) + ")&_defensive=1")
	if err != nil {
		return err
	}
	defer opened.Close()
	opened.SetMaxOpenConns(1)
	db := dbx.NewFromDB(opened, "sqlite")
	if logged, ok := server.ConcurrentDB().(*dbx.DB); ok {
		db.QueryLogFunc, db.ExecLogFunc = logged.QueryLogFunc, logged.ExecLogFunc
	}
	began, err := opened.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer began.Rollback()
	app := &readSnapshotApp{App: server, tx: db.Wrap(began), identities: newNotionDeferredIdentities()}
	// The walk's table is the database's own, whatever a later version makes of it.
	made := ""
	if err := app.DB().NewQuery(`SELECT [[sql]] FROM {{sqlite_master}} WHERE [[type]] = 'table' AND [[name]] = {:name}`).
		Bind(dbx.Params{"name": workspaceExportScopePagesTable}).Row(&made); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(strings.Replace(made, "CREATE TABLE", "CREATE TEMP TABLE", 1)).Execute(); err != nil {
		return err
	}
	return fn(app)
}

// allowed refuses someone who may not share it so: one who may not publish the
// page, or the workspace's owner alone for the whole of it, and what the
// organization or the page's teamspace keeps from the web or from exports.
func (taken *takenPages) allowed(by string) error {
	var err error
	if taken.scope, err = authorizeWorkspaceExportScope(taken.app, by, taken.job.WorkspaceID, taken.payload.Scope); err == nil && taken.scope.PageID != "" {
		// It is shared as it is published to the web.
		_, err = authorizePublicMutationManager(taken.app, by, taken.scope.PageID)
	}
	if isPermissionDenied(err) || errors.Is(err, errPublicMutationNotFound) {
		if pageAccessHeld(err) != "" {
			return err
		}
		if opens, readErr := taken.opens(by); readErr != nil {
			return readErr
		} else if !opens {
			return &bringin.Refusal{Code: errorCodePageNotFound, Why: meant.PagesSharesNone}
		}
		why := meant.PagesSharesManagers
		if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
			why = meant.PagesSharesOwner
		}
		return &bringin.Refusal{Code: errorCodePermissionDenied, Why: why}
	}
	if err != nil {
		return err
	}
	if trashed, err := loadPageTrashEffects(taken.app, takenPagesNamed(taken.scope.PageID)); err != nil {
		return err
	} else if len(trashed) > 0 {
		return &bringin.Refusal{Code: errorCodePageNotFound, Why: meant.PagesSharesNone}
	}
	err = enforceOrganizationPublishing(taken.app, taken.scope.Workspace.Organization.OrganizationID)
	if err == nil && taken.scope.PageID != "" {
		err = enforceTeamspacePublishing(taken.app, taken.scope.PageID)
	}
	if err == nil {
		err = workspaceExportPolicyRefusal(taken.app, taken.scope, false)
	}
	if isDLPPolicyDecisionError(err) || errors.Is(err, errOrganizationSharingSecurityBlocked) {
		return &bringin.Refusal{Code: errorCodeOrganizationSharingSecurityBlocked, Why: meant.PagesSharesOff}
	}
	if err != nil {
		return err
	}
	return nil
}

// opens says whether someone who may not share it reads it at all: one who
// doesn't is told no more than that nothing is there, as wherever they name a
// page closed to them.
func (taken *takenPages) opens(by string) (bool, error) {
	scope := taken.payload.Scope
	var err error
	switch scope.Kind {
	case workspaceExportScopeWorkspace:
		_, err = authorizeWorkspace(taken.app, by, taken.job.WorkspaceID, permissionWorkspaceRead)
	case workspaceExportScopeDatabase:
		pageID := ""
		if err := taken.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": scope.TargetID}).Row(&pageID); err != nil {
			return false, err
		}
		_, err = pageAccessToRead(authorizeSourceReader(taken.app, by, pageID, scope.TargetID))
	default:
		_, err = pageAccessToRead(authorizePageAccessRole(taken.app, by, scope.TargetID, pageAccessRoleView))
	}
	if isPermissionDenied(err) && pageAccessHeld(err) == "" {
		return false, nil
	}
	return err == nil, err
}

// readsAs has it read as the sharer reads it, or as the page's visitor does.
func (taken *takenPages) readsAs(by string, public bool) error {
	if public {
		site, shown, err := taken.siteShown()
		if err != nil {
			return err
		}
		if !shown {
			return &bringin.Refusal{Code: errorCodeTakeLinkUnpublished, Why: meant.PagesSharesUnpublished}
		}
		taken.site = site
	}
	taken.access = newWorkspaceExportArchiveAccess(taken.app, by, taken.payload)
	taken.access.settings = copySettingsSight(taken.app, storedPageDuplicationJob{
		ActorID: by, OwnerID: taken.scope.Workspace.OwnerID, WorkspaceID: taken.workspaceID(), SourcePublicLinkID: taken.site.SourcePublicLinkID,
	})
	if taken.published() {
		closes, err := siteCopyCloser(taken.app, taken.site.SourcePublicLinkID)
		if err != nil {
			return err
		}
		taken.access.principal, taken.access.closes = "", closes
	}
	return nil
}

func takenPagesNamed(pageID string) []string {
	if pageID == "" {
		return nil
	}
	return []string{pageID}
}

// siteShown is the site whose visitors see the page now, the nearest: the
// page's own before one of a page above. One whose graph is being made anew
// (page_duplication_closed.go) is the page's all the same, so that what is
// shared is never more than a visitor sees.
func (taken *takenPages) siteShown() (storedPageDuplicationJob, bool, error) {
	none, pageID := storedPageDuplicationJob{}, taken.scope.PageID
	if pageID == "" {
		return none, false, nil
	}
	above, err := loadPageAccessAncestorIDs(taken.app, taken.workspaceID(), pageID)
	if err != nil {
		return none, false, err
	}
	encoded, err := json.Marshal(above)
	if err != nil {
		return none, false, err
	}
	links := []string{}
	if err := queryColumn(taken.app.DB().NewQuery(`
		SELECT [[link]].[[id]] FROM json_each({:pages}) AS [[page]]
		JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[root_page_id]] = [[page]].[[value]]
		JOIN {{leafen_public_sites}} [[site]] ON [[site]].[[share_link_id]] = [[link]].[[id]]
		WHERE [[link]].[[workspace_id]] = {:workspace} AND [[link]].[[enabled]] = 1 AND [[site]].[[published]] = 1
		ORDER BY [[page]].[[key]], [[link]].[[root_container_id]] != '', [[link]].[[id]]
	`).Bind(dbx.Params{"workspace": taken.workspaceID(), "pages": string(encoded)}), &links); err != nil {
		return none, false, err
	}
	for _, link := range links {
		site := storedPageDuplicationJob{
			ID: takenPagesJobID, OwnerID: taken.scope.Workspace.OwnerID, WorkspaceID: taken.workspaceID(),
			SourceRootPageID: pageID, SourcePublicLinkID: link,
		}
		if shown, err := taken.shownOn(site); err != nil || shown {
			return site, shown, err
		}
	}
	return none, false, nil
}

// shownOn is whether a site shows its visitors the page, or the database asked
// for on it where that alone is published.
func (taken *takenPages) shownOn(site storedPageDuplicationJob) (bool, error) {
	sites, err := loadPublicSiteAuthorities(taken.app, `[[link]].[[id]] = {:link}`, dbx.Params{"link": site.SourcePublicLinkID})
	if err != nil || len(sites) != 1 {
		return false, err
	}
	up := sites[0]
	if _, err := authorizePublicVisibilityPages(taken.app, up, nil); errors.Is(err, errPublicVisibilityNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	pageID := taken.scope.PageID
	if up.RootContainerID == "" {
		if up.RootPageID == pageID {
			return true, nil
		}
		closed, err := siteCopyPageClosed(taken.app, site, pageID)
		return !closed, err
	}
	if up.RootPageID == pageID {
		// The page itself isn't what is published there.
		if taken.payload.Scope.Kind != workspaceExportScopeDatabase {
			return false, nil
		}
		database, err := dataSourceOwnDatabase(taken.app, taken.payload.Scope.TargetID)
		return database.ContainerID == up.RootContainerID, err
	}
	var shown bool
	err = taken.app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_public_share_graph_memberships}}
			WHERE [[share_link_id]] = {:link} AND [[page_id]] = {:page})
		OR NOT EXISTS (SELECT 1 FROM {{leafen_public_share_graph_memberships}}
			WHERE [[share_link_id]] = {:link} AND [[page_id]] != {:root} AND [[state]] = 'complete')`).
		Bind(dbx.Params{"link": site.SourcePublicLinkID, "page": pageID, "root": up.RootPageID}).Row(&shown)
	return shown, err
}

// walk finds the pages the reading takes.
func (taken *takenPages) walk() error {
	if taken.payload.Scope.Kind == workspaceExportScopeWorkspace {
		after, more, err := "", true, error(nil)
		for more && err == nil {
			after, more, err = discoverWorkspaceExportSharedPages(taken.app, taken.job, taken.scope.Workspace, after, nil, true)
			err = errors.Join(err, taken.ctx.Err())
		}
		return err
	}
	if err := seedWorkspaceExportScope(taken.app, taken.job.ID, taken.payload.Format, taken.payload.Scope, taken.scope); err != nil {
		return err
	}
	for {
		found, err := expandWorkspaceExportPageScope(taken.app, taken.job, taken.payload, taken.scope, takenWalkStep)
		if err != nil || found == 0 {
			return err
		}
		if err := taken.ctx.Err(); err != nil {
			return err
		}
	}
}

// each gives every item the reading has, as an export's windows do.
func (taken *takenPages) each(give func([]workspaceExportInventoryItem) error) error {
	for cursor, done := "", false; !done; {
		if err := taken.ctx.Err(); err != nil {
			return err
		}
		chunk, next, ended, err := loadWorkspaceExportInventoryForJob(taken.app, taken.scope.Workspace, taken.job, taken.payload, cursor, workspaceExportChunkItems)
		if err != nil {
			return err
		}
		if len(chunk.Items) == 0 && !ended {
			return newWorkspaceExportFailure(errorCodeWorkspaceExportArtifactInvalid)
		}
		if err := give(chunk.Items); err != nil {
			return err
		}
		cursor, done = next, ended
	}
	return nil
}
