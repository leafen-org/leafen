package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// Bringing a workspace over from Slack, from the export its administrator
// makes there: opened and looked over first (who is who here, which
// channels come and where to), then brought in beside what people do, its
// messages at their own times. Done again with a later export, what came
// stays and what is new comes. The methods' names are ours.
func (w *web) registerImports(api *slackapi.API) {
	api.Handle("imports.open", changing(w.importsOpen))
	api.Handle("imports.list", reading(w.importsList))
	api.Handle("imports.info", reading(w.importsInfo))
	api.Handle("imports.start", changing(w.importsStart))
	api.Handle("imports.cancel", changing(w.importsCancel))
	api.Handle("imports.remove", changing(w.importsRemove))
	api.Handle("imports.people.list", reading(w.importsPeople))
	api.Handle("imports.people.claim", changing(w.importsClaim))
}

// importer runs one import at a time.
type importer struct {
	web *web
	mu  sync.Mutex
	// going is the import that runs, and how it is stopped.
	going string
	stop  context.CancelFunc
	// kept, when set, is told each time part of a conversation's messages
	// is written, with how many came: where a test stops a run.
	kept func(added int)
}

func importObject(one store.Import) map[string]any {
	plan := importPlan{}
	_ = json.Unmarshal([]byte(one.Progress), &plan)
	// resumable says its export is still kept, to start or go on with.
	return map[string]any{"id": one.ID, "status": one.Status, "source_team": one.SourceTeam, "date_created": one.CreatedAt, "date_finished": one.FinishedAt, "plan": plan,
		"resumable": one.StoredKey != ""}
}

// atReader reads kept bytes anywhere in them, as a ZIP is read.
type atReader struct {
	mu     sync.Mutex
	reader io.ReadSeeker
}

func (at *atReader) ReadAt(into []byte, from int64) (int, error) {
	at.mu.Lock()
	defer at.mu.Unlock()
	if _, err := at.reader.Seek(from, io.SeekStart); err != nil {
		return 0, err
	}
	return io.ReadFull(at.reader, into)
}

// openExport opens an export kept in the server's files; close lets go of it.
func (w *web) openExport(ctx context.Context, key string) (export *slackexport.Export, close func(), err error) {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return nil, nil, slackapi.Refuse("service_unavailable")
	}
	kept, err := area.Open(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	export, err = slackexport.Open(&atReader{reader: kept}, kept.Size())
	if err != nil {
		_ = kept.Close()
		if errors.Is(err, slackexport.ErrNotExport) {
			err = slackapi.Refuse("not_an_export")
		}
		return nil, nil, err
	}
	return export, func() { _ = kept.Close() }, nil
}

// importsOpen looks an uploaded export over: its people, those here by
// their address already chosen, and its conversations, the general channel
// and those of a name a channel here has going into it.
func (w *web) importsOpen(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	one := store.Import{Org: me.workspace.Org, Kind: "export", Status: "queued", CreatedBy: me.user.PK, CreatedAt: w.now().Unix()}
	if one.ID, err = ids.Named("Im", 10); err != nil {
		return nil, err
	}
	var size int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		one.StoredKey, size, err = writer.TakeUpload(arg(call, "upload_id"), me.user.PK)
		if err != nil || size == 0 {
			return cmp.Or(err, store.ErrNotUploaded)
		}
		one.Progress = "{}"
		return writer.SaveImport(one)
	}); err != nil {
		if errors.Is(err, store.ErrNotUploaded) {
			return nil, slackapi.Refuse("file_upload_not_complete")
		}
		return nil, found(err, "file_not_found")
	}
	if err == nil && arg(call, "kind") == "csv" {
		err = w.linesAsExport(ctx, me.data, &one, arg(call, "delimiter"))
	}
	var export *slackexport.Export
	done := func() {}
	if err == nil {
		export, done, err = w.openExport(ctx, one.StoredKey)
	}
	if err == nil {
		defer done()
		var plan importPlan
		if plan, err = w.planOf(ctx, me, export); err == nil {
			one.SourceTeam = export.Team
			err = w.keepImport(ctx, me.data, &one, plan)
		}
	}
	if err != nil {
		// A file that is no export, or can't be looked over, is refused, and
		// stays among the imports canceled, its problem with it, as Slack's
		// does: nothing came, and there is no going on with it.
		one.Status, one.FinishedAt = "canceled", w.now().Unix()
		why := &slackapi.Error{}
		if !errors.As(err, &why) {
			why.Code = "internal_error"
		}
		encoded, _ := json.Marshal(importPlan{Workspace: me.workspace.ID, People: []importPerson{}, Channels: []importChannel{}, Error: why.Code})
		one.Progress = string(encoded)
		w.dropImport(ctx, me.data, one)
		return nil, err
	}
	return slackapi.Result{"import": importObject(one)}, nil
}

// keepImport keeps an import as it stands and tells the administrators'
// screens.
func (w *web) keepImport(ctx context.Context, data *store.Store, one *store.Import, plan importPlan) error {
	encoded, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	one.Progress = string(encoded)
	if err := data.Write(ctx, func(writer *store.Writer) error { return writer.SaveImport(*one) }); err != nil {
		return err
	}
	if accounts, err := data.AccountsOf(ctx, []int64{one.CreatedBy}); err == nil {
		w.live.Send([]string{accounts[one.CreatedBy]}, realtime.Event{"type": "import_changed", "import_id": one.ID, "status": one.Status, "messages": plan.Messages})
	}
	return nil
}

// dropImport lets go of an import's export: it is done with, or there is no
// going on with it.
func (w *web) dropImport(ctx context.Context, data *store.Store, one store.Import) {
	ctx = context.WithoutCancel(ctx)
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area != nil && one.StoredKey != "" {
		_ = area.Delete(ctx, one.StoredKey)
	}
	one.StoredKey = ""
	_ = data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SaveImport(one); err != nil {
			return err
		}
		// What it brought is in its record now: its counts are done with.
		return writer.ForgetCounts(one.ID)
	})
}

func (w *web) importsList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return nil, err
	}
	list, err := me.data.Imports(ctx, me.workspace.Org)
	if err != nil {
		return nil, err
	}
	objects := []map[string]any{}
	for _, one := range list {
		if object := importObject(one); importOf(object["plan"].(importPlan), me.workspace.ID) {
			objects = append(objects, object)
		}
	}
	// The channels a conversation may be chosen to go into, the same the
	// look-over chose among.
	channels, err := importTargets(ctx, me)
	targets := []map[string]any{}
	for _, channel := range channels {
		targets = append(targets, map[string]any{"id": channel.ID, "name": channel.Name, "is_private": channel.Kind == "private", "is_archived": channel.Archived})
	}
	return slackapi.Result{"imports": objects, "targets": targets}, err
}

// importNamed is the import a call names, as an owner.
func (w *web) importNamed(ctx context.Context, call *slackapi.Call) (caller, store.Import, importPlan, error) {
	plan := importPlan{}
	me, err := w.ownerOf(ctx, call)
	if err != nil {
		return me, store.Import{}, plan, err
	}
	one, err := me.data.ImportByID(ctx, arg(call, "import_id"))
	if err == nil && one.Org == me.workspace.Org {
		err = json.Unmarshal([]byte(one.Progress), &plan)
	}
	if err != nil || one.Org != me.workspace.Org || !importOf(plan, me.workspace.ID) {
		return me, one, plan, errors.Join(found(err, "import_not_found"), slackapi.Refuse("import_not_found"))
	}
	return me, one, plan, nil
}

func (w *web) importsInfo(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	_, one, _, err := w.importNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"import": importObject(one)}, nil
}

// importsStart brings what was looked over in: the people as a call says
// they are here (people), each conversation where it says (channels), with
// the files or without.
func (w *web) importsStart(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, plan, err := w.importNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	if one.Status != "queued" && one.Status != "failed" && one.Status != "canceled" || one.StoredKey == "" {
		return nil, slackapi.Refuse("import_started")
	}
	people, channels := map[string]string{}, map[string]string{}
	if _, err := structured(call, "people", &people); err != nil {
		return nil, err
	}
	if _, err := structured(call, "channels", &channels); err != nil {
		return nil, err
	}
	for at := range plan.People {
		as, given := people[plan.People[at].ID]
		if !given {
			continue
		}
		if as != "" {
			person, err := me.data.PersonByID(ctx, me.workspace, as)
			if err != nil || person.Role == "" {
				return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
			}
		}
		plan.People[at].As, plan.People[at].Said, plan.People[at].Apart = as, true, as == ""
	}
	for at := range plan.Channels {
		into, given := channels[plan.Channels[at].ID]
		if !given {
			continue
		}
		if into != "new" && into != "skip" {
			channel, err := me.data.ConversationByID(ctx, me.user.PK, me.workspace, into)
			if err != nil || channel.Kind != "public" && channel.Kind != "private" || channel.Kind != plan.Channels[at].Kind || !placedIn(channel, me.workspace.ID) {
				return nil, errors.Join(found(err, "channel_not_found"), slackapi.Refuse("channel_not_found"))
			}
		}
		plan.Channels[at].Into = into
	}
	if given, ok := call.Args["files"]; ok && given != nil {
		plan.Files = flag(call, "files")
	}
	one.Status, one.FinishedAt, plan.Error = "running", 0, ""
	if err := w.keepImport(ctx, me.data, &one, plan); err != nil {
		return nil, err
	}
	guard.Go("import", w.imports.goOn)
	return slackapi.Result{"import": importObject(one)}, nil
}

func (w *web) importsCancel(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, one, plan, err := w.importNamed(ctx, call)
	if err != nil {
		return nil, err
	}
	w.imports.mu.Lock()
	// One running here notes it stopped itself (run), its progress as it
	// stands.
	going := w.imports.going == one.ID
	if going {
		w.imports.stop()
	}
	w.imports.mu.Unlock()
	if one.Status == "queued" {
		// Thrown away before it began: canceled, its file let go, as Slack
		// keeps one canceled among its imports.
		one.Status, one.FinishedAt = "canceled", w.now().Unix()
		w.dropImport(ctx, me.data, one)
		return slackapi.Result{}, nil
	}
	if one.Status == "running" && !going {
		one.Status, one.FinishedAt = "canceled", w.now().Unix()
		return slackapi.Result{}, w.keepImport(ctx, me.data, &one, plan)
	}
	return slackapi.Result{}, nil
}
