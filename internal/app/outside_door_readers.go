package app

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A request says where it writes by a page's ID too, and what is written on a
// page people elsewhere read goes to them (outside_readers.go). What writes a
// page's graph, its comments and its suggestions asks where it writes; what
// brings something onto a page another way — an earlier version, a file, a
// database, a copy — may forget to. So the door asks about the readers of
// every page a request names too, but on the ways named here.

// doorReaders are the ways it doesn't: those whose own route asks about whom
// it writes to, which may be another page than the one it names (true), and
// those that put nothing on the page for its readers (false).
var doorReaders = map[string]bool{
	"POST /pages":                                                                           true,
	"PATCH /pages/{id}/metadata":                                                            true,
	"POST /pages/{id}/content-graph/mutations":                                              true,
	"POST /pages/{pageId}/duplicate":                                                        true,
	"POST /pages/{pageId}/data-sources/{dataSourceId}/move":                                 true,
	"POST /pages/{sourcePageId}/blocks/{blockId}/move":                                      true,
	"POST /pages/{sourcePageId}/blocks/{blockId}/move/parts":                                true,
	"POST /pages/{pageId}/comments":                                                         true,
	"PATCH /pages/{pageId}/comments/{commentId}":                                            true,
	"POST /pages/{pageId}/buttons/{blockId}/execute":                                        true,
	"POST /pages/{pageId}/database-row-values":                                              true,
	"POST /database-rows/{rowId}/comments":                                                  true,
	"PATCH /database-rows/{rowId}/comments/{commentId}":                                     true,
	"POST /database-rows/{rowId}/send":                                                      true,
	"POST /database-rows/{rowId}/page/values":                                               true,
	"POST /database-rows/{rowId}/page/move":                                                 true,
	"PUT /database-rows/{rowId}/page/presentation":                                          true,
	"POST /workspaces/{workspaceId}/imports":                                                true,
	"POST /workspaces/{workspaceId}/imports/batches":                                        true,
	"POST /workspaces/{workspaceId}/pages/{pageId}/imports/markdown":                        true,
	"PUT /workspaces/{workspaceId}/pages/{pageId}/imports/markdown/replace":                 true,
	"POST /workspaces/{workspaceId}/data-sources/{dataSourceId}/imports/csv":                true,
	"POST /pages/{pageId}/databases/{databaseId}/rows/{rowId}/buttons/{propertyId}/execute": true,

	// What the person alone sees, or is told.
	"PUT /pages/{pageId}/favorite":                                    false,
	"PUT /pages/{id}/lock/me":                                         false,
	"PUT /pages/{id}/notification-preference":                         false,
	"PUT /pages/{id}/databases/{containerId}/notification-preference": false,
	"POST /pages/{pageId}/visit":                                      false,
	"POST /pages/{pageId}/view-links":                                 false,
	"POST /pages/{pageId}/database-views/{viewId}/shown":              false,
	"POST /pages/{pageId}/leave":                                      false,
	"PUT /database-rows/{rowId}/page/favorite":                        false,
	"PUT /database-rows/{rowId}/page/lock/me":                         false,
	"PUT /database-rows/{rowId}/notification-preference":              false,
	"PUT /database-containers/{containerId}/favorite":                 false,
	"PATCH /account/display-preferences":                              false,
	"PUT /workspaces/{workspaceId}/sidebar-layout":                    false,
	"PUT /workspaces/{workspaceId}/sidebar-presets":                   false,
	"PUT /workspaces/{workspaceId}/my-tasks/sources":                  false,
	"POST /workspaces/{workspaceId}/library-pages":                    false,
	"POST /workspaces/{workspaceId}/notifications/sync":               false,
	"POST /workspaces/{workspaceId}/page-visits/remove":               false,
	"POST /offline-page-marks":                                        false,
	"POST /page-left":                                                 false,

	// A mark on what is there, or what takes it away.
	"PUT /pages/{pageId}/reactions":                                            false,
	"PUT /pages/{pageId}/comments/{commentId}/reactions":                       false,
	"PUT /pages/{pageId}/comments/{commentId}/thread-state":                    false,
	"PUT /database-rows/{rowId}/reactions":                                     false,
	"PUT /database-rows/{rowId}/comments/{commentId}/reactions":                false,
	"PUT /database-rows/{rowId}/comments/{commentId}/thread-state":             false,
	"POST /pages/{pageId}/reactions/resolve":                                   false,
	"POST /database-rows/{rowId}/reactions/resolve":                            false,
	"PUT /pages/{pageId}/verification":                                         false,
	"PUT /pages/{pageId}/databases/{blockId}/verification":                     false,
	"PUT /database-rows/{rowId}/page/lock":                                     false,
	"PUT /database-rows/{rowId}/page/archive":                                  false,
	"POST /database-rows/{rowId}/page/trash":                                   false,
	"POST /database-rows/{rowId}/page/delete-permanently":                      false,
	"POST /pages/{pageId}/permanent-delete":                                    false,
	"POST /pages/{pageId}/data-sources/{dataSourceId}/trash":                   false,
	"POST /pages/{pageId}/database-properties/{propertyId}/trash":              false,
	"POST /pages/{pageId}/database-properties/{propertyId}/delete-permanently": false,
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/trash":              false,
	"POST /workspaces/{workspaceId}/content/pages/{pageId}/delete-permanently": false,
	"POST /workspaces/{workspaceId}/deleted-pages/{pageId}/purge":              false,
	"POST /workspaces/{workspaceId}/exports":                                   false,
	"POST /organizations/{organizationId}/legal-holds":                         false,
	"POST /organizations/{organizationId}/legal-holds/{legalHoldId}/scope":     false,
}

// namedID is how the server's IDs look: PocketBase's own, or a UUID, written
// with its dashes or without.
var namedID = regexp.MustCompile(`^([a-z0-9]{15}|[0-9a-fA-F]{8}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{4}-?[0-9a-fA-F]{12})$`)

// mostIDsAsked is how many of them are looked up at a time.
const mostIDsAsked = 200

// goesToReadersNamed are those elsewhere who read a page a request names, or
// the one a row, a database or a data source it names is on. One the person
// can't open isn't told of: the route refuses it.
func goesToReadersNamed(app core.App, person string, words []requestWord) ([]outsideGoing, error) {
	ids := []string{}
	for _, word := range slices.Concat(pathWords(words), words) {
		if word.Field != "" && namedID.MatchString(word.Value) {
			ids = append(ids, readID(word.Value))
		}
	}
	slices.Sort(ids)
	goings, seen := []outsideGoing{}, map[string]bool{}
	for some := range slices.Chunk(slices.Compact(ids), mostIDsAsked) {
		pages, err := pagesOfIDs(app, some)
		if err != nil {
			return nil, err
		}
		for _, page := range pages {
			if _, err := authorizePage(app, person, page.ID, permissionWorkspaceRead); isPermissionDenied(err) {
				continue
			} else if err != nil {
				return nil, err
			}
			readers, err := goesToReaders(app, page.Workspace, page.ID, page.databases()...)
			if err != nil {
				return nil, err
			}
			for _, going := range readers {
				if key := string(going.Kind) + "\x00" + strings.Join(going.Places, "\x00"); !seen[key] {
					seen[key] = true
					goings = append(goings, going)
				}
			}
		}
	}
	return goings, nil
}

// readID is an ID as it is kept: a UUID with its dashes.
func readID(id string) string {
	if len(id) != 32 {
		return id
	}
	id = strings.ToLower(id)
	return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
}

type pageOfID struct {
	ID        string `db:"id"`
	Workspace string `db:"workspace"`
	// Database is the one on it an ID names, "" for the page itself.
	Database string `db:"database"`
}

func (page pageOfID) databases() []string {
	if page.Database == "" {
		return nil
	}
	return []string{page.Database}
}

// pagesOfIDs are the pages among some IDs, and those what the rest name is on.
func pagesOfIDs(app core.App, ids []string) ([]pageOfID, error) {
	params, holders := dbx.Params{}, []string{}
	for index, id := range ids {
		name := "id" + strconv.Itoa(index)
		params[name], holders = id, append(holders, "{:"+name+"}")
	}
	among := "[[id]] IN (" + strings.Join(holders, ",") + ")"
	pages := []pageOfID{}
	err := app.DB().NewQuery(`SELECT [[page]].[[id]], [[page]].[[workspace]], [[named]].[[database]] FROM (
			SELECT [[id]] AS [[page_id]], '' AS [[database]] FROM {{leafen_pages}} WHERE ` + among + `
			UNION SELECT [[page_id]], [[data_source_id]] FROM {{leafen_database_rows}} WHERE ` + among + `
			UNION SELECT [[page_id]], [[id]] FROM {{leafen_data_sources}} WHERE ` + among + `
			UNION SELECT [[page_id]], [[id]] FROM {{leafen_database_containers}} WHERE ` + among + `
		) [[named]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[named]].[[page_id]]`).
		Bind(params).All(&pages)
	return pages, err
}
