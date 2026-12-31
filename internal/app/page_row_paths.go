package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database row's page is a page whose id is its row's id, and its own
// paths are /database-rows/{rowId}/…. A page's path given that id, by one
// who opens the row (in the trash too), answers by one rule, here:
//   - as the page's, where the page's path does for it what it does for any
//     page: reading it, sharing it, its favorite, notifications and history,
//     copying it to another place as a page;
//   - on its row's own path, where that path is what the change is for a row:
//     as asked where both take the same request (its comments, reactions and
//     suggestions — Notion's API takes a row's comments by its page id — and
//     its unlock for oneself), or said as the row's path takes it (its copy
//     beside it, its deletion for good, its going into another database, and
//     its metadata's lock, archive, trash, place and title,
//     page_metadata_row_page_paths.go), with the row's revision as it stands
//     where the page's path takes none, and answered as the page's path
//     answers (page_row_path_requests.go);
//   - refused with the ways it has, where its row has none (its content as a
//     whole).
//
// Anyone who can't read the row is answered as the page path answers anyone,
// so nothing tells them a row is there.

// rowRouteRequest is a page path's request as its row's own route takes it:
// run is that route's handler; body, when not nil, the request said again;
// answer, when not nil, says the row route's answer as the page path's.
type rowRouteRequest struct {
	run    func(*core.RequestEvent) error
	body   map[string]any
	answer func(event *core.RequestEvent, answer *rowRouteAnswer) error
}

// itsRowRoute says how a page path's request goes for an item's page: a nil
// request goes the page's way; answered is true where it answered itself,
// refusing what the row's routes don't take.
type itsRowRoute func(event *core.RequestEvent, item databaseRowPageAuthority) (request *rowRouteRequest, answered bool, err error)

// asItsRowRoute hands the request as it came to the row's route.
func asItsRowRoute(run func(*core.RequestEvent) error) itsRowRoute {
	return func(*core.RequestEvent, databaseRowPageAuthority) (*rowRouteRequest, bool, error) {
		return &rowRouteRequest{run: run}, false, nil
	}
}

// answeredOnItsRowRoute is the rule a page's path runs first: a database
// row's page (or a template's) its reader opens goes on as said to its row's
// route, which answers; answered is false for any other page and for one
// said goes the page's way.
func answeredOnItsRowRoute(event *core.RequestEvent, said itsRowRoute) (answered bool, err error) {
	user, ok := authenticatedUser(event)
	if !ok {
		return false, nil
	}
	id := strings.TrimSpace(firstPathValue(event, "pageId", "id"))
	item, readable, err := readItemPage(event.App, user.Id, id)
	if err != nil {
		return true, err
	}
	if !readable {
		return false, nil
	}
	request, answered, err := said(event, item)
	if answered || request == nil {
		return answered, err
	}
	return true, runOnItsRowRoute(event, id, *request)
}

// commentsOfRowPage answers a page's comment path for a database row's page
// as the row's own path does (answeredOnItsRowRoute), the request as it came.
func commentsOfRowPage(page, row func(*core.RequestEvent) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		if answered, err := answeredOnItsRowRoute(event, asItsRowRoute(row)); answered {
			return err
		}
		return page(event)
	}
}

// firstPathValue is the path's first value of those names: a page's id is
// {pageId} on some page paths and {id} on others.
func firstPathValue(event *core.RequestEvent, names ...string) string {
	for _, name := range names {
		if value := event.Request.PathValue(name); value != "" {
			return value
		}
	}
	return ""
}

// readItemPage reads the database row's page (or template's) the id names,
// as the person reads it, in the trash too; readable is false for any other
// page and for an item they can't open; err is that not read.
func readItemPage(app core.App, personID, id string) (databaseRowPageAuthority, bool, error) {
	if row, err := databaseRowPageID(app, id); err != nil || !row {
		return databaseRowPageAuthority{}, false, err
	}
	// A row's read takes it in the trash too (authorizeDatabaseRowPage).
	authority, _, err := authorizeDatabaseRowPageRead(app, personID, id)
	if storageFailure(err) {
		return databaseRowPageAuthority{}, false, err
	}
	return authority, err == nil, nil
}

// readableDatabaseRowPage says the id names a database row's page (or a
// template's) the person reads; err is that not read.
func readableDatabaseRowPage(app core.App, personID, id string) (bool, error) {
	_, readable, err := readItemPage(app, personID, id)
	return readable, err
}

// databaseRowPageID says the id is a database row's page; err is that not
// read.
func databaseRowPageID(app core.App, id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	var dataSourceID string
	_, err := queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": id}), &dataSourceID)
	return dataSourceID != "", err
}

// rowRouteAnswer keeps what a row's route answered.
type rowRouteAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (answer *rowRouteAnswer) Header() http.Header { return answer.header }

func (answer *rowRouteAnswer) WriteHeader(status int) {
	if answer.status == 0 {
		answer.status = status
	}
}

func (answer *rowRouteAnswer) Write(data []byte) (int, error) {
	answer.WriteHeader(http.StatusOK)
	return answer.body.Write(data)
}

// passOn answers as the row's route answered.
func (answer *rowRouteAnswer) passOn(event *core.RequestEvent) error {
	for name, values := range answer.header {
		event.Response.Header()[name] = values
	}
	event.Response.WriteHeader(answer.status)
	_, err := event.Response.Write(answer.body.Bytes())
	return err
}

// runOnItsRowRoute runs the request on its row's route as if it were asked
// there with the row's id: as it came, or said again and answered as the page
// path answers; a refusal, a question to its person among them, is the
// route's own.
func runOnItsRowRoute(event *core.RequestEvent, rowID string, request rowRouteRequest) error {
	if request.body == nil && request.answer == nil {
		event.Request.SetPathValue("rowId", rowID)
		return request.run(event)
	}
	answer, err := askItsRowRoute(event, rowID, request)
	if err != nil || answer.status == 0 {
		return err
	}
	if answer.status >= http.StatusBadRequest || request.answer == nil {
		return answer.passOn(event)
	}
	return request.answer(event, answer)
}

// askItsRowRoute runs the request on its row's route and keeps its answer.
func askItsRowRoute(event *core.RequestEvent, rowID string, request rowRouteRequest) (*rowRouteAnswer, error) {
	answer := &rowRouteAnswer{header: http.Header{}}
	sent := event.Request.Clone(event.Request.Context())
	if request.body != nil {
		raw, err := json.Marshal(request.body)
		if err != nil {
			return answer, err
		}
		sent.Body, sent.ContentLength = io.NopCloser(bytes.NewReader(raw)), int64(len(raw))
		sent.Header.Set("Content-Type", "application/json")
	}
	sent.SetPathValue("rowId", rowID)
	response, original := event.Response, event.Request
	event.Response, event.Request = answer, sent
	err := request.run(event)
	event.Response, event.Request = response, original
	return answer, err
}
