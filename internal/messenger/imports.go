package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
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

// importPlan is what an import brings and how far it has come, kept as its
// progress.
type importPlan struct {
	Name     string          `json:"name"`
	People   []importPerson  `json:"people"`
	Channels []importChannel `json:"channels"`
	// Workspace is the one it comes into, the one whose administrator
	// opened it ("" for one opened before imports were a workspace's: the
	// organization's first).
	Workspace string `json:"workspace,omitempty"`
	// Files says whether the files come too, from where Slack keeps them.
	Files    bool   `json:"files"`
	Messages int    `json:"messages"`
	Brought  int    `json:"files_brought"`
	Left     int    `json:"files_left"`
	Error    string `json:"error,omitempty"`
	// Traced says what it brings notes it brought it, so it can be taken
	// back (one opened before it could can't be). Removing is who is
	// taking that back (import_reverse.go), by number, while it goes on;
	// Removed is when it was taken back.
	Traced   bool  `json:"traced,omitempty"`
	Removing int64 `json:"removing,omitempty"`
	Removed  int64 `json:"removed,omitempty"`
}

// importPerson is someone of the export: who they are here ("" for a name
// alone).
type importPerson struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Bot   bool   `json:"bot,omitempty"`
	Gone  bool   `json:"gone,omitempty"`
	As    string `json:"as,omitempty"`
}

// importChannel is a conversation of the export, and where it goes: a new
// one ("new"), nowhere ("skip"), or a channel here by its ID.
type importChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Archived bool   `json:"archived,omitempty"`
	Members  int    `json:"members"`
	Days     int    `json:"days"`
	Into     string `json:"into"`
	Done     bool   `json:"done,omitempty"`
	Messages int    `json:"messages"`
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
	me, err := w.adminOf(ctx, call)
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
	export, done, err := w.openExport(ctx, one.StoredKey)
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

// placedIn says a channel is one of a workspace's: placed in it, shared with
// the whole organization, or placed nowhere.
func placedIn(channel store.Channel, workspace string) bool {
	return channel.OrgWide || len(channel.Workspaces) == 0 || slices.Contains(channel.Workspaces, workspace)
}

// importInto is where a conversation of an export goes unless an
// administrator chooses: where it went before, then — a public channel —
// the general channel into the general channel and any other into the one
// of its name; else a new one.
func importInto(ours []store.Channel, conversation slackexport.Conversation, before string) string {
	for _, same := range []func(store.Channel) bool{
		func(channel store.Channel) bool { return before != "" && channel.ID == before },
		func(channel store.Channel) bool { return conversation.General && channel.General },
		func(channel store.Channel) bool { return channel.Name == conversation.Name },
	} {
		for _, channel := range ours {
			if same(channel) && (channel.ID == before || conversation.Kind == "public" && channel.Kind == "public") {
				return channel.ID
			}
		}
	}
	return "new"
}

// importTargets are the channels an import's conversations may go into:
// only the workspace's own, as Slack brings an export into the workspace it
// is given to — its public channels, joined or not, and the private ones the
// administrator is in.
func importTargets(ctx context.Context, me caller) ([]store.Channel, error) {
	channels, err := me.data.Conversations(ctx, me.user.PK, me.workspace)
	ours := []store.Channel{}
	for _, channel := range channels {
		if (channel.Kind == "public" || channel.Kind == "private") && placedIn(channel, me.workspace.ID) {
			ours = append(ours, channel)
		}
	}
	return ours, err
}

// importOf says an import is a workspace's: opened by its administrator, or
// opened before imports were a workspace's.
func importOf(plan importPlan, workspace string) bool {
	return plan.Workspace == "" || plan.Workspace == workspace
}

func (w *web) planOf(ctx context.Context, me caller, export *slackexport.Export) (importPlan, error) {
	plan := importPlan{Workspace: me.workspace.ID, Files: true, People: []importPerson{}, Channels: []importChannel{}, Traced: true}
	members, err := me.data.People(ctx, me.workspace)
	if err != nil {
		return plan, err
	}
	byMail := map[string]string{}
	for _, person := range members {
		if person.Profile.Email != "" && !person.Deactivated {
			byMail[strings.ToLower(person.Profile.Email)] = person.ID
		}
	}
	brought, err := me.data.BroughtAs(ctx, export.Team, "user")
	if err != nil {
		return plan, err
	}
	here := map[string]bool{}
	for _, person := range members {
		here[person.ID] = true
	}
	for _, user := range export.Users {
		one := importPerson{ID: user.ID, Name: user.Called(), Email: user.Profile.Email, Bot: user.Bot || user.ID == slackbotID, Gone: user.Deleted}
		if one.As = byMail[strings.ToLower(user.Profile.Email)]; one.As == "" && here[brought[user.ID]] {
			one.As = brought[user.ID]
		}
		plan.People = append(plan.People, one)
	}
	slices.SortFunc(plan.People, func(a, b importPerson) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	ours, err := importTargets(ctx, me)
	if err != nil {
		return plan, err
	}
	came, err := me.data.BroughtAs(ctx, export.Team, "conversation")
	if err != nil {
		return plan, err
	}
	for _, conversation := range export.Conversations {
		one := importChannel{ID: conversation.ID, Name: conversation.Name, Kind: conversation.Kind, Archived: conversation.Archived,
			Members: len(conversation.Members), Days: len(export.Days(conversation)), Into: "new"}
		one.Into = importInto(ours, conversation, came[conversation.ID])
		plan.Channels = append(plan.Channels, one)
	}
	return plan, nil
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
	me, err := w.adminOf(ctx, call)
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

// importNamed is the import a call names, as an administrator.
func (w *web) importNamed(ctx context.Context, call *slackapi.Call) (caller, store.Import, importPlan, error) {
	plan := importPlan{}
	me, err := w.adminOf(ctx, call)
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
		plan.People[at].As = as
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

// importsPeople are those brought over who have no account here: what they
// wrote can be given to who they are, once they have come.
func (w *web) importsPeople(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	people, wrote, err := me.data.Unclaimed(ctx, me.workspace)
	objects := []map[string]any{}
	for at, person := range people {
		objects = append(objects, map[string]any{"id": person.ID, "name": person.Name(), "email": person.Profile.Email, "messages": wrote[at]})
	}
	return slackapi.Result{"people": objects}, err
}

func (w *web) importsClaim(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	imported, err := me.data.PersonByID(ctx, me.workspace, arg(call, "imported"))
	if err != nil || imported.Kind != "imported" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	person, err := me.data.PersonByID(ctx, me.workspace, arg(call, "user"))
	if err != nil || person.Role == "" {
		return nil, errors.Join(found(err, "user_not_found"), slackapi.Refuse("user_not_found"))
	}
	if err := claimInTurns(ctx, me.data, imported.PK, person.PK); err != nil {
		return nil, err
	}
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "workspace_changed"})
	return slackapi.Result{}, nil
}
