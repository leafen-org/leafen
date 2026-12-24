package messenger

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
	"leafen.org/leafen/internal/servedfiles"
)

// The exports made of a workspace, by an administrator's asking or by its
// schedule: each is made apart from what people do, tells how far it is, and
// is kept a while to be downloaded; whoever asked hears of it in their own
// direct messages once it is there. One the server's end cut short is made
// again as it starts.

// exportsKept is how long an export's file is kept: as long as its links to
// the workspace's files open them.
const exportsKept = exportFilesLife

// exportsListed is how many of a workspace's exports its page shows.
const exportsListed = 50

func init() {
	adminQuestions["admin.export.start"] = asking{ko: "워크스페이스 데이터 내보내기", en: "Export the workspace’s data", once: true, about: (*question).exported}
}

func exportObject(one store.WorkspaceExport, by, address string) map[string]any {
	return map[string]any{"id": one.ID, "status": one.Status, "scheduled": one.Scheduled, "user": by, "from": one.From, "to": one.To, "messages": one.Messages, "size": one.Size,
		"date_created": one.CreatedAt, "date_finished": one.FinishedAt, "download_url": address}
}

// exportsList are the workspace's exports, the latest first, each there to
// be downloaded with its address.
func (w *web) exportsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	exports, err := me.data.WorkspaceExports(ctx, me.workspace.ID, exportsListed)
	if err != nil {
		return nil, err
	}
	asked := []int64{}
	for _, one := range exports {
		asked = append(asked, one.By)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, asked)
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for _, one := range exports {
		address := ""
		if one.Status == "ready" {
			if address, err = w.exportFileAddress(ctx, me.workspace, one, me.user.ID, w.now().Add(exportLife)); err != nil {
				return nil, err
			}
		}
		list = append(list, exportObject(one, people[one.By].ID, address))
	}
	return slackapi.Result{"exports": list}, nil
}

// exportStart has an export made of the days between two times (from, to),
// or of all there is. One at a time: another is refused while one is made.
func (w *web) exportStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	from, to, err := exportDays(call)
	if err != nil {
		return nil, err
	}
	running, err := me.data.WorkspaceExportsRunning(ctx)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(running, func(one store.WorkspaceExport) bool { return one.Workspace == me.workspace.ID }) {
		return nil, slackapi.Refuse("export_in_progress")
	}
	one := store.WorkspaceExport{Workspace: me.workspace.ID, By: me.user.PK, From: from, To: to}
	if err := w.beginExport(ctx, me.data, &one, func(writer *store.Writer) error {
		return w.audit(writer, me, "manual_export_started", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name}}, map[string]any{"from": from, "to": to})
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{"export": exportObject(one, me.user.ID, "")}, nil
}

// beginExport notes an export to be made, with what else is written as it
// begins, and has it made.
func (w *web) beginExport(ctx context.Context, data *store.Store, one *store.WorkspaceExport, also func(*store.Writer) error) error {
	var err error
	if one.ID, err = ids.Named("Ex", 10); err != nil {
		return err
	}
	one.Status, one.CreatedAt = "running", w.now().Unix()
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SaveWorkspaceExport(*one); err != nil {
			return err
		}
		return also(writer)
	}); err != nil {
		return err
	}
	begun := *one
	guard.Go("workspace export", func() { w.makeExport(data, begun) })
	return nil
}

// goOnExporting makes again, as the server starts, the exports it was
// making as it ended.
func (w *web) goOnExporting(data *store.Store) {
	running, err := data.WorkspaceExportsRunning(w.loops.ctx())
	if err != nil {
		return
	}
	for _, one := range running {
		w.makeExport(data, one)
	}
}

// makeExport makes an export, keeps its file and tells whoever asked.
func (w *web) makeExport(data *store.Store, one store.WorkspaceExport) {
	ctx := w.loops.ctx()
	workspace, person, err := w.exportFor(ctx, data, one)
	if err == nil {
		err = w.begun("export", one.ID, 0, func() error { return w.writeExportFile(ctx, data, workspace, person, &one) })
	}
	if ctx.Err() != nil {
		return
	}
	one.Status, one.FinishedAt = "ready", w.now().Unix()
	if err != nil {
		guard.Failed("a workspace's export", err)
		one.Status, one.Key = "failed", ""
	}
	w.keepExport(ctx, data, one, person.AccountID)
	if err != nil {
		return
	}
	address, err := w.exportFileAddress(ctx, workspace, one, person.ID, w.now().Add(scheduledExportLife))
	if err != nil {
		return
	}
	words := exportWords[w.writtenFor(ctx, person.AccountID)]
	line := words["line"]
	if one.Scheduled {
		line = words["scheduled"]
	}
	me := caller{data: data, user: store.User{PK: person.PK, ID: person.ID}, workspace: workspace}
	w.tellOwn(ctx, me, fmt.Sprintf(line, workspace.Name), w.origin()+address, words["open"])
}

// exportWords are the words an export's line has.
var exportWords = map[string]map[string]string{
	delivery.Korean:  {"line": "%s 워크스페이스의 내보내기가 준비되었습니다.", "scheduled": "%s 워크스페이스의 예약된 내보내기가 준비되었습니다.", "open": "내보내기 받기"},
	delivery.English: {"line": "The export of %s is ready.", "scheduled": "The scheduled export of %s is ready.", "open": "Download the export"},
}

// exportFor is the workspace an export is of, and whoever asked for it, who
// looks after it still.
func (w *web) exportFor(ctx context.Context, data *store.Store, one store.WorkspaceExport) (store.Workspace, store.Person, error) {
	workspaces, err := data.Workspaces(ctx)
	at := slices.IndexFunc(workspaces, func(workspace store.Workspace) bool { return workspace.ID == one.Workspace })
	if err != nil || at < 0 {
		return store.Workspace{}, store.Person{}, found(err, "team_not_found")
	}
	people, err := data.PeopleByPK(ctx, workspaces[at], []int64{one.By})
	person := people[one.By]
	if err == nil && (!isAdmin(person.Role) || person.Deactivated) {
		err = slackapi.Refuse("not_an_admin")
	}
	return workspaces[at], person, err
}

// keepExport keeps an export as it stands and tells whoever asked for it.
func (w *web) keepExport(ctx context.Context, data *store.Store, one store.WorkspaceExport, account string) {
	if data.Write(ctx, func(writer *store.Writer) error { return writer.SaveWorkspaceExport(one) }) == nil && account != "" {
		w.live.Send([]string{account}, realtime.Event{"type": "export_changed", "export_id": one.ID, "status": one.Status, "messages": one.Messages})
	}
}

// writeExportFile writes an export's ZIP and keeps it in the messenger's
// area of the server's files, saying now and then how far it is.
func (w *web) writeExportFile(ctx context.Context, data *store.Store, workspace store.Workspace, person store.Person, one *store.WorkspaceExport) error {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return slackapi.Refuse("service_unavailable")
	}
	kept, err := os.CreateTemp("", "leafen-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(kept.Name())
	defer kept.Close()
	one.Messages = 0
	told := time.Now()
	archive := zip.NewWriter(kept)
	if err := w.writeExport(ctx, archive, data, workspace, person, one.From, one.To, func(more int) {
		if one.Messages += more; time.Since(told) > 2*time.Second {
			told = time.Now()
			w.keepExport(ctx, data, *one, person.AccountID)
		}
	}); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	if one.Size, err = kept.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	if err := seekStart(kept); err != nil {
		return err
	}
	stored, err := area.Put(ctx, kept, one.Size)
	one.Key = stored.Key
	return err
}

// exportsOver lets go of the files of the exports kept long enough.
func (w *web) exportsOver(ctx context.Context) {
	data := w.service.Data()
	if data == nil {
		return
	}
	over, err := data.WorkspaceExportsOver(ctx, w.now().Add(-exportsKept).Unix())
	if err != nil {
		return
	}
	for _, one := range over {
		one.Status, one.Key = "expired", ""
		w.keepExport(ctx, data, one, "")
	}
}

func exportFileSigned(team, id, person string) string {
	return "workspace-export-file:" + team + ":" + id + ":" + person
}

// exportFileAddress is the path an export's file downloads at, as one of
// the workspace's administrators (person), until a time.
func (w *web) exportFileAddress(ctx context.Context, workspace store.Workspace, one store.WorkspaceExport, person string, until time.Time) (string, error) {
	sig, err := w.sign(ctx, exportFileSigned(workspace.ID, one.ID, person), until.Unix())
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s export %s.zip", workspace.Name, time.Unix(one.CreatedAt, 0).Format("2006-01-02"))
	return fmt.Sprintf("%sworkspace-exports/%s/%s?as=%s&export=%s&exp=%d&sig=%s", Prefix, workspace.ID, url.PathEscape(exportName(name)), person, one.ID, until.Unix(), sig), nil
}

// serveExportFile answers an export's kept file to one of the workspace's
// administrators, whose standing is asked by the caller.
func (w *web) serveExportFile(response http.ResponseWriter, request *http.Request, data *store.Store, workspace store.Workspace, id string) {
	one, err := data.WorkspaceExportByID(request.Context(), id)
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if err != nil || one.Workspace != workspace.ID || one.Key == "" || area == nil {
		http.Error(response, "export_not_found", http.StatusNotFound)
		return
	}
	body, err := area.Open(request.Context(), one.Key)
	if err != nil {
		http.Error(response, "export_not_found", http.StatusNotFound)
		return
	}
	defer body.Close()
	if err := servedfiles.ServeByAddress(response, request, servedfiles.File{Name: request.PathValue("name"), Type: "application/zip", Modified: time.Unix(one.FinishedAt, 0)}, true, body); err != nil {
		http.Error(response, "export_not_found", http.StatusNotFound)
	}
}
