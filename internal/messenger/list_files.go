package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/listdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// listKeeper keeps a list's newest version a while after it was edited;
// edits coming one after another are kept together.
type listKeeper struct {
	web      *web
	mu       sync.Mutex
	settling map[string]*time.Timer
}

// settleListAfter is how long after an edit a list's version is kept.
const settleListAfter = 20 * time.Second

func (keeper *listKeeper) settleSoon(id string) {
	keeper.mu.Lock()
	defer keeper.mu.Unlock()
	if keeper.settling == nil {
		keeper.settling = map[string]*time.Timer{}
	}
	if keeper.settling[id] == nil {
		keeper.settling[id] = guard.After(settleListAfter, "list settled", func() { keeper.settle(context.Background(), id) })
	}
}

func (keeper *listKeeper) settle(ctx context.Context, id string) {
	keeper.mu.Lock()
	if timer := keeper.settling[id]; timer != nil {
		timer.Stop()
		delete(keeper.settling, id)
	}
	keeper.mu.Unlock()
	data := keeper.web.service.Data()
	if data == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if file, err := data.FileByID(ctx, id); err == nil && !file.Deleted {
		_ = data.SettleList(ctx, file, keeper.web.now())
	}
}

// listsVersions lists a list's versions, the newest first: each is how it
// stood at the end of ten minutes in which it was edited.
func (w *web) listsVersions(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	// What was edited a moment ago is among them.
	w.lists.settle(ctx, open.file.ID)
	versions, err := open.me.data.ListVersions(ctx, open.file.PK)
	if err != nil {
		return nil, err
	}
	list, err := w.versionObjects(ctx, open.me, versions)
	return slackapi.Answer(listVersionsAnswer{Versions: list}), err
}

func (w *web) listVersion(ctx context.Context, call *slackapi.Call, least string) (openList, store.ListState, error) {
	open, err := w.list(ctx, call, "list_id", least)
	if err != nil {
		return open, store.ListState{}, err
	}
	number, err := number(call, "version", 0)
	if err != nil {
		return open, store.ListState{}, err
	}
	state, err := open.me.data.ListVersion(ctx, open.file.PK, int64(number))
	return open, state, found(err, "version_not_found")
}

func (w *web) listsVersion(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, state, err := w.listVersion(ctx, call, "read")
	if err != nil {
		return nil, err
	}
	docs, err := w.asDoc(ctx, open.me, state.Items)
	if err != nil {
		return nil, err
	}
	docs = slices.DeleteFunc(docs, func(item listdoc.Item) bool { return item.Archived })
	return slackapi.Answer(listVersionAnswer{Title: state.Title, Schema: state.List.Columns, Views: state.List.Views, TodoMode: state.List.Tasks, Items: docs}), nil
}

// listsRestore puts a list back as one of its versions kept it, as an edit
// of the list, which itself stays in the history.
func (w *web) listsRestore(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, state, err := w.listVersion(ctx, call, "write")
	if err != nil {
		return nil, err
	}
	// How it stands now is kept first.
	w.lists.settle(ctx, open.file.ID)
	err = w.changeList(ctx, open, func(list *store.List, title *string) error {
		list.Columns, list.Views, list.Description, list.Tasks, *title = state.List.Columns, state.List.Views, state.List.Description, state.List.Tasks, state.Title
		return nil
	}, func(writer *store.Writer, list store.List) error {
		items, err := writer.RestoreItems(open.file.PK, state.Items)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := w.holdPeopleAndFiles(writer, list, item); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	w.tellWatching(ctx, open.me, open.file, listEvent(listChangedEventWire{Type: listChangedEvent, ListID: open.file.ID, Whole: true}))
	return slackapi.Result{}, nil
}

// A list is written out as the Web API writes one: the call starts it and
// answers a job, and the job its address, signed for a while for the one who
// asked. Ours is written as its address is read, so every job is done.

func (w *web) listsDownloadStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.list(ctx, call, "list_id", "read"); err != nil {
		return nil, err
	}
	if _, err := exportFormat(call); err != nil {
		return nil, err
	}
	job, err := ids.Named(exportJob, 10)
	return slackapi.Answer(listDownloadStartAnswer{JobID: job}), err
}

func exportFormat(call *slackapi.Call) (string, error) {
	switch format := arg(call, "format"); format {
	case "", "csv":
		return "csv", nil
	case "json":
		return format, nil
	}
	return "", slackapi.Refuse("invalid_arguments")
}

// exportLife is how long a list's address to download it opens it.
const exportLife = 10 * time.Minute

func (w *web) listsDownloadGet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	open, err := w.list(ctx, call, "list_id", "read")
	if err != nil {
		return nil, err
	}
	format, err := exportFormat(call)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(arg(call, "job_id"), exportJob) {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	address, err := w.listAddress(ctx, open.file.ID, open.file.Title, open.me.user.ID, format, flag(call, "include_archived"), exportWith(call))
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(listDownloadAnswer{Status: "COMPLETED", DownloadURL: address}), nil
}

// exportJob begins the ID of a job writing a list out.
const exportJob = "Le"

// listAddress is where a list is downloaded, signed for a while for the
// one who asked; with is what its JSON takes besides its items (exportWith).
func (w *web) listAddress(ctx context.Context, list, title, person, format string, whole bool, with string) (string, error) {
	archived := "0"
	if whole {
		archived = "1"
	}
	until := w.now().Add(exportLife).Unix()
	sig, err := w.sign(ctx, exportOf(list, person, format, archived)+with, until)
	if err != nil {
		return "", err
	}
	if with != "" {
		with = "&with=" + with
	}
	return fmt.Sprintf("%sexports/%s/%s.%s?as=%s&archived=%s%s&exp=%d&sig=%s", Prefix, list, url.PathEscape(exportName(title)), format, person, archived, with, until, sig), nil
}

// exportHead says what a list written out is: a file to keep, by its name.
func exportHead(header http.Header, name, format string) {
	header.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "private, no-store")
	header.Set("Content-Type", map[string]string{"csv": "text/csv; charset=utf-8", "json": "application/json; charset=utf-8"}[format])
}

func exportOf(list, person, format, archived string) string {
	return "list:" + list + ":" + person + ":" + format + ":" + archived
}

// exportName is a list's title as a file's name.
func exportName(title string) string {
	title = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, title)
	if title == "" || strings.Trim(title, ".") == "" {
		return "list"
	}
	return title
}

// serveList writes a list out at its signed address, as the one who asked
// for it may read it then.
func (w *web) serveList(response http.ResponseWriter, request *http.Request) {
	ctx, query, id := request.Context(), request.URL.Query(), request.PathValue("id")
	name := request.PathValue("name")
	format := "csv"
	if strings.HasSuffix(name, ".json") {
		format = "json"
	}
	with := query.Get("with")
	if !w.signedOK(ctx, exportOf(id, query.Get("as"), format, query.Get("archived"))+with, query) {
		http.Error(response, "invalid_link", http.StatusForbidden)
		return
	}
	data := w.service.Data()
	file, err := data.FileByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		// One a shared channel's host keeps.
		if server, err := data.RemoteCanvas(ctx, id); err == nil {
			w.serveHostList(response, request, server, id, name, format)
			return
		}
	}
	if err != nil {
		http.Error(response, "list_not_found", http.StatusNotFound)
		return
	}
	me, err := w.exporter(ctx, data, file, query.Get("as"))
	if err != nil {
		http.Error(response, "list_not_found", http.StatusNotFound)
		return
	}
	open, err := w.listByID(ctx, me, id)
	if err != nil {
		http.Error(response, "list_not_found", http.StatusNotFound)
		return
	}
	docs, names, err := w.wholeList(ctx, open, query.Get("archived") == "1")
	if err != nil {
		http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
		return
	}
	if format == "json" {
		// Written out as a file, each item takes its thread and files beside it.
		items := []map[string]any{}
		for _, record := range itemObjects(file.ID, open.list.Columns, docs) {
			items = append(items, slackapi.Fields(record))
		}
		if err := w.exportBesides(ctx, open, items, with); err != nil {
			http.Error(response, "service_unavailable", http.StatusServiceUnavailable)
			return
		}
		exportHead(response.Header(), name, format)
		_ = json.NewEncoder(response).Encode(map[string]any{"id": file.ID, "title": file.Title, "schema": open.list.Columns,
			"views": open.list.Views, "items": items})
		return
	}
	exportHead(response.Header(), name, format)
	// A spreadsheet reads the words of every language by this mark.
	_, _ = response.Write([]byte("\xef\xbb\xbf"))
	_ = listdoc.WriteCSV(response, w.headed(ctx, me, open.list.Columns), docs, names)
}

// exporter is who a list's address was signed for, as a caller.
func (w *web) exporter(ctx context.Context, data *store.Store, file store.File, id string) (caller, error) {
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return caller{}, err
	}
	for _, workspace := range workspaces {
		if workspace.Org != file.Org {
			continue
		}
		if person, err := data.PersonByID(ctx, workspace, id); err == nil {
			return caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspace}, nil
		}
	}
	return caller{}, store.ErrNotFound
}

// wholeList is every item of a list as its CSV has them, each followed by
// its subtasks, and the names in them.
func (w *web) wholeList(ctx context.Context, open openList, archived bool) ([]listdoc.Item, listdoc.Names, error) {
	items, err := open.me.data.ListItems(ctx, open.file.PK, false, 0, 0)
	if err != nil {
		return nil, listdoc.Names{}, err
	}
	if archived {
		away, err := open.me.data.ListItems(ctx, open.file.PK, true, 0, 0)
		if err != nil {
			return nil, listdoc.Names{}, err
		}
		items = append(items, away...)
	}
	docs, err := w.asDoc(ctx, open.me, items)
	if err != nil {
		return nil, listdoc.Names{}, err
	}
	docs = listdoc.Nested(docs)
	names, err := w.listNames(ctx, open.me, open.list.Columns, docs)
	return docs, names, err
}

// listsImport makes a list of a CSV's text (csv), its first line naming the
// columns; what a cell may hold is read from what the column has.
func (w *web) listsImport(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	title, err := listTitle(call)
	if err != nil {
		return nil, err
	}
	text, _ := call.Args["csv"].(string)
	if title == "" || text == "" {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	columns, rows, err := listdoc.ReadCSV(strings.NewReader(text))
	if err != nil {
		return nil, badList(err)
	}
	items := make([]store.ListItem, 0, len(rows))
	for _, cells := range rows {
		items = append(items, store.ListItem{Cells: cells})
	}
	file, err := w.keepList(ctx, me, title, store.List{Columns: columns}, items)
	if err != nil {
		return nil, err
	}
	return slackapi.Answer(listImportAnswer{ListID: file.ID}), nil
}
